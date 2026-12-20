import { reviewPermissions } from '../academic/reviewPermissions'
import type { HttpClient, components } from '@stuhelper/client-core'
import { useRuntime, useScopedPages, useScopedQuery } from '@stuhelper/vue-core'
import { covers } from '../../shared/scope'

export type Schema = components['schemas']
export type AdminEntry = Schema['Review']
export type Task = Schema['Task']
export type Decision = Schema['DecideInputBody']
export type ModerationScope = { school: string; campus?: string; module?: string }
export type ModerationFilter = {
  module: string
  state: string
  content_kind: string
  category: string
  q: string
}

export function useModerationPages(
  mode: 'queue' | 'content',
  scope: () => ModerationScope,
  filters: () => ModerationFilter,
) {
  return useScopedPages<{ items: (Task | AdminEntry)[]; next_cursor: string }>({
    name: 'admin-moderation',
    enabled: () => !!scope().school,
    args: () => [mode, scope(), filters()],
    load: async (api, cursor) => {
      const { state, content_kind, category, q } = filters()
      const current = scope()
      if (mode === 'queue') {
        const { data } = await api().GET('/api/v1/admin/moderation/tasks', {
          params: {
            query: {
              ...current,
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
      return (
        await api().GET('/api/v1/admin/reviews', {
          params: {
            query: {
              school: current.school,
              campus: current.campus,
              q: q || undefined,
              state: (state || undefined) as AdminEntry['state'] | undefined,
              kind: (content_kind || undefined) as AdminEntry['kind'] | undefined,
              cursor,
            },
          },
        })
      ).data!
    },
  })
}

export function useQueueSummary(scope: () => ModerationScope) {
  return useScopedQuery(
    'admin-moderation-summary',
    async (api) =>
      (await api().GET('/api/v1/admin/moderation/summary', { params: { query: scope() } })).data!,
    scope,
  )
}

export function useDecisionDetail(id: string, queue: boolean) {
  const { principal } = useRuntime()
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
      if (!task) {
        entry = (
          await api().GET('/api/v1/admin/reviews/{id}', {
            params: { path: { id } },
          })
        ).data!
      } else if (task.module === 'reviews') {
        const scope = {
          school: task.school,
          campus: task.campus || '*',
          module: 'reviews',
          group_id: '*',
        }
        const canReadReview =
          principal.value?.is_super_admin ||
          principal.value?.grants.some(
            (g) => g.permission === reviewPermissions.moderate && covers(g, scope),
          )
        if (canReadReview) {
          entry = (
            await api().GET('/api/v1/admin/reviews/{id}', {
              params: { path: { id: task.target_id } },
            })
          ).data
        }
      }
      return { entry, task }
    },
    () => [queue, id],
  )
}

export function useDecisionHistory(id: string) {
  return useScopedPages({
    name: 'admin-decision-history',
    args: () => id,
    load: async (api, before_id) => {
      const { data } = await api().GET('/api/v1/admin/reviews/{id}/decisions', {
        params: { path: { id }, query: { before_id } },
      })
      return { items: data!.items, next_cursor: data!.next_id ?? '' }
    },
  })
}

export async function decide(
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
    : (await api.POST('/api/v1/admin/reviews/{id}/moderate', { params, body })).data!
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
        params: { query, header: { 'Idempotency-Key': key } },
        body,
      })
    ).data ?? []
  )
}

export async function revealAuthor(http: HttpClient, id: string, reason: string) {
  return (
    await http.api().POST('/api/v1/admin/reviews/{id}/author-reveal', {
      params: { path: { id } },
      body: { reason: reason.trim() || undefined },
    })
  ).data!
}
