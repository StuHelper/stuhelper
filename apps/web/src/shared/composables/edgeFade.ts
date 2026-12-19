import { onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'

/**
 * Tracks whether a horizontal scroller has hidden content before its start or after its end, so
 * the caller can fade that edge. scrollLeft is negative in right-to-left layouts, so distances use
 * its absolute value. Size changes are observed, since rows often arrive after the first paint.
 */
export function useEdgeFade(element: Ref<HTMLElement | undefined>) {
  const start = ref(false)
  const end = ref(false)
  function measure() {
    const el = element.value
    if (!el) return
    const offset = Math.abs(el.scrollLeft)
    start.value = offset > 2
    end.value = offset + el.clientWidth < el.scrollWidth - 2
  }
  let observer: ResizeObserver | undefined
  function observe(el: HTMLElement | undefined) {
    observer?.disconnect()
    if (!el || typeof ResizeObserver === 'undefined') return
    observer = new ResizeObserver(measure)
    observer.observe(el)
    for (const child of el.children) observer.observe(child)
    measure()
  }
  onMounted(() => observe(element.value))
  watch(element, observe)
  onBeforeUnmount(() => observer?.disconnect())
  return { start, end, measure }
}
