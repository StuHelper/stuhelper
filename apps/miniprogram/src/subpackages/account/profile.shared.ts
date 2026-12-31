import { HttpError, type paths } from '@stuhelper/client-core'
import { api, origin } from '../../runtime/http'
import { slotEntries } from '../../runtime/routes'
import { session } from '../../runtime/session'
import { ui } from '../../runtime/i18n'

export const usernamePattern = /^[a-z][a-z0-9_]{2,31}$/
const endpoint = '/api/v1/users/{username}/avatar' satisfies keyof paths

// Only the generated public endpoint is relative. Never attach credentials to an external avatar.
export function avatarSource(username: string, url: string) {
  if (!url || !usernamePattern.test(username)) return ''
  if (url === endpoint.replace('{username}', username)) return origin + url
  return url.length <= 1024 && /^https:\/\/[^\s/@\\?#]+(?:[/?][^\s\\#]*)?$/.test(url) ? url : ''
}

export async function readPublicProfile(username: string, signal: AbortSignal) {
  if (!usernamePattern.test(username ?? '')) throw new HttpError(422, 'invalid')
  const { data } = await api().GET('/api/v1/users/{username}', {
    params: { path: { username } },
    signal,
  })
  signal.throwIfAborted()
  if (data?.username !== username || typeof data.display_name !== 'string')
    throw new HttpError(422, 'invalid')
  const name = data.display_name || username
  return {
    username,
    displayName: name,
    initial: Array.from(name)[0],
    avatar: avatarSource(username, data.avatar_url),
    bio: data.bio,
    school: session.schools.find((s) => s.slug === data.preferred_school)?.name || data.preferred_school,
    badge: data.show_badge && data.badge ? ui.msg['mp.badge.' + data.badge] || data.badge : '',
    department: data.show_department ? data.department || '' : '',
    grade: data.show_grade ? data.grade || '' : '',
    identity: session.principal?.username === username ? slotEntries('profile.identity') : [],
  }
}
