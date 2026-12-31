import { isTerminalDenial, wechatErrorCode } from '@stuhelper/client-core'
import { api, badgeTicket, recheck, refreshBadges } from './http'
import { onClear, publishSession, schoolStorageKey, session } from './session'
import { setLocale, setTheme, syncExtensionPrimaryLocale, t, updateStatusBar } from './i18n'
import {
  miniProgramExtensions,
  registerMiniProgramExtensions,
  type MiniProgramExtension,
} from './extensions'
import { pendingIntent } from './intent'
import { restoreIntent } from './routes'

export let ready = Promise.resolve()
let failed = false
let observingTheme = false
export function retryBoot() {
  if (failed) launch()
}
async function restoreSession() {
  try {
    await recheck()
  } catch (error) {
    // An expired stored session has already been purged. Continue with the public shell.
    if (!(isTerminalDenial(error) && !session.refresh)) throw error
  }
}

let choosing: AbortController | undefined
onClear((_, denial) => choosing?.abort(denial))

// Initial selection runs before the view is ready. It must neither persist a
// preference nor cancel the navigation intent that supplied the target.
function initialSchool(slug: string) {
  if (session.school === slug) return
  session.school = slug
  session.manualSchool = false
  session.schoolEpoch++
}

export async function chooseInitialSchool() {
  choosing?.abort()
  const controller = new AbortController()
  choosing = controller
  const { signal } = controller
  const { schools, principal, sessionEpoch } = session
  const active = new Set(schools.filter((s) => s.status === 'active').map((s) => s.slug))
  if (!active.has(session.school)) initialSchool('')
  const { schoolEpoch } = session
  const intent = pendingIntent()
  const current = (error?: unknown) =>
    choosing === controller &&
    (!signal.aborted ||
      (isTerminalDenial(error) && !!error.denial && signal.reason === error.denial)) &&
    session.foreground &&
    sessionEpoch === session.sessionEpoch &&
    schoolEpoch === session.schoolEpoch &&
    principal?.id === session.principal?.id &&
    session.schools === schools &&
    intent === pendingIntent()
  session.schoolError = ''
  try {
    if (!active.size) return
    if (intent?.school && active.has(intent.school)) return initialSchool(intent.school)
    if (session.school) return
    const local = wx.getStorageSync?.(schoolStorageKey())
    if (local && active.has(local)) return initialSchool(local)
    const member = principal && !principal.consent_required
    if (member) {
      const { data } = await api().GET('/api/v1/profile/me', { signal })
      if (!current() || session.principal?.consent_required) return
      if (data?.preferred_school && active.has(data.preferred_school)) {
        return initialSchool(data.preferred_school)
      }
    }
    if (active.size === 1) return initialSchool([...active][0])
    const resolve = miniProgramExtensions().find(
      (ext) => ext.resolveDefaultSchool,
    )?.resolveDefaultSchool
    if (!member || !resolve) return
    const suggestions = await resolve({ signal, schools: [...active] })
    if (!current() || session.principal?.consent_required) return
    const candidates = new Set(suggestions.filter((s) => active.has(s)))
    if (candidates.size === 1) initialSchool([...candidates][0])
  } catch (error) {
    if (!current(error)) return
    session.schoolError = wechatErrorCode(error)
    if (session.schoolError === 'internal') console.error('School resolution failed', error)
    wx.showToast({ title: t('error.' + session.schoolError), icon: 'none' })
  } finally {
    if (choosing === controller) choosing = undefined
  }
}
export async function finishAuthentication() {
  const attempt = pendingIntent()?.attempt
  const epoch = session.sessionEpoch
  const ticket = badgeTicket()
  if (session.principal && !session.principal.consent_required) {
    await chooseInitialSchool()
    if (epoch !== session.sessionEpoch || !session.foreground) return
    refreshBadges(ticket)
  }
  publishSession()
  restoreIntent(attempt)
}

function track(task: Promise<void>) {
  ready = task
  void task.catch(() => {
    if (ready === task) failed = true
  })
}
export function launch(extensions?: readonly MiniProgramExtension[]) {
  if (extensions) registerMiniProgramExtensions(extensions)
  if (!observingTheme && typeof wx.onThemeChange === 'function') {
    observingTheme = true
    wx.onThemeChange(({ theme }) => updateStatusBar(theme))
  }
  syncExtensionPrimaryLocale()
  session.foreground = true
  session.refresh = wx.getStorageSync('refresh') || ''
  setTheme(wx.getStorageSync('theme') || 'system')
  const locale = wx.getStorageSync('locale')
  failed = false
  const ticket = badgeTicket()
  // A terminal session response aborts all requests in its HTTP epoch.
  // Start the public directory only after that boundary has settled.
  track(
    Promise.all([
      locale ? setLocale(locale).catch(async () => {
        // The primary dictionary is bundled and does not need a subpackage.
        await setLocale('zh-CN')
      }) : null,
      session.refresh ? restoreSession() : null,
    ]).then(async () => {
      const [caps, schools] = await Promise.all([
        api().GET('/api/v1/system/capabilities'),
        api().GET('/api/v1/schools'),
      ])
      session.capabilities = caps.data!.enabled ?? []
      session.schools = (schools.data ?? []).filter((s) => s.status === 'active')
      await chooseInitialSchool()
      publishSession()
      refreshBadges(ticket)
    }),
  )
}
let resuming: Promise<void> | undefined
export function resume() {
  session.foreground = true
  if (!session.refresh || resuming === ready) return
  const epoch = session.sessionEpoch
  const ticket = badgeTicket()
  const task = ready
    .then(async () => {
      if (!session.refresh || epoch !== session.sessionEpoch || !session.foreground) return
      await restoreSession()
      refreshBadges(ticket)
    })
    .finally(() => {
      if (resuming === task) resuming = undefined
    })
  resuming = task
  track(task)
}
