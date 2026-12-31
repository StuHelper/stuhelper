import { isTab, type RootTab } from './core-routes'

type Sheet = 'school' | 'compose' | 'sidebar'
type Panel = Sheet | 'options' | 'challenge' | 'none'
export interface PanelClose {
  detail: { panel: Sheet; id: number }
}
interface Owner {
  setData(patch: Record<string, unknown>): void
  compose(): void
  retap(): void
  chooseSchool(): void
}
export interface TabHost extends Pick<Owner, 'compose' | 'retap' | 'chooseSchool'> {
  readonly current: RootTab
  readonly hidden: boolean
}
interface Binding {
  owner: Owner
  current: RootTab
  panel: Panel
  id: number
  closing: Map<number, Sheet>
  onDismiss?: () => void
}
let active: Binding | undefined
let serial = 0
const observers = new Set<(host?: TabHost) => void>()

export function currentTabHost(): TabHost | undefined {
  const binding = active
  if (!binding) return
  const { owner, current } = binding
  return {
    current,
    hidden: binding.panel !== 'none' || !!binding.closing.size,
    compose() {
      if (active === binding) owner.compose()
    },
    retap() {
      if (active === binding) owner.retap()
    },
    chooseSchool() {
      if (active === binding) owner.chooseSchool()
    },
  }
}
function publish() {
  const host = currentTabHost()
  observers.forEach((fn) => fn(host))
}
// A late component receives the same selection as one already attached.
// With no owner it must hide, leaving its last valid selection untouched.
export function observeTabHost(fn: (host?: TabHost) => void) {
  observers.add(fn)
  fn(currentTabHost())
  return () => observers.delete(fn)
}
// A drawer belongs to its tab. Cancel edits before retaining the tab's form
// or replacing the drawer with another panel (including a challenge).
function dismissOptions(binding: Binding) {
  const dismiss = binding.onDismiss
  binding.onDismiss = undefined
  dismiss?.()
}
export function bindTabHost(owner: Owner, current: RootTab) {
  if (!isTab(current)) return
  if (active?.owner !== owner) {
    if (active) {
      dismissOptions(active)
      active.owner.setData({ panel: 'none', compose: false, selecting: false })
    }
    active = { owner, current, panel: 'none', id: 0, closing: new Map() }
  }
  publish()
}
export function releaseTabHost(owner: Owner | undefined = active?.owner) {
  if (!owner) return false
  if (active?.owner !== owner) return false
  dismissOptions(active)
  active = undefined
  publish()
  owner.setData({ panel: 'none', compose: false, selecting: false })
  return true
}
function transition(binding: Binding, panel: Panel, onDismiss?: () => void) {
  if (binding.panel === panel) return
  if (binding.panel === 'options') dismissOptions(binding)
  binding.onDismiss = onDismiss
  if (binding.panel === 'school' || binding.panel === 'compose' || binding.panel === 'sidebar')
    binding.closing.set(binding.id, binding.panel)
  // Reopening a component can interrupt its previous leave animation.
  for (const [id, leaving] of binding.closing) if (leaving === panel) binding.closing.delete(id)
  binding.panel = panel
  if (panel !== 'none') binding.id = ++serial
  // Hide synchronously before asking the page to expose a popup. Keep the
  // opening ID until the component's own leave transition has completed.
  publish()
  binding.owner.setData({
    panel: panel === 'none' && binding.closing.size ? 'leaving' : panel,
    panelId: binding.id,
    compose: panel === 'compose',
    selecting: panel === 'school',
  })
}
export function showSheet(owner: Owner, panel: Sheet | 'options', onDismiss?: () => void) {
  if (active?.owner !== owner || active.panel === 'challenge') return onDismiss?.()
  transition(active, panel, onDismiss)
}
export function hideSheet(owner: Owner, panel?: Sheet | 'options', id?: number) {
  if (
    active?.owner !== owner ||
    active.panel === 'none' ||
    active.panel === 'challenge' ||
    (panel && active.panel !== panel) ||
    (id != null && active.id !== id)
  )
    return false
  transition(active, 'none')
  return true
}
export function finishSheet(owner: Owner, { detail: { panel, id } }: PanelClose) {
  if (active?.owner !== owner || active.closing.get(id) !== panel) return
  active.closing.delete(id)
  if (!active.closing.size && active.panel === 'none') {
    owner.setData({ panel: 'none' })
    publish()
  }
}
export function beginChallenge() {
  const binding = active
  if (!binding) return () => {}
  transition(binding, 'challenge')
  const id = binding.id
  return () => {
    if (active === binding && binding.id === id && binding.panel === 'challenge')
      transition(binding, 'none')
  }
}
