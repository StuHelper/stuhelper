import type { components } from '@stuhelper/client-core'
import { useRuntime, useScopedMutation, useScopedPages, useScopedQuery } from '@stuhelper/vue-core'

export type Schema = components['schemas']
export type MemberFeedbackTicket = Schema['MemberFeedbackTicket']
export type MemberFeedbackDetail = Schema['MemberFeedbackDetail']
export type FeedbackCategory = MemberFeedbackTicket['category']
export const feedbackCategories: FeedbackCategory[] = [
  'general',
  'bug',
  'suggestion',
  'appeal',
  'abuse',
  'other',
]

export function useMyFeedbackTickets() {
  return useScopedPages<Schema['MemberFeedbackPage']>({
    name: 'my-feedback-tickets',
    args: () => null,
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/me/feedback/tickets', {
          params: { query: { cursor, limit: 20 } },
        })
      ).data!,
  })
}

export function useMyFeedbackDetail(id: () => string) {
  return useScopedQuery(
    'my-feedback-detail',
    async (api) => {
      const target = id()
      if (!target) return null
      return (
        await api().GET('/api/v1/me/feedback/tickets/{id}', {
          params: { path: { id: target } },
        })
      ).data!
    },
    id,
  )
}

export function useCreateFeedbackTicket() {
  const { client, sessionEpoch } = useRuntime()
  return useScopedMutation<
    { category: FeedbackCategory; subject: string; body: string; media_asset_ids?: string[] },
    MemberFeedbackDetail
  >(async (http, body, key) => {
    const epoch = sessionEpoch.value
    const { data } = await http.api().POST('/api/v1/feedback/tickets', {
      params: { header: { 'Idempotency-Key': key } },
      body,
    })
    await client.invalidateQueries({ queryKey: ['my-feedback-tickets', epoch] })
    return data!
  })
}

export function useReplyMyFeedbackTicket() {
  const { client, sessionEpoch } = useRuntime()
  return useScopedMutation<{ id: string; body: string; media_asset_ids: string[] }, Schema['FeedbackMessage']>(
    async (http, input, key) => {
      const epoch = sessionEpoch.value
      const { data } = await http.api().POST('/api/v1/me/feedback/tickets/{id}/messages', {
        params: { path: { id: input.id }, header: { 'Idempotency-Key': key } },
        body: { body: input.body, media_asset_ids: input.media_asset_ids },
      })
      await Promise.all([
        client.invalidateQueries({ queryKey: ['my-feedback-detail', epoch] }),
        client.invalidateQueries({ queryKey: ['my-feedback-tickets', epoch] }),
      ])
      return data!
    },
  )
}
