import { screen, pagination, favorite } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
Page(
  screen('review', (v) => {
    const path = { short_code: v.query.code }
    let review: Schema['ReviewDetail']
    const list = pagination(
      v,
      async (cursor) =>
        (
          await api().GET('/api/v1/reviews/{short_code}/replies', {
            params: { path, query: { cursor } },
          })
        ).data!,
    )
    async function load() {
      review = (await api().GET('/api/v1/reviews/{short_code}', { params: { path } })).data!
      v.set({ review })
      await list()
    }
    return {
      load,
      more: () => list(true),
      target({ id }) {
        v.fill({ parent: id || '' })
      },
      async vote({ vote }) {
        const value = vote === '1' ? 1 : -1
        await api().PUT('/api/v1/reviews/{short_code}/vote', {
          params: { path },
          body: { vote: review.my_vote === value ? 0 : value },
        })
        await load()
      },
      async reply() {
        await api().POST('/api/v1/reviews/{short_code}/replies', {
          params: { path, ...mutation() },
          body: {
            parent_id: v.form.parent || undefined,
            body: v.form.body,
            signed: review.can_teacher_reply || v.flags.signed,
            teacher_reply: review.can_teacher_reply || undefined,
          },
        })
        v.fill({ body: '', parent: '' })
        await load()
      },
      async save() {
        await favorite('review', review.id)
        v.done('favorites.saved')
      },
    }
  }),
)
