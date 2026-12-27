import { readLocalFileBytes } from '../../runtime/files'
import { http } from '../../runtime/http'
import { privateApi } from './common'
import type { View } from '../../runtime/page'
import type { ImageBinding } from './ast'
import { uuid } from './identifiers'

// Keep bytes and image sources in the view, never in setData or a downloaded file.
async function source(school: string, image: ImageBinding, signal: AbortSignal) {
  const { asset_id } = image.asset
  if (!uuid.test(asset_id)) return
  if (image.kind === 'staged') {
    const bytes = readLocalFileBytes(image.path, image.asset.size_bytes)
    if (bytes.byteLength !== image.asset.size_bytes) return
    return 'data:' + image.asset.mime_type + ';base64,' + wx.arrayBufferToBase64(bytes)
  }
  if (!uuid.test(image.id)) return
  const options = {
    parseAs: 'arrayBuffer' as const, signal, headers: { 'Cache-Control': 'no-store' },
    params: { path: { school, id: image.id, asset_id } },
  }
  const { data, response } = image.kind === 'revision'
    ? await privateApi().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/revisions/{revision_id}/images/{asset_id}', {
        ...options, params: { path: { school, short_code: image.code, revision_id: image.id, asset_id } },
      })
    : image.kind === 'draft'
      ? await privateApi().GET('/api/v1/schools/{school}/wiki/me/drafts/{id}/images/{asset_id}', options)
      : await privateApi().GET('/api/v1/schools/{school}/wiki/me/submissions/{id}/images/{asset_id}', options)
  signal.throwIfAborted()
  const type = response.headers.get('Content-Type')?.split(';')[0] ?? ''
  if (response.status !== 200 || !data || !data.byteLength || data.byteLength > 20 * 1024 * 1024 ||
    !['image/png', 'image/jpeg'].includes(type) ||
    response.headers.get('X-StuHelper-Delivery-Purpose') !== 'memory_only' ||
    (image.kind !== 'proposal' && (type !== image.asset.mime_type || data.byteLength !== image.asset.size_bytes)))
    return
  return 'data:' + type + ';base64,' + wx.arrayBufferToBase64(data)
}

type Frame = { node: WechatMiniprogram.Canvas; width: number }
type Status = { ready?: boolean; failed?: boolean; height?: number }
function release(canvas: WechatMiniprogram.Canvas) {
  canvas.width = canvas.height = 0
}

// Only one full source is decoded at a time. The server accepts static PNG/JPEG
// up to 8192 px and 16 MP. Limit combined visible backing stores to 16 MiB.
export function media(v: View, group: 'images' | 'proposalImages') {
  let active: AbortController | undefined
  const canvases = new Set<WechatMiniprogram.Canvas>()
  let status: Record<string, Status> = {}
  let ids = new Map<string, number[]>()
  let sources = new Map<string, ImageBinding>()
  let queue = Promise.resolve()
  let pixels = 0

  function clear() {
    active?.abort()
    active = undefined
    canvases.forEach(release)
    canvases.clear()
    status = {}
    ids = new Map()
    sources = new Map()
    queue = Promise.resolve()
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

  async function paint(key: string, signal: AbortSignal) {
    signal.throwIfAborted()
    const binding = sources.get(key)
    const slots = ids.get(key)
    if (!binding || !slots?.length) return
    const src = await source(v.school, binding, signal)
    signal.throwIfAborted()
    if (!src) throw new Error()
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
        image.src = src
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
      status[key] = { ready: true, height: Math.max(1, Math.round(first.width * height / width)) }
      v.set({ [group]: status })
    } finally {
      image.src = ''
    }
  }
  function enqueue(id: string) {
    if (!active || active.signal.aborted) return
    const signal = AbortSignal.any([active.signal, http.binarySignal])
    queue = queue.then(() => paint(id, signal)).catch(() => {
      if (signal.aborted) return
      status[id] = { failed: true }
      v.set({ [group]: status })
    })
  }
  return {
    clear,
    mount(assets: Map<string, number[]>, bindings: Map<string, ImageBinding>) {
      clear()
      active = new AbortController()
      const current = active
      ids = assets
      sources = bindings
      pixels = Math.floor(4 * 1024 * 1024 / Math.max(1, [...ids.values()].reduce((n, a) => n + a.length, 0)))
      v.set({ [group]: status }, () => {
        if (current === active) for (const id of assets.keys()) enqueue(id)
      })
    },
    retry({ id }: Record<string, string>) {
      if (!status[id]?.failed || !ids.has(id)) return
      status[id] = {}
      v.set({ [group]: status }, () => enqueue(id))
    },
  }
}
