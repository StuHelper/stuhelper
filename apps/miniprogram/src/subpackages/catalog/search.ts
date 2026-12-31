import { screen, pagination } from '../../runtime/page'
import { api } from '../../runtime/http'
import { selectSchool, session, type Schema } from '../../runtime/session'
import { go, openTarget, allowed } from '../../runtime/routes'
import { t } from '../../runtime/i18n'

type Kind = Schema['SearchHit']['kind']
const routes: Record<Kind, string> = {
  school: 'subject',
  course: 'subject',
  teacher: 'subject',
  resource: 'resource',
  post: 'post',
  review: 'review',
  wiki: 'wikiPage',
}
const initial = () => ({
  form: { q: '' },
  model: { items: null, more: false, popular: [], recent: [], filters: [], popularKinds: [] },
})

Page(
  screen('search', (v) => {
    const { signal } = v
    if (v.query.q) v.fill({ q: v.query.q })
    const kinds = (Object.keys(routes) as Kind[]).filter((k) => allowed(routes[k]))
    const popularKinds = (['course', 'teacher', 'resource'] as const).filter((key) =>
      kinds.includes(key),
    )
    let popularKind = popularKinds.find((k) => k === v.query.popularKind) ?? popularKinds[0]
    let kind = kinds.find((k) => k === v.query.kind)
    const defaultSchool = v.school || session.schools[0]?.slug || ''
    let school = session.schools.find((s) => s.slug === v.query.filterSchool)?.slug || ''
    let submitted: { q: string; kind?: Kind; school?: string; campus?: string } | undefined
    const campuses = () => session.schools.find((row) => row.slug === school)?.campuses ?? []
    let campus = campuses().find((c) => c.slug === v.query.campus)?.slug || ''
    const scope = () => school || defaultSchool
    function showFilters() {
      const all = { id: '', name: t('search.all') }
      v.school = scope()
      Object.assign(v.query, { q: v.form.q, kind: kind || '', filterSchool: school, campus, popularKind })
      v.set({
        filters: [
          {
            field: 'kind',
            label: 'search.filter',
            active: kind || '',
            choices: [all, ...kinds.map((id) => ({ id, name: t('search.kinds.' + id) }))],
          },
          {
            field: 'school',
            label: 'catalog.school',
            active: school,
            choices: [all, ...session.schools.map((s) => ({ id: s.slug, name: s.name }))],
          },
          ...(campuses().length
            ? [
                {
                  field: 'campus',
                  label: 'catalog.campus',
                  active: campus,
                  choices: [all, ...campuses().map((c) => ({ id: c.slug, name: c.name }))],
                },
              ]
            : []),
        ],
        filtered: !!(school || kind || campus),
        popularKinds,
        popularKind: popularKind || '',
        scope: scope(),
        canViewRecent: allowed('recent', scope()),
      })
    }
    const results = pagination(v, async (cursor) => {
      const { data } = await api().GET('/api/v1/search', {
        params: { query: { ...submitted!, cursor } },
        signal,
      })
      return {
        ...data!,
        items: data!.items
          .filter((hit) => kinds.includes(hit.kind))
          .map((hit) => ({
            ...hit,
            key: hit.kind + ':' + hit.id,
            description: [
              session.schools.find((s) => s.slug === hit.school)?.name,
              hit.code,
              hit.short_code,
              hit.kind === 'post' && hit.title ? t('community.' + hit.title) : hit.title,
              hit.department,
              hit.category,
              hit.credits != null ? t('academic.subject.credits', { credits: hit.credits }) : '',
            ]
              .filter(Boolean)
              .join(' · '),
          })),
      }
    })
    async function load() {
      const q = [...v.form.q.trim()].slice(0, 128).join('')
      if (q !== v.form.q) v.fill({ q })
      submitted = undefined
      showFilters()
      v.set({ items: null, more: false, popular: [], recent: [], showRecent: false })
      if (q) {
        submitted = { q, kind, school: school || undefined, campus: campus || undefined }
        await results()
        return
      }
      if (!scope() || !popularKind) return
      const { data } = await api().GET('/api/v1/schools/{school}/search/popular', {
        params: { path: { school: scope() }, query: { kind: popularKind, limit: 10 } },
        signal,
      })
      v.set({ popular: data!.items.filter((item) => item.kind === popularKind) })
    }
    return {
      load,
      project: showFilters,
      input({ value }) {
        v.query.q = value
        if (!value || /^[1-9]\d{9}$/.test(value)) return load()
      },
      more: () => (submitted ? results(true) : undefined),
      filter({ field, value }) {
        if (field === 'kind') kind = kinds.find((k) => k === value)
        else if (field === 'school') {
          school = session.schools.find((row) => row.slug === value)?.slug || ''
          campus = ''
        } else if (field === 'campus')
          campus = campuses().find((row) => row.slug === value)?.slug || ''
        else return
        return load()
      },
      clear() {
        kind = undefined
        school = campus = ''
        return load()
      },
      popular({ value }) {
        const selected = popularKinds.find((k) => k === value)
        if (!selected) return
        popularKind = selected
        return load()
      },
      async recent() {
        if (!scope() || !allowed('recent', scope())) return
        const { data } = await api().GET('/api/v1/me/recent-courses', {
          params: { query: { school: scope(), limit: 12 } },
          signal,
        })
        v.set({ recent: (data ?? []).filter((r) => r.school === scope()), showRecent: true })
      },
      visit({ kind, code, school }) {
        const key = kinds.find((k) => k === kind)
        if (!key || !allowed(routes[key], school)) return
        if (kind === 'school') {
          if (!session.schools.some((row) => row.slug === school)) return
          selectSchool(school)
          go('catalog')
        } else openTarget(kind, code, school || scope())
      },
    }
  }, { initial }),
)
