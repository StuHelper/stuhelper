import { readLocalFileBytes } from '../../runtime/files'
import { http } from '../../runtime/http'
import { imageCanvas } from '../../runtime/image-canvas'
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
    return { type: image.asset.mime_type, bytes }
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
  return { type, bytes: data }
}

type Status = { ready?: boolean; failed?: boolean; height?: number }

// Only one full source is decoded at a time. The server accepts static PNG/JPEG
// up to 8192 px and 16 MP. Limit combined visible backing stores to 16 MiB.
export function media(v: View, group: 'images' | 'proposalImages') {
  let active: AbortController | undefined
  const canvas = imageCanvas(v, group)
  let status: Record<string, Status> = {}
  let ids = new Map<string, number[]>()
  let sources = new Map<string, ImageBinding>()
  let decode = Promise.resolve()
  let enqueue: ((key: string) => void) | undefined
  let pixels = 0

  function clear() {
    active?.abort()
    active = undefined
    canvas.clear()
    status = {}
    ids = new Map()
    sources = new Map()
    enqueue = undefined
    decode = Promise.resolve()
  }
  v.signal.addEventListener('abort', clear)

  function update(key: string, state: Status) {
    status[key] = state
    v.set({ [group + '.' + key]: state })
  }

  // Each window owns its queue. Bound outstanding bytes as well as request
  // count. Convert to base64 and decode only once the previous paint finishes.
  function start(signal: AbortSignal) {
    const queue = [...ids.keys()]
    const budget = 20 * 1024 * 1024
    let running = 0, reserved = 0
    async function fetchImage(key: string, binding: ImageBinding) {
      const data = await source(v.school, binding, signal)
      signal.throwIfAborted()
      if (!data) throw new Error()
      const slots = ids.get(key)
      if (!slots?.length) return
      const job = decode.then(async () => {
        const height = await canvas.paint(slots, signal, data, pixels)
        if (!signal.aborted) update(key, { ready: true, height })
      })
      decode = job.catch(() => {})
      await job
    }
    function drain() {
      while (!signal.aborted && running < 3 && queue.length) {
        const id = queue[0]
        const binding = sources.get(id)
        if (!binding) {
          queue.shift()
          continue
        }
        const size = binding.kind === 'proposal' ? budget : binding.asset.size_bytes
        if (reserved + size > budget) return
        queue.shift()
        reserved += size
        running++
        void fetchImage(id, binding).catch(() => {
          if (!signal.aborted) update(id, { failed: true })
        }).finally(() => {
          reserved -= size
          running--
          drain()
        })
      }
    }
    enqueue = (id) => {
      queue.push(id)
      drain()
    }
    drain()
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
        if (current === active) start(AbortSignal.any([current.signal, http.binarySignal]))
      })
    },
    retry({ id }: Record<string, string>) {
      if (!status[id]?.failed || !ids.has(id)) return
      update(id, {})
      enqueue?.(id)
    },
  }
}
