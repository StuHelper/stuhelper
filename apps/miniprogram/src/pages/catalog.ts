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
type Sort = 'recent' | 'reviews' | 'recommend'
type List = {
  q: string
  submitted?: string
  sort: Sort
  items: unknown[]
  cursor?: string
  top: number
  loaded: boolean
}
const sorts = [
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
      categories.find((k) => k.value === (v.query.tab || v.form.kind))?.value ?? categories[0].value
    const list = (): List => {
      if (!v.memory.has(kind))
        v.memory.set(kind, { q: '', sort: 'recent', items: [], top: 0, loaded: false })
      return v.memory.get(kind) as List
    }
    function show(restore = false) {
      const state = list()
      v.fill({ kind, q: state.q })
      v.set(
        {
          categories,
          sorts,
          sort: state.sort,
          items: state.items,
          more: !!state.cursor,
          compare: enabled('compare'),
        },
        () => {
          if (restore && !v.signal.aborted) wx.pageScrollTo({ scrollTop: state.top, duration: 0 })
        },
      )
    }
    const { signal } = v
    async function fetchRows(cursor?: string) {
      const { sort, q } = list()
      const path = { school: v.school }
      const query = { q: q || undefined, cursor }
      const params = { path, query: { ...query, sort } }
      if (kind === 'course') {
        const { data } = await api().GET('/api/v1/schools/{school}/courses', { params, signal })
        return { items: directory(data!), next_cursor: data!.next_cursor }
      }
      if (kind === 'teacher') {
        const { data } = await api().GET('/api/v1/schools/{school}/teachers', { params, signal })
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
      if (kind === v.form.kind) state.q = v.form.q.trim()
      more = more && state.q === state.submitted
      show()
      if (!v.school || !session.principal) return
      if (has('search') && /^[1-9]\d{9}$/.test(state.q)) {
        const { data } = await api().GET('/api/v1/search', {
          params: { query: { q: state.q } },
          signal,
        })
        signal.throwIfAborted()
        const match = data!.items.find((hit) => hit.short_code === state.q)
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
      sort({ value }) {
        list().sort = value as Sort
        return load()
      },
      async category({ value }) {
        if (kind === value) return
        list().top = v.scrollTop
        kind = value
        v.query.tab = kind
        show(true)
        if (!list().loaded) await load()
      },
    }
  }, { initial }),
)
