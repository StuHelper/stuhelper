import { HttpError, isAllowedPreviewPath, isPreviewableMime, PREVIEW_MAX_BYTES, type paths } from '@stuhelper/client-core'
import { imageSize } from 'image-size'
import { http, origin } from './http'
import type { View } from './page'

export const previewSizeLimit = 8 * 1024 ** 2
const maxImageBytes = 20 * 1024 ** 2
export type MemoryPreview = {
  path: string
  mime?: string
  size?: number
  school?: string
  page?: number
  maxBytes?: number
}
export type MemoryContent = { type: string; bytes: ArrayBuffer; pages?: number }
type Frame = { node: WechatMiniprogram.Canvas; width: number; height: number }
type PreviewResponse = Pick<paths['/api/v1/resources/{short_code}/files/{file_id}/preview']['get'], 'responses'>
const unsupported = () => new HttpError(415, 'unsupported_media_type')
const tooLarge = () => new HttpError(413, 'payload_too_large')

// Accept only a canonical, query-free preview route. The caller never supplies
// a raw query or redirects. Page and school are scoped to resource previews.
export async function withMemoryPreview<T>(
  file: MemoryPreview,
  abort: AbortSignal,
  consume: (content: MemoryContent, signal: AbortSignal) => Promise<T> | T,
): Promise<T> {
  const { path, mime, size, page, school, maxBytes = maxImageBytes } = file
  const url = new URL(path, origin)
  const pdf = mime === 'application/pdf'
  if (url.origin !== new URL(origin).origin || url.pathname !== path || !isAllowedPreviewPath(path) ||
    (school !== undefined && (!path.startsWith('/api/v1/resources/') || !/^[a-z0-9-]+$/.test(school))) ||
    (pdf && (!/\/files\/[0-9a-f-]+\/preview$/.test(path) || !page || !Number.isInteger(page) || page < 1 || page > 10000)) ||
    (!pdf && page !== undefined)) throw new HttpError(400, 'invalid')
  if (mime && !isPreviewableMime(mime)) throw unsupported()
  const expectedType = pdf ? 'image/png' : mime
  const limit = Math.min(maxBytes, maxImageBytes)
  if (!(limit > 0) || (size !== undefined && (!Number.isSafeInteger(size) || size <= 0 ||
    size > (pdf ? PREVIEW_MAX_BYTES : limit)))) throw tooLarge()
  if (school) url.searchParams.set('school', school)
  if (page) url.searchParams.set('pdf_page', String(page))
  const signal = AbortSignal.any([abort, http.binarySignal])
  signal.throwIfAborted()
  const { data, response } = await http.api<Record<string, { get: PreviewResponse }>>(
    undefined, { requireNoStore: true },
  ).GET(url.pathname + url.search, {
    signal, parseAs: 'arrayBuffer', headers: { 'Cache-Control': 'no-store' },
  })
  try {
    signal.throwIfAborted()
    const type = response.headers.get('Content-Type')?.split(';')[0].trim() ?? ''
    if (response.status !== 200 || response.headers.get('X-StuHelper-Delivery-Purpose') !== 'memory_only' ||
      !isPreviewableMime(type) || (expectedType ? type !== expectedType : !type.startsWith('image/')))
      throw new HttpError(403, 'forbidden')
    if (!data?.byteLength || data.byteLength > limit) throw tooLarge()
    if (!pdf && size !== undefined && data.byteLength !== size) throw unsupported()
    const count = response.headers.get('X-StuHelper-PDF-Pages') ?? ''
    if (page && (!/^[1-9]\d{0,4}$/.test(count) || Number(count) > 10000 || Number(count) < page))
      throw unsupported()
    const result = await consume({ bytes: data, type, pages: page ? Number(count) : undefined }, signal)
    signal.throwIfAborted()
    return result
  } finally {
    if (data) new Uint8Array(data).fill(0)
  }
}

function dimensions({ type, bytes }: MemoryContent) {
  if (bytes.byteLength > maxImageBytes) throw tooLarge()
  let size: ReturnType<typeof imageSize>
  try {
    size = imageSize(new Uint8Array(bytes))
  } catch {
    throw unsupported()
  }
  if (!isPreviewableMime(type) || 'image/' + (size.type === 'jpg' ? 'jpeg' : size.type) !== type)
    throw unsupported()
  const { width, height } = size
  if (!Number.isSafeInteger(width) || !Number.isSafeInteger(height) || Math.min(width, height) < 1 ||
    Math.max(width, height) > 8192 || width * height > 2 ** 24) throw tooLarge()
  return size
}

