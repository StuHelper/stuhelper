import { screen, pagination } from '../../runtime/page'
import { api } from '../../runtime/http'
import { selectSchool } from '../../runtime/session'
import { go, openTarget, enabled } from '../../runtime/routes'

Page(
  screen('search', (v) => {
    const { signal } = v
    const results = pagination(
      v,
      async (cursor) =>
        (await api().GET('/api/v1/search', { params: { query: { q: v.form.q, cursor } }, signal }))
          .data!,
    )
    async function load() {
      const q = v.form.q?.trim()
      if (q) {
        v.set({ popular: [] })
        await results()
        return
      }
      v.set({ items: null, more: false })
      if (!v.school || !enabled('subject')) return
      const { data } = await api().GET('/api/v1/schools/{school}/search/popular', {
        params: { path: { school: v.school }, query: { kind: 'course', limit: 10 } },
        signal,
      })
      v.set({ popular: data!.items })
    }
    return {
      load,
      input({ value }) {
        if (!value || /^[1-9]\d{9}$/.test(value)) return load()
      },
      more: () => results(true),
      visit({ kind, code, school }) {
        if (kind === 'school') {
          selectSchool(school)
          go('catalog')
        } else openTarget(kind, code, school || v.school)
      },
    }
  }),
)
