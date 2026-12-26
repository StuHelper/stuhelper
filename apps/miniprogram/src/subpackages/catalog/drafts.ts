import { screen, pagination } from '../../runtime/page'
import { api } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
import { reviewExpansion } from './actions'
Page(
  screen('drafts', (v) => {
    v.fill({ section: v.query.section === 'drafts' ? 'drafts' : 'entries' })
    const list = pagination<Schema['ReviewDraft'] | Schema['Review']>(v, async (cursor) => {
      const params = { query: { cursor } }
      return v.form.section === 'drafts'
        ? (await api().GET('/api/v1/me/review-drafts', { params })).data!
        : (await api().GET('/api/v1/me/reviews', { params })).data!
    })
    return {
      load: () => list(),
      more: () => list(true),
      toggleReview: reviewExpansion(v),
      async remove({ id }) {
        await api().DELETE('/api/v1/me/review-drafts/{id}', { params: { path: { id } } })
        await list()
      },
    }
  }),
)
