import { useRuntime } from '@stuhelper/vue-core'
import { useRoute, useRouter } from 'vue-router'
import { languageName } from '@stuhelper/i18n'

export function useLocaleChange() {
  const { locale, locales } = useRuntime()
  const route = useRoute()
  const router = useRouter()
  const localeOptions = locales.map((value) => ({ value, label: languageName(value) }))
  function change(value: unknown) {
    if (typeof value !== 'string' || !locales.includes(value)) return
    locale.value = value
    if (route.query.lang !== undefined && route.query.lang !== value) {
      void router.replace({ query: { ...route.query, lang: value }, hash: route.hash })
    }
  }
  return { localeOptions, change }
}
