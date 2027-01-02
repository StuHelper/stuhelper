import { HttpError } from '@stuhelper/client-core'
import { resourceSummary, avatarTone, reviewSummary } from '../runtime/shared-display'
import { screen } from '../runtime/page'
import { api } from '../runtime/http'
import { session, type Schema } from '../runtime/session'
import { enabled, has, openTarget } from '../runtime/routes'
import { t, ui } from '../runtime/i18n'

const kinds = [
  { value: 'course', label: 'nav.courses', route: 'subject' },
  { value: 'resource', label: 'browse.resourcesShort', route: 'resource' },
  { value: 'teacher', label: 'nav.teachers', route: 'subject' },
  { value: 'review', label: 'study.reviews', route: 'review' },
]
type DirectorySort = 'name' | 'code' | 'recent' | 'reviews' | 'recommend'
type Sort = DirectorySort | 'votes' | 'rating' | 'replies' | 'title'
type List = {
  q: string
  submitted?: string
  sort: Sort
  filters: Record<string, string>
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
    return {
      id: item.id,
      short_code: item.short_code,
      name: 'course_code' in item ? item.localized_names?.[ui.loadedLocale] || item.name : item.name,
      ...('course_code' in item ? { course_code: item.course_code } : { title: item.title }),
      initial: Array.from(item.name)[0],
      avatar: avatarTone(item.id || item.short_code),
      ...reviewSummary(item),
      teachers: 'teachers' in item ? item.teachers?.map((x) => x.name).join(' · ') : '',
      credits:
        'credits' in item && item.credits != null
          ? t('academic.subject.credits', { credits: item.credits })
          : '',
      department: page.facets.departments.find((d) => d.id === item.department_id)?.name,
    }
  })
}

