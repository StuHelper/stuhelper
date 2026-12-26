import { expect, it } from 'vitest'
import { access, directActions } from './quick'

const target = { school: 'east', campus: 'main', id: 'group-a', state: 'published', revision: 1 }
const grant = {
  school: 'east',
  campus: 'main',
  module: 'groups',
  group_id: 'group-a',
  permission: 'groups.moderate',
}
const user = {
  username: 'm',
  display_name: 'User',
  is_super_admin: false,
  id: 'me',
  closure_effective_at: null,
  consent_required: false,
  grants: [grant],
  permissions: [grant.permission],
}
it('keeps group-only moderation grants out of the task queue', () => {
  const decide = { ...grant, permission: 'moderation.decide' }
  const moderator = {
    ...user,
    grants: [grant, decide],
    permissions: [grant.permission, decide.permission],
  }
  expect(access(moderator, 'groups', target)).toMatchObject({ direct: true, decide: false })
  decide.group_id = '*'
  expect(access(moderator, 'groups', target)).toMatchObject({ direct: true, decide: true })
})

it('checks every grant dimension independently and separates direct moderation, task decisions and reveal', () => {
  expect(access(user, 'groups', target)).toMatchObject({ direct: true, decide: false })
  for (const key of ['school', 'campus', 'module', 'group_id']) {
    const principal = { ...user, grants: [{ ...grant, [key]: 'other' }] }
    expect(access(principal, 'groups', target).direct).toBe(false)
  }
  const scoped = { ...grant, group_id: '*', module: 'community' }
  const post = { ...target, anonymous: true }
  const moderator = { ...user, grants: [{ ...scoped, permission: 'moderation.decide' }] }
  expect(access(moderator, 'community', post)).toEqual({
    direct: false,
    decide: true,
    reveal: undefined,
  })
  moderator.grants.push({ ...scoped, permission: 'community.author.read' })
  expect(access(moderator, 'community', { ...post, post_id: 'root' }).reveal).toContain(
    '/comments/',
  )
  expect(access(moderator, 'community', { ...post, anonymous: false }).reveal).toBeUndefined()
  expect(directActions('community', post)).toContain('pin')
  expect(directActions('community', { ...post, post_id: 'root' })).not.toContain('pin')
  expect(directActions('reviews', { ...target, featured: true })).toContain('unfeature')
  expect(directActions('reviews', { ...target, state: 'deleted' })).toEqual([])
  expect(directActions('resources', { ...target, state: 'hidden' })).toContain('restore')
})
