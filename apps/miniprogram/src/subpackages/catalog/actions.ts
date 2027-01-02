import { formatInstant } from '@stuhelper/client-core'
import { t, ui } from '../../runtime/i18n'
import { dimensions } from './ratings'
import type { Schema } from '../../runtime/session'
import type { View } from '../../runtime/page'

export function reviewExpansion(v: View) {
  const expanded: Record<string, boolean> = {}
  v.set({ expanded })
  return ({ id }: Record<string, string>) => {
    expanded[id] = !expanded[id]
    v.set({ expanded })
  }
}

export function draftExpiry(draft?: Schema['ReviewDraft']) {
  if (!draft?.withdrawn || !draft.expires_at) return ''
  const minutes = Math.max(0, Math.ceil((Date.parse(draft.expires_at) - Date.now()) / 60000))
  return t('academic.editor.remaining', { hours: Math.floor(minutes / 60), minutes: minutes % 60 })
}

export function reviewActions(review: Schema['Review'], now = Date.now()) {
  const { state, mine, kind, edit_until } = review
  const published = state === 'published'
  const editing = published && !!edit_until && Date.parse(edit_until) > now
  const actions: Schema['ReviewAction']['action'][] = []
  if (mine) {
    if (state === 'withdrawn') {
      if (review.can_republish) actions.push('republish')
      actions.push('delete')
    }
    if (published || state === 'pending' || state === 'flagged') actions.push('withdraw')
    if (editing || state === 'pending' || state === 'flagged') actions.push('delete')
    if (published && !editing) {
      if (kind !== 'reply') actions.push('append')
      actions.push('request_edit', 'request_delete')
    }
    if (review.can_appeal) actions.push('appeal')
  } else if (published) actions.push('report')
  return {
    expired: published && !editing,
    edit: mine && (editing || (state === 'withdrawn' && review.can_republish)),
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

export function reviewFacts(r: Schema['Review']) {
  const grade = r.grade
  const score =
    grade?.scale === 'withdrawn'
      ? t('academic.grade.withdrawnDisplay')
      : grade
        ? t('academic.grade.display', {
            value:
              grade.scale === 'percent'
                ? grade.value
                : t(
                    'academic.grade.' +
                      (grade.scale === 'five_level' ? 'five.' : 'two.') +
                      grade.value,
                  ),
          })
        : ''
  return {
    authorLabel: r.signed
      ? r.author?.display_name || r.teacher_name || t('academic.author.unavailable')
      : r.is_root_author ? t('academic.author.root') : r.anonymous_label || t('academic.author.anonymous'),
    published: r.published_at ? formatInstant(r.published_at, ui.loadedLocale) : '',
    teachers: r.teacher_names?.join(' · '),
    score,
    bands: r.ratings
      ? dimensions.map((key) => ({
          label: t('academic.ratings.' + key + '.label'),
          level: t('academic.ratings.' + key + '.level' + r.ratings![key]),
        }))
      : [],
  }
}
