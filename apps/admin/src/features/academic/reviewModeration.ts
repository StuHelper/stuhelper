import { defineAsyncComponent } from 'vue'
import type { components } from '@stuhelper/client-core'
import type { DirectModerationAdapter, Decision } from '../moderation/api'

type Review = components['schemas']['Review']
export const reviewModeration: DirectModerationAdapter = {
  module: 'reviews',
  permission: 'reviews.moderate',
  revealPermission: 'reviews.author.read',
  reveal: (entry) =>
    entry.signed ? undefined : '/api/v1/admin/reviews/' + entry.id + '/author-reveal',
  summary: defineAsyncComponent(() => import('./ReviewDecisionSummary.vue')),
  kinds: ['course', 'mentor', 'reply'],
  states: ['pending', 'published', 'flagged', 'hidden', 'removed', 'withdrawn', 'deleted'],
  actions(current) {
    if (current.state === 'withdrawn' || current.state === 'deleted') return []
    const values: Decision['action'][] = []
    if (current.state === 'pending' || current.state === 'flagged') values.push('approve', 'reject')
    if (current.state === 'published') {
      values.push('hide')
      if (current.kind !== 'reply') values.push(current.featured ? 'unfeature' : 'feature')
    }
    if (current.state === 'hidden' || current.state === 'removed') values.push('restore')
    if (current.state !== 'removed') values.push('remove')
    return values
  },
  async list(api, { school, campus }, { q, state, content_kind, thread }, cursor) {
    return (
      await api().GET('/api/v1/admin/reviews', {
        params: {
          query: {
            school,
            campus,
            ...thread,
            q: q || undefined,
            state: (state || undefined) as Review['state'] | undefined,
            kind: (content_kind || undefined) as Review['kind'] | undefined,
            cursor,
          },
        },
      })
    ).data!
  },
  async detail(api, id) {
    return (await api().GET('/api/v1/admin/reviews/{id}', { params: { path: { id } } })).data!
  },
  async history(api, id, before_id) {
    return (
      await api().GET('/api/v1/admin/reviews/{id}/decisions', {
        params: { path: { id }, query: { before_id } },
      })
    ).data!
  },
  async decide(http, id, body, key) {
    return (
      await http.api().POST('/api/v1/admin/reviews/{id}/moderate', {
        params: { path: { id }, header: { 'Idempotency-Key': key } },
        body,
      })
    ).data!
  },
}
