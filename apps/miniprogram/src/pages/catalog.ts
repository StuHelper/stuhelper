import { ratingState } from '@stuhelper/client-core'
import { screen } from '../runtime/page'
import { api } from '../runtime/http'
import { session, type Schema } from '../runtime/session'
import { enabled, has, openTarget } from '../runtime/routes'
import { t } from '../runtime/i18n'

const recommendation = {
  unrated: '',
  not_recommended: 'browse.levelNotRecommended',
  average: 'browse.levelAverage',
  recommended: 'browse.levelRecommended',
  strongly_recommended: 'browse.levelStrongly',
}
const kinds = [
  { value: 'course', label: 'nav.courses', route: 'subject' },
  { value: 'teacher', label: 'nav.teachers', route: 'subject' },
  { value: 'resource', label: 'browse.resourcesShort', route: 'resource' },
  { value: 'review', label: 'study.reviews', route: 'review' },
]
type Sort = 'name' | 'code' | 'recent' | 'reviews' | 'recommend'
type List = {
  q: string
  submitted?: string
  sort: Sort
  filters: Record<string, string>
  expanded?: boolean
  items: unknown[]
  cursor?: string
  top: number
  loaded: boolean
}
const sorts = [
  { value: 'name', key: 'browse.byName' },
  { value: 'code', key: 'catalog.byCode' },
  { value: 'recent', key: 'catalog.byRecent' },
  { value: 'reviews', key: 'browse.mostReviews' },
  { value: 'recommend', key: 'browse.mostRecommended' },
]
function directory(page: Schema['CoursesPage'] | Schema['TeachersPage']) {
  return page.items.map((item) => {
    const state = ratingState(item)
    return {
      id: item.id,
      short_code: item.short_code,
      name: item.name,
      ...('course_code' in item ? { course_code: item.course_code } : { title: item.title }),
      initial: item.name.slice(0, 1),
      count:
        state === 'empty'
          ? t('browse.noReviews')
          : t('academic.stats.reviews', { count: item.review_count }),
      teachers: 'teachers' in item ? item.teachers?.map((x) => x.name).join(' · ') : '',
      credits:
        'credits' in item && item.credits != null
          ? t('academic.subject.credits', { credits: item.credits })
          : '',
      department: page.facets.departments.find((d) => d.id === item.department_id)?.name,
      badge: state === 'rated' ? recommendation[item.recommendation] : '',
      positive:
        item.recommendation === 'recommended' || item.recommendation === 'strongly_recommended',
    }
  })
}

const initial = () => ({
  form: { kind: '', q: '' },
  model: { categories: [], sorts: [], items: [], more: false, compare: false, sort: 'recent' },
})

