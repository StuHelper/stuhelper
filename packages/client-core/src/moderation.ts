import type { components } from './generated/openapi.gen'
import type { HttpClient } from './http'

type Schema = components['schemas']
type Decision = Schema['DecideInputBody']
export type Action =
  | Decision['action']
  | Schema['CommunityModeration']['action']
  | Schema['AdminModerateBody']['action']
export type Target = {
  id: string
  school: string
  campus?: string
  state: string
  revision: number
  signed?: boolean
  anonymous?: boolean
  featured?: boolean
  kind?: string
  pinned?: boolean
  locked?: boolean
  post_id?: string
}
export type Module = 'reviews' | 'community' | 'resources' | 'groups'
export function allowsModeration(
  user: Schema['Principal'] | undefined,
  permission: string,
  scope: { school: string; campus?: string; module: string },
  groupId = '*',
) {
  return (
    !!user?.is_super_admin ||
    !!user?.grants.some(
      (g) =>
        g.permission === permission &&
        (g.school === '*' || g.school === scope.school) &&
        (g.campus === '*' || g.campus === (scope.campus || '*')) &&
        (g.module === '*' || g.module === scope.module) &&
        (g.group_id === '*' || g.group_id === groupId),
    )
  )
}
export function access(user: Schema['Principal'] | undefined, module: Module, target: Target) {
  const allows = (permission: string, groupId = '*') =>
    allowsModeration(
      user,
      permission,
      { school: target.school, campus: target.campus, module },
      groupId,
    )
  const anonymous =
    module === 'reviews' ? target.signed === false : module === 'community' && target.anonymous
  return {
    direct: allows(module + '.moderate', module === 'groups' ? target.id : '*'),
    decide: allows('moderation.decide'),
    reveal:
      anonymous && allows(module + '.author.read')
        ? '/api/v1/admin/' +
          (module === 'reviews'
            ? 'reviews'
            : target.post_id
              ? 'community/comments'
              : 'community/posts') +
          '/' +
          target.id +
          '/author-reveal'
        : undefined,
  }
}

export function directActions(module: Module, item: Target): Action[] {
  if (item.state === 'withdrawn' || item.state === 'deleted' || item.state === 'archived') return []
  if (item.state === 'removed') return ['restore']
  if (item.state === 'hidden') return ['restore', 'remove']
  if (item.state === 'published') {
    const actions: Action[] = ['hide', 'remove']
    if (module === 'reviews' && item.kind !== 'reply')
      actions.push(item.featured ? 'unfeature' : 'feature')
    if (module === 'community' && !item.post_id)
      actions.push(item.pinned ? 'unpin' : 'pin', item.locked ? 'unlock' : 'lock')
    if (module === 'groups') actions.push('archive')
    return actions
  }
  if (module === 'reviews') return ['approve', 'reject', 'remove']
  if (module === 'groups') return ['approve', 'remove']
  return ['remove']
}

export type Command = {
  id: string
  revision: number
  action: Action
  category?: string
  reason?: string
  task: boolean
}
export async function moderate(
  http: HttpClient,
  module: Module,
  target: Target,
  input: Command,
  key: string,
) {
  const api = http.api()
  const params = { path: { id: input.id }, header: { 'Idempotency-Key': key } }
  const common = { expected_revision: input.revision, reason: input.reason }
  const body = { ...common, category: input.category, action: input.action as Decision['action'] }
  if (input.task) await api.POST('/api/v1/admin/moderation/tasks/{id}/decisions', { params, body })
  else if (module === 'community')
    await api.POST(
      target.post_id
        ? '/api/v1/admin/community/comments/{id}/moderate'
        : '/api/v1/admin/community/posts/{id}/moderate',
      {
        params,
        body: { ...common, action: input.action as Schema['CommunityModeration']['action'] },
      },
    )
  else if (module === 'groups')
    await api.POST('/api/v1/admin/groups/{id}/moderate', {
      params,
      body: { ...body, action: input.action as Schema['AdminModerateBody']['action'] },
    })
  else
    await api.POST(
      module === 'reviews'
        ? '/api/v1/admin/reviews/{id}/moderate'
        : '/api/v1/admin/resources/{id}/moderate',
      { params, body },
    )
}
