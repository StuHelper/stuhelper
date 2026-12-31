import { watch, type Ref } from 'vue'

export async function renderPdf(
  blob: Blob,
  page: Ref<number>,
  canvas: Ref<HTMLCanvasElement | undefined>,
  signal: AbortSignal,
  fail: (error: unknown) => void,
  onStart?: () => void,
) {
  const [pdf, worker, data] = await Promise.all([
    import('pdfjs-dist'),
    import('pdfjs-dist/build/pdf.worker.min.mjs?url'),
    blob.arrayBuffer(),
  ])
  signal.throwIfAborted()
  pdf.GlobalWorkerOptions.workerSrc = worker.default
  const options = {
    data,
    isEvalSupported: false,
    disableAutoFetch: true,
    useWorkerFetch: false,
    enableXfa: false,
  }
  const loading = pdf.getDocument(options)
  signal.addEventListener('abort', () => void loading.destroy().catch(() => {}), { once: true })
  const doc = await loading.promise
  signal.throwIfAborted()
  const stop = watch(
    [page, canvas],
    async ([number, target], _, cleanup) => {
      onStart?.()
      if (!target) return
      let cancelled = false
      cleanup(() => {
        cancelled = true
      })
      try {
        const sheet = await doc.getPage(number)
        if (cancelled || signal.aborted) return
        const size = sheet.getViewport({ scale: 1 })
        const viewport = sheet.getViewport({
          scale: Math.min(2, 1600 / size.width, 2400 / size.height),
        })
        target.width = viewport.width
        target.height = viewport.height
        const job = sheet.render({ canvas: target, viewport })
        cleanup(() => job.cancel())
        await job.promise
      } catch (error) {
        if (!cancelled && !signal.aborted) fail(error)
      }
    },
    { immediate: true },
  )
  signal.addEventListener('abort', stop, { once: true })
  return doc.numPages
}
