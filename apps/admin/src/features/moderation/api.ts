import { inject, type InjectionKey, type Component } from 'vue'
import type { HttpClient, components } from '@stuhelper/client-core'
import { useRuntime, useScopedPages, useScopedQuery } from '@stuhelper/vue-core'
import { covers } from '../../shared/scope'

export type Schema = components['schemas']
export interface AdminEntry {
  id: string
  school: string
  campus: string
  short_code: string
  revision: number
  title: string
  body: string
  kind: string
  state: string
  signed: boolean
  featured: boolean
  published_at?: string
}
type QueryApi = ReturnType<HttpClient['forQuery']>
export interface DirectModerationAdapter {
  module: string
  permission: string
  revealPermission: string
  reveal(entry: AdminEntry): string | undefined
  summary: Component
  kinds: string[]
  states: string[]
  actions(entry: AdminEntry): Decision['action'][]
  list(
    api: QueryApi,
    scope: ModerationScope,
    filters: ModerationFilter,
    cursor?: string,
  ): Promise<{ items: AdminEntry[]; next_cursor?: string }>
  detail(api: QueryApi, id: string): Promise<AdminEntry>
  history(api: QueryApi, id: string, before?: string): Promise<Schema['DecisionPage']>
  decide(
    http: HttpClient,
    id: string,
    body: Decision,
    key: string,
  ): Promise<Schema['DecisionReceipt']>
}
export const directModeration: InjectionKey<DirectModerationAdapter> = Symbol('directModeration')
export function useDirectModeration() {
  const adapter = inject(directModeration)
  if (!adapter) throw new Error('Missing direct moderation adapter')
  return adapter
}

export type Task = Schema['Task']
export type Decision = Schema['DecideInputBody']
export type ModerationScope = { school: string; allSchools?: boolean; campus?: string; module?: string; group_id?: string }
export type ModerationFilter = {
  thread?: { root_id: string; anonymous_seq: number }
  module: string
  group_id?: string
  state: string
  content_kind: string
  category: string
  q: string
}

export function isModerationScopeReady(mode: 'queue' | 'content', scope: ModerationScope) {
  return Boolean(scope.school || (mode === 'queue' && (scope.module || scope.allSchools)))
}

export function queryScope(scope: ModerationScope) {
  return {
    school: scope.school || undefined,
    campus: scope.campus || undefined,
    module: scope.module || undefined,
    group_id: scope.group_id || undefined,
  }
}

export function useModerationPages(
  mode: 'queue' | 'content',
  scope: () => ModerationScope,
  filters: () => ModerationFilter,
) {
  const adapter = useDirectModeration()
  return useScopedPages<{ items: (Task | AdminEntry)[]; next_cursor?: string }>({
    name: 'admin-moderation',
    enabled: () => isModerationScopeReady(mode, scope()),
    args: () => [mode, scope(), filters()],
    load: async (api, cursor) => {
      const { state, content_kind, category, q } = filters()
      const current = scope()
      if (mode === 'queue') {
        const { data } = await api().GET('/api/v1/admin/moderation/tasks', {
          params: {
            query: {
              ...queryScope(current),
              q: q || undefined,
              state: (state || undefined) as Task['state'] | undefined,
              content_kind: content_kind || undefined,
              category: category || undefined,
              after_id: cursor,
            },
          },
        })
        return { items: data!.items, next_cursor: data!.next_id ?? '' }
      }
      return adapter.list(api, current, filters(), cursor)
    },
  })
}

export function useQueueSummary(scope: () => ModerationScope) {
  return useScopedQuery(
    'admin-moderation-summary',
    async (api) => {
      const current = scope()
      if (!isModerationScopeReady('queue', current)) return null
      const { data } = await api().GET('/api/v1/admin/moderation/summary', {
        params: { query: queryScope(current) },
      })
      return data!
    },
    scope,
  )
}

export function useDecisionDetail(id: string, queue: boolean) {
  const { principal } = useRuntime()
  const adapter = useDirectModeration()
  return useScopedQuery(
    'admin-decision',
    async (api) => {
      const task = queue
        ? (
            await api().GET('/api/v1/admin/moderation/tasks/{id}', {
              params: { path: { id } },
            })
          ).data
        : undefined
      let entry: AdminEntry | undefined
      if (!task) entry = await adapter.detail(api, id)
      else if (task.module === adapter.module) {
        const scope = {
          school: task.school,
          campus: task.campus || '*',
          module: task.module,
          group_id: task.group_id,
        }
        if (
          principal.value?.is_super_admin ||
          principal.value?.grants.some(
            (g) => g.permission === adapter.permission && covers(g, scope),
          )
        )
          entry = await adapter.detail(api, task.target_id)
      }
      return { entry, task }
    },
    () => [queue, id],
  )
}

export function useDecisionHistory(id: string, revision: number, enabled: () => boolean) {
  const adapter = useDirectModeration()
  return useScopedPages({
    name: 'admin-decision-history',
    args: () => [id, revision],
    enabled,
    load: async (api, before_id) => {
      const data = await adapter.history(api, id, before_id)
      return { items: data.items, next_cursor: data.next_id ?? '' }
    },
  })
}

export async function decide(
  adapter: DirectModerationAdapter,
  http: HttpClient,
  id: string,
  queue: boolean,
  body: Decision,
  key: string,
) {
  const params = { path: { id }, header: { 'Idempotency-Key': key } }
  const api = http.api()
  return queue
    ? (await api.POST('/api/v1/admin/moderation/tasks/{id}/decisions', { params, body })).data!
    : adapter.decide(http, id, body, key)
}

export async function applyBatch(
  http: HttpClient,
  query: ModerationScope,
  body: Schema['BatchInputBody'],
  key: string,
) {
  return (
    (
      await http.api().POST('/api/v1/admin/moderation/tasks/batch', {
        params: { query: queryScope(query), header: { 'Idempotency-Key': key } },
        body,
      })
    ).data ?? []
  )
}
