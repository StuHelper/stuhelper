import { pagination, screen } from '../../runtime/page'
import { api } from '../../runtime/http'
Page(
  screen('developerApps', (v) => {
    const list = pagination(v, async (cursor) => {
      const page = (await api().GET('/api/v1/me/developer-apps', { params: { query: { cursor } } }))
        .data!
      return {
        ...page,
        items: page.items.map(({ id, name, state, client_id, decision_reason }) => ({
          id,
          name,
          state,
          client_id,
          decision_reason,
        })),
      }
    })
    return { load: () => list(), more: () => list(true) }
  }),
)
