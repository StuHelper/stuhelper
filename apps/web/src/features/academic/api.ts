import { computed, watch, type Ref } from 'vue'
import {
  readStorage,
  useRuntime,
  useScopedQuery,
  useSchoolScope,
  writeStorage,
  useScopedInfiniteQuery,
} from '@stuhelper/vue-core'
import type { components, paths } from '@stuhelper/client-core'
import { useProfile } from '../account/api'

export const dimensions = ['recommendation', 'quality', 'difficulty', 'workload', 'grading'] as const
export type Kind = 'course' | 'teacher'
export type Schema = components['schemas']
export function useSchools() {
  return useScopedQuery('schools', async (api) => (await api().GET('/api/v1/schools')).data!)
}

export function useActiveSchool() {
  const scope = useSchoolScope()
  const schools = useSchools()
  const profile = useProfile()
  const storageKey = 'stuhelper.school'
  const school = computed(() => {
    const options = schools.data.value ?? []
    const find = (slug?: string | null) => options.find((s) => s.slug === slug?.trim().toLowerCase())
    const requested = find(scope.value)
    if (requested || profile.isPending.value) return requested
    return find(profile.data.value?.preferred_school) ?? find(readStorage(storageKey)) ?? options[0]
  })
  watch(
    school,
    (value) => {
      if (value) writeStorage(storageKey, value.slug)
    },
    { immediate: true },
  )
  return { school, schools, profile }
}

export type CourseFilter = NonNullable<
  paths['/api/v1/schools/{school}/courses']['get']['parameters']['query']
>

export function useStructure(slug: Ref<string | undefined>) {
  return useScopedQuery(
    'structure',
    async (api) => {
      if (!slug.value) return null
      return (await api().GET('/api/v1/schools/{school}', { params: { path: { school: slug.value } } }))
        .data!
    },
    () => slug.value,
  )
}

export function useDirectory(kind: Kind, slug: Ref<string | undefined>, filters: Ref<CourseFilter>) {
  const structure = useStructure(slug)
  const query = useScopedInfiniteQuery<Schema['CoursesPage'] | Schema['TeachersPage']>({
    name: 'directory',
    args: () => [slug.value, kind, filters.value],
    enabled: () => !!slug.value,
    load: async (api, cursor) => {
      const path = { school: slug.value! }
      if (kind === 'course') {
        const params = { path, query: { ...filters.value, cursor } }
        return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
      }
      const { campus, department_id, q, sort } = filters.value
      return (
        await api().GET('/api/v1/schools/{school}/teachers', {
          params: {
            path,
            query: {
              campus,
              department_id,
              q,
              cursor,
              sort: sort === 'recent' || sort === 'reviews' || sort === 'recommend' ? sort : 'name',
            },
          },
        })
      ).data!
    },
  })
  // Sibling counts omit only the category predicate.
  const counts = useScopedQuery(
    'category-counts',
    async (api) => {
      if (!slug.value || !filters.value.category_id) return null
      const params = {
        path: { school: slug.value },
        query: { ...filters.value, category_id: undefined, limit: 1 },
      }
      return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
    },
    () =>
      filters.value.category_id ? [slug.value, { ...filters.value, category_id: undefined }] : null,
  )
  const pages = computed(() => query.data.value?.pages ?? [])
  const first = computed(() => pages.value[0])
  const facets = computed(() => {
    const data = filters.value.category_id ? counts.data.value : first.value
    return {
      facetTotal: data?.total ?? 0,
      categories: data && 'categories' in data.facets ? data.facets.categories : [],
      departments: first.value?.facets.departments ?? [],
    }
  })
  const courseRows = computed(() =>
    pages.value.flatMap((page) => page.items.filter((row) => 'course_code' in row)),
  )
  const teacherRows = computed(() =>
    pages.value.flatMap((page) => page.items.filter((row) => 'course_count' in row)),
  )
  return {
    query,
    structure,
    counts,
    info: structure.data,
    pages,
    first,
    facets,
    courseRows,
    teacherRows,
  }
}

export function useDepartment(
  school: () => string,
  filters: () => CourseFilter,
  enabled: () => boolean,
) {
  return useScopedInfiniteQuery({
    name: 'department-courses',
    args: () => [school(), filters()],
    enabled,
    load: async (api, cursor) => {
      const params = { path: { school: school() }, query: { ...filters(), limit: 100, cursor } }
      return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
    },
  })
}

