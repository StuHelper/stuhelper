import { nextTick, onBeforeUnmount } from 'vue'
import type { Router } from 'vue-router'
import { trackTitleClicks, beginMorph, endMorph, pendingTitle } from '../shared/ui/pendingTitle'

export function installPageTransition(router: Router) {
  trackTitleClicks()
  router.options.scrollBehavior = (to, from, saved) => {
    if (saved) return saved
    // Wiki anchors (including non-Latin headings) exist only after the page query resolves.
    if (to.meta.section === 'wiki' && to.hash) return false
    if (/^#[\w-]+$/.test(to.hash)) return { el: to.hash, behavior: 'smooth' }
    return to.path === from.path ? false : { top: 0 }
  }
  const completions = new WeakMap<object, () => void>()
  const offAfter = router.afterEach((to) => {
    completions.get(to)?.()
    completions.delete(to)
  })
  const offError = router.onError((_, to) => {
    completions.get(to)?.()
    completions.delete(to)
  })
  const offResolve = router.beforeResolve((to, from) => {
    if (to.path === from.path || !from.matched.length || !document.startViewTransition) return
    return new Promise<void>((proceed) => {
      const navigated = new Promise<void>((resolve) => completions.set(to, resolve))
      beginMorph(to.path)
      const transition = document.startViewTransition(async () => {
        proceed()
        await navigated
        endMorph()
        await nextTick()
      })
      // A skipped transition still updates the page, so its rejection is not a failure.
      transition.ready.catch(() => undefined)
      transition.finished
        .finally(() => {
          pendingTitle.value = ''
        })
        .catch(() => undefined)
    })
  })
  onBeforeUnmount(() => {
    offResolve()
    offAfter()
    offError()
  })
}
