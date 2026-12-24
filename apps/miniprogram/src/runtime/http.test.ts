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
it('shares a rotation across parallel 401s, sends PATCH as POST and aborts RequestTask', async () => {
  let rotations = 0
  const abort = vi.fn()
  const calls: WechatRequestOptions[] = []
  vi.stubGlobal('wx', {
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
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
  session.refresh = 'initial'
  await Promise.all([1, 2, 3].map(() => api().GET('/api/v1/profile/me')))
  expect(rotations).toBe(1)
  expect(session.refresh).toBe('rotated-refresh')
  await api().PATCH('/api/v1/profile/me', { body: { display_name: 'ok' } })
  expect(calls.at(-1)?.method).toBe('POST')
  expect(calls.at(-1)?.header['X-HTTP-Method-Override']).toBe('PATCH')
  const controller = new AbortController()
  const request = api().GET('/api/v1/schools', { signal: controller.signal })
  await vi.waitFor(() => expect(calls.at(-1)?.url).toMatch(/schools$/))
  controller.abort()
  await expect(request).rejects.toMatchObject({ name: 'AbortError' })
  expect(abort).toHaveBeenCalledOnce()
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
