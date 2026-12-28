import type { View } from './page'

type Frame = { node: WechatMiniprogram.Canvas; width: number }

// Keep protected images off the filesystem and out of setData. The caller
// owns the read signal, the backing-store budget and the visible canvas slots.
export function imageCanvas(v: View, group: string) {
  const canvases = new Set<WechatMiniprogram.Canvas>()
  function clear() {
    for (const canvas of canvases) canvas.width = canvas.height = 0
    canvases.clear()
  }
  v.signal.addEventListener('abort', clear)

  function locate(index: number, signal: AbortSignal) {
    return new Promise<Frame>((resolve, reject) => {
      const timeout = setTimeout(() => finish(), 5000)
      const cancel = () => finish()
      function finish(frame?: Frame) {
        clearTimeout(timeout)
        signal.removeEventListener('abort', cancel)
        if (frame?.node && frame.width > 0 && !signal.aborted) resolve(frame)
        else reject()
      }
      signal.addEventListener('abort', cancel)
      v.select().select('#' + group + '-' + index).fields({ node: true, size: true })
        .exec(([frame]) => finish(frame))
    })
  }

  async function paint(
    slots: number[], signal: AbortSignal, data: { type: string; bytes: ArrayBuffer }, pixels: number,
  ) {
    signal.throwIfAborted()
    const first = await locate(slots[0], signal)
    signal.throwIfAborted()
    const image = first.node.createImage()
    try {
      await new Promise<void>((resolve, reject) => {
        const timeout = setTimeout(() => done(false), 15000)
        const cancel = () => done(false)
        function done(ok: boolean) {
          clearTimeout(timeout)
          signal.removeEventListener('abort', cancel)
          image.onload = image.onerror = () => {}
          if (ok) resolve()
          else reject()
        }
        signal.addEventListener('abort', cancel)
        image.onload = () => done(true)
        image.onerror = cancel
        image.src = 'data:' + data.type + ';base64,' + wx.arrayBufferToBase64(data.bytes)
      })
      signal.throwIfAborted()
      const { width, height } = image
      if (!Number.isInteger(width) || !Number.isInteger(height) || width < 1 || height < 1 ||
        Math.max(width, height) > 8192 || width * height > 2 ** 24) throw new Error()
      const scale = Math.min(1, 1280 / Math.max(width, height), Math.sqrt(pixels / (width * height)))
      for (const index of slots) {
        const frame = index === slots[0] ? first : await locate(index, signal)
        signal.throwIfAborted()
        const canvas = frame.node
        canvases.add(canvas)
        canvas.width = Math.max(1, Math.floor(width * scale))
        canvas.height = Math.max(1, Math.floor(height * scale))
        canvas.getContext('2d').drawImage(image, 0, 0, canvas.width, canvas.height)
      }
      return Math.max(1, Math.round(first.width * height / width))
    } finally {
      image.src = ''
    }
  }
  return { paint, clear }
}
