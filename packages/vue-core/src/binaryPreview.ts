import { ref, watch, onBeforeUnmount } from 'vue'
import { useRuntime, errorCode } from './index'

export function useBinaryPreview(url: () => string | undefined, onRevoke?: () => void) {
  const { http } = useRuntime()
  const session = http.binarySignal
  const text = ref(''),
    image = ref(''),
    failure = ref('')
  const canvas = ref<HTMLCanvasElement>()
  const page = ref(1),
    pages = ref(0),
    loading = ref(true)
  let controller: AbortController | undefined
  function clear() {
    controller?.abort()
    if (image.value) URL.revokeObjectURL(image.value)
    image.value = text.value = failure.value = ''
    if (canvas.value) canvas.value.width = 0
    pages.value = 0
    page.value = 1
  }
  async function load() {
    const path = url()
    if (session.aborted || !path) return
    clear()
    loading.value = true
    controller = new AbortController()
    const { signal } = controller
    try {
      const blob = await http.preview(path, signal)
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
  session.addEventListener('abort', revoke, { once: true })
  watch(
    url,
    (path) => {
      if (path) void load()
      else clear()
    },
    { immediate: true },
  )
  onBeforeUnmount(() => {
    session.removeEventListener('abort', revoke)
    clear()
  })
  return { text, image, failure, canvas, page, pages, loading, load, clear }
}