export function imageCanvas(v: View, group: string) {
  const canvases = new Map<number, () => void>()
  let scope = new AbortController()
  function clear() {
    scope.abort()
    scope = new AbortController()
  }
  v.signal.addEventListener('abort', clear)

  function locate(index: number, signal: AbortSignal, mount?: Record<string, unknown>) {
    return new Promise<Frame>((resolve, reject) => {
      const timeout = setTimeout(() => finish(), 5000)
      const cancel = () => finish()
      function finish(frame?: Frame) {
        clearTimeout(timeout)
        signal.removeEventListener('abort', cancel)
        if (frame?.node && frame.width > 0 && !signal.aborted) resolve(frame)
        else reject(signal.reason ?? unsupported())
      }
      signal.addEventListener('abort', cancel)
      const query = () => {
        if (!signal.aborted) v.select().select('#' + group + '-' + index)
          .fields({ node: true, size: true }).exec(([frame]) => finish(frame))
      }
      if (mount) v.set(mount, query)
      else query()
    })
  }

  async function paint(
    slots: number[], signal: AbortSignal, data: MemoryContent, pixels = 4 * 1024 ** 2,
    mount?: Record<string, unknown>, cover = false,
  ) {
    signal = AbortSignal.any([v.signal, scope.signal, signal])
    signal.throwIfAborted()
    for (const index of slots) canvases.get(index)?.()
    const header = dimensions(data)
    const first = await locate(slots[0], signal, mount)
    signal.throwIfAborted()
    const image = first.node.createImage()
    const painted: (() => void)[] = []
    try {
      await new Promise<void>((resolve, reject) => {
        const timeout = setTimeout(() => done(false), 15000)
        const cancel = () => done(false)
        function done(ok: boolean) {
          clearTimeout(timeout)
          signal.removeEventListener('abort', cancel)
          image.onload = image.onerror = () => {}
          if (ok) resolve()
          else reject(signal.reason ?? unsupported())
        }
        signal.addEventListener('abort', cancel)
        image.onload = () => done(true)
        image.onerror = cancel
        image.src = 'data:' + data.type + ';base64,' + wx.arrayBufferToBase64(data.bytes)
      })
      signal.throwIfAborted()
      const { width, height } = image
      const rotated = header.orientation && header.orientation >= 5 && header.orientation <= 8
      if (!(width === header.width && height === header.height) &&
        !(rotated && width === header.height && height === header.width)) throw unsupported()
      const ratio = cover && first.height ? first.width / first.height : width / height
      const w = Math.min(width, height * ratio), h = Math.min(height, width / ratio)
      const scale = Math.min(1, 1280 / Math.max(w, h), Math.sqrt(pixels / (w * h)))
      for (const index of slots) {
        const frame = index === slots[0] ? first : await locate(index, signal)
        signal.throwIfAborted()
        const canvas = frame.node
        const release = () => {
          canvas.width = canvas.height = 0
          signal.removeEventListener('abort', release)
          canvases.delete(index)
        }
        signal.addEventListener('abort', release)
        canvases.set(index, release)
        painted.push(release)
        canvas.width = Math.max(1, Math.floor(w * scale))
        canvas.height = Math.max(1, Math.floor(h * scale))
        canvas.getContext('2d').drawImage(image, (width - w) / 2, (height - h) / 2, w, h,
          0, 0, canvas.width, canvas.height)
      }
      return Math.min(1600, Math.max(1, Math.round(first.width / ratio)))
    } catch (error) {
      painted.forEach((release) => release())
      throw error
    } finally {
      image.src = ''
    }
  }

  function show(file: MemoryPreview, index: number, mount: Record<string, unknown>,
    signal = v.signal, pixels?: number, cover = false) {
    return withMemoryPreview(file, AbortSignal.any([v.signal, scope.signal, signal]), (data, current) =>
      paint([index], current, data, pixels, mount, cover))
  }
  return { paint, show, clear }
}