const initial = () => ({
  form: { kind: '', q: '' },
  model: { categories: [], sorts: [], items: [], more: false, sort: 'recent' },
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
          sort: (kind === 'course' || kind === 'teacher') && has('reviews') ? 'reviews' : 'recent',
          items: [],
          top: 0,
          loaded: false,
        })
      return v.memory.get(kind) as List
    }
    function sortOptions() {
      if (kind === 'review') return [
        { value: 'recent', key: 'academic.feed.newest' },
        { value: 'votes', key: 'academic.feed.upvotes' },
        { value: 'rating', key: 'browse.mostRecommended' },
        { value: 'replies', key: 'academic.replies.title' },
      ]
      if (kind === 'resource') return [
        { value: 'recent', key: 'resources.recent' },
        { value: 'title', key: 'resources.name' },
      ]
      const order = ['reviews', 'recommend', 'recent', 'name', 'code']
      return sorts.filter(
        (s) =>
          (s.value !== 'code' || kind === 'course') &&
          (has('reviews') || !['reviews', 'recommend'].includes(s.value)),
      ).sort((a, b) => order.indexOf(a.value) - order.indexOf(b.value))
    }
    let draft: Record<string, string> | undefined
    function choices() {
      const group = (
        field: string,
        label: string,
        rows: { id: string; name: string; slug?: string }[],
      ) => ({
        field,
        label,
        active: draft?.[field] || '',
        choices: [
          { id: '', name: t('common.all') },
          ...rows.map((row) => ({ id: row.slug || row.id, name: row.name })),
        ],
      })
      if (kind === 'review' && list().q) return []
      if (kind === 'review') return [group('kind', 'study.reviews',
        ['course', 'mentor'].map((id) => ({ id, name: t('academic.kind.' + id) })))]
      if (kind === 'resource') {
        const meta = v.memory.get('resourceMeta') as Schema['Meta'] | undefined
        const active = meta?.categories.filter((row) => row.id && row.status === 'active') ?? []
        return active.length ? [group('category_id', 'resources.category', active.map((row) => ({
          id: row.id!, name: row.names[ui.loadedLocale] || row.names['en-US'] || row.names['zh-CN'],
        })))] : []
      }
      const info = v.memory.get('structure') as Schema['Structure'] | undefined
      if (!info) return []
      return [
        group('campus', 'catalog.campus', info.campuses),
        group('department_id', 'academic.directory.department', info.departments),
        ...(kind === 'course'
          ? [
              group('category_id', 'academic.directory.category', info.categories.filter((x) => !x.filter_hidden && (!x.filter_category_id || x.filter_category_id === x.id)).map((x) => ({ id: x.id, name: x.localized_names?.[ui.loadedLocale] || x.name }))),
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
          sorts: sortOptions(),
          filterCount: kind === 'review' && state.q ? 0 : Object.keys(state.filters).length,
          sortKey: state.sort === 'reviews' ? 'mobile.popular' : sortOptions().find((s) => s.value === state.sort)?.key,
          filters: draft ? choices() : [],
          sort: state.sort,
          items: state.items,
          more: !!state.cursor,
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
      const filters = list().filters
      const directorySort: DirectorySort = sort === 'votes' || sort === 'replies' ||
        sort === 'rating' || sort === 'title' ? 'recent' : sort
      const params = { path, query: { ...query, ...filters, sort: directorySort } }
      if (kind === 'course') {
        const { data } = await api().GET('/api/v1/schools/{school}/courses', { params, signal })
        return { items: directory(data!), next_cursor: data!.next_cursor }
      }
      if (kind === 'teacher') {
        const { data } = await api().GET('/api/v1/schools/{school}/teachers', {
          params: { path, query: { ...params.query, sort: directorySort === 'code' ? 'name' : directorySort } },
          signal,
        })
        return { items: directory(data!), next_cursor: data!.next_cursor }
      }
      if (kind === 'resource') {
        const { data } = await api().GET('/api/v1/schools/{school}/resources', {
          params: { path, query: {
            ...query, category_id: filters.category_id, sort: sort === 'title' ? 'title' : 'recent',
          } },
          signal,
        })
        return {
          items: data!.items.map(resourceSummary),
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
        params: { path, query: {
          cursor,
          kind: filters.kind === 'course' || filters.kind === 'mentor' ? filters.kind : undefined,
          sort: sort === 'votes' || sort === 'rating' || sort === 'replies' ? sort : 'recent',
        } },
        signal,
      })
      return {
        next_cursor: data!.next_cursor,
        items: data!.items.map((review) => {
          const author = review.signed
            ? review.author?.display_name || review.teacher_name || t('academic.author.unavailable')
            : review.is_root_author ? t('academic.author.root') : review.anonymous_label || t('academic.author.anonymous')
          return {
            id: review.id,
            short_code: review.short_code,
            title: review.title,
            target_name: review.target_name,
            term_name: review.term_name,
            folded: review.folded,
            body: review.folded ? '' : review.body.slice(0, 240),
            is_anonymous: review.is_anonymous, reader_mark: review.reader_mark,
            author, initial: Array.from(author)[0], avatar: avatarTone(author),
            teachers: review.teacher_names?.join(' · '),
            verified: review.enrollment_status === 'enrolled' && review.enrollment_verified,
            assessment: review.assessment_method,
            recommendation: review.ratings?.recommendation,
            recommendationKey: review.ratings
              ? `academic.ratings.recommendation.level${review.ratings.recommendation}`
              : '',
            dimensions: review.ratings && !review.folded
              ? (['quality', 'workload', 'difficulty', 'grading'] as const).map((key) => ({
                  key, level: review.ratings![key],
                }))
              : [],
            upvotes: review.upvotes,
            reply_count: review.reply_count,
          }
        }),
      }
    }
    async function load(more = false) {
      const state = list()
      if (kind === v.form.kind)
        state.q = kind === 'review' && !has('search') ? '' :
          [...v.form.q.trim()].slice(0, kind === 'resource' ? 150 : 128).join('')
      more = more && state.q === state.submitted
      show()
      if (!v.school || !session.principal) return
      if (has('search') && /^[1-9]\d{9}$/.test(state.q)) {
        const { data } = await api().GET('/api/v1/search', {
          params: { query: { q: state.q, school: v.school } },
          signal,
        })
        signal.throwIfAborted()
        if (v.form.q.trim() !== state.q) return
        const match = data!.items.find(
          (hit) => hit.short_code === state.q && hit.kind === kind && hit.school === v.school,
        )
        if (match) {
          state.q = ''
          v.fill({ q: '' })
          return openTarget(match.kind, match.short_code!, match.school)
        }
      }
      const page = await fetchRows(more ? state.cursor : undefined).catch((error) => {
        if (!more || !(error instanceof HttpError) || error.code !== 'directory_cursor_stale') throw error
        signal.throwIfAborted()
        state.items = []
        state.cursor = undefined
        more = false
        show()
        return fetchRows()
      })
      signal.throwIfAborted()
      state.items = more ? [...state.items, ...page.items] : page.items
      state.submitted = state.q
      state.cursor = page.next_cursor
      state.loaded = true
      v.set({ items: state.items, more: !!state.cursor })
    }
    function dismissDrawer() {
      draft = undefined
      v.set({ filters: [], sorting: false })
    }
    return {
      load() {
        v.drawer(false)
        return load()
      },
      browse: () => load(),
      resume() {
        if (!list().loaded) return load()
        list().q = v.form.q
        show()
      },
      more: () => draft ? undefined : load(true),
      input({ value }) {
        list().q = value
        if (/^[1-9]\d{9}$/.test(value)) return load()
      },
      async filters() {
        if (!v.school || !session.principal) return
        if (has('catalog') && ['course', 'teacher'].includes(kind) && !v.memory.has('structure')) {
          const { data } = await api().GET('/api/v1/schools/{school}', {
            params: { path: { school: v.school } },
            signal,
          })
          signal.throwIfAborted()
          v.memory.set('structure', data)
        }
        if (kind === 'resource' && !v.memory.has('resourceMeta')) {
          const { data } = await api().GET('/api/v1/schools/{school}/resources/meta', {
            params: { path: { school: v.school } }, signal,
          })
          signal.throwIfAborted()
          v.memory.set('resourceMeta', data)
        }
        draft ??= { ...list().filters }
        v.set({ sorting: false, filters: choices() })
        v.drawer(true, dismissDrawer)
      },
      filter({ field, value }) {
        if (!draft || !choices().find((r) => r.field === field)?.choices.some((o) => o.id === value)) return
        if (value) draft[field] = value
        else delete draft[field]
        v.set({ filters: choices() })
      },
      clearFilters() {
        if (!draft) return
        draft = {}
        v.set({ filters: choices() })
      },
      applyFilters() {
        if (!draft) return
        list().filters = draft
        draft = undefined
        v.drawer(false)
        return load()
      },
      closeDrawer() {
        v.drawer(false)
      },
      sortMenu() {
        v.set({ sorting: true })
        v.drawer(true, dismissDrawer)
      },
      sort({ value }) {
        if (!sortOptions().some((row) => row.value === value)) return
        v.drawer(false)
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
  }, { initial, diffItems: true }),
)
