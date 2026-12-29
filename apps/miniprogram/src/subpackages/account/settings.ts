import { go, menu, slotEntries } from '../../runtime/routes'
import { logout } from '../../runtime/http'
import { screen } from '../../runtime/page'
import { ui, languages, t, setLocale, setTheme, type Locale } from '../../runtime/i18n'

const icons = {
  profile: 'userRound',
  devices: 'smartphone',
  grants: 'keyRound',
  feedback: 'circleQuestionMark',
  developerApps: 'codeXml',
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
      const themes = () => ['System', 'Light', 'Dark'].map((k) => ({
        label: t(`shell.theme${k}`),
        value: k.toLowerCase(),
      }))
      const legalLabel = (key: string) => t(key).replace(/^\u300a|\u300b$/g, '')
      function project() {
        v.fill({ locale: ui.loadedLocale, theme: ui.theme })
        v.set({
          account: [...rows(['profile', 'devices', 'grants']), ...slotEntries('settings.sections')],
          extras: rows(['feedback', 'developerApps']),
          languages: languages.map((l) => ({ label: l.name, value: l.value })),
          themes: themes(),
          themeLabel: themes().find((item) => item.value === ui.theme)?.label,
          languageLabel: languages.find((item) => item.value === ui.loadedLocale)?.name,
          terms: legalLabel('consent.documents.terms'),
          privacy: legalLabel('consent.documents.privacy'),
        })
      }
      return {
        load() {
          project()
          const field = v.query.section
          if (field === 'locale' || field === 'theme') {
            v.set({ choosing: field })
            v.query.section = ''
          }
        },
        project,
        async logout() {
          try {
            await logout()
          } catch {
            wx.showToast({ title: t('auth.logoutUnconfirmed'), icon: 'none' })
          }
          go('discover')
        },
        choose({ field }) {
          if (field === 'locale' || field === 'theme') v.set({ choosing: field })
        },
        close() {
          v.set({ choosing: '' })
        },
        async select({ field, value }) {
          v.set({ choosing: '' })
          if (field === 'theme') setTheme(value)
          if (field === 'locale' && languages.some((item) => item.value === value))
            await setLocale(value as Locale)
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
