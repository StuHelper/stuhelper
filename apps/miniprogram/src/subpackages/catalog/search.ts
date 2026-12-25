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
    async function loadPopular() {
      if (!v.school) return
      try {
        const { data } = await api().GET('/api/v1/schools/{school}/search/popular', {
          params: { path: { school: v.school }, query: { kind: 'course', limit: 10 } },
        })
        v.set({ popular: data?.items ?? [] })
      } catch {
        v.set({ popular: [] })
      }
    }
    return {
      async load() {
        if (v.form.q) {
          v.set({ popular: [] })
          await load()
        } else {
          await loadPopular()
        }
      },
      more: () => load(true),
      visit({ kind, code, school }) {
        if (kind === 'school') {
          selectSchool(school)
          go('catalog')
        } else openTarget(kind, code, school || v.school)
      },
    }
  }),
)
