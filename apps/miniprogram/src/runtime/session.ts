import { cancelIntent, pendingIntent } from './intent'
import { releaseTabHost } from './tab-host'
import type { components, TerminalDenial } from '@stuhelper/client-core'
import { notifyExtensionClear, type MiniProgramClearReason } from './extensions'
export { access } from '@stuhelper/client-core'
export type Schema = components['schemas']
export const session = {
  principal: undefined as Schema['Principal'] | undefined,
  access: '',
  refresh: '',
  school: '',
  schools: [] as Schema['SchoolSummary'][],
  schoolEpoch: 0,
  manualSchool: false,
  dismissedSchool: false,
  schoolError: '',
  foreground: true,
  unreadStatus: 'unknown' as 'unknown' | 'loading' | 'ready' | 'error',
  unreadError: '',
  unreadCount: null as number | null,
  postsEnabled: undefined as boolean | undefined,
  sessionEpoch: 0,
  denialEpoch: 0,
  capabilities: [] as string[],
}
const listeners = new Set<() => void>()
export function observeSession(fn: () => void) {
  listeners.add(fn)
  return () => listeners.delete(fn)
}
export function publishSession() {
  listeners.forEach((fn) => fn())
}
type ClearReason = MiniProgramClearReason
type Cleanup = (reason: ClearReason, denial?: TerminalDenial) => void
const cleanup = new Set<Cleanup>()
export function onClear(callback: Cleanup) {
  cleanup.add(callback)
  return () => cleanup.delete(callback)
}
export function invalidateUnread() {
  session.unreadStatus = 'unknown'
  session.unreadError = ''
  // Guests have no account badge. A member without a result has no count yet.
  session.unreadCount = session.principal ? null : 0
}
export function clearViews(reason: ClearReason, denial?: TerminalDenial) {
  if (reason === 'background') {
    session.foreground = false
    releaseTabHost()
  }
  if (reason === 'denied' || reason === 'forbidden') session.denialEpoch++
  if (reason !== 'school') invalidateUnread()
  session.postsEnabled = undefined
  cleanup.forEach((fn) => fn(reason, denial))
  notifyExtensionClear(reason)
  publishSession()
}
export function clearSession(denied = false, denial?: TerminalDenial) {
  cancelIntent()
  session.sessionEpoch++
  session.principal = undefined
  session.schoolError = ''
  session.dismissedSchool = false
  session.manualSchool = false
  if (session.school) session.schoolEpoch++
  session.school = ''
  session.access = session.refresh = ''
  try {
    wx.removeStorageSync('refresh')
  } finally {
    clearViews(denied ? 'denied' : 'session', denial)
  }
}
export function rotate(pair: Schema['TokenPair']) {
  wx.setStorageSync('refresh', pair.refresh_token)
  session.refresh = pair.refresh_token
  session.access = pair.access_token
}
export function schoolStorageKey() {
  return session.principal ? 'school:member:' + session.principal.id : 'school:guest'
}
export function selectSchool(school: string) {
  if (
    !school ||
    (session.schools.length &&
      !session.schools.some((s) => s.status === 'active' && s.slug === school))
  )
    return
  session.manualSchool = true
  wx.setStorageSync(schoolStorageKey(), school)
  if (school === session.school) return
  const target = pendingIntent()
  if (session.school || (target?.school && target.school !== school)) cancelIntent()
  session.school = school
  session.schoolError = ''
  session.schoolEpoch++
  clearViews('school')
}
