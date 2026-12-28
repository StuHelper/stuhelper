import { VIOLATION_CATEGORIES, wikiGroup, type Module, type Target } from '@stuhelper/client-core'
import type { Schema } from '../../runtime/session'

export function needsCategory(action: string, spec?: Schema['KindSpec'], module?: Module) {
  if (!spec && module === 'community') return false
  if (spec?.kind === 'wiki_submit' && action === 'approve') return false
  if (spec?.module === 'wiki' && action === 'reject') return false
  if (spec?.quick_approve && action === spec.quick_approve) return false
  return (
    ['hide', 'reject', 'remove', 'archive'].includes(action) || (!!spec && action === 'approve')
  )
}
export function validReason(user: Schema['Principal'] | undefined, reason = '') {
  const text = reason.trim()
  return !!user && (user.is_super_admin || !!text) && [...text].length <= 500
}
export function validDecision(
  user: Schema['Principal'] | undefined,
  actions: string[],
  form: Record<string, string>,
  spec?: Schema['KindSpec'],
  module?: Module,
) {
  return (
    validReason(user, form.reason) &&
    actions.includes(form.decision) &&
    (!needsCategory(form.decision, spec, module) ||
      VIOLATION_CATEGORIES.some((code) => code === form.category))
  )
}
export const uuid = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/

export function context(query: Record<string, string>) {
  if (!['groups', 'reviews', 'resources', 'community', 'wiki'].includes(query.module)) return
  let target: Target
  try {
    target = JSON.parse(query.target)
  } catch {
    return
  }
  if (
    !target ||
    !uuid.test(target.id) ||
    target.id !== query.target_id ||
    target.school !== query.school ||
    !/^[a-z0-9][a-z0-9-]{1,47}$/.test(target.school || '') ||
    (target.campus != null && typeof target.campus !== 'string') ||
    (query.module === 'wiki' && !wikiGroup(target.section_id)) ||
    typeof target.state !== 'string' ||
    !Number.isSafeInteger(target.revision) ||
    target.revision < 1
  )
    return
  return { module: query.module as Module, target }
}
