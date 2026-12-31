import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useScopedQuery } from '@stuhelper/vue-core'
import { useActiveSchool, type Schema } from '../../shared/school'
import './resources.css'
export function useResourceOptions(course: () => string) {
  const route = useRoute()
  const active = useActiveSchool()
  const school = computed(() => String(route.query.school || active.school.value?.slug || ''))
  const { locale, t, te } = useI18n()
  const label = (names: Record<string, string>) =>
    names[locale.value] || names['en-US'] || names['zh-CN']
  const choiceLabel = (value: string) => {
    const key = 'resources.choiceValues.' + value
    return te(key) ? t(key) : value
  }
  const meta = useScopedQuery(
    'resource-meta',
    async (api) =>
      school.value
        ? (
            await api().GET('/api/v1/schools/{school}/resources/meta', {
              params: { path: { school: school.value } },
            })
          ).data
        : null,
    () => school.value,
  )
  const search = ref<string>()
  const selected = useScopedQuery(
    'resource-course',
    async (api) => {
      if (!school.value || !course()) return null
      const { data } = await api().GET('/api/v1/schools/{school}/courses', {
        params: { path: { school: school.value }, query: { id: course() } },
      })
      return data!.items[0] ?? null
    },
    () => [school.value, course()],
  )
  const courses = useScopedQuery(
    'resource-courses',
    async (api) => {
      if (!school.value || search.value === undefined) return []
      const { data } = await api().GET('/api/v1/schools/{school}/courses', {
        params: { path: { school: school.value }, query: { q: search.value, limit: 20 } },
      })
      return data!.items
    },
    () => [school.value, search.value],
  )
  const folders = useScopedQuery(
    'resource-directories',
    async (api) => {
      if (!school.value || !course()) return []
      const { data } = await api().GET('/api/v1/schools/{school}/resources/directories', {
        params: { path: { school: school.value }, query: { course_id: course() } },
      })
      return data ?? []
    },
    () => [school.value, course()],
  )
  const directories = computed(() => {
    const children = new Map<string, Schema['TaxonomyItem'][]>()
    for (const row of folders.data.value ?? []) {
      const parent = row.parent_id ?? ''
      if (!children.has(parent)) children.set(parent, [])
      children.get(parent)!.push(row)
    }
    const result: { id: string; label: string }[] = []
    function visit(id: string, depth: number) {
      for (const row of children.get(id) ?? []) {
        result.push({ id: row.id!, label: '　'.repeat(depth) + label(row.names) })
        visit(row.id!, depth + 1)
      }
    }
    visit('', 0)
    return result
  })
  return {
    school,
    schoolFailure: computed(() => [active.schools, active.profile].find((query) => query.error.value)),
    schoolPending: computed(() => active.schools.isPending.value || active.profile.isPending.value),
    meta: meta.data,
    search,
    courses: courses.data,
    selected: selected.data,
    label,
    choiceLabel,
    directories,
    error: computed(
      () => meta.error.value || selected.error.value || courses.error.value || folders.error.value,
    ),
    retry: () => {
      for (const query of [meta, selected, courses, folders])
        if (query.error.value) void query.refetch()
    },
  }
}
export function packageTooLarge(files: Pick<Schema['ResourceFile'], 'size_bytes'>[]) {
  return files.length > 50 || files.reduce((sum, file) => sum + file.size_bytes, 0) > 2 * 1024 ** 3
}

export function download(path: string) {
  const link = document.createElement('a')
  link.download = ''
  link.href = path
  if (link.origin === location.origin) link.click()
}
