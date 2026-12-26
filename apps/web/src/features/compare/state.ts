import { computed, ref, watch } from 'vue'
import { readStorage, useScopedMutation, useScopedQuery, writeStorage } from '@stuhelper/vue-core'

export interface CompareEntry {
  kind: 'course' | 'teacher'
  school: string
  short_code: string
  id: string
  name: string
}

const STORAGE_KEY = 'stuhelper.compare.v1'
const MAX_COMPARE = 4

function loadInitial(): CompareEntry[] {
  try {
    const raw = readStorage(STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    const counts = { course: 0, teacher: 0 }
    return parsed.filter(
      (item): item is CompareEntry =>
        item &&
        (item.kind === 'course' || item.kind === 'teacher') &&
        typeof item.school === 'string' &&
        typeof item.short_code === 'string' &&
        typeof item.id === 'string' &&
        typeof item.name === 'string',
    ).filter((item) => ++counts[item.kind] <= MAX_COMPARE)
  } catch {
    return []
  }
}

const entries = ref<CompareEntry[]>(loadInitial())

watch(
  entries,
  (list) => {
    writeStorage(STORAGE_KEY, JSON.stringify(list))
  },
  { deep: true },
)

export function useCompareStore() {
  const byKind = (kind: CompareEntry['kind']) => entries.value.filter((e) => e.kind === kind)
  // The tray follows the most recently added kind. Tabs retain separate selections.
  const tray = computed(() => byKind(entries.value[0]?.kind ?? 'course'))

  function has(kind: CompareEntry['kind'], shortCode: string) {
    return entries.value.some((e) => e.kind === kind && e.short_code === shortCode)
  }

  function toggle(item: CompareEntry) {
    if (has(item.kind, item.short_code)) {
      entries.value = entries.value.filter(
        (e) => !(e.kind === item.kind && e.short_code === item.short_code),
      )
      return false
    }
    const sameKind = byKind(item.kind)
    if (sameKind.length >= MAX_COMPARE) return false
    entries.value = [...sameKind, item, ...entries.value.filter((e) => e.kind !== item.kind)]
    return true
  }

  function remove(kind: CompareEntry['kind'], shortCode: string) {
    entries.value = entries.value.filter(
      (e) => !(e.kind === kind && e.short_code === shortCode),
    )
  }

  function clear(kind: CompareEntry['kind']) {
    entries.value = entries.value.filter((e) => e.kind !== kind)
  }

  return { entries: tray, byKind, has, toggle, remove, clear, max: MAX_COMPARE }
}

export function useRecentCourses(school: () => string) {
  return useScopedQuery(
    'recent-courses',
    async (api) =>
      (
        await api().GET('/api/v1/me/recent-courses', {
          params: { query: { school: school() || undefined, limit: 12 } },
        })
      ).data!,
    school,
  )
}

export function useRecordCourseVisit() {
  return useScopedMutation<{ school: string; short_code: string }>(async (http, input, key) => {
    await http.api().POST('/api/v1/schools/{school}/courses/{short_code}/visit', {
      params: { path: input, header: { 'Idempotency-Key': key } },
    })
  })
}
