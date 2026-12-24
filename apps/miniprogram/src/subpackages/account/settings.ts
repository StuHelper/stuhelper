import { screen } from '../../runtime/page'
import { ui, languages, t, setLocale, setTheme, type Locale } from '../../runtime/i18n'
Page(
  screen('settings', (v) => ({
    load() {
      v.fill({ locale: ui.loadedLocale, theme: ui.theme })
      v.set({
        languages: languages.map((l) => ({ label: l.name, value: l.value })),
        themes: ['System', 'Light', 'Dark'].map((k) => ({
          label: t(`shell.theme${k}`),
          value: k.toLowerCase(),
        })),
      })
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
  })),
)
