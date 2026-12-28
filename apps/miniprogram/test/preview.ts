import { Buffer } from 'node:buffer'
import { vi } from 'vitest'

export function png(width = 1, height = 1) {
  const data = Uint8Array.from(Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII=',
    'base64',
  ))
  const header = new DataView(data.buffer)
  header.setUint32(16, width)
  header.setUint32(20, height)
  return data.buffer
}

export function previewResponse(data = png(), type = 'image/png') {
  return {
    statusCode: 200, data,
    header: { 'Cache-Control': 'no-store', 'Content-Type': type, 'X-StuHelper-Delivery-Purpose': 'memory_only' },
  }
}

export function canvasBridge(width = 1, height = 1) {
  const drawImage = vi.fn()
  const canvas = {
    width: 0, height: 0, getContext: () => ({ drawImage }),
    createImage: vi.fn(() => ({
      width, height, onload: () => {},
      set src(value: string) { if (value) queueMicrotask(() => this.onload()) },
    })),
  }
  const query = {
    select: vi.fn(() => query),
    fields: () => query,
    exec: (done: (frames: unknown[]) => void) => done([{ node: canvas, width: 320 }]),
  }
  return {
    canvas, drawImage, query,
    bridge: {
      downloadFile: vi.fn(), previewImage: vi.fn(), openDocument: vi.fn(),
      createSelectorQuery: () => query,
      arrayBufferToBase64: (bytes: ArrayBuffer) => Buffer.from(bytes).toString('base64'),
    },
  }
}
