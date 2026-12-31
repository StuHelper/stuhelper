import { formatInstant } from '@stuhelper/client-core'
import { screen, pagination } from '../../runtime/page'
import { api } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'
import { reviewExpansion, draftExpiry } from './actions'

function entry(item: Schema['ReviewDraft'] | Schema['Review']) {
  const updated = formatInstant(item.updated_at, ui.loadedLocale)
  if (!('payload' in item)) return { ...item, updated }
  const school = session.schools.find((s) => s.slug === item.school)?.name || item.school
  const target = item.target_name.trim()
  return {
    ...item,
    updated,
    expiry: draftExpiry(item),
    available: !!(target && item.school && item.target_id),
    context: t('academic.draft.context', {
      school,
      target: target || t('academic.draft.targetUnavailable'),
    }),
  }
}

const initial = () => ({
  form: { section: 'entries' },
  model: { items: [], more: false, expanded: {} },
})

Page(
  screen('drafts', (v) => {
    v.fill({ section: v.query.section === 'drafts' ? 'drafts' : 'entries' })
    const list = pagination(v, async (cursor) => {
      const params = { query: { cursor } }
      const { data } =
        v.form.section === 'drafts'
          ? await api().GET('/api/v1/me/review-drafts', { params, signal: v.signal })
          : await api().GET('/api/v1/me/reviews', { params, signal: v.signal })
      return { items: data!.items.map(entry), next_cursor: data!.next_cursor }
    })
    return {
      load: () => list(),
      more: () => list(true),
      toggleReview: reviewExpansion(v),
      conflict: () => list(),
      async remove({ id }) {
        if (!id || v.form.section !== 'drafts') return
        await api().DELETE('/api/v1/me/review-drafts/{id}', {
          params: { path: { id } },
          signal: v.signal,
        })
        await list()
      },
    }
  }, { initial }),
)
