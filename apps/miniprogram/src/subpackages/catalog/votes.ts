import { pagination, screen } from '../../runtime/page'
import { api } from '../../runtime/http'
Page(
  screen('votes', (v) => {
    const list = pagination(
      v,
      async (cursor) =>
        (await api().GET('/api/v1/me/review-votes', { params: { query: { cursor } } })).data!,
    )
    return {
      load: () => list(),
      more: () => list(true),
      async undo({ code }) {
        await api().PUT('/api/v1/reviews/{short_code}/vote', {
          params: { path: { short_code: code } },
          body: { vote: 0 },
        })
        await list()
      },
    }
  }),
)
