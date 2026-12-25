import type { RouteMeta } from '@stuhelper/client-core'
import { session } from './session'
import { t } from './i18n'

const routes = {
  discover: { title: 'nav.discover', menu: true, icon: 'home' },
  catalog: { title: 'catalog.directory', menu: true, icon: 'book', member: true },
  feed: { title: 'community.title', menu: true, icon: 'chat', member: true },
  me: { title: 'nav.me', menu: true, icon: 'user' },
  auth: { title: 'auth.login' },
  consent: { title: 'consent.title', member: true },
  subject: { title: 'academic.subject.facts', root: 'catalog', member: true },
  search: { title: 'search.title', root: 'catalog', member: true },
  editor: { title: 'academic.launcher.write', root: 'catalog', member: true },
  review: { title: 'browse.reviews', root: 'catalog', member: true },
  drafts: { title: 'me.reviews', root: 'catalog', member: true },
  schedule: { title: 'schedule.title', root: 'catalog', member: true, capability: 'catalog' },
  resources: { title: 'resources.title', root: 'resources', member: true },
  resource: { title: 'search.kinds.resource', root: 'resources', member: true },
  upload: { title: 'resources.new', root: 'resources', member: true },
  post: { title: 'search.kinds.post', root: 'community', member: true },
  publish: { title: 'community.new', root: 'community', member: true },
  groups: { title: 'groups.title', root: 'community', member: true },
  group: { title: 'groups.title', root: 'community', member: true },
  notifications: { title: 'notifications.title', root: 'account', member: true },
  favorites: { title: 'favorites.title', root: 'account', member: true },
  profile: { title: 'profile.title', root: 'account', member: true },
  devices: { title: 'devices.title', root: 'account', member: true },
  settings: { title: 'common.language', root: 'account' },
  triage: {
    title: 'capability.moderation',
    root: 'moderation',
    member: true,
    permission: 'moderation.decide',
  },
  quick: { title: 'quick.title', root: 'moderation', member: true },
} satisfies Record<string, RouteMeta>
export type Route = keyof typeof routes
export const meta = (route: Route): RouteMeta & { root?: string; icon?: string } => routes[route]
export function allowed(route: Route) {
  const { permission, member, capability } = meta(route)
  const p = session.principal
  return (
    (!member || !!p) &&
    (!capability || session.capabilities.includes(capability)) &&
    (!permission ||
      !!p?.is_super_admin ||
      !!p?.grants?.some((g) => g.permission === permission && g.group_id === '*'))
  )
}
export const menu = (names: Route[]) =>
  names
    .filter(allowed)
    .map((value) => ({ value, name: t(meta(value).title), icon: meta(value).icon }))
export const tabs = () =>
  (Object.keys(routes) as Route[])
    .filter((r) => meta(r).menu)
    .map((value) => ({ value, name: t(meta(value).title), icon: meta(value).icon }))

export function go(route: Route, params: Record<string, string> = {}, reset = false) {
  if (!Object.hasOwn(routes, route)) return
  const { root, menu, member } = meta(route)
  if (member && !session.principal) return go('auth')
  if (route !== 'consent' && session.principal?.consent_required) return go('consent', {}, true)
  if (!allowed(route)) return
  const path = (root ? '/subpackages/' + root + '/' : '/pages/') + route
  const query = new URLSearchParams({ ...params, school: params.school || session.school })
    .toString()
    .replace(/\+/g, '%20')
  if (menu) wx.switchTab({ url: path })
  else if (reset) wx.reLaunch({ url: path + '?' + query })
  else wx.navigateTo({ url: path + '?' + query })
}
export const targets = {
  course: 'subject',
  teacher: 'subject',
  post: 'post',
  resource: 'resource',
  review: 'review',
  group: 'group',
} as const
export function openTarget(kind: string, code: string, school = session.school) {
  const route = targets[kind as keyof typeof targets]
  if (route && code) go(route, { kind, code, school })
}
