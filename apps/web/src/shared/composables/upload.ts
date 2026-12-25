import { onBeforeUnmount, watch } from 'vue'
import { useRuntime, useScopedMutation } from '@stuhelper/vue-core'
import type { Schema } from '../school'

export function useUploadSession() {
  const { http, sessionEpoch } = useRuntime()
  let current: { controller: AbortController; epoch: number; id?: string } | undefined
  function cancel() {
    const active = current
    current = undefined
    if (!active) return
    active.controller.abort()
    cleanup(active.id, active.epoch)
  }
  function cleanup(id: string | undefined, epoch: number) {
    if (!id || epoch !== sessionEpoch.value) return
    void http
      .api()
      .DELETE('/api/v1/media/uploads/{id}', { params: { path: { id } } })
      .catch(() => {})
  }
  function start() {
    cancel()
    const controller = new AbortController()
    current = { controller, epoch: sessionEpoch.value }
    return controller.signal
  }
  const create = useScopedMutation<
    { school: string; body: Schema['CreateUploadBody'] },
    Schema['Upload']
  >(async (http, { school, body }, key) => {
    const active = current
    if (!active) throw new DOMException('Cancelled', 'AbortError')
    const { data } = await http.api().POST('/api/v1/media/uploads', {
      params: { query: school ? { school } : {}, header: { 'Idempotency-Key': key } },
      body,
      signal: active.controller.signal,
    })
    const id = data?.asset_id ? undefined : data?.id
    if (active.controller.signal.aborted) cleanup(id, active.epoch)
    active.controller.signal.throwIfAborted()
    active.id = id
    return data!
  })
  async function upload(
    school: string,
    file: File,
    body: Schema['CreateUploadBody'],
    progress: (bytes: number) => void,
  ) {
    const active = current
    if (!active) throw new DOMException('Cancelled', 'AbortError')
    const abort = active.controller.signal
    const info = await create.mutateAsync({ school, body })
    abort.throwIfAborted()
    const asset = info.asset_id
      ? info
      : await http.upload({
          id: info.id,
          file,
          offset: info.uploaded_bytes,
          signal: abort,
          progress,
        })
    abort.throwIfAborted()
    if (!asset.asset_id) throw new TypeError('Upload did not produce an asset')
    active.id = undefined
    return asset
  }
  watch(sessionEpoch, cancel, { flush: 'sync' })
  onBeforeUnmount(cancel)
  return { start, cancel, upload }
}
