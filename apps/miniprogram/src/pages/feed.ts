import { screen, pagination } from '../runtime/page'
import { api } from '../runtime/http'
Page(
  screen('feed', (v) => {
    let mine = false
    const list = pagination(v, async (cursor) => {
      const query = { cursor, q: v.form.q || undefined }
      return mine
        ? (await api().GET('/api/v1/me/posts', { params: { query } })).data!
        : (
            await api().GET('/api/v1/schools/{school}/community/posts', {
              params: { path: { school: v.school }, query },
            })
          ).data!
    })
    return {
      load: () => list(),
      more: () => list(true),
      mine() {
        mine = true
        return list()
      },
      all() {
        mine = false
        return list()
      },
    }
  }),
)
