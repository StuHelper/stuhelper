import { useInvalidateModeration } from '../../shared/moderationCache'
import { useScopedMutation, useScopedPages, useScopedQuery } from '@stuhelper/vue-core'
import type { components, paths } from '@stuhelper/client-core'

type Schema = components['schemas']
type Query = NonNullable<paths['/api/v1/admin/groups']['get']['parameters']['query']>

export type AdminGroup = Schema['Group']
export type GroupAction = Schema['AdminModerateBody']['action']

export function useAdminGroups(filters: () => Query) {
  return useScopedPages<Schema['GroupPage']>({
    name: 'admin-groups',
    args: filters,
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/admin/groups', {
          params: { query: { ...filters(), cursor } },
        })
      ).data!,
  })
}

export function useAdminGroupDetail(id: () => string) {
  return useScopedQuery(
    'admin-group-detail',
    async (api) => {
      if (!id()) return null
      return (
        await api().GET('/api/v1/admin/groups/{id}', {
          params: { path: { id: id() } },
        })
      ).data!
    },
    () => id() || null,
  )
}

export function useModerateGroup() {
  const invalidate = useInvalidateModeration()
  return useScopedMutation<{ id: string; body: Schema['AdminModerateBody'] }, Schema['GroupReceipt']>(
    async (http, { id, body }, key) => {
      const { data } = await http.api().POST('/api/v1/admin/groups/{id}/moderate', {
        params: { path: { id }, header: { 'Idempotency-Key': key } },
        body,
      })
      await invalidate()
      return data!
    },
  )
}
