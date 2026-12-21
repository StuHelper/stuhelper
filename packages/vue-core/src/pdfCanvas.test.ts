import { deferred } from '../../test-utils/deferred'
import { expect, it, vi } from 'vitest'
import { nextTick, ref, shallowRef } from 'vue'
import { renderPdf } from './pdfCanvas'

const getDocument = vi.hoisted(() => vi.fn())
vi.mock('pdfjs-dist', () => ({ GlobalWorkerOptions: {}, getDocument }))
vi.mock('pdfjs-dist/build/pdf.worker.min.mjs?url', () => ({ default: 'worker' }))

it('ignores stale pages, cancels the active render and destroys the loading task', async () => {
  const oldPage = deferred<unknown>()
  const page = ref(1)
  const canvas = shallowRef({ width: 0, height: 0 } as HTMLCanvasElement)
  const ctrl = new AbortController()
  const fail = vi.fn()
  const stale = vi.fn()
  const job = { promise: deferred<void>(), cancel: vi.fn() }
  const render = vi.fn(() => ({ promise: job.promise.promise, cancel: job.cancel }))
  const getViewport = () => ({ width: 800, height: 700 })
  const getPage = vi
    .fn()
    .mockReturnValueOnce(oldPage.promise)
    .mockResolvedValue({ getViewport, render })
  const destroy = vi.fn(async () => {})
  getDocument.mockReturnValue({ promise: Promise.resolve({ getPage, numPages: 3 }), destroy })
  expect(await renderPdf(new Blob(), page, canvas, ctrl.signal, fail)).toBe(3)
  page.value = 2
  await nextTick()
  oldPage.resolve({ getViewport, render: stale })
  await oldPage.promise
  expect(stale).not.toHaveBeenCalled()
  expect(render).toHaveBeenCalledOnce()
  page.value = 3
  await nextTick()
  expect(job.cancel).toHaveBeenCalledOnce()
  await vi.waitFor(() => expect(render).toHaveBeenCalledTimes(2))
  ctrl.abort()
  job.promise.reject(new Error('cancelled'))
  await nextTick()
  expect(job.cancel).toHaveBeenCalledTimes(2)
  expect(destroy).toHaveBeenCalledOnce()
  expect(fail).not.toHaveBeenCalled()
})
it('cancels a pending document before starting canvas work', async () => {
  const loading = deferred<unknown>()
  const destroy = vi.fn(async () => loading.reject(new DOMException('cancelled', 'AbortError')))
  getDocument.mockClear().mockReturnValue({ promise: loading.promise, destroy })
  const ctrl = new AbortController()
  const pending = renderPdf(new Blob(), ref(1), ref(), ctrl.signal, vi.fn())
  await vi.waitFor(() => expect(getDocument).toHaveBeenCalledOnce())
  ctrl.abort()
  await expect(pending).rejects.toMatchObject({ name: 'AbortError' })
  expect(destroy).toHaveBeenCalledOnce()
})
