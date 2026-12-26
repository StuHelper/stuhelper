import type { components, paths } from '@stuhelper/client-core'
import { useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import type { Scope } from '../../shared/scope'

type Schema = components['schemas']
export type Role = Schema['RoleView']
export type AssignableRole = Schema['RolesRow']
export type Binding = Schema['BindingView']
type RoleEdit = { role: Role; reason?: string; deleting: boolean }

export function useRoles() {
  const list = useScopedQuery(
    'roles',
    async (api) => (await api().GET('/api/v1/admin/roles')).data ?? [],
  )
  const save = useScopedMutation<RoleEdit>(async (http, { role, reason, deleting }) => {
    const params = { path: { id: role.id } }
    const body = { reason, code: role.code, permissions: role.permissions ?? [] }
    if (deleting) await http.api().DELETE('/api/v1/admin/roles/{id}', { params, body: { reason } })
    else if (role.id) await http.api().PUT('/api/v1/admin/roles/{id}', { params, body })
    else await http.api().POST('/api/v1/admin/roles', { body })
    await list.refetch()
  })
  return { list, save }
}

export function useBindings(scope: () => Scope, manages: (scope: Scope) => boolean) {
  const list = useScopedQuery(
    'bindings',
    async (api) =>
      (await api().GET('/api/v1/admin/bindings', { params: { query: scope() } })).data ?? [],
    scope,
  )
  const assignable = useScopedQuery(
    'assignable-roles',
    async (api) => {
      if (!manages(scope())) return []
      return (
        (await api().GET('/api/v1/admin/assignable-roles', { params: { query: scope() } })).data ??
        []
      )
    },
    () => [scope(), manages(scope())],
  )
  const revoke = useScopedMutation<{ id: string; reason?: string }>(
    async (http, { id, reason }) => {
      await http
        .api()
        .DELETE('/api/v1/admin/bindings/{id}', { params: { path: { id } }, body: { reason } })
      await list.refetch()
    },
  )
  return { list, assignable, revoke }
}

export function useBind() {
  return useScopedMutation<Schema['BindingInputBody']>(async (http, body) => {
    await http.api().POST('/api/v1/admin/bindings', { body })
  })
}

type AuditQuery = NonNullable<paths['/api/v1/admin/audit-logs']['get']['parameters']['query']>
export function useAudit(query: () => AuditQuery) {
  return useScopedQuery(
    'audit',
    async (api) =>
      (await api().GET('/api/v1/admin/audit-logs', { params: { query: query() } })).data!,
    query,
  )
}
