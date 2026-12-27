import { formatInstant } from '@stuhelper/client-core'
import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
import { ui } from '../../runtime/i18n'

Page(
  screen(
    'recent',
    (v) => {
      async function load() {
        const { data } = await api().GET('/api/v1/me/recent-courses', { signal: v.signal })
        v.set({
          items: data!.map((item) => ({
            ...item,
            visited: formatInstant(item.visited_at, ui.loadedLocale),
          })),
        })
      }
      return {
        load,
        async clear() {
          await api().DELETE('/api/v1/me/recent-courses', { signal: v.signal })
          await load()
        },
      }
    },
    { initial: () => ({ model: { items: [] } }) },
  ),
)
