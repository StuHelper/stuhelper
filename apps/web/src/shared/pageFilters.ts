import { computed, type WritableComputedRef } from 'vue'
import { useDebounceFn } from '@vueuse/core'
import { useRouteQuery } from '@vueuse/router'
import { useRoute, useRouter, type LocationQuery, type LocationQueryRaw, type RouteLocationRaw } from 'vue-router'

const maxLength = 2000

export type PageFilters = Record<string, string>

/** Canonical URL query key aliases so internal filter names map cleanly to Blueprint §4.3 URL keys. */
const globalKeyAliases: Record<string, string> = {
  department: 'dept',
  course_id: 'course',
}

function canonicalParam(key: string, aliases?: Partial<Record<string, string>>): string {
  return aliases?.[key] ?? globalKeyAliases[key] ?? key
}

function cleanValue(value: unknown): string {
  if (typeof value !== 'string') return ''
  return value.length <= maxLength ? value : ''
}

function normalizeQuery(
  entries: Record<string, string | undefined>,
  defaults?: Partial<Record<string, string>>,
  aliases?: Partial<Record<string, string>>,
): LocationQueryRaw {
  const mapped: Array<[string, string]> = []
  for (const [key, raw] of Object.entries(entries)) {
    const value = cleanValue(raw)
    const def = defaults?.[key] ?? ''
    if (!value || value === def) continue
    mapped.push([canonicalParam(key, aliases), value])
  }
  mapped.sort(([a], [b]) => a.localeCompare(b))
  const out: LocationQueryRaw = {}
  for (const [k, v] of mapped) out[k] = v
  return out
}

/**
 * Build a deep-linkable route location with normalized URL `?query` filters.
 * Never hides filter state inside `history.state`.
 */
export function withFilters(path: string, filters: Record<string, string | undefined>): RouteLocationRaw {
  const query = normalizeQuery(filters)
  return Object.keys(query).length ? { path, query } : { path }
}

/**
 * Reactive single-parameter URL `?query` binding powered by `@vueuse/router` (`useRouteQuery`).
 * Omits the parameter from the URL when set to empty string or `defaultValue`.
 */
export function useUrlParam(name: string, defaultValue = '', mode: 'replace' | 'push' = 'replace'): WritableComputedRef<string> {
  const raw = useRouteQuery<string | undefined>(name, undefined, { mode })
  return computed<string>({
    get: () => {
      const value = cleanValue(raw.value)
      return value || defaultValue
    },
    set: (next: string) => {
      const cleaned = cleanValue(next)
      raw.value = !cleaned || cleaned === defaultValue ? undefined : cleaned
    },
  })
}

export interface PageFilterOptions<K extends string> {
  /** Default values omitted from the URL `?query` when active. */
  defaults?: Partial<Record<K, string>>
  /** Optional mapping from internal key name to canonical URL query parameter name. */
  aliases?: Partial<Record<K, string>>
  /** Debounce duration in milliseconds for `replaceDebounced` (default 250ms). */
  debounceMs?: number
}

function readParam(query: LocationQuery, key: string, alias?: string): string {
  const primary = alias ? query[alias] : query[key]
  if (typeof primary === 'string') return cleanValue(primary)
  return ''
}

/**
 * Synchronize page list filters bidirectionally with canonical URL `?query` search parameters.
 * - Default and empty values are omitted from the URL, and query keys are sorted deterministically.
 * - `replace` updates the current history entry (tab/filter toggles); `replaceDebounced` debounces
 *   high-frequency text search (`250ms`) with `router.replace` so typing does not pollute Back history.
 * - `push` adds a history entry (directory drilldown).
 * - `#hash` is reserved exclusively for in-page anchors and is never used for filters.
 */
export function usePageFilters<K extends string>(keys: readonly K[], options: PageFilterOptions<K> = {}) {
  const route = useRoute()
  const router = useRouter()
  const path = route.path
  const defaults = options.defaults ?? ({} as Partial<Record<K, string>>)
  const aliases = options.aliases ?? ({} as Partial<Record<K, string>>)

  const paramNames = new Set<string>()
  for (const key of keys) {
    paramNames.add(key)
    const canonical = canonicalParam(key, aliases)
    paramNames.add(canonical)
  }

  let last = Object.fromEntries(keys.map((key) => [key, defaults[key] ?? ''])) as Record<K, string>

  const values = computed<Record<K, string>>(() => {
    // While leaving for another page, keep the last snapshot so a KeepAlive list does not reload.
    if (route.path === path) {
      const next = {} as Record<K, string>
      for (const key of keys) {
        const canonical = canonicalParam(key, aliases)
        const found = readParam(route.query, key, canonical)
        next[key] = found || (defaults[key] ?? '')
      }
      last = next
    }
    return last
  })

  const signature = computed(() => JSON.stringify(values.value))

  function buildNextQuery(changes: Partial<Record<K, string | undefined>>): LocationQueryRaw {
    const merged: Record<string, string | undefined> = { ...values.value }
    for (const [key, val] of Object.entries(changes) as Array<[K, string | undefined]>) {
      merged[key] = val ?? ''
    }
    const controlled = normalizeQuery(merged, defaults, aliases)
    // Preserve unrelated query parameters (e.g. ?lang=).
    const preserved: Array<[string, LocationQueryRaw[string]]> = []
    for (const [k, v] of Object.entries(route.query)) {
      if (!paramNames.has(k) && v !== undefined) preserved.push([k, v])
    }
    for (const [k, v] of Object.entries(controlled)) {
      preserved.push([k, v])
    }
    preserved.sort(([a], [b]) => a.localeCompare(b))
    const finalQuery: LocationQueryRaw = {}
    for (const [k, v] of preserved) finalQuery[k] = v
    return finalQuery
  }

  function replace(changes: Partial<Record<K, string | undefined>>) {
    if (router.currentRoute.value.path !== path) return
    const query = buildNextQuery(changes)
    void router.replace({ path, query, hash: route.hash })
  }

  const replaceDebounced = useDebounceFn((changes: Partial<Record<K, string | undefined>>) => {
    replace(changes)
  }, options.debounceMs ?? 250)

  function push(changes: Partial<Record<K, string | undefined>>) {
    if (router.currentRoute.value.path !== path) return
    const query = buildNextQuery(changes)
    void router.push({ path, query })
  }

  return { values, signature, replace, replaceDebounced, push }
}
