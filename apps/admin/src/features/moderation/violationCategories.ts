import { useI18n } from 'vue-i18n'

export { VIOLATION_CATEGORIES as violationCategories } from '@stuhelper/client-core'

export function useCategoryLabel() {
  const { t, te } = useI18n()
  return (code: string) => {
    const key = 'page.moderation.categories.' + code
    return te(key) ? t(key) : code
  }
}
