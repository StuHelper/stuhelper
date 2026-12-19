import { computed } from 'vue'
import type { components } from '@stuhelper/client-core'
import { useRuntime, useSchoolScope, useScopedPages, useScopedQuery } from '@stuhelper/vue-core'
import { covers, schoolScope } from './scope'

export type Schema = components['schemas']
export type Entry = Schema['CourseItem'] | Schema['TeacherItem']
export type Kind = 'course' | 'teacher'
export type StructureKind = 'school' | 'campus' | 'department' | 'category' | 'nature'
export type StructureRow =
  Schema['School'] | Schema['Campus'] | Schema['Department'] | Schema['Taxonomy']
export const sections = {
  campus: 'campuses',
  department: 'departments',
  category: 'categories',
  nature: 'natures',
} as const
export function useCatalogAccess() {
  const { principal } = useRuntime()
  const school = useSchoolScope()
  function allows(permission: string, campus = '*') {
    const scope =
      permission === 'catalog.schools.manage'
        ? schoolScope()
        : { ...schoolScope(school.value), campus, module: 'catalog' }
    return (
      !!principal.value?.is_super_admin ||
      !!principal.value?.grants.some((g) => g.permission === permission && covers(g, scope))
    )
  }
  const manages = (campus?: string) => allows('catalog.manage', campus)
  return { school, allows, manages }
}

export function useAdminSchools() {
  const { principal } = useRuntime()
  const catalog = computed(
    () =>
      principal.value?.is_super_admin ||
      principal.value?.grants.some(
        (g) =>
          g.permission === 'catalog.read' &&
          (g.module === '*' || g.module === 'catalog') &&
          g.group_id === '*',
      ),
  )
  return useScopedQuery(
    'admin-schools',
    async (api) => {
      if (catalog.value) return (await api().GET('/api/v1/admin/schools')).data ?? []
      const active = (await api().GET('/api/v1/schools')).data ?? []
      return active.filter((s) =>
        principal.value?.grants.some((g) => g.school === '*' || g.school === s.slug),
      )
    },
    () => catalog.value,
  )
}
export function useStructure() {
  const school = useSchoolScope()
  return useScopedQuery('admin-structure', async (api) => {
    if (!school.value) return null
    return (
      await api().GET('/api/v1/admin/schools/{school}/structure', {
        params: { path: { school: school.value } },
      })
    ).data!
  })
}

export type Status = 'all' | 'active' | 'inactive' | 'merged'
export function useCatalogPages(options: {
  kind: () => Kind
  query: () => { campus?: string; q?: string; status: Status }
}) {
  const { school, allows } = useCatalogAccess()
  const pages = useScopedPages<Schema['CoursesPage'] | Schema['TeachersPage']>({
    name: 'admin-catalog',
    args: () => [options.kind(), options.query()],
    enabled: () => !!school.value && allows('catalog.read', options.query().campus),
    load: async (api, cursor) => {
      const params = { path: { school: school.value }, query: { ...options.query(), cursor } }
      if (options.kind() === 'course')
        return (await api().GET('/api/v1/admin/schools/{school}/courses', { params })).data!
      return (await api().GET('/api/v1/admin/schools/{school}/teachers', { params })).data!
    },
  })
  const rows = computed(() => pages.data.value?.pages.flatMap<Entry>((page) => page.items) ?? [])
  return { pages, rows }
}
