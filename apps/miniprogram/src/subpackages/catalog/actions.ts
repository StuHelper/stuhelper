import type { Schema } from '../../runtime/session'
export function reviewActions(review: Schema['Review'], now = Date.now()) {
  const { state, mine, kind, edit_until } = review
  const published = state === 'published'
  const editing = published && !!edit_until && Date.parse(edit_until) > now
  const actions: Schema['ReviewAction']['action'][] = []
  if (mine) {
    if (state === 'withdrawn') actions.push('republish', 'delete')
    if (published || state === 'pending' || state === 'flagged') actions.push('withdraw')
    if (editing || state === 'pending' || state === 'flagged') actions.push('delete')
    if (published && !editing) {
      if (kind !== 'reply') actions.push('append')
      actions.push('request_edit', 'request_delete')
    }
    if (state === 'hidden' || state === 'removed' || state === 'flagged') actions.push('appeal')
  } else if (published) actions.push('report')
  return {
    expired: published && !editing,
    edit: mine && (editing || state === 'withdrawn'),
    actions,
  }
}

export const labels = {
  withdraw: 'academic.review.withdraw',
  delete: 'common.delete',
  republish: 'academic.review.republish',
  append: 'academic.followUp',
  report: 'academic.review.report',
  appeal: 'resources.appeal',
  request_edit: 'academic.review.requestEdit',
  request_delete: 'academic.review.requestDelete',
  save_withdrawn: 'me.draftWithdrawn',
} satisfies Record<Schema['ReviewAction']['action'], string>
