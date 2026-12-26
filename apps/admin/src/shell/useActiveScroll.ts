import { watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'

// Scroll only the navigation container. Scrolling the page would move focus away
// from the user's current reading position when a label or the viewport changes.
export function useActiveScroll(
  container: Readonly<Ref<HTMLElement | null>>,
  selector: string,
  axis: 'horizontal' | 'vertical',
) {
  const route = useRoute()
  const { locale } = useI18n()
  watch(
    [container, () => route.fullPath, locale],
    ([host], _, cleanup) => {
      if (!host) return
      const reveal = () => {
        const item = host.querySelector<HTMLElement>(selector)
        if (!item) return
        const bounds = host.getBoundingClientRect()
        const rect = item.getBoundingClientRect()
        if (axis === 'horizontal') {
          if (rect.left < bounds.left) host.scrollLeft += rect.left - bounds.left
          else if (rect.right > bounds.right) host.scrollLeft += rect.right - bounds.right
        } else {
          if (rect.top < bounds.top) host.scrollTop += rect.top - bounds.top
          else if (rect.bottom > bounds.bottom) host.scrollTop += rect.bottom - bounds.bottom
        }
      }
      reveal()
      const observer = new ResizeObserver(reveal)
      observer.observe(host)
      // The menu also changes height during submenu expansion.
      if (axis === 'vertical' && host.firstElementChild) observer.observe(host.firstElementChild)
      cleanup(() => observer.disconnect())
    },
    { flush: 'post' },
  )
}
