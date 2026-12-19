import { reactive, watch, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Policy } from './api'

// A background refresh must not silently rebase an edited value onto a newer revision.
export function usePolicyDrafts(policies: Ref<Policy[] | undefined>) {
  const { t } = useI18n()
  const drafts = reactive<Record<string, unknown>>({})
  const original = reactive<Record<string, Policy>>({})
  function isDirty({ key }: Policy) {
    return JSON.stringify(drafts[key]) !== JSON.stringify(original[key]?.effective)
  }
  function sync(desc: Policy, keepDraft = false) {
    original[desc.key] = desc
    if (!keepDraft) drafts[desc.key] = desc.effective
  }
  watch(
    policies,
    (items) => {
      for (const desc of items ?? []) {
        if (!original[desc.key] || !isDirty(desc)) sync(desc)
      }
    },
    { immediate: true },
  )
  function boundsError(desc: Policy) {
    const value = drafts[desc.key]
    if (desc.kind !== 'int') return ''
    if (typeof value !== 'number' || !Number.isSafeInteger(value))
      return t('policyCenter.errors.invalidInteger')
    if (value < (desc.min ?? -Infinity) || value > (desc.max ?? Infinity)) {
      return t('policyCenter.errors.outOfBounds', { min: desc.min ?? '-∞', max: desc.max ?? '∞' })
    }
    return ''
  }
  return { drafts, original, sync, isDirty, boundsError }
}
