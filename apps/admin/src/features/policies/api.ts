import type { components } from '@stuhelper/client-core'
import { useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'

export type Policy = components['schemas']['Policy']
type Update = { key: string; body: components['schemas']['Change'] }

export function usePolicies() {
  const list = useScopedQuery(
    'policies',
    async (api) => (await api().GET('/api/v1/admin/policies')).data ?? [],
  )
  const save = useScopedMutation<Update>(async (http, { key, body }, id) => {
    await http.api().PUT('/api/v1/admin/policies/{key}', {
      params: { path: { key }, header: { 'Idempotency-Key': id } },
      body,
    })
  })
  return { list, save }
}
