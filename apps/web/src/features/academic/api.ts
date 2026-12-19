import { computed, watch, type Ref } from 'vue'
import {
  readStorage,
  useScopedQuery,
  useSchoolScope,
  writeStorage,
  useScopedInfiniteQuery,
} from '@stuhelper/vue-core'
import type { components, paths } from '@stuhelper/client-core'
import { useProfile } from '../account/api'

export const dimensions = [
  'recommendation',
  'quality',
  'difficulty',
  'workload',
  'grading',
] as const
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
    const find = (slug?: string | null) =>
      options.find((s) => s.slug === slug?.trim().toLowerCase())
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
      return (
        await api().GET('/api/v1/schools/{school}', { params: { path: { school: slug.value } } })
      ).data!
    },
    () => slug.value,
  )
}

export function useDirectory(
  kind: Kind,
  slug: Ref<string | undefined>,
  filters: Ref<CourseFilter>,
) {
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
              sort: sort === 'recent' ? 'recent' : 'name',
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
  const course = computed(() =>
    data.value && 'course' in data.value ? data.value.course : undefined,
  )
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
