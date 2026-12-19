import { onBeforeUnmount, ref } from 'vue'

// Show the clicked name on the detail skeleton while the title moves into place.
export const pendingTitle = ref('')
const MORPH = 'title-morph'
let source: HTMLElement | undefined

export function trackTitleClicks() {
  const track = (event: MouseEvent) => {
    if (!(event.target instanceof Element)) return
    source = event.target.closest<HTMLElement>('main a.name, main a.card-title') ?? undefined
  }
  document.addEventListener('click', track, true)
  onBeforeUnmount(() => document.removeEventListener('click', track, true))
}
/** Run before navigation from a list name to a detail page. */
export function beginMorph(toPath: string) {
  pendingTitle.value = ''
  if (!source?.isConnected || !/^\/(courses|teachers)\/[^/]+$/.test(toPath)) return
  pendingTitle.value = source.textContent?.trim() ?? ''
  source.style.viewTransitionName = MORPH
}
export function endMorph() {
  if (source) source.style.viewTransitionName = ''
  source = undefined
}
