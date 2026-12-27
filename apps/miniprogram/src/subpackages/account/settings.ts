import { go, menu, slotEntries } from '../../runtime/routes'
import { logout } from '../../runtime/http'
import { screen } from '../../runtime/page'
import { ui, languages, t, setLocale, setTheme, type Locale } from '../../runtime/i18n'

const icons = {
  profile: 'user',
  devices: 'mobile',
  grants: 'secured',
  feedback: 'chat',
  developerApps: 'code',
}
function rows(names: (keyof typeof icons)[]) {
  return menu(names).map((entry) => ({
    ...entry,
    icon: entry.icon || icons[entry.value as keyof typeof icons],
  }))
}

Page(
  screen(
    'settings',
    (v) => {
      function project() {
        v.fill({ locale: ui.loadedLocale, theme: ui.theme })
        v.set({
          account: [...rows(['profile', 'devices', 'grants']), ...slotEntries('settings.sections')],
          extras: rows(['feedback', 'developerApps']),
          languages: languages.map((l) => ({ label: l.name, value: l.value })),
          themes: ['System', 'Light', 'Dark'].map((k) => ({
            label: t(`shell.theme${k}`),
            value: k.toLowerCase(),
          })),
        })
      }
      return {
        load: project,
        project,
        async logout() {
          try {
            await logout()
          } catch {
            wx.showToast({ title: t('auth.logoutUnconfirmed'), icon: 'none' })
          }
          go('discover')
        },
        async language() {
          try {
            await setLocale(v.form.locale as Locale)
          } catch (e) {
            v.fill({ locale: ui.loadedLocale })
            throw e
          }
        },
        appearance() {
          setTheme(v.form.theme)
        },
      }
    },
    {
      initial: () => ({
        form: { locale: ui.loadedLocale, theme: ui.theme },
        model: { account: [], extras: [], languages: [], themes: [] },
      }),
    },
  ),
)
