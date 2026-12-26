import './platform'
import { GuardChallengeCoordinator, HttpClient } from '@stuhelper/client-core'
import { createWechatTransport } from '@stuhelper/client-core/miniprogram'
import {
  clearSession,
  clearViews,
  publishSession,
  onClear,
  rotate,
  session,
  type Schema,
} from './session'
import { extensionGuardChallengeHandler, extensionRequestHeaders } from './extensions'
import { beginAttempt, isCurrentAttempt } from './intent'
import { has } from './routes'
import { ui } from './i18n'

export const origin = (import.meta.env.VITE_API_ORIGIN || 'http://127.0.0.1:4310').replace(
  /\/$/,
  '',
)
export const http: HttpClient = new HttpClient({
  authMode: 'bearer',
  baseUrl: origin,
  transport: createWechatTransport(wx),
  scope: () => ({
    principal: session.principal?.id || '',
    school: session.school,
    locale: ui.loadedLocale,
  }),
  getAccessToken: () => session.access || undefined,
  extraHeaders: extensionRequestHeaders,
  guard: new GuardChallengeCoordinator((res, ctx) => {
    closeSheets.forEach((close) => close())
    const handler = extensionGuardChallengeHandler()
    return handler ? handler(res, ctx) : Promise.resolve('cancel')
  }),
  onSessionDenied: () => clearSession(true),
  onAuthError,
  async refreshAccessToken(signal) {
    if (!session.refresh) return null
    const result = await http.api().POST('/api/v1/auth/tokens/refresh', {
      body: { refresh_token: session.refresh },
      signal,
    })
    signal.throwIfAborted()
    if (!result.data) return null
    rotate(result.data)
    return session.access
  },
})
onClear((reason) => {
  if (reason !== 'school') unreadRequest++
  if (reason === 'session' || reason === 'denied') http.clear()
  else if (reason === 'school' || reason === 'access') {
    http.purgeCache()
    http.revokeBinaries()
  }
})
export function onAuthError(status: 401 | 403) {
  if (status === 401) return clearSession(true)
  clearViews('forbidden')
  const epoch = session.sessionEpoch
  if (session.principal)
    void recheck().catch((error) => {
      if (session.principal && session.sessionEpoch === epoch) clearSession(true)
      console.warn('Session recheck failed', error)
    })
}
export const api = () => http.api()
export const mutation = () => ({
  header: {
    'Idempotency-Key': [
      Date.now(),
      Math.random().toString(36).slice(2),
      Math.random().toString(36).slice(2),
    ].join('-'),
  },
})

export async function recheck() {
  const epoch = session.sessionEpoch
  const { data } = await api().GET('/api/v1/auth/session')
  if (!data || epoch !== session.sessionEpoch) return
  const previous = session.principal
  if (previous && previous.id !== data.id) return clearSession(true)
  session.principal = data
  if (!previous) return
  if (
    previous.closure_effective_at !== data.closure_effective_at ||
    previous.consent_required !== data.consent_required ||
    JSON.stringify(previous.grants) !== JSON.stringify(data.grants) ||
    previous.is_super_admin !== data.is_super_admin
  )
    clearViews('access')
}

export async function login(issue: () => Promise<{ data?: Schema['TokenPair'] }>) {
  if (session.principal || session.refresh) clearSession()
  else session.sessionEpoch++
  const epoch = session.sessionEpoch
  const attempt = beginAttempt()
  const { data } = await issue()
  if (epoch !== session.sessionEpoch || !isCurrentAttempt(attempt) || !data) return
  rotate(data)
  await recheck()
  if (epoch !== session.sessionEpoch) return
  if (!isCurrentAttempt(attempt)) return clearSession()
  publishSession()
}
export async function logout() {
  const token = session.refresh
  clearSession()
  if (token) await api().POST('/api/v1/auth/tokens/revoke', { body: { refresh_token: token } })
}

const closeSheets = new Set<() => void>()
export function onChallenge(close: () => void) {
  closeSheets.add(close)
  return () => closeSheets.delete(close)
}

let unreadRequest = 0
export async function refreshUnread() {
  const request = ++unreadRequest
  if (!session.principal || session.principal.consent_required || !has('notifications')) {
    session.unreadCount = 0
    publishSession()
    return
  }
  const { data } = await api().GET('/api/v1/notifications/unread-count')
  if (request !== unreadRequest) return
  session.unreadCount = data!.count
  publishSession()
  return data
}
export function refreshBadges() {
  void refreshUnread().catch((error) => {
    if (error?.name !== 'AbortError') console.warn('Unread refresh failed', error)
  })
}
