import { HttpError, type components, type HttpClient, type ClientExtension, type NotificationTarget } from '@stuhelper/client-core'
import {
  type MutationInput,
  useRuntime,
  useScopedMutation,
  useScopedPages,
  useScopedQuery,
} from '@stuhelper/vue-core'

type Schema = components['schemas']
export type Notification = Schema['Notification']
type Summary = Schema['UnreadSummary']
type Filters = { box?: Notification['box']; unread_only: boolean }
export const boxes = ['all', 'interaction', 'review', 'verification', 'system'] as const

export function useUnreadCount({ poll = false } = {}) {
  // Only the shell polls. The inbox observes the same query, even when both are mounted.
  return useScopedQuery(
    'notifications-unread',
    async (api) => (await api().GET('/api/v1/notifications/unread-count')).data!,
    () => null,
    { staleTime: 60_000, refetchOnWindowFocus: true, refetchInterval: poll ? 60_000 : undefined },
  )
}

export function useNotifications(filters: () => Filters) {
  return useScopedPages<Schema['NotificationPage']>({
    name: 'notifications-list',
    args: filters,
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/notifications', {
          params: { query: { ...filters(), cursor, limit: 20 } },
        })
      ).data!,
  })
}

export function useNotificationPreferences() {
  return useScopedQuery(
    'notifications-preferences',
    async (api) => (await api().GET('/api/v1/notifications/preferences')).data!,
  )
}

function useSummaryMutation<T extends MutationInput>(
  write: (http: HttpClient, input: T, key: string) => Promise<Summary>,
) {
  const { client, sessionEpoch } = useRuntime()
  function onSuccess(summary: Summary, epoch: number) {
    if (epoch !== sessionEpoch.value) return
    // Counts belong to the account across schools and locales. Cancel earlier reads so a
    // pre-commit snapshot cannot overwrite this receipt, even after the view has unmounted.
    const unread = { queryKey: ['notifications-unread', epoch] }
    void client.cancelQueries(unread)
    client.setQueriesData(unread, summary)
    void client.invalidateQueries({ queryKey: ['notifications-list', epoch] })
  }
  return useScopedMutation<T, Summary>(async (http, input, key) => {
    const epoch = sessionEpoch.value
    try {
      const summary = await write(http, input, key)
      onSuccess(summary, epoch)
      return summary
    } catch (error) {
      if (epoch === sessionEpoch.value && error instanceof HttpError && error.status === 404) {
        // Expired or deleted elsewhere. Refresh both snapshots for this session.
        await Promise.all([
          client.invalidateQueries({ queryKey: ['notifications-list', epoch] }),
          client.invalidateQueries({ queryKey: ['notifications-unread', epoch] }),
        ])
      }
      throw error
    }
  })
}

export function useMarkRead() {
  return useSummaryMutation<string>(
    async (http, id, key) =>
      (
        await http.api().POST('/api/v1/notifications/{id}/read', {
          params: { path: { id }, header: { 'Idempotency-Key': key } },
        })
      ).data!,
  )
}

export function useMarkAllRead() {
  return useSummaryMutation<Schema['NotificationReadAllInputBody']>(
    async (http, body, key) =>
      (
        await http.api().POST('/api/v1/notifications/read-all', {
          params: { header: { 'Idempotency-Key': key } },
          body,
        })
      ).data!,
  )
}

export function useDeleteNotification() {
  return useSummaryMutation<string>(
    async (http, id, key) =>
      (
        await http.api().DELETE('/api/v1/notifications/{id}', {
          params: { path: { id }, header: { 'Idempotency-Key': key } },
        })
      ).data!,
  )
}

export function useUpdatePreferences() {
  const { client, sessionEpoch } = useRuntime()
  return useScopedMutation<
    Schema['NotificationPreferencesInputBody'],
    Schema['NotificationPreferences']
  >(async (http, body, key) => {
    const epoch = sessionEpoch.value
    const { data } = await http.api().PUT('/api/v1/notifications/preferences', {
      params: { header: { 'Idempotency-Key': key } },
      body,
    })
    if (epoch === sessionEpoch.value)
      client.setQueriesData({ queryKey: ['notifications-preferences', epoch] }, data!)
    return data!
  })
}

export function targetRoute(
  n: NotificationTarget,
  extensions: readonly ClientExtension[] = [],
) {
  if (n.target_status === 'unavailable') return null
  const owner = n.target_status === 'owner_only'
  const code = n.target_code
  switch (n.target_kind) {
    case 'wiki_page': {
      const school = n.params?.school
      return n.target_status === 'accessible' && school && /^[a-z0-9][a-z0-9-]{1,47}$/.test(school) && /^[1-9]\d{9}$/.test(code)
        ? '/schools/' + school + '/wiki/p/' + code : null
    }
    case 'role_binding':
      return '/me'
    case 'account':
      return '/me/account'
    case 'review':
    case 'review_reply':
      if (owner) return n.target_id ? '/me/reviews/' + n.target_id : '/me/reviews'
      return code ? '/reviews/' + code : null
    case 'resource':
      if (owner) return '/me/resources'
      return code ? '/resources/' + code : null
    case 'community_post':
      if (owner) return '/me/posts'
      return code ? '/community/posts/' + code : null
    case 'community_comment':
      return code ? '/community/posts/' + code + '#comments' : null
    case 'group':
      return code ? '/groups/' + code : null
    case 'oauth_app':
      return '/developers'
    case 'profile':
      return '/me/profile'
    case 'feedback_ticket':
      return '/me/feedback'
  }
  for (const extension of extensions) {
    const to = extension.notificationRoute?.(n)
    if (to) return to
  }
  return null
}
