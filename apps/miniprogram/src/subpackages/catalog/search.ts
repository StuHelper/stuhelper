import { screen, pagination } from '../../runtime/page'
import { api } from '../../runtime/http'
import { selectSchool } from '../../runtime/session'
import { go, openTarget } from '../../runtime/routes'
Page(
  screen('search', (v) => {
    const load = pagination(
      v,
      async (cursor) =>
        (await api().GET('/api/v1/search', { params: { query: { q: v.form.q, cursor } } })).data!,
    )
    return {
      load: () => (v.form.q ? load() : undefined),
      more: () => load(true),
      visit({ kind, code, school }) {
        if (kind === 'school') {
          selectSchool(school)
          go('catalog')
        } else openTarget(kind, code, school)
      },
    }
  }),
)
