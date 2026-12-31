import { nextTick, onBeforeUnmount } from 'vue'
import { useTheme, type ThemeChoice } from '@stuhelper/vue-core'
import type { Router, RouterScrollBehavior } from 'vue-router'
import { trackTitleClicks, beginMorph, endMorph, pendingTitle } from '../shared/ui/pendingTitle'

export function createPageScroll(): RouterScrollBehavior {
  let cancel: (() => void) | undefined
  return (to, from, saved) => {
    cancel?.()
    if (saved) {
      const ready = () => document.documentElement.scrollHeight >= saved.top + window.innerHeight
      if (saved.top <= 0 || ready() || typeof ResizeObserver === 'undefined') return saved
      // A detail page may still be showing its skeleton on the first tick after back.
      return new Promise<typeof saved | false>((resolve) => {
        function finish(position: NonNullable<typeof saved> | false) {
          observer.disconnect()
          clearTimeout(timer)
          cancel = undefined
          resolve(position)
        }
        const observer = new ResizeObserver(() => { if (ready()) finish(saved) })
        const timer = setTimeout(() => finish(saved), 1500)
        cancel = () => finish(false)
        observer.observe(document.body)
      })
    }
    // Wiki anchors (including non-Latin headings) exist only after the page query resolves.
    if (to.meta.section === 'wiki' && to.hash) return false
    if (/^#[\w-]+$/.test(to.hash)) {
      const el = document.getElementById(to.hash.slice(1))
      if (el) return { el, top: parseFloat(getComputedStyle(el).scrollMarginTop) || 0, behavior: 'smooth' }
    }
    return to.path === from.path ? false : { top: 0 }
  }
}

export function installPageTransition(router: Router) {
  trackTitleClicks()
  const desktopMotion = '(min-width: 761px) and (pointer: fine) and (prefers-reduced-motion: no-preference)'
  let active: ViewTransition | undefined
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
    if (active) {
      active.skipTransition()
      active = undefined
      pendingTitle.value = ''
    }
    if (
      to.path === from.path ||
      !from.matched.length ||
      !document.startViewTransition ||
      navigator.maxTouchPoints > 0 ||
      !window.matchMedia?.(desktopMotion).matches
    ) {
      endMorph()
      return
    }
    // Snapshot capture blocks hit testing, even with pointer-events disabled on the snapshots.
    beginMorph(to.path)
    if (!pendingTitle.value) {
      endMorph()
      return
    }
    return new Promise<void>((proceed) => {
      const navigated = new Promise<void>((resolve) => completions.set(to, resolve))
      const transition = document.startViewTransition(async () => {
        proceed()
        await navigated
        if (active === transition) endMorph()
        await nextTick()
      })
      active = transition
      // A skipped transition still updates the page, so its rejection is not a failure.
      transition.ready.catch(() => undefined)
      transition.finished
        .finally(() => {
          if (active !== transition) return
          active = undefined
          pendingTitle.value = ''
        })
        .catch(() => undefined)
    })
  })
  onBeforeUnmount(() => {
    active?.skipTransition()
    active = undefined
    endMorph()
    pendingTitle.value = ''
    offResolve()
    offAfter()
    offError()
  })
}

// The new appearance spreads from the button. Browsers without the View
// Transitions API, and people who asked for reduced motion, switch directly.
export function useThemeTransition() {
  const { theme, systemTheme, setThemeChoice } = useTheme()
  return (next: ThemeChoice, box: DOMRect) => {
    const willChangeVisual = (next === 'system' ? systemTheme.value : next) !== theme.value
    const root = document.documentElement
    if (
      !willChangeVisual ||
      !document.startViewTransition ||
      window.matchMedia('(prefers-reduced-motion: reduce)').matches
    ) {
      setThemeChoice(next)
      return
    }
    root.style.setProperty('--theme-x', `${box.left + box.width / 2}px`)
    root.style.setProperty('--theme-y', `${box.top + box.height / 2}px`)
    root.classList.add('theme-switching')
    const transition = document.startViewTransition(async () => {
      setThemeChoice(next)
      await nextTick()
    })
    // A skipped transition still applies the appearance, so its rejection is not a failure.
    transition.ready.catch(() => undefined)
    transition.finished.catch(() => undefined).finally(() => root.classList.remove('theme-switching'))
  }
}
