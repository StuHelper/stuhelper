import { useRuntime, useScopedMutation, useScopedPages } from '@stuhelper/vue-core'
import type { components, paths } from '@stuhelper/client-core'

type Schema = components['schemas']
type Query = NonNullable<paths['/api/v1/admin/open-platform/apps']['get']['parameters']['query']>

export type AdminOAuthApp = Schema['OAuthApp']
export type AdminAppStateAction = Schema['AdminAppStateBody']['action']

export function useAdminOAuthApps(filters: () => Query) {
  return useScopedPages<Schema['OAuthAppPage']>({
    name: 'admin-openplatform-apps',
    args: filters,
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/admin/open-platform/apps', {
          params: { query: { ...filters(), cursor } },
        })
      ).data!,
  })
}

export function useUpdateAdminOAuthAppState() {
  const { client, sessionEpoch } = useRuntime()
  return useScopedMutation<
    { id: string; body: Schema['AdminAppStateBody'] },
    AdminOAuthApp
  >(async (http, { id, body }, key) => {
    const epoch = sessionEpoch.value
    const { data } = await http.api().POST('/api/v1/admin/open-platform/apps/{id}/state', {
      params: { path: { id }, header: { 'Idempotency-Key': key } },
      body,
    })
    await client.invalidateQueries({ queryKey: ['admin-openplatform-apps', epoch] })
    return data!
  })
}
