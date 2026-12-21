import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { useRuntime } from '@stuhelper/vue-core'

// A scoped denial clears both caches. Keep only the current public view mounted
// so its binary consumers can show the denial and release their own URLs.
export function useVisibleContent<T>(query: { data: Ref<T | undefined>; isSuccess: Ref<boolean> }) {
  const { http } = useRuntime()
  const visible = shallowRef<T>()
  let signal: AbortSignal | undefined
  function clear() {
    visible.value = undefined
  }
  watch(
    [query.data, query.isSuccess],
    ([data, success]) => {
      if (success && data === undefined) return
      signal?.removeEventListener('abort', clear)
      signal = http.binarySignal
      signal.addEventListener('abort', clear, { once: true })
      visible.value = data
    },
    { immediate: true },
  )
  onBeforeUnmount(() => signal?.removeEventListener('abort', clear))
  return visible
}
