import { HttpError } from '@stuhelper/client-core'
import { api, recheck, refreshBadges } from './http'
import { publishSession, session } from './session'
import { setLocale, setTheme, syncExtensionPrimaryLocale } from './i18n'
import { registerMiniProgramExtensions, type MiniProgramExtension } from './extensions'
import { pendingIntent } from './intent'
import { restoreIntent } from './routes'

export let ready = Promise.resolve()
let failed = false
export function retryBoot() {
  if (failed) launch()
}
async function restoreSession() {
  try {
    await recheck()
  } catch (error) {
    // An expired stored session has already been purged. Continue with the public shell.
    if (
      !(
        error instanceof HttpError &&
        (error.status === 401 || error.status === 403) &&
        !session.refresh
      )
    )
      throw error
  }
}
export async function chooseInitialSchool() {
  const { schools, principal, sessionEpoch, schoolEpoch } = session
  const valid = (slug: string) => schools.some((s) => s.slug === slug)
  if (valid(session.school)) return
  session.school = ''
  if (principal && !principal.consent_required && schools.length) {
    const { data } = await api().GET('/api/v1/profile/me')
    if (sessionEpoch !== session.sessionEpoch || schoolEpoch !== session.schoolEpoch) return
    if (data && valid(data.preferred_school)) session.school = data.preferred_school
  }
  if (!session.school && schools.length === 1) session.school = schools[0].slug
}
export async function finishAuthentication() {
  const attempt = pendingIntent()?.attempt
  const epoch = session.sessionEpoch
  if (!session.principal?.consent_required) {
    await chooseInitialSchool()
    if (epoch !== session.sessionEpoch) return
    refreshBadges()
  }
  publishSession()
  restoreIntent(attempt)
}

export function launch(extensions?: readonly MiniProgramExtension[]) {
  if (extensions) registerMiniProgramExtensions(extensions)
  syncExtensionPrimaryLocale()
  session.school = wx.getStorageSync('school') || ''
  session.refresh = wx.getStorageSync('refresh') || ''
  setTheme(wx.getStorageSync('theme') || 'system')
  const locale = wx.getStorageSync('locale')
  failed = false
  ready = Promise.all([
    locale ? setLocale(locale) : null,
    api().GET('/api/v1/system/capabilities'),
    api().GET('/api/v1/schools'),
    session.refresh ? restoreSession() : null,
  ]).then(async ([, caps, schools]) => {
    session.capabilities = caps.data!.enabled ?? []
    session.schools = (schools.data ?? []).filter((s) => s.status === 'active')
    await chooseInitialSchool()
    publishSession()
    refreshBadges()
  })
  void ready.catch(() => {
    failed = true
  })
}
export function resume() {
  if (!session.refresh) return
  ready = ready.then(async () => {
    if (!session.refresh) return
    await restoreSession()
    refreshBadges()
  })
  void ready.catch(() => {
    failed = true
  })
}
