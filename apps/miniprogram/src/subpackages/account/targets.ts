import {
  miniProgramExtensions,
  type Destination,
  type NotificationTarget,
} from '../../runtime/extensions'

export function notificationTarget(item: NotificationTarget): Destination | undefined {
  if (item.target_status !== 'accessible' && item.target_status !== 'owner_only') return
  const mine = item.target_status === 'owner_only' ? '1' : '0'
  const { target_code: code, target_id: id } = item
  const slug = item.params?.school
  const school: Record<string, string> =
    slug && /^[a-z0-9][a-z0-9-]{1,47}$/.test(slug) ? { school: slug } : {}
  const scoped = !slug || !!school.school
  const validCode = scoped && typeof code === 'string' && /^[1-9]\d{9}$/.test(code)
  const validId = id && /^[a-zA-Z0-9_-]{1,80}$/.test(id)
  switch (item.target_kind) {
    case 'wiki_page':
    case 'teacher_homepage':
      return mine === '0' && validCode && school.school
        ? {
            route: item.target_kind === 'wiki_page' ? 'wikiPage' : 'subject',
            params: item.target_kind === 'wiki_page' ? { code, ...school } : { kind: 'teacher', code, ...school },
          }
        : undefined
    case 'role_binding':
      return { route: 'me' }
    case 'account':
      return { route: 'profile', params: { section: 'account' } }
    case 'profile':
      return { route: 'profile' }
    case 'review':
    case 'review_reply':
      if (!scoped) return
      if (mine === '1')
        return id && validId
          ? { route: 'review', params: { id, mine, ...school } }
          : { route: 'drafts' }
      return validCode ? { route: 'review', params: { code, ...school } } : undefined
    case 'resource':
      if (mine === '1' && !code && school.school)
        return { route: 'resources', params: { mine, ...school } }
      return validCode ? { route: 'resource', params: { code, mine, ...school } } : undefined
    case 'community_post':
      if (mine === '1' && !code && scoped) return { route: 'feed', params: { mine } }
      return validCode ? { route: 'post', params: { code, ...school, mine } } : undefined
    case 'community_comment':
      return validCode
        ? { route: 'post', params: { code, ...school, mine: '0', section: 'comments' } }
        : undefined
    case 'group':
      return validCode ? { route: 'group', params: { code, ...school } } : undefined
    case 'feedback_ticket':
      return { route: 'feedback', params: id && validId ? { id } : {} }
    case 'oauth_app':
      return { route: 'developerApps' }
  }
  for (const extension of miniProgramExtensions()) {
    const dest = extension.notificationTarget?.(item)
    if (dest) return dest
  }
}
