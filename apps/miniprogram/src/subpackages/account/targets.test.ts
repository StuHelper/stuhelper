import { expect, it } from 'vitest'
import { notificationTarget } from './targets'
const base = { target_status: 'accessible' as const, target_code: '1023456789', target_id: 'id' }
it.each([
  ['role_binding', 'me'],
  ['profile', 'profile'],
  ['account', 'profile'],
  ['review', 'review'],
  ['review_reply', 'review'],
  ['community_post', 'post'],
  ['community_comment', 'post'],
  ['resource', 'resource'],
  ['group', 'group'],
  ['feedback_ticket', 'feedback'],
  ['oauth_app', 'developerApps'],
])('opens %s only when available', (target_kind, route) => {
  const target = { ...base, target_kind }
  expect(notificationTarget(target)?.route).toBe(route)
  expect(notificationTarget({ ...target, target_status: 'unavailable' })).toBeUndefined()
})
it('routes owner-only targets by their contract identifier', () => {
  const owner = { ...base, target_status: 'owner_only' as const }
  expect(notificationTarget({ ...owner, target_kind: 'review_reply' })).toEqual({
    route: 'review',
    params: { id: 'id', mine: '1' },
  })
  expect(notificationTarget({ ...owner, target_kind: 'resource' })).toEqual({
    route: 'resource',
    params: { code: base.target_code, mine: '1' },
  })
  expect(notificationTarget({ ...owner, target_kind: 'feedback_ticket' })).toEqual({
    route: 'feedback',
    params: { id: 'id' },
  })
  expect(notificationTarget({ ...owner, target_kind: 'unregistered' })).toBeUndefined()
})

it('opens Wiki notifications only in their validated source school', () => {
  const item = { ...base, target_kind: 'wiki_page', params: { school: 'east' } }
  expect(notificationTarget(item)).toEqual({
    route: 'wikiPage',
    params: { school: 'east', code: base.target_code },
  })
  expect(notificationTarget({ ...item, target_status: 'owner_only' })).toBeUndefined()
  expect(notificationTarget({ ...item, params: { school: '../west' } })).toBeUndefined()
  expect(notificationTarget({ ...item, target_code: '1' })).toBeUndefined()
})

it('does not convert a missing identifier or an external target into a navigation request', () => {
  for (const target_kind of [
    'community_post',
    'group',
    'resource',
    'review',
    'https://example.org',
  ]) {
    expect(
      notificationTarget({ ...base, target_kind, target_code: '', target_id: null }),
    ).toBeUndefined()
  }
})

it.each([
  'resource',
  'group',
  'community_post',
  'community_comment',
  'review',
  'review_reply',
  'teacher_homepage',
])('keeps the notification school without copying other params for %s', (target_kind) => {
  const dest = notificationTarget({
    ...base,
    target_kind,
    params: { school: 'west', role_code: 'unrelated' },
  })
  expect(dest?.params).toMatchObject({ school: 'west', code: base.target_code })
  expect(dest?.params).not.toHaveProperty('role_code')
})
