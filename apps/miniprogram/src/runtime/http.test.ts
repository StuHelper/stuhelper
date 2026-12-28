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
it('shares rotation across downloads and JSON, tunnels PATCH and aborts RequestTask', async () => {
  let rotations = 0
  const abort = vi.fn()
  const calls: WechatRequestOptions[] = []
  const headers: string[] = []
  const unlink = vi.fn()
  vi.stubGlobal('wx', {
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
    getFileSystemManager: () => ({ unlink }),
    openDocument: vi.fn(),
    downloadFile(o: WechatMiniprogram.DownloadFileOption) {
      const token = o.header!.Authorization
      headers.push(token)
      const statusCode = token === 'Bearer rotated' ? 200 : 401
      queueMicrotask(() =>
        o.success?.({
          statusCode,
          tempFilePath: 'temp-' + statusCode,
        } as WechatMiniprogram.DownloadFileSuccessCallbackResult),
      )
      return { abort: vi.fn() }
    },
    request(o: WechatRequestOptions) {
      calls.push(o)
      if (o.url.endsWith('/refresh')) {
        rotations++
        send(o, 200, { access_token: 'rotated', refresh_token: 'rotated-refresh' })
      } else if (o.header.authorization !== 'Bearer rotated') send(o, 401, {})
      else if (!o.url.endsWith('/schools')) send(o, 200, { display_name: 'ok' })
      return { abort }
    },
  })
  const { api } = await import('./http')
  const { session } = await import('./session')
  const { PreviewFiles } = await import('./files')
  const files = new PreviewFiles()
  session.refresh = 'initial'
  session.access = 'expired'
  await Promise.all([
    ...[1, 2, 3].map(() => api().GET('/api/v1/profile/me')),
    files.open('/api/v1/admin/resources/versions/a/files/b/preview', 'application/pdf', 1),
  ])
  expect(headers).toEqual(['Bearer expired', 'Bearer rotated'])
  expect(unlink).toHaveBeenCalledWith({ filePath: 'temp-401' })
  expect(wx.openDocument).toHaveBeenCalledWith({
    filePath: 'temp-200',
    fileType: 'pdf',
    showMenu: false,
  })
  files.clear()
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
it.each([401, 403])('stops after one download retry ending in %i', async (status) => {
  const unlink = vi.fn()
  const downloadFile = vi.fn((o: WechatMiniprogram.DownloadFileOption) => {
    const statusCode = o.header!.Authorization === 'Bearer new' ? status : 401
    queueMicrotask(() =>
      o.success?.({ statusCode, tempFilePath: 'tmp' } as WechatMiniprogram.DownloadFileSuccessCallbackResult),
    )
    return { abort: vi.fn() }
  })
  vi.stubGlobal('wx', {
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
    getFileSystemManager: () => ({ unlink }),
    downloadFile,
    request(o: WechatRequestOptions) {
      send(o, 200, { access_token: 'new', refresh_token: 'keep' })
      return { abort: vi.fn() }
    },
  })
  const { PreviewFiles } = await import('./files')
  const { session } = await import('./session')
  session.refresh = 'initial'
  const path = '/api/v1/admin/resources/versions/a/files/b/preview'
  await expect(new PreviewFiles().open(path, 'application/pdf', 1)).rejects.toMatchObject({ status })
  expect(downloadFile).toHaveBeenCalledTimes(2)
  expect(unlink).toHaveBeenCalledTimes(2)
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

it('merges DownloadTask challenge headers, rotates once and releases temporary files', async () => {
  const unlink = vi.fn(), challenge = vi.fn(async (response: Response) => {
    expect(response.headers.get('X-Guard-Challenge')).toBe('mode=member')
    expect(response.headers.get('X-Guard-Reason')).toBe('download')
    return 'retry' as const
  })
  const headers: string[] = []
  type Bridge = import('@stuhelper/client-core/miniprogram').WechatFileBridge
  vi.stubGlobal('wx', {
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
    getFileSystemManager: () => ({ unlink }),
    openDocument: vi.fn(),
    downloadFile(o: Parameters<Bridge['downloadFile']>[0]) {
      const index = headers.length
      headers.push(o.header.Authorization)
      let emit: ((event: { header: Record<string, string> }) => void) | undefined
      queueMicrotask(() => {
        if (!index) emit?.({ header: { 'x-guard-challenge': 'mode=member' } })
        o.success({
          tempFilePath: 'temporary-' + index,
          header: { 'X-Guard-Reason': 'download' },
          statusCode: [403, 401, 200][index],
        })
        o.complete()
      })
      return { abort: vi.fn(), onHeadersReceived(fn: typeof emit) { emit = fn } }
    },
    request(o: WechatRequestOptions) {
      send(o, 200, { access_token: 'new', refresh_token: 'next' })
      return { abort: vi.fn() }
    },
  })
  const { registerMiniProgramExtensions } = await import('./extensions')
  registerMiniProgramExtensions([{ id: 'test', guardChallengeHandler: challenge }])
  const { session } = await import('./session')
  const { PreviewFiles } = await import('./files')
  session.access = 'old'
  session.refresh = 'initial'
  const files = new PreviewFiles()
  await files.open('/api/v1/admin/resources/versions/a/files/b/preview', 'application/pdf', 1)
  expect(challenge).toHaveBeenCalledOnce()
  expect(headers).toEqual(['Bearer old', 'Bearer old', 'Bearer new'])
  expect(unlink).toHaveBeenCalledTimes(2)
  files.clear()
  expect(unlink).toHaveBeenCalledTimes(3)
})
