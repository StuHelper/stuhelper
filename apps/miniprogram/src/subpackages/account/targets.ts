import {
  miniProgramExtensions,
  type Destination,
  type NotificationTarget,
} from '../../runtime/extensions'

export function notificationTarget(item: NotificationTarget): Destination | undefined {
  if (item.target_status === 'unavailable') return
  const mine = item.target_status === 'owner_only' ? '1' : '0'
  const { target_code: code, target_id: id } = item
  switch (item.target_kind) {
    case 'wiki_page': {
      const school = item.params?.school
      return item.target_status === 'accessible' && school &&
        /^[a-z0-9][a-z0-9-]{1,47}$/.test(school) && /^[1-9]\d{9}$/.test(code)
        ? { route: 'wikiPage', params: { school, code } }
        : undefined
    }
    case 'role_binding':
      return { route: 'me' }
    case 'account':
    case 'profile':
      return { route: 'profile' }
    case 'review':
    case 'review_reply':
      if (mine === '1') return id ? { route: 'review', params: { id, mine } } : { route: 'drafts' }
      return code ? { route: 'review', params: { code } } : undefined
    case 'resource':
      return code ? { route: 'resource', params: { code, mine } } : undefined
    case 'community_post':
    case 'community_comment':
      return code
        ? {
            route: 'post',
            params: { code, mine: item.target_kind === 'community_post' ? mine : '0' },
          }
        : undefined
    case 'group':
      return code ? { route: 'group', params: { code } } : undefined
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
