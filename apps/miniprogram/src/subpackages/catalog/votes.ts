import { pagination, screen } from '../../runtime/page'
import { api } from '../../runtime/http'
Page(
  screen('votes', (v) => {
    const visible = new Set<string>()
    const list = pagination(v, async (cursor) => {
      const { data } = await api().GET('/api/v1/me/review-votes', {
        signal: v.signal,
        params: { query: { cursor } },
      })
      if (!cursor) visible.clear()
      for (const row of data!.items) visible.add(row.short_code)
      return data!
    })
    return {
      load: () => list(),
      more: () => list(true),
      async undo({ code }) {
        if (!visible.has(code)) return
        await api().PUT('/api/v1/reviews/{short_code}/vote', {
          signal: v.signal,
          params: { path: { short_code: code } },
          body: { vote: 0 },
        })
        v.signal.throwIfAborted()
        visible.delete(code)
        await list()
      },
    }
  }),
)
