import { api } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import { screen, pagination, type Binding } from '../../runtime/page'
import { requirePath } from './identifiers'
import { dateLabel, sectionLabel, workspace } from './common'
import { session, type Schema } from '../../runtime/session'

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

Page({
  ...screen(
    'wiki',
    (v) => {
      const path = { school: v.school }
      const signal = v.signal
      let sections: Schema['WikiSectionCount'][] = []
      let campuses: Schema['Campus'][] = []
      let rows: ReturnType<typeof directory> = []
      let count = 80
      function project() {
        const all = { label: t('common.all'), value: '' }
        v.set({
          campuses: [all, ...campuses.map((c) => ({ label: c.name, value: c.slug }))],
          sections: [all, ...sections.map((s) => ({
            label: [s.nav_group, sectionLabel(s)].filter(Boolean).join(' · ') + ' (' + s.page_count + ')',
            value: s.id,
          }))],
          labels: Object.fromEntries(sections.map((s) => [s.id, sectionLabel(s)])),
        })
      }
      function directoryPage() {
        v.set({ rows: rows.slice(0, count), treeMore: rows.length > count })
      }
      v.fill({ campus: '', section: '', q: '' })
      let filters: { campus?: string; section_id?: string } = {}
      let q = ''
      const list = pagination<Entry | Schema['WikiSearchHit']>(v, async (cursor) => {
        const query = { ...filters, cursor }
        const result = q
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
        return { ...result, items: result.items.map((item) => ({
          ...item, published_at: 'published_at' in item ? dateLabel(item.published_at) : '',
        })) }
      })
      async function browse() {
        filters = { campus: v.form.campus || undefined, section_id: v.form.section || undefined }
        q = v.form.q.trim()
        if (q.length > 150) return v.done('error.invalid')
        count = 80
        rows = []
        v.set({ rows: [], items: [], treeMore: false, more: false, searching: !!q })
        if (!q) {
          const { data } = await api().GET('/api/v1/schools/{school}/wiki/tree', {
            params: { path, query: { campus: filters.campus } },
            signal,
          })
          if (!filters.campus) {
            sections = data!.sections
            project()
          }
          rows = directory(data!.pages.filter((p) => !filters.section_id || filters.section_id === p.section_id))
          directoryPage()
        }
        await list()
      }
      return {
        async load() {
          if (!v.school) return v.set({ missingSchool: true })
          requirePath(v.school)
          const [schools, work] = await Promise.all([
            api().GET('/api/v1/schools', { signal }),
            workspace(v).catch(() => {
              signal.throwIfAborted()
              // Reading an article does not depend on the personal workspace.
              return undefined
            }),
            browse(),
          ])
          signal.throwIfAborted()
          const school = schools.data?.find((s) => s.slug === path.school)
          campuses = school?.campuses ?? []
          project()
          v.set({
            school: school?.name ?? path.school,
            schools: schools.data?.filter((s) => s.status === 'active' && s.slug !== path.school)
              .map(({ slug, name }) => ({ slug, name })) ?? [],
            create: sections.length > 0 && !session.principal?.closure_effective_at &&
              (work?.edit_mode === 'review_required' || work?.edit_mode === 'trusted_publish'),
          })
        },
        project,
        browse,
        treeMore() { count += 80; directoryPage() },
        choose({ open }) { v.set({ choosing: !!open && open !== 'false' }) },
        resetSearch() {
          v.fill({ q: '' })
          return browse()
        },
        more: () => list(true),
      }
    },
    { incremental: true },
  ),
  browse(this: Binding) {
    return this.perform('browse')
  },
})
