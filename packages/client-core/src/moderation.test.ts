import { expect, it } from 'vitest'
import { access, allowsModeration, queueGrant, wikiGroup } from './moderation'
const section_id = '00000000-1111-2222-3333-444444444444'
const grant = {
  permission: 'moderation.decide',
  school: 'east',
  campus: 'main',
  module: 'wiki',
  group_id: 'wiki.' + section_id,
}
const user = {
  id: 'actor',
  username: 'reviewer',
  display_name: '',
  is_super_admin: false,
  grants: [grant],
  permissions: [grant.permission],
  closure_effective_at: null,
  consent_required: false,
}
const target = {
  school: grant.school,
  campus: grant.campus,
  section_id,
  state: 'published',
  id: 'page',
  revision: 1,
}
it('requires one grant to match school, campus, module and Wiki section together', () => {
  expect(access(user, 'wiki', target)).toMatchObject({ decide: true, direct: false })
  expect(access(user, 'wiki', { ...target, section_id: undefined }).decide).toBe(false)
  expect(allowsModeration(user, grant.permission, grant, wikiGroup(section_id))).toBe(true)
  expect(allowsModeration(user, grant.permission, { ...target, module: 'wiki' })).toBe(true)
  for (const key of ['school', 'campus', 'module', 'group_id']) {
    const other = { ...grant, [key]: 'other' }
    expect(access({ ...user, grants: [other] }, 'wiki', target).decide).toBe(false)
  }
  expect(
    access(
      {
        ...user,
        grants: [
          { ...grant, campus: 'south' },
          { ...grant, group_id: section_id },
        ],
      },
      'wiki',
      target,
    ).decide,
  ).toBe(false)
  expect(queueGrant(grant)).toBe(true)
  expect(queueGrant({ ...grant, group_id: section_id })).toBe(false)
  expect(queueGrant({ ...grant, module: '*' })).toBe(false)
})
