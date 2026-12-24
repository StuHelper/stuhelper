import { VIOLATION_CATEGORIES, type Module, type Target } from '@stuhelper/client-core'
import type { Schema } from '../../runtime/session'

export function needsCategory(action: string, spec?: Schema['KindSpec']) {
  if (spec?.quick_approve && action === spec.quick_approve) return false
  return (
    ['hide', 'reject', 'remove', 'archive'].includes(action) || (!!spec && action === 'approve')
  )
}
export function validDecision(
  user: Schema['Principal'] | undefined,
  actions: string[],
  form: Record<string, string>,
  spec?: Schema['KindSpec'],
) {
  return (
    !!user &&
    (user.is_super_admin || !!form.reason?.trim()) &&
    actions.includes(form.decision) &&
    (!needsCategory(form.decision, spec) ||
      VIOLATION_CATEGORIES.some((code) => code === form.category))
  )
}
export function context(query: Record<string, string>) {
  if (!['groups', 'reviews', 'resources', 'community'].includes(query.module)) return
  let target: Target
  try {
    target = JSON.parse(query.target)
  } catch {
    return
  }
  if (
    !target ||
    !/^[\da-f-]{36}$/.test(target.id) ||
    target.id !== query.target_id ||
    target.school !== query.school ||
    !Number.isSafeInteger(target.revision)
  )
    return
  return { module: query.module as Module, target }
}
