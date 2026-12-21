import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { useRuntime } from '@stuhelper/vue-core'

// A scoped denial clears both caches. Keep only the current public view mounted
// so its binary consumers can show the denial and release their own URLs.
export function useVisibleContent<T>(query: {
  data: Ref<T | undefined>
  isSuccess: Ref<boolean>
  isFetching?: Ref<boolean>
  isEnabled?: Ref<boolean>
  queryKey?: Ref<readonly unknown[]>
  refetch: () => unknown
}) {
  const { http, client, sessionEpoch } = useRuntime()
  const visible = shallowRef<T>()
  let signal: AbortSignal | undefined
  let mounted = true
  let awaitingRefresh = false
  let sawFetching = false
  let sawIdleAfterClear = false
  let fetchDispatched = false
  let needsTrigger = false
  let refreshSeq = 0

  function arm() {
    if (signal === http.binarySignal) return
    signal?.removeEventListener('abort', clear)
    signal = http.binarySignal
    signal.addEventListener('abort', clear, { once: true })
  }

  const isDisabled = () => query.isEnabled?.value === false

  async function triggerRefetch(seq: number, epoch: number) {
    if (!mounted || seq !== refreshSeq || epoch !== sessionEpoch.value) return
    if (!awaitingRefresh) return
    if (isDisabled()) {
      needsTrigger = true
      return
    }
    // TanStack Query v5 ignores cancelRefetch when data is undefined and joins
    // the pre-revocation promise instead; cancel explicitly before refetching.
    if (query.queryKey)
      await client.cancelQueries(
        { queryKey: query.queryKey.value, exact: true },
        { silent: true },
      )
    if (!mounted || seq !== refreshSeq || epoch !== sessionEpoch.value) return
    if (!awaitingRefresh) return
    if (isDisabled()) {
      needsTrigger = true
      return
    }
    needsTrigger = false
    fetchDispatched = true
    sawFetching = true
    try {
      await query.refetch()
    } finally {
      if (mounted && seq === refreshSeq && epoch === sessionEpoch.value) {
        if (awaitingRefresh && !isDisabled() && !query.isFetching?.value) {
          awaitingRefresh = false
          sawFetching = false
          sawIdleAfterClear = false
          fetchDispatched = false
          needsTrigger = false
          if (query.isSuccess.value && query.data.value !== undefined)
            visible.value = query.data.value
        }
      }
    }
  }

  function clear() {
    const epoch = sessionEpoch.value
    const seq = ++refreshSeq
    visible.value = undefined
    awaitingRefresh = true
    sawFetching = false
    sawIdleAfterClear = !query.isFetching?.value
    fetchDispatched = false
    needsTrigger = false
    // Re-arm immediately so an overlapping revocation while the post-revocation
    // refetch is in flight resets the refresh cycle cleanly.
    arm()
    // clearSession advances the epoch synchronously after aborting binaries.
    // Only a same-session privilege change needs a fresh read here.
    queueMicrotask(() => {
      if (!sawFetching) void triggerRefetch(seq, epoch)
    })
  }

  arm()

  watch(
    sessionEpoch,
    () => {
      awaitingRefresh = false
      sawFetching = false
      sawIdleAfterClear = false
      fetchDispatched = false
      needsTrigger = false
      refreshSeq++
      visible.value = undefined
      arm()
    },
    { flush: 'sync' },
  )

  watch(
    [query.data, query.isSuccess, () => query.isFetching?.value, () => query.isEnabled?.value],
    ([data, success, fetching, enabled]) => {
      if (awaitingRefresh) {
        if (enabled === false) {
          refreshSeq++
          sawFetching = false
          fetchDispatched = false
          sawIdleAfterClear = !fetching
          needsTrigger = true
          visible.value = undefined
          return
        }
        if (fetching) {
          if (fetchDispatched || sawIdleAfterClear) {
            sawFetching = true
            needsTrigger = false
          }
          return
        }
        if (!sawFetching) {
          sawIdleAfterClear = true
          if (needsTrigger) {
            needsTrigger = false
            const seq = refreshSeq
            const epoch = sessionEpoch.value
            queueMicrotask(() => {
              if (!sawFetching) void triggerRefetch(seq, epoch)
            })
          }
          return
        }
        awaitingRefresh = false
        sawFetching = false
        sawIdleAfterClear = false
        fetchDispatched = false
        needsTrigger = false
      }
      if (success && data === undefined) return
      if (enabled === false) {
        visible.value = undefined
        return
      }
      arm()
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
