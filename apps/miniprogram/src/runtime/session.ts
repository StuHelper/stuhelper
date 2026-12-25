import type { components } from '@stuhelper/client-core'
import { notifyExtensionClear, type MiniProgramClearReason } from './extensions'
export { access } from '@stuhelper/client-core'
export type Schema = components['schemas']
export const session = {
  principal: undefined as Schema['Principal'] | undefined,
  access: '',
  refresh: '',
  school: '',
  sessionEpoch: 0,
  denialEpoch: 0,
  capabilities: [] as string[],
}
type ClearReason = MiniProgramClearReason
const cleanup = new Set<(reason: ClearReason) => void>()
export function onClear(callback: (reason: ClearReason) => void) {
  cleanup.add(callback)
  return () => cleanup.delete(callback)
}
export function clearViews(reason: ClearReason) {
  if (reason === 'denied' || reason === 'forbidden') session.denialEpoch++
  cleanup.forEach((fn) => fn(reason))
  notifyExtensionClear(reason)
}
export function clearSession(denied = false) {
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
  session.school = school
  wx.setStorageSync('school', school)
  session.sessionEpoch++
  clearViews('session')
}
