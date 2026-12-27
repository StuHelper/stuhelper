import { imageSize } from 'image-size'
import { HttpError } from '@stuhelper/client-core'
import type { View } from '../../runtime/page'

const memoryLimit = 8 * 1024 ** 2
export const previewSizeLimit = memoryLimit

function verify(data: ArrayBuffer, mime: string) {
  if (data.byteLength > memoryLimit) throw new HttpError(413, 'payload_too_large')
  let size: ReturnType<typeof imageSize>
  try {
    size = imageSize(new Uint8Array(data))
  } catch {
    throw new HttpError(415, 'unsupported_media_type')
  }
  if ('image/' + (size.type === 'jpg' ? 'jpeg' : size.type) !== mime)
    throw new HttpError(415, 'unsupported_media_type')
  const { width, height } = size
  if (
    !Number.isSafeInteger(width) ||
    !Number.isSafeInteger(height) ||
    Math.min(width, height) < 1 ||
    Math.max(width, height) > 8192 ||
    width * height > 4 * 1024 ** 2
  )
    throw new HttpError(413, 'payload_too_large')
  return size
}

// Only project dimensions into setData. The data URI is retained for one
// canvas draw, then released, including on late completion after a revoke.
export async function renderImage(
  v: View,
  id: string,
  mime: string,
  data: ArrayBuffer,
  signal: AbortSignal,
  pagination?: { page: number; pages: number },
) {
  const { width, height } = verify(data, mime)
  signal.throwIfAborted()
  type Frame = { node: WechatMiniprogram.Canvas; width: number }
  const frame = await new Promise<Frame>((resolve, reject) => {
    const cancel = () => finish()
    const timer = setTimeout(cancel, 5000)
    function finish(frame?: Frame) {
      clearTimeout(timer)
      signal.removeEventListener('abort', cancel)
      if (frame?.node && frame.width > 0 && !signal.aborted) resolve(frame)
      else reject(new HttpError(415, 'unsupported_media_type'))
    }
    signal.addEventListener('abort', cancel, { once: true })
    v.set({ preview: { id, image: true, height: 1 } }, () => {
      if (signal.aborted) return finish()
      v.select()
        .select('#resource-preview')
        .fields({ node: true, size: true })
        .exec(([frame]) => finish(frame))
    })
  })
  signal.throwIfAborted()
  const canvas = frame.node,
    image = canvas.createImage()
  function clear() {
    canvas.width = canvas.height = 0
  }
  try {
    await new Promise<void>((resolve, reject) => {
      const cancel = () => done(false)
      const timer = setTimeout(cancel, 15000)
      function done(success: boolean) {
        clearTimeout(timer)
        signal.removeEventListener('abort', cancel)
        image.onload = image.onerror = () => {}
        if (success) resolve()
        else reject(new HttpError(415, 'unsupported_media_type'))
      }
      signal.addEventListener('abort', cancel, { once: true })
      image.onload = () => done(true)
      image.onerror = cancel
      image.src = 'data:' + mime + ';base64,' + wx.arrayBufferToBase64(data)
    })
    signal.throwIfAborted()
    if (image.width !== width || image.height !== height)
      throw new HttpError(415, 'unsupported_media_type')
    const scale = Math.min(1, 1600 / Math.max(width, height))
    canvas.width = Math.max(1, Math.round(width * scale))
    canvas.height = Math.max(1, Math.round(height * scale))
    canvas.getContext('2d').drawImage(image, 0, 0, canvas.width, canvas.height)
    v.set({
      preview: {
        id,
        image: true,
        ...pagination,
        height: Math.min(1600, Math.max(1, Math.round((frame.width * height) / width))),
      },
    })
    return clear
  } catch (error) {
    clear()
    throw error
  } finally {
    image.src = ''
  }
}
