import { readLocalFileBytes } from '../../runtime/files'
import { http } from '../../runtime/http'
import { imageCanvas, withMemoryPreview, type MemoryContent } from '../../runtime/image-canvas'
import type { View } from '../../runtime/page'
import type { ImageBinding } from './ast'
import { uuid } from './identifiers'

// Keep bytes and image sources in the view, never in setData or a downloaded file.
async function source(school: string, image: ImageBinding, signal: AbortSignal,
  consume: (data: MemoryContent, signal: AbortSignal) => Promise<void>) {
  const { asset_id } = image.asset
  if (!uuid.test(asset_id)) throw new Error()
  if (image.kind === 'staged') {
    const bytes = readLocalFileBytes(image.path, image.asset.size_bytes)
    try {
      if (bytes.byteLength !== image.asset.size_bytes) throw new Error()
      return await consume({ type: image.asset.mime_type, bytes }, signal)
    } finally {
      new Uint8Array(bytes).fill(0)
    }
  }
  if (!uuid.test(image.id)) throw new Error()
  const scope = image.kind === 'revision' ? 'pages/' + image.code + '/revisions/'
    : image.kind === 'draft' ? 'me/drafts/' : 'me/submissions/'
  const path = '/api/v1/schools/' + school + '/wiki/' + scope + image.id + '/images/' + asset_id
  return withMemoryPreview({ path, ...(image.kind === 'proposal' ? {} : {
    size: image.asset.size_bytes, mime: image.asset.mime_type,
  }) }, signal, (data, current) => {
    if (!['image/png', 'image/jpeg'].includes(data.type)) throw new Error()
    return consume(data, current)
  })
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
      await source(v.school, binding, signal, async (data, current) => {
        const slots = ids.get(key)
        if (!slots?.length) return
        const job = decode.then(async () => {
          const height = await canvas.paint(slots, current, data, pixels)
          if (!current.aborted) update(key, { ready: true, height })
        })
        decode = job.catch(() => {})
        await job
      })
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
