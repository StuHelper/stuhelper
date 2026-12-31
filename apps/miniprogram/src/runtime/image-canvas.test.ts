import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import { canvasBridge, png, previewResponse } from '../../test/preview'
import type { View } from './page'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

async function viewer(width: number, height: number) {
  const { bridge, canvas, drawImage, query } = canvasBridge(width, height)
  vi.stubGlobal('wx', bridge)
  const { imageCanvas } = await import('./image-canvas')
  const control = new AbortController()
  const set = vi.fn()
  const view = { signal: control.signal, set, select: bridge.createSelectorQuery } as unknown as View
  return { control, set, query, drawImage, canvas, ...imageCanvas(view, 'slot') }
}

function jpeg(orientation: number) {
  // APP1 Exif with little-endian IFD0 orientation followed by a 4000x3000 SOF0.
  return new Uint8Array([
    255, 216, 255, 225, 0, 34, 69, 120, 105, 102, 0, 0, 73, 73, 42, 0, 8, 0, 0, 0,
    1, 0, 18, 1, 3, 0, 1, 0, 0, 0, orientation, 0, 0, 0, 0, 0, 0, 0,
    255, 192, 0, 17, 8, 11, 184, 15, 160, 3, 1, 34, 0, 2, 17, 1, 3, 17, 1,
  ]).buffer
}

it.each([5, 6, 7, 8])('mounts before querying and scales decoded EXIF %i dimensions', async (orientation) => {
  const { paint, control, set, query, canvas } = await viewer(3000, 4000)
  const pending = paint([0], control.signal, { type: 'image/jpeg', bytes: jpeg(orientation) }, undefined, { visible: true })
  expect(query.select).not.toHaveBeenCalled()
  set.mock.calls[0][1]()
  expect(await pending).toBe(427)
  expect(canvas).toMatchObject({ width: 960, height: 1280 })
  control.abort()
  expect(canvas).toMatchObject({ width: 0, height: 0 })
})

it('accepts up to 16 MP, rejects larger sources before decode, and rejects an unrotated mismatch', async () => {
  const { paint, control, canvas } = await viewer(4096, 4096)
  await expect(paint([0], control.signal, { type: 'image/png', bytes: png(4096, 4097) }))
    .rejects.toMatchObject({ status: 413 })
  expect(canvas.createImage).not.toHaveBeenCalled()
  await paint([0], control.signal, { type: 'image/png', bytes: png(4096, 4096) })
  expect(canvas.width).toBe(1280)
  const other = await viewer(3000, 4000)
  await expect(other.paint([0], other.control.signal, { type: 'image/jpeg', bytes: jpeg(1) }))
    .rejects.toMatchObject({ status: 415 })
  expect(other.drawImage).not.toHaveBeenCalled()
})

it.each(['', '1,2', '0', '10001', '1.2'])('rejects an invalid page count for a moderation PDF (%s)', async (count) => {
  const path = '/api/v1/admin/resources/versions/a/files/b/preview'
  const reply = previewResponse()
  vi.stubGlobal('wx', {
    request(o: WechatRequestOptions) {
      queueMicrotask(() => o.success({ ...reply, header: { ...reply.header, 'X-StuHelper-PDF-Pages': count } }))
      return { abort: vi.fn() }
    },
  })
  const { withMemoryPreview } = await import('./image-canvas')
  const consume = vi.fn()
  await expect(withMemoryPreview(
    { path, mime: 'application/pdf', page: 1 }, new AbortController().signal, consume,
  )).rejects.toMatchObject({ status: 415 })
  expect(consume).not.toHaveBeenCalled()
})

it.each(['ok', 'throw', 'abort', 'purpose', 'cache', 'limit'])('previews a scoped pending avatar and wipes its buffer on %s', async (mode) => {
  const path = '/api/v1/admin/profiles/a1-b2/pending-avatar'
  const reply = previewResponse()
  if (mode === 'cache') reply.header['Cache-Control'] = 'private'
  if (mode === 'purpose') reply.header['X-StuHelper-Delivery-Purpose'] = 'explicit_export'
  const request = vi.fn((o: WechatRequestOptions) => {
    queueMicrotask(() => o.success(reply))
    return { abort: vi.fn() }
  })
  const disk = vi.fn()
  vi.stubGlobal('wx', { request, downloadFile: disk, previewImage: disk, openDocument: disk, getFileSystemManager: disk })
  const { withMemoryPreview } = await import('./image-canvas')
  const control = new AbortController()
  const consume = vi.fn((data: { bytes: ArrayBuffer }, signal: AbortSignal) => {
    expect(new Uint8Array(data.bytes)[0]).toBe(137)
    if (mode === 'abort') control.abort()
    signal.throwIfAborted()
    if (mode === 'throw') throw new Error('decode')
    return true
  })
  const result = withMemoryPreview({ path, maxBytes: mode === 'limit' ? 1 : undefined }, control.signal, consume)
  if (mode === 'ok') await expect(result).resolves.toBe(true)
  else await expect(result).rejects.toThrow()
  expect(request.mock.calls[0][0].url).toContain(path)
  expect(request.mock.calls[0][0].header['cache-control']).toBe('no-store')
  if (['cache', 'purpose', 'limit'].includes(mode)) expect(consume).not.toHaveBeenCalled()
  else expect(new Uint8Array(consume.mock.calls[0][0].bytes).every((n) => n === 0)).toBe(true)
  expect(disk).not.toHaveBeenCalled()
})
