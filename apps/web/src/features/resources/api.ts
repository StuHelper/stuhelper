import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useScopedQuery } from '@stuhelper/vue-core'
import { useActiveSchool, type Schema } from '../academic/api'
import './resources.css'
export function useResourceOptions() {
  const route = useRoute()
  const active = useActiveSchool()
  const school = computed(() => String(route.query.school || active.school.value?.slug || ''))
  const { locale } = useI18n()
  const label = (names: Record<string, string>) =>
    names[locale.value] || names['en-US'] || names['zh-CN']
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
  const courses = useScopedQuery(
    'resource-courses',
    async (api) => {
      if (!school.value) return []
      const items: Schema['CoursesPage']['items'] = []
      let cursor: string | undefined
      do {
        const { data } = await api().GET('/api/v1/schools/{school}/courses', {
          params: { path: { school: school.value }, query: { cursor, limit: 50 } },
        })
        items.push(...data!.items)
        cursor = data!.next_cursor
      } while (cursor)
      return items
    },
    () => school.value,
  )
  function directories(course: string) {
    const rows = meta.data.value?.directories.filter((d) => d.course_id === course) ?? []
    const visit = (id: string | undefined, depth: number): { id: string; label: string }[] =>
      rows
        .filter((d) => d.parent_id === id)
        .flatMap((d) => [
          { id: d.id!, label: '　'.repeat(depth) + label(d.names) },
          ...visit(d.id, depth + 1),
        ])
    return visit(undefined, 0)
  }
  return {
    school,
    meta: meta.data,
    courses: courses.data,
    label,
    directories,
    error: computed(() => meta.error.value || courses.error.value),
  }
}
export function mine(code: () => string | undefined, offset: () => number = () => 0) {
  return useScopedQuery(
    'my-resources',
    async (api) =>
      (
        await api().GET('/api/v1/me/resources', {
          params: { query: { short_code: code(), offset: offset() } },
        })
      ).data ?? [],
    () => [code(), offset()],
  )
}
export function download(path: string) {
  const link = document.createElement('a')
  link.download = ''
  link.href = path
  if (link.origin === location.origin) link.click()
}
