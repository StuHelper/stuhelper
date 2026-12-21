import { useScopedInfiniteQuery, useScopedQuery } from '@stuhelper/vue-core'
import type { Schema } from '../../shared/school'
import { subjectPath } from '../academic/paths'
import { withFilters } from '../../shared/pageFilters'

export type SearchItem = Schema['SearchHit']
export type SearchKind = SearchItem['kind']
export function searchText(text: string) {
  let query = ''
  let count = 0
  for (const letter of text.trim()) {
    if (count++ >= 200) break
    query += letter
  }
  return query
}

export function targetRoute(hit: SearchItem) {
  if (hit.kind === 'school') return withFilters('/courses', { school: hit.school })
  if (hit.kind === 'post') return '/community/posts/' + hit.short_code
  if (hit.kind === 'resource') return '/resources/' + hit.short_code
  return subjectPath(hit.kind, hit.short_code!)
}

export function useSearch(
  filters: () => { q: string; kind?: SearchKind; school?: string; campus?: string },
) {
  return useScopedInfiniteQuery({
    name: 'search',
    args: filters,
    enabled: () => !!filters().q,
    load: async (api, cursor) =>
      (await api().GET('/api/v1/search', { params: { query: { ...filters(), cursor } } })).data!,
  })
}

export function usePalette(text: () => string) {
  return useScopedQuery(
    'search-palette',
    async (api) => {
      const q = text()
      if (!q) return []
      return (await api().GET('/api/v1/search', { params: { query: { q, limit: 8 } } })).data!.items
    },
    text,
  )
}