export function useDetail(kind: Kind, code: () => string | undefined) {
  const query = useScopedQuery(
    'catalog-detail',
    async (api) => {
      const value = code()
      if (!value || !/^[1-9][0-9]{9}$/.test(value)) return null
      const params = { path: { short_code: value } }
      return kind === 'course'
        ? (await api().GET('/api/v1/catalog/courses/{short_code}', { params })).data!
        : (await api().GET('/api/v1/catalog/teachers/{short_code}', { params })).data!
    },
    () => [kind, code()],
  )
  const data = query.data
  const course = computed(() => (data.value && 'course' in data.value ? data.value.course : undefined))
  const teacher = computed(() =>
    data.value && 'teacher' in data.value ? data.value.teacher : undefined,
  )
  const entry = computed(() => course.value ?? teacher.value)
  const related = computed(() => {
    const detail = data.value
    if (!detail) return []
    return 'teachers' in detail ? detail.teachers : detail.courses
  })
  return { ...query, course, teacher, entry, related }
}

export function useRecentCourses(slug: Ref<string | undefined>) {
  return useScopedQuery(
    'recent-courses',
    async (api) => {
      if (!slug.value) return []
      const params = {
        path: { school: slug.value },
        query: { limit: 5, sort: 'recent' as const },
      }
      return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!.items
    },
    () => slug.value,
  )
}

export type Recommendation = Schema['ReviewSummary']['recommendation']
export type Review = Schema['Review']
export type Grade = Schema['Grade']
export type Draft = Schema['ReviewDraft']
export type Band = { level: number; samples: number; courses?: number; ratio?: number }
export type ReviewKind = Review['kind']
export type AssessmentMethod = NonNullable<Review['assessment_method']>
export function levels(ratings?: Schema['DraftRatings']) {
  return dimensions.map((name) => ratings?.[name] ?? 0)
}

