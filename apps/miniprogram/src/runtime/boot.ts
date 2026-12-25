import { api, recheck } from './http'
import { session } from './session'
import { setLocale, setTheme, syncExtensionPrimaryLocale } from './i18n'
import { registerMiniProgramExtensions, type MiniProgramExtension } from './extensions'

export let ready = Promise.resolve()
export function launch(extensions?: readonly MiniProgramExtension[]) {
  if (Array.isArray(extensions)) registerMiniProgramExtensions(extensions)
  syncExtensionPrimaryLocale()
  session.school = wx.getStorageSync('school') || ''
  session.refresh = wx.getStorageSync('refresh') || ''
  setTheme(wx.getStorageSync('theme') || 'system')
  const locale = wx.getStorageSync('locale')
  ready = Promise.allSettled([
    locale ? setLocale(locale).catch(() => {}) : null,
    api()
      .GET('/api/v1/system/capabilities')
      .then(({ data }) => {
        session.capabilities = data!.enabled ?? []
      }),
    api()
      .GET('/api/v1/schools')
      .then(({ data }) => {
        if (!data?.some((s) => s.slug === session.school)) session.school = data?.[0]?.slug ?? ''
      }),
    session.refresh ? recheck() : null,
  ]).then(() => {})
}
export function resume() {
  if (!session.refresh) return
  ready = ready.then(async () => {
    if (!session.refresh) return
    // Terminal denials synchronously clear and redirect the visible page.
    await recheck().catch(() => {})
  })
}
