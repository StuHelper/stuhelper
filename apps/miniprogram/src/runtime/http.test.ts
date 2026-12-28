import { previewResponse } from '../../test/preview'
import { it, expect, vi, afterEach } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})
function send(o: WechatRequestOptions, statusCode: number, value: object) {
  queueMicrotask(() =>
    o.success({
      statusCode,
      header: { 'Content-Type': 'application/json' },
      data: new TextEncoder().encode(JSON.stringify(value)).buffer,
    }),
  )
}
const preview = '/api/v1/admin/resources/versions/a/files/b/preview'
async function readPreview() {
  const { withMemoryPreview } = await import('./image-canvas')
  return withMemoryPreview({ path: preview }, new AbortController().signal, ({ bytes }) => bytes.byteLength)
}

it('shares rotation across previews and JSON, tunnels PATCH and aborts RequestTask', async () => {
  let rotations = 0
  const abort = vi.fn()
  const calls: WechatRequestOptions[] = []
  const headers: string[] = []
  const downloadFile = vi.fn()
  vi.stubGlobal('wx', {
    setStorageSync: vi.fn(), removeStorageSync: vi.fn(), downloadFile, openDocument: vi.fn(),
    request(o: WechatRequestOptions) {
      calls.push(o)
      if (o.url.endsWith(preview)) headers.push(o.header.authorization)
      if (o.url.endsWith('/refresh')) {
        rotations++
        send(o, 200, { access_token: 'rotated', refresh_token: 'rotated-refresh' })
      } else if (o.header.authorization !== 'Bearer rotated') send(o, 401, {})
      else if (o.url.endsWith(preview)) queueMicrotask(() => o.success(previewResponse()))
      else if (!o.url.endsWith('/schools')) send(o, 200, { display_name: 'ok' })
      return { abort }
    },
  })
  const { api } = await import('./http')
  const { session } = await import('./session')
  session.refresh = 'initial'
  session.access = 'expired'
  await import('./image-canvas')
  await Promise.all([readPreview(), ...[1, 2, 3].map(() => api().GET('/api/v1/profile/me'))])
  expect(headers).toEqual(['Bearer expired', 'Bearer rotated'])
  expect(downloadFile).not.toHaveBeenCalled()
  expect(wx.openDocument).not.toHaveBeenCalled()
  expect(rotations).toBe(1)
  expect(session.refresh).toBe('rotated-refresh')
  await api().PATCH('/api/v1/profile/me', { body: { expected_revision: 3, display_name: 'ok' } })
  expect(JSON.parse(new TextDecoder().decode(calls.at(-1)?.data))).toMatchObject({
    expected_revision: 3,
  })
  expect(calls.at(-1)?.method).toBe('POST')
  expect(calls.at(-1)?.header['X-HTTP-Method-Override']).toBe('PATCH')
  const controller = new AbortController()
  const request = api().GET('/api/v1/schools', { signal: controller.signal })
  await vi.waitFor(() => expect(calls.at(-1)?.url).toMatch(/schools$/))
  controller.abort()
  await expect(request).rejects.toMatchObject({ name: 'AbortError' })
  expect(abort).toHaveBeenCalledOnce()
})
it.each([401, 403])('stops after one preview retry ending in %i', async (status) => {
  const headers: string[] = []
  const downloadFile = vi.fn()
  vi.stubGlobal('wx', {
    setStorageSync: vi.fn(), removeStorageSync: vi.fn(), downloadFile,
    request(o: WechatRequestOptions) {
      if (o.url.endsWith(preview)) {
        headers.push(o.header.authorization)
        send(o, headers.length === 1 ? 401 : status, {})
      } else send(o, 200, { access_token: 'new', refresh_token: 'keep' })
      return { abort: vi.fn() }
    },
  })
  const { session } = await import('./session')
  session.refresh = 'initial'
  session.access = 'old'
  await expect(readPreview()).rejects.toMatchObject({ status })
  expect(headers).toEqual(['Bearer old', 'Bearer new'])
  expect(downloadFile).not.toHaveBeenCalled()
  expect(session.refresh).toBe(status === 401 ? '' : 'keep')
})
it('reads exactly 4 MiB then only the tail from the native filesystem', async () => {
  const size = 4 << 20,
    readFileSync = vi.fn(
      (_path: string, _encoding: undefined, _offset: number, length: number) =>
        new ArrayBuffer(length),
    )
  const offsets: number[] = []
  vi.stubGlobal('wx', {
    getFileSystemManager: () => ({ readFileSync }),
    request(o: WechatRequestOptions) {
      if (o.url.endsWith('/content')) {
        expect(o.header['X-HTTP-Method-Override']).toBe('PATCH')
        expect(o.header['content-type']).toBe('application/octet-stream')
        const offset = Number(o.header['upload-offset'])
        offsets.push(offset)
        send(o, 200, { asset_id: 'asset', uploaded_bytes: offset + o.data!.byteLength })
      } else send(o, 200, { id: 'upload', uploaded_bytes: 0 })
      return { abort: vi.fn() }
    },
  })
  const { upload } = await import('./files')
  const file = { size: size + 13, path: 'tmp', name: 'file.pdf' }
  expect(await upload(file, 'east', 'resource_file', new AbortController().signal, vi.fn())).toBe(
    'asset',
  )
  expect(offsets).toEqual([0, size])
  expect(readFileSync.mock.calls).toEqual([
    ['tmp', undefined, 0, size],
    ['tmp', undefined, size, 13],
  ])
})

