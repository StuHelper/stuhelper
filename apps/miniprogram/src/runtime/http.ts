import './platform'
import { GuardChallengeCoordinator, HttpClient } from '@stuhelper/client-core'
import { createWechatTransport } from '@stuhelper/client-core/miniprogram'
import { clearSession, clearViews, onClear, rotate, session, type Schema } from './session'
import { extensionGuardChallengeHandler, extensionRequestHeaders } from './extensions'
import { go } from './routes'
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
  if (reason !== 'background' && reason !== 'forbidden') http.clear()
})
export function onAuthError(status: 401 | 403) {
  if (status === 401) return clearSession(true)
  clearViews('forbidden')
  if (session.principal) void recheck().catch(() => {})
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
  if (data.consent_required && !previous.consent_required) {
    clearViews('access')
    return go('consent', {}, true)
  }
  if (
    JSON.stringify(previous.grants) !== JSON.stringify(data.grants) ||
    previous.is_super_admin !== data.is_super_admin
  )
    clearViews('access')
}

export async function login(issue: () => Promise<{ data?: Schema['TokenPair'] }>) {
  clearSession()
  const epoch = session.sessionEpoch
  const { data } = await issue()
  if (epoch !== session.sessionEpoch || !data) return
  rotate(data)
  await recheck()
}
export async function logout() {
  const token = session.refresh
  clearSession()
  if (token) await api().POST('/api/v1/auth/tokens/revoke', { body: { refresh_token: token } })
}