export function useReviewSummary(school: () => string, kind: Kind, id: () => string) {
  return useScopedQuery(
    'review-summary',
    async (api) => {
      const params = { path: { school: school() }, query: { target_kind: kind, target_id: id() } }
      return (await api().GET('/api/v1/schools/{school}/reviews/summary', { params })).data!
    },
    () => [school(), kind, id()],
  )
}
export function useComposer(school: () => string, kind: Kind, id: () => string) {
  return useScopedQuery(
    'review-composer',
    async (api) => {
      const params = { path: { school: school() }, query: { target_kind: kind, target_id: id() } }
      return (await api().GET('/api/v1/schools/{school}/reviews/composer', { params })).data!
    },
    () => [school(), kind, id()],
  )
}
export function useReview(code: () => string | undefined) {
  return useScopedQuery(
    'review-detail',
    async (api) => {
      const short_code = code()
      if (!short_code) return null
      return (await api().GET('/api/v1/reviews/{short_code}', { params: { path: { short_code } } }))
        .data!
    },
    code,
  )
}
export function useReviewReplies(
  code: () => string,
  initial: () => Schema['ReviewDetail'] | null | undefined,
  focus: () => string,
) {
  return useScopedInfiniteQuery<Schema['ReviewReplyPage']>({
    name: 'review-replies',
    enabled: () => !!initial(),
    args: () => [code(), initial()?.replies_next_cursor, initial()?.revision, focus()],
    load: async (api, cursor) => {
      const first = initial()!
      // The detail query owns the embedded page. Only seed its cursor here so
      // a refetch never replaces freshly edited rows with an older copy.
      if (!cursor && !focus()) return { items: [], next_cursor: first.replies_next_cursor ?? '' }
      const { data } = await api().GET('/api/v1/reviews/{short_code}/replies', {
        params: {
          path: { short_code: code() },
          query: { cursor, limit: 20, focus_id: cursor ? undefined : focus() || undefined },
        },
      })
      return data!
    },
  })
}
export function useDrafts() {
  return useScopedQuery(
    'review-drafts',
    async (api) => (await api().GET('/api/v1/me/review-drafts')).data ?? [],
  )
}
export function useMyReviews() {
  return useScopedInfiniteQuery({
    name: 'review-mine',
    args: () => null,
    load: async (api, cursor) =>
      (await api().GET('/api/v1/me/reviews', { params: { query: { cursor } } })).data!,
  })
}
export function useMyReview(id: () => string) {
  return useScopedQuery(
    'review-own',
    async (api) =>
      (await api().GET('/api/v1/me/reviews/{id}', { params: { path: { id: id() } } })).data!,
    id,
  )
}
export function useMyVotes() {
  return useScopedQuery(
    'review-votes',
    async (api) => (await api().GET('/api/v1/me/review-votes')).data ?? [],
  )
}
export function useFeed(
  school: () => string,
  filters: () => NonNullable<paths['/api/v1/schools/{school}/reviews']['get']['parameters']['query']>,
) {
  return useScopedInfiniteQuery({
    name: 'review-feed',
    args: () => [school(), filters()],
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/schools/{school}/reviews', {
          params: { path: { school: school() }, query: { ...filters(), cursor } },
        })
      ).data!,
  })
}
export function useReviewAPI() {
  const { http, client } = useRuntime()
  const invalidate = async (catalog = false) => {
    const names = [
      'review-feed',
      'review-detail',
      'review-replies',
      'review-mine',
      'review-own',
      'review-votes',
      'review-composer',
      'review-drafts',
    ]
    if (catalog)
      names.push('review-summary', 'directory', 'department-courses', 'catalog-detail', 'recent-courses')
    await Promise.all(names.map((name) => client.invalidateQueries({ queryKey: [name] })))
  }
  const header = (key: string) => ({ 'Idempotency-Key': key })
  return {
    invalidate,
    async create(school: string, body: Schema['NewReview'], key: string) {
      return (
        await http.api().POST('/api/v1/schools/{school}/reviews', {
          params: { path: { school }, header: header(key) },
          body,
        })
      ).data!
    },
    async reply(short_code: string, body: Schema['ReviewReply'], key: string) {
      return (
        await http.api().POST('/api/v1/reviews/{short_code}/replies', {
          params: { path: { short_code }, header: header(key) },
          body,
        })
      ).data!
    },
    async edit(short_code: string, body: Schema['PatchReviewInputBody']) {
      return (
        await http
          .api()
          .PATCH('/api/v1/reviews/{short_code}', { params: { path: { short_code } }, body })
      ).data!
    },
    async act(short_code: string, body: Schema['ReviewAction'], key: string) {
      return (
        await http.api().POST('/api/v1/reviews/{short_code}/actions', {
          params: { path: { short_code }, header: header(key) },
          body,
        })
      ).data!
    },
    async vote(short_code: string, vote: -1 | 0 | 1) {
      return (
        await http
          .api()
          .PUT('/api/v1/reviews/{short_code}/vote', { params: { path: { short_code } }, body: { vote } })
      ).data!
    },
    async listDrafts() {
      return (await http.api().GET('/api/v1/me/review-drafts')).data ?? []
    },
    async createDraft(body: Schema['NewDraft'], key: string) {
      return (
        await http.api().POST('/api/v1/me/review-drafts', { params: { header: header(key) }, body })
      ).data!
    },
    async updateDraft(id: string, body: Schema['EditDraftInputBody']) {
      return (
        await http.api().PATCH('/api/v1/me/review-drafts/{id}', { params: { path: { id } }, body })
      ).data!
    },
    async removeDraft(id: string) {
      await http.api().DELETE('/api/v1/me/review-drafts/{id}', { params: { path: { id } } })
    },
    async publishDraft(id: string, expected_revision: number, key: string) {
      return (
        await http.api().POST('/api/v1/me/review-drafts/{id}/publish', {
          params: { path: { id }, header: header(key) },
          body: { expected_revision },
        })
      ).data!
    },
  }
}

export function useLauncherSearch(slug: () => string | undefined, search: () => string) {
  return useScopedQuery(
    'review-launcher',
    async (api) => {
      const school = slug()
      if (!school || !search()) return []
      const params = { path: { school }, query: { q: search(), limit: 8 } }
      const page = (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
      return page.items.map((item) => ({
        id: item.id,
        name: item.name,
        short_code: item.short_code,
        kind: 'course' as const,
        school,
        code: item.course_code,
        credits: item.credits ?? undefined,
      }))
    },
    () => [slug(), search()],
  )
}