it('merges preview challenge headers, rotates once and never opens a temporary file', async () => {
  const challenge = vi.fn(async (response: Response) => {
    expect(response.headers.get('X-Guard-Challenge')).toBe('mode=member')
    expect(response.headers.get('X-Guard-Reason')).toBe('download')
    return 'retry' as const
  })
  const headers: string[] = []
  const downloadFile = vi.fn()
  vi.stubGlobal('wx', {
    setStorageSync: vi.fn(), removeStorageSync: vi.fn(), downloadFile,
    request(o: WechatRequestOptions) {
      if (!o.url.endsWith(preview)) {
        send(o, 200, { access_token: 'new', refresh_token: 'next' })
        return { abort: vi.fn() }
      }
      const index = headers.length
      headers.push(o.header.authorization)
      let emit: ((event: { header: Record<string, string> }) => void) | undefined
      queueMicrotask(() => {
        if (!index) emit?.({ header: { 'x-guard-challenge': 'mode=member' } })
        if (index === 2) return o.success(previewResponse())
        o.success({ data: new ArrayBuffer(0), header: { 'X-Guard-Reason': 'download' }, statusCode: [403, 401][index] })
      })
      return { abort: vi.fn(), onHeadersReceived(fn: typeof emit) { emit = fn } }
    },
  })
  const { registerMiniProgramExtensions } = await import('./extensions')
  registerMiniProgramExtensions([{ id: 'test', guardChallengeHandler: challenge }])
  const { session } = await import('./session')
  session.access = 'old'
  session.refresh = 'initial'
  await readPreview()
  expect(challenge).toHaveBeenCalledOnce()
  expect(headers).toEqual(['Bearer old', 'Bearer old', 'Bearer new'])
  expect(downloadFile).not.toHaveBeenCalled()
})

it('keeps one replay key after status 0 and 5xx and rotates it on a 4xx, success or changed input', async () => {
  vi.stubGlobal('wx', {})
  const { retryable } = await import('./http')
  const { HttpError } = await import('@stuhelper/client-core')
  const controller = new AbortController()
  const write = retryable(controller.signal)
  const keys: string[] = []
  const run = (status: number, value = 1) => write({ value }, async ({ header }) => {
    keys.push(header['Idempotency-Key'])
    if (status !== 200) throw new HttpError(status, 'internal')
  })
  for (const code of [0, 408, 504, 409]) await expect(run(code)).rejects.toMatchObject({ status: code })
  expect(new Set(keys).size).toBe(1)
  await run(200)
  await expect(run(0)).rejects.toMatchObject({ status: 0 })
  await run(200, 2)
  expect(new Set(keys).size).toBe(4)
  controller.abort()
  await expect(run(200)).rejects.toMatchObject({ name: 'AbortError' })
})
