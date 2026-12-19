import { onScopeDispose, ref, watch, type Ref } from 'vue'

/**
 * Whether the content of an element is cut off (taller than the element shows), for a "show more"
 * control on folded text.
 *
 * The size is read only where the browser has just finished layout: in a ResizeObserver callback,
 * which also runs once after an observed element is first laid out, or in an animation frame where
 * ResizeObserver is missing. Reading scrollHeight while a list mounts forced a synchronous layout of
 * the whole page for every card.
 *
 * The element ref is followed after each render, so a node that the template replaces (for example
 * when the reading protection removes the text and brings it back) is observed and measured in turn;
 * the old node is no longer observed.
 *
 * `observe` says whether this element is folded at all; `measure` says whether it is folded right
 * now (while the text is expanded the last answer is kept, so the control can fold it again).
 */
export function useOverflow(element: Ref<HTMLElement | undefined>, options: { observe: () => boolean; measure: () => boolean }) {
  const overflowing = ref(false)
  let observer: ResizeObserver | undefined
  let observed: HTMLElement | undefined
  let frame = 0
  const read = () => {
    const target = element.value
    if (target && options.measure()) overflowing.value = target.scrollHeight > target.clientHeight + 1
  }
  watch(element, (target) => {
    if (target === observed) return
    if (observed) observer?.unobserve(observed)
    cancelAnimationFrame(frame)
    observed = undefined
    if (!target || !options.observe()) return
    observed = target
    if (typeof ResizeObserver === 'undefined') {
      frame = requestAnimationFrame(read)
      return
    }
    observer ??= new ResizeObserver(read)
    observer.observe(target)
  }, { flush: 'post', immediate: true })
  onScopeDispose(() => {
    observer?.disconnect()
    cancelAnimationFrame(frame)
  })
  return overflowing
}
