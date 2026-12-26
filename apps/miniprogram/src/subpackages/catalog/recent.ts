import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
Page(
  screen('recent', (v) => {
    async function load() {
      const result = await api().GET('/api/v1/me/recent-courses')
      v.set({ items: result.data ?? [] })
    }
    return {
      load,
      async clear() {
        await api().DELETE('/api/v1/me/recent-courses')
        await load()
      },
    }
  }),
)
