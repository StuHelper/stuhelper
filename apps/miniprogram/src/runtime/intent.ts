import { routes, targets } from './core-routes'
import { extensionRouteMeta, extensionTargetRoute } from './extensions'

export interface PendingIntent {
  route: string
  params: Record<string, string>
  tab: string
  section: string
  school: string
  attempt: number
}

// Keep only route-specific fields in memory. OAuth state is opaque, including whitespace.
export const oauthFields = [
  'client_id', 'redirect_uri', 'scope', 'response_type', 'state', 'code_challenge', 'code_challenge_method',
]
const fields: Record<string, string[]> = {
  subject: ['kind'],
  wikiPage: ['anchor'],
  wikiEditor: ['proposal'],
  wikiHistory: ['revision'],
  publicProfile: ['username'],
  review: ['id', 'mine'],
  post: ['mine'],
  resource: ['mine'],
  resources: ['id', 'mine'],
  editor: ['id', 'kind', 'draft', 'review', 'mode'],
  publish: ['mine', 'campus', 'zone', 'channel', 'linked_kind', 'linked_id'],
  upload: ['id', 'directory'],
  compare: ['id', 'kind'],
  homepage: ['id'],
  favorites: ['kind', 'target_id'],
  feedback: ['id', 'category', 'wikiSchool', 'wikiCode', 'wikiVersion'],
  schedule: ['term_id'],
  oauthAuthorize: oauthFields,
  legalReading: ['slug', 'version', 'digest'],
  feed: ['mine', 'channel'],
}
const identifier = (s: string) =>
  typeof s === 'string' && /^[a-zA-Z0-9_-]{1,80}$/.test(s) ? s : ''
let pending: PendingIntent | undefined
let tabTarget: { route: string; params: Record<string, string> } | undefined
let attempt = 0
export function rememberIntent(route: string, query: Record<string, string>, school: string) {
  cancelIntent()
  const ext = extensionRouteMeta(route)
  if (
    (!Object.hasOwn(routes, route) && !ext) ||
    ext?.sensitive ||
    ['quick', 'triage', 'auth', 'consent'].includes(route)
  )
    return
  const params: Record<string, string> = {}
  for (const key of ext ? ['id', 'kind', 'mode', 'channel'] : (fields[route] ?? [])) {
    const value = query[key]
    if (route === 'oauthAuthorize') {
      if (typeof value === 'string' && value.length <= 512) params[key] = value
    } else if (route === 'legalReading' && key === 'version') {
      if (/^[\w.-]{1,64}$/.test(value || '')) params[key] = value
    } else if (identifier(value)) params[key] = value
  }
  if (
    (Object.values(targets) as string[]).includes(route) ||
    route === 'wikiEditor' ||
    route === 'wikiHistory' ||
    route === 'upload' ||
    route === 'publish' ||
    route === 'homepage'
  ) {
    if (/^[1-9]\d{9}$/.test(query.code)) params.code = query.code
  } else if (ext && extensionTargetRoute(query.kind) === route && identifier(query.code))
    params.code = query.code
  pending = {
    route,
    params,
    school: identifier(school),
    tab: identifier(query.tab),
    section: identifier(query.section),
    attempt,
  }
}
export function pendingIntent() {
  return pending
}
export function beginAttempt() {
  attempt++
  if (pending) pending = { ...pending, attempt }
  return attempt
}
export function isCurrentAttempt(id: number) {
  return id === attempt
}
export function cancelIntent() {
  attempt++
  pending = undefined
  tabTarget = undefined
}
export function stageTab(route: string, params: Record<string, string>) {
  const selected = Object.fromEntries(
    ['tab', 'section', 'mine', 'channel']
      .filter((k) => identifier(params[k]))
      .map((k) => [k, params[k]]),
  )
  tabTarget = Object.keys(selected).length ? { route, params: selected } : undefined
}
export function takeTab(route: string) {
  if (tabTarget?.route !== route) return
  const { params } = tabTarget
  tabTarget = undefined
  return params
}
