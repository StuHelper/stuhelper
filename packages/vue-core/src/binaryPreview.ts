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
    failure = ref(''),
    pageFailure = ref('')
  const canvas = ref<HTMLCanvasElement>()
  const page = ref(1),
    pages = ref(0),
    loading = ref(true),
    textLoaded = ref(false)
  let controller: AbortController | undefined
  let pageErrorActive = false
  function clear() {
    session?.removeEventListener('abort', revoke)
    controller?.abort()
    loading.value = false
    textLoaded.value = false
    if (image.value) URL.revokeObjectURL(image.value)
    image.value = text.value = failure.value = pageFailure.value = ''
    pageErrorActive = false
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
          (e) => {
            const code = errorCode(e)
            pageFailure.value = code
            failure.value = code
            pageErrorActive = true
          },
          () => {
            pageFailure.value = ''
            if (pageErrorActive) {
              failure.value = ''
              pageErrorActive = false
            }
          },
        )
        signal.throwIfAborted()
        pages.value = count
      } else if (blob.type.startsWith('image/')) image.value = URL.createObjectURL(blob)
      else {
        const content = await blob.text()
        signal.throwIfAborted()
        text.value = content
        textLoaded.value = true
      }
    } catch (error) {
      if (!signal.aborted) {
        pageErrorActive = false
        failure.value = errorCode(error)
      }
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
  return { text, textLoaded, image, failure, pageFailure, canvas, page, pages, loading, load, clear }
}
