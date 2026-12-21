import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { useRuntime } from '@stuhelper/vue-core'

// A scoped denial clears both caches. Keep only the current public view mounted
// so its binary consumers can show the denial and release their own URLs.
export function useVisibleContent<T>(query: {
  data: Ref<T | undefined>
  isSuccess: Ref<boolean>
  isFetching?: Ref<boolean>
  isEnabled?: Ref<boolean>
  refetch: () => unknown
}) {
  const { http, sessionEpoch } = useRuntime()
  const visible = shallowRef<T>()
  let signal: AbortSignal | undefined
  let mounted = true
  function clear() {
    const epoch = sessionEpoch.value
    visible.value = undefined
    // clearSession advances the epoch synchronously after aborting binaries.
    // Only a same-session privilege change needs a fresh read here.
    queueMicrotask(() => {
      // A dependent feed is disabled while its school list is being refreshed.
      if (!mounted || epoch !== sessionEpoch.value || query.isEnabled?.value === false) return
      if (visible.value === undefined) void query.refetch()
    })
  }
  watch(
    [query.data, query.isSuccess, () => query.isFetching?.value],
    ([data, success, fetching]) => {
      // An unchanged response can reuse the old object. Observe completion,
      // but never restore the pre-revocation copy while the request is pending.
      if (signal?.aborted && fetching) return
      if (success && data === undefined) return
      signal?.removeEventListener('abort', clear)
      signal = http.binarySignal
      signal.addEventListener('abort', clear, { once: true })
      visible.value = success ? data : undefined
    },
    { immediate: true },
  )
  onBeforeUnmount(() => {
    mounted = false
    signal?.removeEventListener('abort', clear)
  })
  return visible
}
