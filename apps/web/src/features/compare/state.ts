import { computed, inject, provide, ref, watch, type InjectionKey } from 'vue'
import { useRuntime, useScopedMutation, useScopedQuery, writeStorage } from '@stuhelper/vue-core'

export interface CompareEntry {
  kind: 'course' | 'teacher'
  school: string
  short_code: string
  id: string
  name: string
}

const MAX_COMPARE = 4
const compareKey: InjectionKey<ReturnType<typeof createCompareStore>> = Symbol('web-compare')

export function provideCompare() {
  const { principal, sessionEpoch, school, activeSchool } = useRuntime()
  // Retire the former unowned cache without parsing or showing it.
  writeStorage('stuhelper.compare.v1', '[]')
  const store = createCompareStore(
    () => principal.value?.id,
    () => sessionEpoch.value,
    () => school.value || activeSchool.value,
  )
  provide(compareKey, store)
}

export function useCompareStore() {
  return inject(compareKey)!
}

export function createCompareStore(user: () => string | undefined, epoch: () => number, school = () => '') {
  const storageKey = 'stuhelper.compare.v2'
  const entries = ref<CompareEntry[]>([])
  const activeKind = ref<CompareEntry['kind']>('course')
  watch(
    [user, epoch],
    ([id], [previous]) => {
      if (!id && !previous) return
      let restored: CompareEntry[] = []
      try {
        const saved = JSON.parse(sessionStorage.getItem(storageKey) ?? 'null')
        if (!previous && id && saved?.owner === id && Array.isArray(saved.entries))
          restored = saved.entries
        else sessionStorage.removeItem(storageKey)
      } catch { /* Session storage can be unavailable. */ }
      entries.value = restored
      activeKind.value = restored[0]?.kind ?? 'course'
    },
    { immediate: true, flush: 'sync' },
  )
  watch(entries, (items) => {
    try {
      if (items.length) sessionStorage.setItem(storageKey, JSON.stringify({ owner: user(), entries: items }))
      else sessionStorage.removeItem(storageKey)
    } catch { /* Comparisons remain available in memory. */ }
  }, { flush: 'sync' })
  const canAdd = (kind: CompareEntry['kind']) => !!user() && byKind(kind).length < MAX_COMPARE
  const inSchool = (e: CompareEntry) => e.school === (school() || entries.value[0]?.school)
  const byKind = (kind: CompareEntry['kind']) => entries.value.filter((e) => inSchool(e) && e.kind === kind)
  // The tray follows the active kind (most recently added or selected tab). Tabs retain separate selections.
  const tray = computed(() => {
    const active = byKind(activeKind.value)
    if (active.length) return active
    return byKind(activeKind.value === 'course' ? 'teacher' : 'course')
  })

  function selectKind(kind: CompareEntry['kind']) {
    activeKind.value = kind
  }

  function has(kind: CompareEntry['kind'], shortCode: string) {
    return byKind(kind).some((e) => e.short_code === shortCode)
  }

  function toggle(item: CompareEntry) {
    if (has(item.kind, item.short_code)) {
      remove(item.kind, item.short_code)
      return false
    }
    const sameKind = byKind(item.kind)
    if (!canAdd(item.kind)) return false
    activeKind.value = item.kind
    entries.value = [...sameKind, item, ...entries.value.filter((e) => !sameKind.includes(e))]
    return true
  }

  function remove(kind: CompareEntry['kind'], shortCode: string) {
    entries.value = entries.value.filter(
      (e) => !(inSchool(e) && e.kind === kind && e.short_code === shortCode),
    )
  }

  function clear(kind: CompareEntry['kind']) {
    entries.value = entries.value.filter((e) => e.kind !== kind || !inSchool(e))
  }

  return { entries: tray, byKind, selectKind, has, canAdd, toggle, remove, clear, max: MAX_COMPARE }
}

export function useRecentCourses(school: () => string) {
  return useScopedQuery(
    'recent-courses',
    async (api) => {
      const slug = school()
      if (!slug) return []
      return (await api().GET('/api/v1/me/recent-courses', {
        params: { query: { school: slug, limit: 12 } },
      })).data!
    },
    school,
  )
}

export function useRecordCourseVisit() {
  const { client, sessionEpoch } = useRuntime()
  return useScopedMutation<{ school: string; short_code: string }>(async (http, input, key) => {
    const epoch = sessionEpoch.value
    await http.api().POST('/api/v1/schools/{school}/courses/{short_code}/visit', {
      params: { path: input, header: { 'Idempotency-Key': key } },
    })
    if (sessionEpoch.value === epoch) await client.invalidateQueries({ queryKey: ['recent-courses', epoch] })
  })
}
