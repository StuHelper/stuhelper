import { cancelIntent, pendingIntent } from './intent'
import type { components } from '@stuhelper/client-core'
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
  unreadCount: 0,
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
const cleanup = new Set<(reason: ClearReason) => void>()
export function onClear(callback: (reason: ClearReason) => void) {
  cleanup.add(callback)
  return () => cleanup.delete(callback)
}
export function clearViews(reason: ClearReason) {
  if (reason === 'denied' || reason === 'forbidden') session.denialEpoch++
  if (reason !== 'school') session.unreadCount = 0
  session.postsEnabled = undefined
  cleanup.forEach((fn) => fn(reason))
  notifyExtensionClear(reason)
  publishSession()
}
export function clearSession(denied = false) {
  cancelIntent()
  session.sessionEpoch++
  session.principal = undefined
  session.access = session.refresh = ''
  try {
    wx.removeStorageSync('refresh')
  } finally {
    clearViews(denied ? 'denied' : 'session')
  }
}
export function rotate(pair: Schema['TokenPair']) {
  wx.setStorageSync('refresh', pair.refresh_token)
  session.refresh = pair.refresh_token
  session.access = pair.access_token
}
export function selectSchool(school: string) {
  if (!school || school === session.school) return
  const target = pendingIntent()
  if (session.school || (target?.school && target.school !== school)) cancelIntent()
  session.school = school
  wx.setStorageSync('school', school)
  session.schoolEpoch++
  clearViews('school')
}
