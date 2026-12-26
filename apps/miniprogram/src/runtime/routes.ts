import { queueGrant, type RouteMeta } from '@stuhelper/client-core'
import { session } from './session'
import { t } from './i18n'
import {
  extensionRouteMeta,
  extensionTargetRoute,
  normalizeMiniProgramRoutePath,
} from './extensions'

const routes = {
  compare: { title: 'compare.title', root: 'catalog', member: true },
  recent: { title: 'compare.recentCourses', root: 'catalog', member: true },
  votes: { title: 'me.reviewVotes', root: 'catalog', member: true },
  homepage: { title: 'teacherHomepage.title', root: 'catalog', member: true },
  grants: { title: 'openPlatform.authorizedApps.title', root: 'account', member: true },
  feedback: { title: 'feedback.title', root: 'account', member: true },
  developerApps: { title: 'openPlatform.developers.title', root: 'account', member: true },
  discover: { title: 'nav.discover', menu: true, icon: 'home' },
  catalog: { title: 'catalog.directory', menu: true, icon: 'book', member: true },
  feed: { title: 'community.title', menu: true, icon: 'chat', member: true },
  me: { title: 'nav.me', menu: true, icon: 'user' },
  auth: { title: 'auth.login' },
  consent: { title: 'consent.title', member: true },
  legalReading: { title: 'legal.title', root: 'account', member: true },
  subject: { title: 'academic.subject.facts', root: 'catalog', member: true },
  search: { title: 'search.title', root: 'catalog', member: true },
  editor: { title: 'academic.launcher.write', root: 'catalog', member: true },
  review: { title: 'browse.reviews', root: 'catalog', member: true },
  drafts: { title: 'me.reviews', root: 'catalog', member: true },
  schedule: { title: 'schedule.title', root: 'catalog', member: true, capability: 'catalog' },
  resources: { title: 'resources.title', root: 'resources', member: true },
  resource: { title: 'search.kinds.resource', root: 'resources', member: true },
  upload: { title: 'resources.new', root: 'resources', member: true },
  wiki: { title: 'wiki.title', root: 'wiki', member: true, capability: 'wiki', sensitive: true },
  wikiPage: {
    title: 'search.kinds.wiki',
    root: 'wiki',
    path: '/subpackages/wiki/page',
    member: true,
    capability: 'wiki',
    sensitive: true,
  },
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
export type AnyRoute = Route | (string & {})
export interface ResolvedRouteMeta {
  title: string
  menu?: boolean
  member?: boolean
  permission?: string
  capability?: string
  root?: string
  icon?: string
  path?: string
  sensitive?: boolean
}
export function meta(route: Route): ResolvedRouteMeta
export function meta(route: string): ResolvedRouteMeta | undefined
export function meta(route: string): ResolvedRouteMeta | undefined {
  if (Object.hasOwn(routes, route)) return routes[route as Route]
  return extensionRouteMeta(route)
}
export function allowed(route: string) {
  const info = meta(route)
  if (!info) return false
  const { permission, member, capability } = info
  const p = session.principal
  return (
    (!member || !!p) &&
    (!capability || session.capabilities.includes(capability)) &&
    (!permission ||
      !!p?.is_super_admin ||
      !!p?.grants?.some((g) => g.permission === permission && (g.group_id === '*' || queueGrant(g))))
  )
}
export const menu = (names: AnyRoute[]) =>
  names.filter(allowed).map((value) => {
    const info = meta(value)!
    return { value, name: t(info.title), icon: info.icon }
  })
export const tabs = () =>
  (Object.keys(routes) as Route[])
    .filter((r) => meta(r).menu)
    .map((value) => ({ value, name: t(meta(value).title), icon: meta(value).icon }))

export function go(route: AnyRoute, params: Record<string, string> = {}, reset = false) {
  const info = meta(route)
  if (!info) return
  const { root, menu, member } = info
  if (member && !session.principal) return go('auth')
  if (route !== 'consent' && route !== 'legalReading' && session.principal?.consent_required)
    return go('consent', {}, true)
  if (!allowed(route)) return
  const isCore = Object.hasOwn(routes, route)
  const rawPath = info.path ?? (root ? '/subpackages/' + root + '/' : '/pages/') + route
  const path = normalizeMiniProgramRoutePath(rawPath)
  if (!path) return
  const query = new URLSearchParams({ ...params, school: params.school || session.school })
    .toString()
    .replace(/\+/g, '%20')
  if (isCore && menu) wx.switchTab({ url: path })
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
  wiki: 'wikiPage',
  wiki_page: 'wikiPage',
} as const
export function openTarget(kind: string, code: string, school = session.school, id = '') {
  if ((kind === 'wiki' || kind === 'wiki_page') && (!school || !/^[1-9]\d{9}$/.test(code))) return
  const route =
    (Object.hasOwn(targets, kind) ? targets[kind as keyof typeof targets] : undefined) ??
    extensionTargetRoute(kind)
  if (!route) return
  const target = Object.hasOwn(targets, kind) ? code : id || code
  if (target) go(route, { kind, code: target, school })
}
