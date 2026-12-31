import { computed } from 'vue'
import type { HttpClient, components } from '@stuhelper/client-core'
import { useRuntime, useSchoolScope, useScopedPages, useScopedQuery } from '@stuhelper/vue-core'
import { covers, schoolScope } from '../../shared/scope'

export type Schema = components['schemas']
export type Entry = Schema['CourseItem'] | Schema['TeacherItem']
export type Kind = 'course' | 'teacher'
export type StructureKind = 'school' | 'campus' | 'department' | 'category' | 'nature' | 'term'
export type StructureRow =
  Schema['School'] | Schema['Campus'] | Schema['Department'] | Schema['Taxonomy'] | Schema['Term']
export const sections = {
  campus: 'campuses',
  department: 'departments',
  category: 'categories',
  nature: 'natures',
  term: 'terms',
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

export function useAdminTerms() {
  const { school, allows } = useCatalogAccess()
  return useScopedQuery('admin-terms', async (api) => {
    if (!school.value || !allows('catalog.read')) return []
    return (
      (
        await api().GET('/api/v1/admin/schools/{school}/terms', {
          params: { path: { school: school.value } },
        })
      ).data ?? []
    )
  })
}

export type Status = 'all' | 'active' | 'inactive' | 'merged'
export function useCatalogPages(options: {
  kind: () => Kind
  reviewSchool?: () => string | undefined
  query: () => { campus?: string; department_id?: string; q?: string; status: Status }
}) {
  const { school, allows } = useCatalogAccess()
  const pages = useScopedPages<Schema['CoursesPage'] | Schema['TeachersPage']>({
    name: 'admin-catalog',
    args: () => [options.kind(), options.query(), options.reviewSchool?.()],
    enabled: () => !!options.reviewSchool?.() || (!!school.value && allows('catalog.read', options.query().campus)),
    load: async (api, cursor) => {
      const reviewSchool = options.reviewSchool?.()
      if (reviewSchool && (school.value !== reviewSchool || !allows('catalog.read', options.query().campus))) {
        const { campus, q, department_id } = options.query()
        const params = { path: { school: reviewSchool }, query: { campus, q, department_id, cursor } }
        return options.kind() === 'course'
          ? (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
          : (await api().GET('/api/v1/schools/{school}/teachers', { params })).data!
      }
      const params = { path: { school: school.value }, query: { ...options.query(), cursor } }
      if (options.kind() === 'course')
        return (await api().GET('/api/v1/admin/schools/{school}/courses', { params })).data!
      return (await api().GET('/api/v1/admin/schools/{school}/teachers', { params })).data!
    },
  })
  const rows = computed(() => pages.data.value?.pages.flatMap<Entry>((page) => page.items) ?? [])
  return { pages, rows }
}

export interface EntryDraft {
  name: string
  aliases: string[]
  campus: string | undefined
  department: string | undefined
  category: string | undefined
  nature: string | undefined
  description: string
  code: string
  englishName: string
  credits: number | null | undefined
  hours: number | null | undefined
  teachers: string[]
  former_codes: string[]
  former_names: string[]
  title: string
  avatar: string
  homepage: string
  reason: string
}

export async function saveEntry(
  http: HttpClient,
  kind: Kind,
  school: string,
  entry: Entry | undefined,
  draft: EntryDraft,
  unknown: boolean,
  key: string,
) {
  const api = http.api()
  const header = { 'Idempotency-Key': key }
  const common = {
    name: draft.name.trim(),
    aliases: draft.aliases,
    campus_id: draft.campus ?? null,
    department_id: draft.department ?? null,
    reason: draft.reason.trim() || undefined,
  }
  if (kind === 'course') {
    const body = {
      ...common,
      description: draft.description,
      english_name: draft.englishName,
      course_code: draft.code,
      credits: unknown ? null : (draft.credits ?? null),
      hours: draft.hours ?? null,
      teacher_ids: draft.teachers,
      category_id: draft.category ?? null,
      nature_id: draft.nature ?? null,
      former_codes: draft.former_codes,
      former_names: draft.former_names,
    }
    if (entry)
      await api.PATCH('/api/v1/admin/schools/{school}/courses/{id}', {
        params: { path: { school, id: entry.id } },
        body: { ...body, revision: entry.revision },
      })
    else
      await api.POST('/api/v1/admin/schools/{school}/courses', {
        params: { path: { school }, header },
        body: { ...body, status: 'active' },
      })
  } else {
    const body = {
      ...common,
      bio: draft.description,
      title: draft.title,
      avatar_url: draft.avatar,
      homepage_url: draft.homepage,
    }
    if (entry)
      await api.PATCH('/api/v1/admin/schools/{school}/teachers/{id}', {
        params: { path: { school, id: entry.id } },
        body: { ...body, revision: entry.revision },
      })
    else
      await api.POST('/api/v1/admin/schools/{school}/teachers', {
        params: { path: { school }, header },
        body: { ...body, status: 'active' },
      })
  }
}

export interface StructureDraft {
  name: string
  slug: string
  code: string
  shortName: string
  englishName: string
  description: string
  starts_on: string
  ends_on: string
  order: number
  status: 'active' | 'inactive'
  reason: string
}

export async function saveStructure(
  http: HttpClient,
  kind: StructureKind,
  school: string,
  row: StructureRow | undefined,
  form: StructureDraft,
  key: string,
) {
  const api = http.api()
  const header = { 'Idempotency-Key': key }
  const params = { path: { school }, header }
  const common = {
    name: form.name.trim(),
    reason: form.reason.trim() || undefined,
    status: form.status,
  }
  const slug = form.slug.trim()
  if (kind === 'school') {
    const body = {
      ...common,
      code: form.code,
      short_name: form.shortName,
      english_name: form.englishName,
      description: form.description,
    }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}', {
        params: { path: { school: slug } },
        body: { ...body, revision: row.revision },
      })
    else await api.POST('/api/v1/admin/schools', { params: { header }, body: { ...body, slug } })
  } else if (kind === 'campus') {
    const body = { ...common, short_name: form.shortName }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}/campuses/{campus}', {
        params: { path: { school, campus: slug } },
        body: { ...body, revision: row.revision },
      })
    else
      await api.POST('/api/v1/admin/schools/{school}/campuses', { params, body: { ...body, slug } })
  } else if (kind === 'term') {
    const body = {
      ...common,
      code: form.code.trim(),
      starts_on: form.starts_on,
      ends_on: form.ends_on,
    }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}/terms/{id}', {
        params: { path: { school, id: row.id } },
        body: { ...body, expected_revision: row.revision },
      })
    else await api.POST('/api/v1/admin/schools/{school}/terms', { params, body })
  } else if (kind === 'department') {
    const body = { ...common, code: form.code }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}/departments/{id}', {
        params: { path: { school, id: row.id } },
        body: { ...body, revision: row.revision },
      })
    else await api.POST('/api/v1/admin/schools/{school}/departments', { params, body })
  } else {
    const body = { ...common, sort_order: form.order ?? 0 }
    if (row)
      await api.PATCH('/api/v1/admin/schools/{school}/taxonomies/{kind}/{id}', {
        params: { path: { school, kind, id: row.id } },
        body: { ...body, revision: row.revision },
      })
    else
      await api.POST('/api/v1/admin/schools/{school}/taxonomies', {
        params,
        body: { ...body, kind },
      })
  }
}

export async function updateLifecycle(
  http: HttpClient,
  school: string,
  kind: Kind,
  entry: Entry,
  target: Entry | undefined,
  note: string | undefined,
  key: string,
) {
  const status = entry.status === 'active' ? 'inactive' : 'active'
  const api = http.api()
  const path = { school, id: entry.id }
  if (target) {
    const params = { path, header: { 'Idempotency-Key': key } }
    const body = {
      reason: note,
      source_revision: entry.revision,
      target_revision: target.revision,
      target_id: target.id,
    }
    if (kind === 'course')
      await api.POST('/api/v1/admin/schools/{school}/courses/{id}/merge', { params, body })
    else await api.POST('/api/v1/admin/schools/{school}/teachers/{id}/merge', { params, body })
  } else {
    const body = { reason: note, revision: entry.revision, status } as const
    if (kind === 'course')
      await api.PATCH('/api/v1/admin/schools/{school}/courses/{id}', { params: { path }, body })
    else await api.PATCH('/api/v1/admin/schools/{school}/teachers/{id}', { params: { path }, body })
  }
}
