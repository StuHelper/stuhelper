import { api } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { screen, pagination } from '../../runtime/page'
import type { Schema } from '../../runtime/session'

type Entry = Schema['WikiEntry']
function directory(pages: Entry[]) {
  const ids = new Set(pages.map((p) => p.id))
  const groups = new Map<string, Entry[]>()
  for (const p of pages) {
    const key = p.parent_id && ids.has(p.parent_id) ? p.parent_id : ''
    const group = groups.get(key) ?? []
    group.push(p)
    groups.set(key, group)
  }
  const rows: { code: string; title: string; depth: number; section: string }[] = []
  function walk(parent: string, depth: number) {
    const group = groups.get(parent)
    if (!group || depth >= 6) return
    for (const p of group.sort((a, b) => a.sort_order - b.sort_order)) {
      rows.push({ code: p.short_code, title: p.title, depth, section: p.section_id })
      walk(p.id, depth + 1)
    }
  }
  walk('', 0)
  return rows
}

Page(
  screen(
    'wiki',
    (v) => {
      const path = { school: v.school }
      const signal = v.signal
      const all = { label: t('common.all'), value: '' }
      v.fill({ campus: '', section: '', q: '' })
      let filters: { campus?: string; section_id?: string } = {}
      let q = ''
      const list = pagination<Entry | Schema['WikiSearchHit']>(v, async (cursor) => {
        const query = { ...filters, cursor }
        return q
          ? (
              await api().GET('/api/v1/schools/{school}/wiki/search', {
                params: { path, query: { ...query, q } },
                signal,
              })
            ).data!
          : (
              await api().GET('/api/v1/schools/{school}/wiki/recent', {
                params: { path, query },
                signal,
              })
            ).data!
      })
      async function browse() {
        filters = { campus: v.form.campus || undefined, section_id: v.form.section || undefined }
        q = v.form.q.trim()
        v.set({ rows: [], items: [], more: false, searching: !!q })
        if (!q) {
          const { data } = await api().GET('/api/v1/schools/{school}/wiki/tree', {
            params: { path, query: filters },
            signal,
          })
          v.set({ rows: directory(data!.pages) })
        }
        await list()
      }
      return {
        async load() {
          if (!v.school) return v.set({ missingSchool: true })
          const [schools, sections] = await Promise.all([
            api().GET('/api/v1/schools', { signal }),
            api().GET('/api/v1/schools/{school}/wiki/sections', { params: { path }, signal }),
          ])
          const school = schools.data?.find((s) => s.slug === path.school)
          const choices = sections.data!.items.map((s) => ({
            label: s.names[ui.loadedLocale] || s.names['zh-CN'] || s.slug,
            value: s.id,
          }))
          v.set({
            school: school?.name ?? path.school,
            campuses: [
              all,
              ...(school?.campuses ?? []).map((c) => ({ label: c.name, value: c.slug })),
            ],
            sections: [all, ...choices],
            labels: Object.fromEntries(choices.map((s) => [s.value, s.label])),
          })
          await browse()
        },
        browse,
        resetSearch() {
          v.fill({ q: '' })
          return browse()
        },
        more: () => list(true),
      }
    },
    { incremental: true },
  ),
)