Page(
  screen('catalog', (v) => {
    const categories = kinds.filter((k) => enabled(k.route))
    let kind =
      categories.find((k) => k.value === (v.query.tab || v.form.kind))?.value ??
      categories[0].value
    const list = (): List => {
      if (!v.memory.has(kind))
        v.memory.set(kind, {
          q: '',
          filters: {},
          sort: 'recent',
          items: [],
          top: 0,
          loaded: false,
        })
      return v.memory.get(kind) as List
    }
    const directorySorts = () =>
      sorts.filter(
        (s) =>
          (s.value !== 'code' || kind === 'course') &&
          (has('reviews') || !['reviews', 'recommend'].includes(s.value)),
      )
    function choices() {
      const info = v.memory.get('structure') as Schema['Structure'] | undefined
      if (!info) return []
      const group = (
        field: string,
        label: string,
        rows: { id: string; name: string; slug?: string }[],
      ) => ({
        field,
        label,
        active: list().filters[field] || '',
        choices: [
          { id: '', name: t('common.all') },
          ...rows.map((row) => ({ id: row.slug || row.id, name: row.name })),
        ],
      })
      return [
        group('campus', 'catalog.campus', info.campuses),
        group('department_id', 'academic.directory.department', info.departments),
        ...(kind === 'course'
          ? [
              group('category_id', 'academic.directory.category', info.categories),
              group('nature_id', 'academic.directory.nature', info.natures),
            ]
          : []),
      ].filter((row) => row.choices.length > 1)
    }
    function show(restore = false) {
      const state = list()
      v.fill({ kind, q: state.q })
      v.set(
        {
          categories,
          sorts: directorySorts(),
          filtered: Object.keys(state.filters).length > 0,
          expanded: !!state.expanded,
          filters: state.expanded ? choices() : [],
          sort: state.sort,
          items: state.items,
          more: !!state.cursor,
          compare: enabled('compare'),
        },
        () => {
          if (restore && !v.signal.aborted) v.scroll.restorePosition(state.top)
        },
      )
    }
    const { signal } = v
    async function fetchRows(cursor?: string) {
      const { sort, q } = list()
      const path = { school: v.school }
      const query = { q: q || undefined, cursor }
      const params = { path, query: { ...query, ...list().filters, sort } }
      if (kind === 'course') {
        const { data } = await api().GET('/api/v1/schools/{school}/courses', { params, signal })
        return { items: directory(data!), next_cursor: data!.next_cursor }
      }
      if (kind === 'teacher') {
        const { data } = await api().GET('/api/v1/schools/{school}/teachers', {
          params: { path, query: { ...params.query, sort: sort === 'code' ? 'name' : sort } },
          signal,
        })
        return { items: directory(data!), next_cursor: data!.next_cursor }
      }
      if (kind === 'resource') {
        const { data } = await api().GET('/api/v1/schools/{school}/resources', {
          params: { path, query },
          signal,
        })
        return {
          items: data!.items.map(({ id, short_code, course_name, version }) => ({
            id,
            short_code,
            course_name,
            title: version.title,
            tags: version.tags?.slice(0, 3),
            ext: version.files[0]?.display_name.match(/\.([a-z0-9]{1,5})$/i)?.[1].toUpperCase(),
          })),
          next_cursor: data!.next_cursor,
        }
      }
      if (q && has('search')) {
        const { data } = await api().GET('/api/v1/search', {
          params: { query: { q, cursor, kind: 'review', school: v.school } },
          signal,
        })
        return data!
      }
      const { data } = await api().GET('/api/v1/schools/{school}/reviews', {
        params: { path, query: { cursor } },
        signal,
      })
      return {
        next_cursor: data!.next_cursor,
        items: data!.items.map((review) => ({
          id: review.id,
          short_code: review.short_code,
          title: review.title,
          target_name: review.target_name,
          term_name: review.term_name,
          folded: review.folded,
          body: review.folded ? '' : review.body.slice(0, 240),
          upvotes: review.upvotes,
          reply_count: review.reply_count,
        })),
      }
    }
    async function load(more = false) {
      const state = list()
      if (kind === v.form.kind) state.q = [...v.form.q.trim()].slice(0, 200).join('')
      more = more && state.q === state.submitted
      show()
      if (!v.school || !session.principal) return
      if (has('search') && /^[1-9]\d{9}$/.test(state.q)) {
        const { data } = await api().GET('/api/v1/search', {
          params: { query: { q: state.q, school: v.school } },
          signal,
        })
        signal.throwIfAborted()
        const match = data!.items.find(
          (hit) => hit.short_code === state.q && hit.kind === kind && hit.school === v.school,
        )
        if (match) {
          state.q = ''
          v.fill({ q: '' })
          return openTarget(match.kind, match.short_code!, match.school)
        }
      }
      const page = await fetchRows(more ? state.cursor : undefined)
      signal.throwIfAborted()
      state.items = more ? [...state.items, ...page.items] : page.items
      state.submitted = state.q
      state.cursor = page.next_cursor
      state.loaded = true
      v.set({ items: state.items, more: !!state.cursor })
    }
    return {
      load: () => load(),
      resume() {
        if (!list().loaded) return load()
        list().q = v.form.q
        show()
      },
      more: () => load(true),
      input({ value }) {
        list().q = value
        if (/^[1-9]\d{9}$/.test(value)) return load()
      },
      async filters() {
        if (!v.school || !session.principal || !has('catalog')) return
        const state = list()
        if (!v.memory.has('structure')) {
          const { data } = await api().GET('/api/v1/schools/{school}', {
            params: { path: { school: v.school } },
            signal,
          })
          signal.throwIfAborted()
          v.memory.set('structure', data)
        }
        state.expanded = !state.expanded
        show()
      },
      filter({ field, value }) {
        if (
          !choices()
            .find((r) => r.field === field)
            ?.choices.some((o) => o.id === value)
        )
          return
        if (value) list().filters[field] = value
        else delete list().filters[field]
        return load()
      },
      clearFilters() {
        list().filters = {}
        return load()
      },
      sort({ value }) {
        if (!directorySorts().some((row) => row.value === value)) return
        list().sort = value as Sort
        return load()
      },
      async category({ value }) {
        if (kind === value || !categories.some((c) => c.value === value)) return
        list().top = v.scroll.readPosition()
        kind = value
        v.query.tab = kind
        show(true)
        if (!list().loaded) await load()
      },
    }
  }, { initial }),
)