// One active attachment. PDF pages are server-rendered PNGs. Text pages
// never split a surrogate pair or transfer the entire document via setData.
export function memoryPreview(v: View, group: string) {
  const canvas = imageCanvas(v, group)
  let active: AbortController | undefined
  let current: (MemoryPreview & { id: string }) | undefined
  let text = '', page = 0, pages = 0
  function close() {
    active?.abort()
    active = current = undefined
    canvas.clear()
    text = ''
    page = pages = 0
    if (!v.signal.aborted) v.set({ preview: null })
  }
  v.signal.addEventListener('abort', close)
  function display(at: number, height?: number) {
    page = at
    const boundary = (pos: number) => {
      const c = text.charCodeAt(pos)
      return c >= 0xdc00 && c <= 0xdfff ? pos - 1 : pos
    }
    v.fill({ pageNumber: String(page) })
    v.set({ preview: { id: current!.id, page, pages, ...(height ? { height, image: true }
      : { text: text.slice(boundary((page - 1) * 32768), boundary(page * 32768)) }) } })
  }
  async function open(file: MemoryPreview & { id: string }, at = 1) {
    close()
    current = file
    const controller = new AbortController()
    active = controller
    const options = file.mime === 'application/pdf' ? { ...file, page: at } : file
    try {
      await withMemoryPreview(options, controller.signal, async (data, signal) => {
        if (data.type.startsWith('text/')) {
          text = new TextDecoder().decode(data.bytes)
          pages = Math.max(1, Math.ceil(text.length / 32768))
          return display(at)
        }
        pages = data.pages ?? 1
        const height = await canvas.paint([0], signal, data, undefined, {
          preview: { id: file.id, height: 1, image: true },
        })
        signal.throwIfAborted()
        display(at, height)
      })
    } catch (error) {
      if (active === controller) close()
      throw error
    }
  }
  function turn(at: number) {
    if (!current || !Number.isInteger(at) || at < 1 || at > pages) return v.done('error.invalid')
    if (at !== page) return text ? display(at) : open(current, at)
  }
  return { open, close, prev: () => turn(page - 1), next: () => turn(page + 1),
    jump: () => turn(Number(v.form.pageNumber)) }
}

type Post = Extract<import('./session').Schema['CommunityPost'], { body: string }>
type Slot = { index: number; height?: number; failed?: boolean }

// Feed and detail share the same serialized decoder. A bad attachment only
// marks its own slot. Revocation cancels every outstanding slot in this list.
export function postPhotos(v: View, feed = false) {
  const canvas = imageCanvas(v, 'post-image')
  let images: Record<string, Slot[]> = {}
  let batch = new AbortController()
  let queue = Promise.resolve()
  let index = 0
  function clear() {
    batch.abort()
    batch = new AbortController()
    canvas.clear()
    images = {}
    index = 0
    queue = Promise.resolve()
    if (!v.signal.aborted) v.set({ images, imagesError: false })
  }
  v.signal.addEventListener('abort', clear)
  function mount(posts: Post[]) {
    const signal = AbortSignal.any([v.signal, batch.signal, http.binarySignal])
    const jobs = posts.flatMap((post) => {
      if (post.state !== 'published' || post.unavailable_reason || !post.images?.length) return []
      const files = feed ? post.images.slice(0, 1) : post.images
      const slots = images[post.id] = files.map((): Slot => ({ index: index++ }))
      return files.map((image, i) => ({
        slot: slots[i],
        path: '/api/v1/community/posts/' + post.short_code + '/images/' + image.media_asset_id,
        mime: image.mime_type, size: image.size_bytes,
      }))
    })
    if (!jobs.length) return
    const pixels = feed ? 128 * 1024 : Math.floor(4 * 1024 ** 2 / jobs.length)
    v.set({ images }, () => {
      if (signal.aborted) return
      queue = queue.then(async () => {
        for (const { slot, ...file } of jobs) {
          if (signal.aborted) return
          try {
            const height = await withMemoryPreview(file, signal, (data, current) =>
              canvas.paint([slot.index], current, data, pixels, undefined, feed))
            if (signal.aborted) return
            if (!feed) {
              slot.height = height
              v.set({ images })
            }
          } catch {
            if (signal.aborted) return
            slot.failed = true
            v.set({ images, imagesError: true })
          }
        }
      })
    })
  }
  return { clear, mount }
}
