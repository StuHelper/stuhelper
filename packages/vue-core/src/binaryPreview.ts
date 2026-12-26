import { ref, watch, onBeforeUnmount } from 'vue'
import { useRuntime, errorCode } from './index'

export function useBinaryPreview(
  source: (() => string | undefined) | {
    id: () => string | undefined
    load: (id: string, signal: AbortSignal) => Promise<Blob>
  },
  onRevoke?: () => void,
  onForbidden?: () => void,
) {
  const { http } = useRuntime()
  const resource = typeof source === 'function' ? source : source.id
  let session: AbortSignal | undefined
  const text = ref(''),
    image = ref(''),
    failure = ref('')
  const canvas = ref<HTMLCanvasElement>()
  const page = ref(1),
    pages = ref(0),
    loading = ref(true)
  let controller: AbortController | undefined
  function clear() {
    session?.removeEventListener('abort', revoke)
    controller?.abort()
    loading.value = false
    if (image.value) URL.revokeObjectURL(image.value)
    image.value = text.value = failure.value = ''
    if (canvas.value) canvas.value.width = 0
    pages.value = 0
    page.value = 1
  }
  async function load() {
    const path = resource()
    clear()
    if (!path) return
    session = http.binarySignal
    session.addEventListener('abort', revoke, { once: true })
    loading.value = true
    controller = new AbortController()
    const { signal } = controller
    try {
      const blob = typeof source === 'function'
        ? await http.preview(path, signal, onForbidden)
        : await source.load(path, signal)
      signal.throwIfAborted()
      if (blob.type === 'application/pdf') {
        const { renderPdf } = await import('@stuhelper/vue-core/pdf')
        signal.throwIfAborted()
        const count = await renderPdf(
          blob,
          page,
          canvas,
          signal,
          (e) => (failure.value = errorCode(e)),
        )
        signal.throwIfAborted()
        pages.value = count
      } else if (blob.type.startsWith('image/')) image.value = URL.createObjectURL(blob)
      else {
        const content = await blob.text()
        signal.throwIfAborted()
        text.value = content
      }
    } catch (error) {
      if (!signal.aborted) failure.value = errorCode(error)
    } finally {
      if (!signal.aborted) loading.value = false
    }
  }

  function revoke() {
    clear()
    onRevoke?.()
  }
  watch(resource, load, { immediate: true })
  onBeforeUnmount(clear)
  return { text, image, failure, canvas, page, pages, loading, load, clear }
}
