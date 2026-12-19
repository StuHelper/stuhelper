import { useI18n } from 'vue-i18n'
import { useFormat } from '@stuhelper/vue-core'
import { useNow } from '../../shared/composables/clock'

export function useDraftExpiry() {
  const { t } = useI18n()
  const format = useFormat()
  const now = useNow()
  function remaining(expires?: string) {
    if (!expires) return ''
    const minutes = Math.max(0, Math.ceil((Date.parse(expires) - now.value) / 60_000))
    return t('academic.editor.remaining', { hours: format.value.number(Math.floor(minutes / 60)), minutes: format.value.number(minutes % 60) })
  }
  return { now, remaining }
}
