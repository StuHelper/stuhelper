import type { components, paths } from '@stuhelper/client-core'
import { useScopedPages, useScopedQuery, useRuntime } from '@stuhelper/vue-core'

type Schema = components['schemas']
export type WikiPage = Schema['AdminWikiPage']
export type Revision = Schema['WikiHistoryEntry']
export type Restricted = Schema['WikiRestrictedHistory']
export type Action = Schema['VisibilityInputBody']['action'] | 'history' | 'rollback' | 'protection'
type Path = paths['/api/v1/admin/schools/{school}/wiki/pages/{short_code}']['get']['parameters']['path']

export function useWikiSections(school: () => string) {
  return useScopedQuery(
    'wiki-filter-sections',
    async (api) => {
      if (!school()) return []
      const { data } = await api().GET('/api/v1/admin/schools/{school}/wiki/moderation/sections', {
        params: { path: { school: school() } },
      })
      return data!.items
    },
    school,
    { recoverAfterDenial: () => false },
  )
}

export function useWikiBrowse(school: () => string, query: () => string) {
  const tree = useScopedQuery(
    'admin-wiki-tree',
    async (api) => school() ? (await api().GET('/api/v1/schools/{school}/wiki/tree', {
      params: { path: { school: school() } },
    })).data! : null,
    school,
  )
  const search = useScopedPages<Schema['WikiSearchResults']>({
    name: 'admin-wiki-search',
    args: () => [school(), query()],
    enabled: () => !!school() && !!query(),
    load: async (api, cursor) => (await api().GET('/api/v1/schools/{school}/wiki/search', {
      params: { path: { school: school() }, query: { q: query(), cursor } },
    })).data!,
  })
  return { tree, search }
}

export function useWikiPage(path: () => Path | undefined) {
  return useScopedQuery(
    'admin-wiki-page',
    async (api) => {
      const target = path()
      if (!target) return null
      return (await api().GET('/api/v1/admin/schools/{school}/wiki/pages/{short_code}', {
        params: { path: target },
      })).data!
    },
    path,
  )
}

// Keep audit reasons and restricted Markdown out of query/mutation variables and caches.
export function useWikiActions() {
  const { http } = useRuntime()
  function request(path: Path) {
    return { path, header: { 'Idempotency-Key': crypto.randomUUID() } }
  }
  return {
    async read(path: Path, body: Schema['HistoryInputBody'], signal: AbortSignal) {
      const { data } = await http.api().POST('/api/v1/admin/schools/{school}/wiki/pages/{short_code}/history-access', {
        params: request(path), body, signal,
      })
      return data!
    },
    async rollback(path: Path, body: Schema['RollbackInputBody']) {
      return (await http.api().POST('/api/v1/admin/schools/{school}/wiki/pages/{short_code}/rollbacks', {
        params: request(path), body,
      })).data!
    },
    async protect(path: Path, body: Schema['ProtectionInputBody']) {
      await http.api().PUT('/api/v1/admin/schools/{school}/wiki/pages/{short_code}/protection', {
        params: request(path), body,
      })
    },
    async update(path: Path, body: Schema['VisibilityInputBody']) {
      await http.api().POST('/api/v1/admin/schools/{school}/wiki/pages/{short_code}/visibility', {
        params: request(path), body,
      })
    },
  }
}
