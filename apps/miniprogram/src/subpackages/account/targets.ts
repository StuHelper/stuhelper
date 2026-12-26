import {
  miniProgramExtensions,
  type Destination,
  type NotificationTarget,
} from '../../runtime/extensions'

export function notificationTarget(item: NotificationTarget): Destination | undefined {
  if (item.target_status === 'unavailable') return
  const mine = item.target_status === 'owner_only' ? '1' : '0'
  const { target_code: code, target_id: id } = item
  const school: Record<string, string> = item.params?.school ? { school: item.params.school } : {}
  switch (item.target_kind) {
    case 'role_binding':
      return { route: 'me' }
    case 'account':
    case 'profile':
      return { route: 'profile' }
    case 'review':
    case 'review_reply':
      if (mine === '1')
        return id ? { route: 'review', params: { id, mine, ...school } } : { route: 'drafts' }
      return code ? { route: 'review', params: { code, ...school } } : undefined
    case 'resource':
      return code ? { route: 'resource', params: { code, mine, ...school } } : undefined
    case 'community_post':
    case 'community_comment':
      return code
        ? {
            route: 'post',
            params: { code, ...school, mine: item.target_kind === 'community_post' ? mine : '0' },
          }
        : undefined
    case 'group':
      return code ? { route: 'group', params: { code, ...school } } : undefined
    case 'feedback_ticket':
      return { route: 'feedback', params: id ? { id } : {} }
    case 'oauth_app':
      return { route: 'developerApps' }
    case 'teacher_homepage':
      return id
        ? { route: 'homepage', params: { id, school: item.params?.school || '' } }
        : undefined
  }
  for (const extension of miniProgramExtensions()) {
    const dest = extension.notificationTarget?.(item)
    if (dest) return dest
  }
}
