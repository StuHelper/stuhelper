import type { components } from '@stuhelper/client-core'
import { type JsonValue, useSchoolScope, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'

export type Policy = components['schemas']['Policy']
type Update = { key: string; body: components['schemas']['Change'] & { value: JsonValue } }

export function usePolicies(canReadGlobal: () => boolean = () => false) {
  const school = useSchoolScope()
  const list = useScopedQuery(
    'policies',
    async (api) =>
      (
        await api().GET('/api/v1/admin/policies', {
          params: { query: { school: school.value || undefined } },
        })
      ).data ?? [],
  )
  const globalDefaults = useScopedQuery(
    'admin-policy-defaults',
    async (api) => {
      if (!school.value || !canReadGlobal()) return []
      return (await api().GET('/api/v1/admin/policies')).data ?? []
    },
    () => [school.value, canReadGlobal()],
  )
  const save = useScopedMutation<Update>(async (http, { key, body }, id) => {
    await http.api().PUT('/api/v1/admin/policies/{key}', {
      params: { path: { key }, header: { 'Idempotency-Key': id } },
      body,
    })
  })
  return { list, save, globalDefaults }
}
