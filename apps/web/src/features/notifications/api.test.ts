import type { NotificationTarget } from '@stuhelper/client-core'
import { describe, expect, it } from 'vitest'
import { targetRoute, type Notification } from './api'

describe('notification targets', () => {
  const target = {
    target_code: '1234567890',
    target_id: '01999999-9999-7000-8000-000000000001',
  }
  const routes: [Notification['target_kind'], string, string][] = [
    ['review', '/reviews/1234567890', '/me/reviews/' + target.target_id],
    ['review_reply', '/reviews/1234567890', '/me/reviews/' + target.target_id],
    ['resource', '/resources/1234567890', '/me/resources'],
    ['community_post', '/community/posts/1234567890', '/me/posts'],
    [
      'community_comment',
      '/community/posts/1234567890#comments',
      '/community/posts/1234567890#comments',
    ],
    ['group', '/groups/1234567890', '/groups/1234567890'],
    ['role_binding', '/me', '/me'],
    ['account', '/me/account', '/me/account'],
  ]
  it.each(routes)('respects the current visibility of %s', (target_kind, link, own) => {
    const item = { ...target, target_kind }
    expect(targetRoute({ ...item, target_status: 'unavailable' })).toBeNull()
    expect(targetRoute({ ...item, target_status: 'accessible' })).toBe(link)
    expect(targetRoute({ ...item, target_status: 'owner_only' })).toBe(own)
    if (target_kind === 'community_comment' || target_kind === 'group')
      expect(targetRoute({ ...item, target_status: 'owner_only', target_code: '' })).toBeNull()
    if (target_kind !== 'role_binding' && target_kind !== 'account')
      expect(targetRoute({ ...item, target_status: 'accessible', target_code: '' })).toBeNull()
  })
  it('returns to the review list without a private entry id', () => {
    expect(
      targetRoute({
        target_kind: 'review_reply',
        target_status: 'owner_only',
        target_id: null,
        target_code: '',
      }),
    ).toBe('/me/reviews')
  })
})

it('only links a visible Wiki notification to its own school', () => {
  const item = { target_kind: 'wiki_page', target_code: '1234567890', target_status: 'accessible' as const,
    target_id: null, params: { school: 'east' } }
  expect(targetRoute(item)).toBe('/schools/east/wiki/p/1234567890')
  expect(targetRoute({ ...item, params: {} })).toBeNull()
  expect(targetRoute({ ...item, target_status: 'unavailable' })).toBeNull()
  expect(targetRoute({ ...item, params: { school: '../west' } })).toBeNull()
})

it('passes target context to extensions only after the core visibility check', () => {
  const notification = {
    target_kind: 'external_event',
    target_status: 'accessible' as const,
    target_id: 'example',
    target_code: '',
    params: { school: 'east' },
  }
  const extension = { id: 'events', notificationRoute: (n: NotificationTarget) =>
    '/events?school=' + n.params?.school }
  expect(targetRoute(notification)).toBeNull()
  expect(targetRoute(notification, [extension])).toBe('/events?school=east')
  expect(targetRoute({ ...notification, target_status: 'unavailable' }, [extension])).toBeNull()
  expect(targetRoute({ ...notification, target_kind: 'profile' }, [extension])).toBe('/me/profile')
})
