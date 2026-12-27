import type { RouteMeta } from '@stuhelper/client-core'
export const routes = {
  compare: {
    requireSchool: true,
    title: 'mp.compare',
    root: 'catalog',
    member: true,
    capability: 'reviews',
  },
  recent: { title: 'compare.recentCourses', root: 'catalog', member: true, capability: 'catalog' },
  votes: { title: 'me.reviewVotes', root: 'catalog', member: true, capability: 'reviews' },
  homepage: {
    title: 'teacherHomepage.title',
    root: 'catalog',
    member: true,
    capability: 'catalog',
  },
  grants: {
    title: 'openPlatform.authorizedApps.title',
    root: 'account',
    member: true,
    capability: 'open_platform',
  },
  feedback: { title: 'feedback.title', root: 'account', member: true, capability: 'feedback' },
  developerApps: {
    title: 'openPlatform.developers.title',
    root: 'account',
    member: true,
    capability: 'open_platform',
  },
  discover: { title: 'nav.home', menu: true, icon: 'home' },
  catalog: { title: 'nav.study', menu: true, icon: 'book-open' },
  feed: { title: 'community.square', menu: true, icon: 'chat' },
  me: { title: 'nav.me', menu: true, icon: 'user' },
  auth: { title: 'auth.login' },
  consent: { title: 'consent.title', member: true },
  legalReading: { title: 'legal.title', root: 'account', capability: 'legal' },
  subject: {
    title: 'academic.subject.facts',
    root: 'catalog',
    member: true,
    capability: 'catalog',
  },
  search: { title: 'search.title', root: 'catalog', member: true, capability: 'search' },
  editor: {
    creates: true,
    requireSchool: true,
    title: 'compose.review',
    root: 'catalog',
    member: true,
    capability: 'reviews',
  },
  review: { title: 'browse.reviews', root: 'catalog', member: true, capability: 'reviews' },
  drafts: { title: 'me.reviews', root: 'catalog', member: true, capability: 'reviews' },
  schedule: {
    requireSchool: true,
    title: 'schedule.title',
    root: 'catalog',
    member: true,
    capability: 'catalog',
  },
  wiki: {
    title: 'wiki.title',
    root: 'wiki',
    member: true,
    requireSchool: true,
    capability: 'wiki',
    sensitive: true,
  },
  wikiPage: {
    title: 'search.kinds.wiki',
    root: 'wiki',
    path: '/subpackages/wiki/page',
    member: true,
    requireSchool: true,
    capability: 'wiki',
    sensitive: true,
  },
  resources: {
    requireSchool: true,
    title: 'resources.title',
    root: 'resources',
    member: true,
    capability: 'resources',
  },
  resource: {
    title: 'search.kinds.resource',
    root: 'resources',
    member: true,
    capability: 'resources',
  },
  upload: {
    creates: true,
    requireSchool: true,
    title: 'resources.new',
    root: 'resources',
    member: true,
    capability: 'resources',
  },
  post: { title: 'search.kinds.post', root: 'community', member: true, capability: 'community' },
  publish: {
    creates: true,
    requireSchool: true,
    title: 'community.new',
    root: 'community',
    member: true,
    capability: 'community',
  },
  groups: {
    requireSchool: true,
    title: 'groups.title',
    root: 'community',
    member: true,
    capability: 'groups',
  },
  group: { title: 'groups.title', root: 'community', member: true, capability: 'groups' },
  notifications: {
    title: 'notifications.title',
    root: 'account',
    member: true,
    capability: 'notifications',
  },
  favorites: { title: 'favorites.title', root: 'account', member: true, capability: 'favorites' },
  profile: { title: 'profile.title', root: 'account', member: true },
  devices: { title: 'devices.title', root: 'account', member: true },
  settings: { title: 'nav.settings', root: 'account' },
  triage: {
    title: 'me.workbench',
    root: 'moderation',
    member: true,
    capability: 'moderation',
    sensitive: true,
    permission: 'moderation.decide',
  },
  quick: {
    title: 'quick.title',
    root: 'moderation',
    member: true,
    sensitive: true,
    capability: 'moderation',
  },
} satisfies Record<string, RouteMeta>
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

export type Route = keyof typeof routes
export const corePath = (name: Route) => {
  const info: RouteMeta = routes[name]
  if (typeof info.path === 'string') return info.path
  return (info.root ? '/subpackages/' + info.root + '/' : '/pages/') + name
}

// The middle create action never participates in navigation or selection.
export type RootTab = {
  [K in Route]: (typeof routes)[K] extends { menu: true } ? K : never
}[Route]
export function isTab(route: string): route is RootTab {
  if (!Object.hasOwn(routes, route)) return false
  const info: RouteMeta = routes[route as Route]
  return info.menu === true
}
