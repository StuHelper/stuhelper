import { computed, ref, shallowReactive, watch, type Ref } from 'vue'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import { useRuntime } from '@stuhelper/vue-core'

const prefix = 'stuhelper.directory.v1:'
const keys = ['q', 'campus', 'category', 'nature', 'department', 'teacher', 'sort', 'view'] as const
type Filters = Record<typeof keys[number], string>
const snapshots = shallowReactive(new Map<string, Filters>())
const transfers = new Map<string, Partial<Filters>>()
const revision = ref(0)

function normalize(input: Record<string, unknown>): Filters {
  const values = {} as Filters
  for (const key of keys) {
    const value = input[key] ?? (key === 'department' ? input.dept : undefined)
    values[key] = typeof value === 'string' && value.length <= 128 ? value : ''
  }
  for (const key of ['department', 'category', 'nature'] as const)
    if (!/^[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}$/i.test(values[key])) values[key] = ''
  if (!/^[1-9]\d{9}$/.test(values.teacher)) values.teacher = ''
  if (!/^[a-z0-9][a-z0-9-]{0,47}$/.test(values.campus)) values.campus = ''
  values.sort ||= 'name'
  return values
}
export function purgeDirectoryFilters() {
  transfers.clear()
  snapshots.clear()
  try {
    for (const key of Object.keys(sessionStorage)) if (key.startsWith(prefix)) sessionStorage.removeItem(key)
  } catch { /* Storage may be disabled. */ }
  revision.value++
}
export function useDirectorySession() {
  const { principal, sessionEpoch, denialEpoch } = useRuntime()
  watch([sessionEpoch, denialEpoch], purgeDirectoryFilters, { flush: 'sync' })
  watch(() => principal.value?.id, (id, old) => {
    if (old && old !== id) purgeDirectoryFilters()
  }, { flush: 'sync' })
}

// History contains only an opaque token. Query values never enter an href.
export function directoryLocation(path: string, filters: Record<string, string | undefined>): RouteLocationRaw {
  const token = crypto.randomUUID()
  if (transfers.size >= 512) transfers.delete(transfers.keys().next().value!)
  transfers.set(token, normalize(filters))
  return { path, query: { school: filters.school }, state: { directoryEntry: token } }
}

export function useCleanPageFilters(kind: 'course' | 'teacher', school: Ref<string | undefined>) {
  const route = useRoute()
  const router = useRouter()
  const { principal, sessionEpoch } = useRuntime()
  const path = '/' + kind + 's'
  const current = ref('')
  let pending: Filters | undefined
  function store(key: string, value: Filters) {
    snapshots.set(key, value)
    try { sessionStorage.setItem(key, JSON.stringify(value)) } catch { /* Keep memory copy. */ }
  }
  watch(revision, () => {
    pending = undefined
    current.value = ''
  }, { flush: 'sync' })
  watch([() => route.fullPath, school, () => principal.value?.id, sessionEpoch, revision], () => {
    if (!principal.value) {
      pending = undefined
      current.value = ''
    }
    if (route.path !== path) return
    const entry = history.state?.directoryEntry || crypto.randomUUID()
    if (!history.state?.directoryEntry) {
      try { history.replaceState({ ...history.state, directoryEntry: entry }, '') } catch { /* Keep memory copy. */ }
    }
    const query = { ...route.query }
    const incoming = { ...Object.fromEntries(new URLSearchParams(route.hash.slice(1))), ...query }
    if (keys.some((key) => key in incoming) || 'dept' in incoming) pending = normalize(incoming)
    for (const key of [...keys, 'dept']) delete query[key]
    if (route.hash || Object.keys(query).length !== Object.keys(route.query).length)
      void router.replace({ path, query, hash: '', state: { directoryEntry: entry } })
    if (!school.value || !principal.value) return
    const key = prefix + JSON.stringify([principal.value.id, school.value, kind, entry, sessionEpoch.value])
    current.value = key
    const handoff = transfers.get(entry)
    transfers.delete(entry)
    if (pending || handoff) store(key, pending ?? normalize(handoff!))
    else if (!snapshots.has(key)) {
      try {
        snapshots.set(key, normalize(JSON.parse(sessionStorage.getItem(key) ?? '{}')))
      } catch { snapshots.set(key, normalize({})) }
    }
    pending = undefined
  }, { immediate: true, flush: 'sync' })
  const values = computed(() => snapshots.get(current.value) ?? normalize({}))
  function replace(changes: Partial<Filters>) {
    if (route.path === path && current.value && principal.value)
      store(current.value, normalize({ ...values.value, ...changes }))
  }
  return { values, replace }
}
