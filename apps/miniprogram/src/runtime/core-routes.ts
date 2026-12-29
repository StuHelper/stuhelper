import type { RouteMeta } from '@stuhelper/client-core'
export const routes = {
  portal: { title: 'nav.products', root: 'catalog', sensitive: true },
  campusDirectory: {
    title: 'nav.campusSections',
    root: 'catalog',
    member: true,
    requireSchool: true,
    sensitive: true,
    capability: 'catalog',
  },
  publicProfile: { title: 'profile.public', root: 'account' },
  oauthAuthorize: {
    title: 'openPlatform.authorize.title',
    root: 'account',
    member: true,
    sensitive: true,
    capability: 'open_platform',
  },
  compare: {
    requireSchool: true,
    title: 'compare.title',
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
    sensitive: true,
    title: 'openPlatform.authorizedApps.title',
    root: 'account',
    member: true,
    capability: 'open_platform',
  },
  feedback: { sensitive: true, title: 'feedback.title', root: 'account', member: true, capability: 'feedback' },
  developerApps: {
    sensitive: true,
    title: 'openPlatform.developers.title',
    root: 'account',
    member: true,
    capability: 'open_platform',
  },
  discover: { title: 'nav.home', menu: true, icon: 'house' },
  catalog: { title: 'nav.study', menu: true, icon: 'bookOpen' },
  feed: { title: 'community.square', menu: true, icon: 'messagesSquare' },
  me: { title: 'nav.me', menu: true, icon: 'userRound' },
  auth: { title: 'auth.login' },
  consent: { sensitive: true, consentExempt: true, title: 'consent.title', member: true },
  legalReading: { sensitive: true, consentExempt: true, title: 'legal.title', root: 'account', capability: 'legal' },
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
    sensitive: true,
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
  wikiEditor: {
    title: 'wiki.edit',
    root: 'wiki',
    member: true,
    sensitive: true,
    capability: 'wiki',
    requireSchool: true,
  },
  wikiHistory: {
    title: 'wiki.history',
    root: 'wiki',
    member: true,
    sensitive: true,
    capability: 'wiki',
    requireSchool: true,
  },
  wikiWorkspace: {
    title: 'wiki.mine',
    root: 'wiki',
    member: true,
    sensitive: true,
    capability: 'wiki',
    requireSchool: true,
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
    sensitive: true,
    requireSchool: true,
    title: 'resources.title',
    root: 'resources',
    member: true,
    capability: 'resources',
  },
  resource: {
    sensitive: true,
    title: 'search.kinds.resource',
    root: 'resources',
    member: true,
    capability: 'resources',
  },
  upload: {
    sensitive: true,
    creates: true,
    requireSchool: true,
    title: 'resources.new',
    root: 'resources',
    member: true,
    capability: 'resources',
  },
  post: { sensitive: true, title: 'search.kinds.post', root: 'community', member: true, capability: 'community' },
  publish: {
    sensitive: true,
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
  group: { sensitive: true, title: 'groups.title', root: 'community', member: true, capability: 'groups' },
  notifications: {
    sensitive: true,
    title: 'notifications.title',
    root: 'account',
    member: true,
    capability: 'notifications',
  },
  favorites: { sensitive: true, title: 'favorites.title', root: 'account', member: true, capability: 'favorites' },
  profile: { sensitive: true, title: 'profile.title', root: 'account', member: true },
  devices: { sensitive: true, title: 'devices.title', root: 'account', member: true },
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
