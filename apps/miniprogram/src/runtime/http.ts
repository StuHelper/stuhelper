import './platform'
import {
  GuardChallengeCoordinator,
  HttpClient,
  HttpError,
  wechatErrorCode,
  type TerminalDenial,
} from '@stuhelper/client-core'
import { createWechatTransport } from '@stuhelper/client-core/miniprogram'
import {
  clearSession,
  clearViews,
  invalidateUnread,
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
import { beginChallenge } from './tab-host'

export const origin = (import.meta.env.VITE_API_ORIGIN || 'http://127.0.0.1:4310').replace(
  /\/$/,
  '',
)

const closeSheets = new Set<() => void>()
export function onChallenge(close: () => void) {
  closeSheets.add(close)
  return () => closeSheets.delete(close)
}
// The coordinator can call the handler again for a pending decision. Its
// signal owns one panel for the entire challenge, including those callbacks.
const challenges = new WeakMap<AbortSignal, () => void>()
const guard = new GuardChallengeCoordinator(async (res, ctx) => {
  if (!ctx) return 'cancel'
  const { signal } = ctx
  let finish = challenges.get(signal)
  if (!finish) {
    finish = beginChallenge()
    challenges.set(signal, finish)
    signal.addEventListener('abort', finish, { once: true })
    closeSheets.forEach((close) => close())
  }
  let pending = false
  try {
    const handler = extensionGuardChallengeHandler()
    const decision = handler ? await handler(res, ctx) : 'cancel'
    pending = decision === 'pending'
    return decision
  } catch {
    // Keep the original 403 on a failed challenge so the client clears the view.
    return 'cancel'
  } finally {
    if (!pending) {
      challenges.delete(signal)
      signal.removeEventListener('abort', finish)
      finish()
    }
  }
})
export function cancelChallenge() {
  guard.reset()
}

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
  guard,
  // HttpClient calls the status-only callback after the richer notification.
  // Handle the denial once, while its identity is available to the clearing view.
  onAuthError() {},
  onTerminalDenial: (denial) => onAuthError(denial.status, denial),
  onSessionMismatch: () => clearSession(true),
  async refreshAccessToken(signal) {
    const { access, refresh } = session
    if (!refresh) return null
    const result = await http.api().POST('/api/v1/auth/tokens/refresh', {
      body: { refresh_token: refresh },
      signal,
    })
    signal.throwIfAborted()
    if (!result.data || session.refresh !== refresh || session.access !== access) return null
    rotate(result.data)
    if (confirming) {
      confirming.access = session.access
      confirming.refresh = session.refresh
    }
    return session.access
  },
})

let unreadRequest = 0
onClear((reason, denial) => {
  if (reason !== 'school') unreadRequest++
  if (reason === 'session' || reason === 'denied') {
    confirming = undefined
    recoveries.clear()
    if (!denial?.sessionCheck && denial?.status !== 401) http.clear()
  } else {
    if (reason === 'school' || reason === 'access') http.purgeCache()
    http.revokeBinaries()
    cancelChallenge()
  }
})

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

// A school cache purge can cancel an account GET without denying it. Only
// restart a cancelled check when a newer scope still needs that same check.
type Check = {
  epoch: number
  principal?: string
  access: string
  refresh: string
  promise: Promise<void>
}
let confirming: Check | undefined
async function confirmSession(check: Check) {
  const { epoch, principal } = check
  while (confirming === check) {
    const { schoolEpoch, denialEpoch } = session
    try {
      const { data } = await api().GET('/api/v1/auth/session')
      if (confirming !== check || epoch !== session.sessionEpoch) return
      const previous = session.principal
      if (
        !data?.id ||
        previous?.id !== principal ||
        (principal && principal !== data.id) ||
        session.access !== check.access ||
        session.refresh !== check.refresh
      ) {
        clearSession(true)
        throw new HttpError(401, 'unauthorized')
      }
      session.principal = data
      if (
        previous &&
        (previous.closure_effective_at !== data.closure_effective_at ||
          previous.consent_required !== data.consent_required ||
          JSON.stringify(previous.grants) !== JSON.stringify(data.grants) ||
          JSON.stringify(previous.permissions ?? []) !== JSON.stringify(data.permissions ?? []) ||
          previous.is_super_admin !== data.is_super_admin)
      )
        clearViews('access')
      return
    } catch (error) {
      if (confirming === check && epoch === session.sessionEpoch) {
        if (
          error instanceof Error &&
          error.name === 'AbortError' &&
          (schoolEpoch !== session.schoolEpoch || denialEpoch !== session.denialEpoch)
        )
          continue
        clearSession(true)
      }
      throw error
    }
  }
}
export function recheck(): Promise<void> {
  const epoch = session.sessionEpoch
  const principal = session.principal?.id
  if (confirming?.epoch === epoch && confirming.principal === principal) return confirming.promise
  const check: Check = {
    epoch,
    principal,
    access: session.access,
    refresh: session.refresh,
    promise: Promise.resolve()
      .then(() => confirmSession(check))
      .finally(() => {
        if (confirming === check) confirming = undefined
      }),
  }
  confirming = check
  return check.promise
}

