import type { components } from '@stuhelper/client-core'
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
const cleanup = new Set<() => void>()
export function onClear(callback: () => void) {
  cleanup.add(callback)
  return () => cleanup.delete(callback)
}
export function clearSession(denied = false) {
  session.sessionEpoch++
  if (denied) session.denialEpoch++
  session.principal = undefined
  session.access = session.refresh = ''
  try {
    wx.removeStorageSync('refresh')
  } finally {
    cleanup.forEach((fn) => fn())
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
  cleanup.forEach((fn) => fn())
}