type Confirmation = (denial: TerminalDenial) => Promise<void>
const confirmed = new Set<Confirmation>()
export function onDenialConfirmed(fn: Confirmation) {
  confirmed.add(fn)
  return () => confirmed.delete(fn)
}
const unreadPath = '/api/v1/notifications/unread-count'
const waitingPath = '/api/v1/admin/moderation/summary'
// Only a denial of an actual recovery consumes the rest of its batch. A
// later, independent refusal of a workbench read can still recover unread.
const recoveries = new Map<string, number>()
async function recover(path: string, batch: number, read: () => Promise<unknown> | undefined) {
  recoveries.set(path, batch)
  try {
    await read()
  } finally {
    if (recoveries.get(path) === batch) recoveries.delete(path)
  }
}
let blockedBadge: number | undefined
export function onAuthError(status: 401 | 403, denial?: TerminalDenial) {
  if (status === 401 || denial?.sessionCheck || denial?.pathname === '/api/v1/auth/tokens/refresh')
    return clearSession(true, denial)
  if (!denial && http.cache.size) http.purgeCache()
  const path = denial?.pathname
  const recoveryDenied = path && recoveries.has(path)
  clearViews('forbidden', denial)
  const { sessionEpoch, denialEpoch, principal } = session
  if (!principal) return
  const ticket = badgeTicket()
  if (recoveryDenied || path === unreadPath) blockedBadge = ticket
  void recheck()
    .then(async () => {
      if (
        recoveryDenied ||
        session.sessionEpoch !== sessionEpoch ||
        session.denialEpoch !== denialEpoch ||
        session.principal?.id !== principal.id ||
        session.principal.consent_required ||
        !session.foreground
      )
        return
      await Promise.all([
        path !== unreadPath && recover(unreadPath, denialEpoch, () => refreshBadges(ticket)),
        denial &&
          path !== waitingPath &&
          recover(waitingPath, denialEpoch, () =>
            Promise.all([...confirmed].map((fn) => fn(denial))),
          ),
      ])
    })
    .catch((error) => {
      if (error?.name !== 'AbortError') console.warn('Session recheck failed', error)
    })
}

export async function login(issue: () => Promise<{ data?: Schema['TokenPair'] }>) {
  if (session.principal || session.refresh) clearSession()
  else {
    session.sessionEpoch++
    http.clear()
  }
  const epoch = session.sessionEpoch
  const attempt = beginAttempt()
  const { data } = await issue()
  if (epoch !== session.sessionEpoch || !isCurrentAttempt(attempt) || !data) return
  // A guest's stored choice belongs to the guest. A manual selection in
  // this flow or an explicit target still takes precedence after login.
  if (!session.manualSchool && session.school) {
    session.school = ''
    session.schoolEpoch++
  }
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

function mayReadUnread() {
  return (
    session.foreground &&
    session.principal &&
    !session.principal.consent_required &&
    has('notifications')
  )
}
export async function refreshUnread(
  signal?: AbortSignal,
): Promise<Schema['UnreadSummary'] | undefined> {
  const request = ++unreadRequest
  const { sessionEpoch, schoolEpoch, principal } = session
  const current = () =>
    request === unreadRequest &&
    sessionEpoch === session.sessionEpoch &&
    principal?.id === session.principal?.id &&
    mayReadUnread() &&
    !signal?.aborted
  if (!mayReadUnread()) {
    invalidateUnread()
    publishSession()
    return
  }
  if (confirming) await confirming.promise
  if (!current()) return
  if (session.unreadStatus !== 'ready') session.unreadStatus = 'loading'
  session.unreadError = ''
  publishSession()
  try {
    const { data } = await api().GET(unreadPath, { signal })
    if (!current()) return
    if (!data || !Number.isSafeInteger(data.count) || data.count < 0)
      throw new TypeError('Invalid unread count')
    session.unreadCount = data.count
    session.unreadStatus = 'ready'
    publishSession()
    return data
  } catch (error) {
    if (
      current() &&
      error instanceof Error &&
      error.name === 'AbortError' &&
      schoolEpoch !== session.schoolEpoch
    ) {
      // A school purge does not invalidate a previously confirmed account count.
      // If no value was available, the new school still needs its first badge.
      if (session.unreadStatus === 'ready') return
      return refreshUnread(signal)
    }
    if (request === unreadRequest) {
      invalidateUnread()
      if (current() && !(error instanceof Error && error.name === 'AbortError')) {
        session.unreadStatus = 'error'
        session.unreadError = wechatErrorCode(error)
      }
      publishSession()
    }
    throw error
  }
}
// Take the ticket before login/restore work. A newer read receipt, a denial,
// or a background transition consumes it before an old continuation can run.
export function badgeTicket() {
  return unreadRequest
}
export function refreshBadges(ticket = badgeTicket()) {
  if (ticket !== unreadRequest || ticket === blockedBadge || !mayReadUnread()) return
  return refreshUnread().catch((error) => {
    if (error?.name !== 'AbortError' && !(error instanceof HttpError && error.denial))
      console.warn('Unread refresh failed', error)
  })
}

// An interrupted request can still have committed on the server.
export const deterministic = (error: unknown) =>
  error instanceof HttpError && error.status >= 400 && error.status < 500 && error.status !== 408

export function retryable(signal: AbortSignal) {
  let pending: { input: string; params: ReturnType<typeof mutation> } | undefined
  signal.addEventListener('abort', () => { pending = undefined })
  return async <T>(body: unknown, send: (params: ReturnType<typeof mutation>) => Promise<T>) => {
    signal.throwIfAborted()
    const input = JSON.stringify(body)
    if (pending?.input !== input) pending = { input, params: mutation() }
    try {
      const result = await send(pending.params)
      signal.throwIfAborted()
      pending = undefined
      return result
    } catch (error) {
      if (deterministic(error)) pending = undefined
      throw error
    }
  }
}
