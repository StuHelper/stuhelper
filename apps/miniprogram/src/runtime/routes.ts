import { access, queueGrant, type Module, type Target } from '@stuhelper/client-core'
import { routes, targets, corePath, isTab, type Route } from './core-routes'
export { targets, isTab, type Route, type RootTab } from './core-routes'
import { cancelIntent, pendingIntent, rememberIntent, stageTab } from './intent'
import { session } from './session'
import { currentTabHost } from './tab-host'
import { t } from './i18n'
import {
  miniProgramExtensions,
  mobileIcons,
  type MiniProgramRouteMeta,
  type MobileSlot,
  extensionRouteMeta,
  extensionTargetRoute,
  normalizeMiniProgramRoutePath,
} from './extensions'

export type AnyRoute = Route | (string & {})
export interface ResolvedRouteMeta extends Omit<MiniProgramRouteMeta, 'path'> {
  path?: string
}
export function meta(route: Route): ResolvedRouteMeta
export function meta(route: string): ResolvedRouteMeta | undefined
export function meta(route: string): ResolvedRouteMeta | undefined {
  if (Object.hasOwn(routes, route)) return routes[route as Route]
  return extensionRouteMeta(route)
}
export function openTarget(kind: string, code: string, school = session.school, id = '') {
  if ((kind === 'wiki' || kind === 'wiki_page') && (!school || !/^[1-9]\d{9}$/.test(code))) return
  const route =
    (Object.hasOwn(targets, kind) ? targets[kind as keyof typeof targets] : undefined) ??
    extensionTargetRoute(kind)
  if (!route) return
  const target = Object.hasOwn(targets, kind) ? code : id || code
  if (target) go(route, { kind, code: target, school })
}

export const has = (capability: string) => session.capabilities.includes(capability)
export function enabled(route: string, school = session.school): boolean {
  const info = meta(route)
  if (!info || (info.capability && !has(info.capability))) return false
  if (route === 'schedule') return session.schools.some((s) => s.slug === school && s.my_schedule_enabled)
  if (route === 'publish' && school === session.school && session.postsEnabled === false) return false
  if (route === 'compare' && !has('catalog')) return false
  if (info.creates && session.principal?.closure_effective_at) return false
  if (route === 'catalog') return has('catalog') || has('reviews') || has('resources')
  if (route === 'feed')
    return (
      has('community') ||
      has('groups') ||
      miniProgramExtensions().some((ext) =>
        ext.entries?.some(
          (entry) =>
            (entry.slot === 'square.sections' || entry.slot === 'groups.directory') &&
            entry.route !== 'feed' &&
            allowed(entry.route),
        ),
      )
    )
  return true
}
export function allowed(route: string, school = session.school) {
  const info = meta(route)
  const p = session.principal
  return (
    !!info &&
    enabled(route, school) &&
    (!info.member || !!p) &&
    (!info.permission ||
      !!p?.is_super_admin ||
      !!p?.grants.some(
        (g) =>
          g.permission === info.permission &&
          (g.group_id === '*' || (route === 'triage' && queueGrant(g))) &&
          (g.school === '*' || !school || g.school === school),
      ))
  )
}
export function canModerate(module: Module, target: Target) {
  if (!allowed('quick', target.school)) return false
  const rights = access(session.principal, module, target)
  return rights.direct || rights.decide || !!rights.reveal
}
export const menu = (names: AnyRoute[]) =>
  names
    .filter((name) => allowed(name))
    .map((value) => {
      const info = meta(value)!
      return { value, name: t(info.title), icon: info.icon }
    })
export const tabs = () => menu(Object.keys(routes).filter(isTab))

export function slotEntries(slot: MobileSlot) {
  return miniProgramExtensions()
    .flatMap((ext) => ext.entries ?? [])
    .filter((e) => e.slot === slot && allowed(e.route))
    .sort((a, b) => a.order - b.order)
    .map((e) => ({
      value: e.route,
      name: t(e.labelKey ?? meta(e.route)!.title),
      icon: mobileIcons[e.icon],
      ...(e.shortLabelKey ? { shortName: t(e.shortLabelKey) } : {}),
      ...(e.subtitleKey ? { subtitle: t(e.subtitleKey) } : {}),
      params: e.params,
    }))
}
export function homeServices() {
  const links = [
    ...slotEntries('home.services'),
    ...(enabled('compare') ? [{ value: 'compare', name: t('mobile.compare'), icon: 'arrowLeftRight' }] : []),
    ...(enabled('wiki') ? [{ value: 'wiki', name: t('search.kinds.wiki'), icon: 'bookOpen' }] : []),
    ...(enabled('groups') ? [{ value: 'groups', name: t('groups.title'), icon: 'usersRound' }] : []),
    ...(enabled('campusDirectory')
      ? [{ value: 'campusDirectory', name: t('mobile.directory'), icon: 'mapPin' }]
      : []),
    ...(enabled('recent') ? [{ value: 'recent', name: t('browse.recentlyViewed'), icon: 'history' }] : []),
  ]
  return links.map((item, i) => ({ ...item, tone: ['blue', 'purple', 'orange', 'green'][i % 4] }))
}

export function creationActions() {
  if (session.principal?.closure_effective_at) return []
  return [
    ...(enabled('publish')
      ? [{ value: 'publish', name: t('compose.post'), icon: 'feather' }]
      : []),
    ...(enabled('editor') && has('catalog')
      ? [
          {
            value: 'editor',
            name: t('compose.review'),
            icon: mobileIcons.edit,
            params: { mode: 'pick' },
          },
        ]
      : []),
    ...(enabled('upload')
      ? [{ value: 'upload', name: t('compose.resource'), icon: mobileIcons.upload }]
      : []),
    ...slotEntries('compose.actions'),
  ]
}

type Navigation = boolean | 'replace' | 'preserve'
function navigate(route: string, params: Record<string, string>, reset: Navigation = false) {
  const info = meta(route)!
  const path = normalizeMiniProgramRoutePath(
    Object.hasOwn(routes, route) ? corePath(route as Route) : info.path!,
  )
  if (!path) return
  if (isTab(route)) {
    stageTab(route, params)
    wx.switchTab({ url: path })
    return
  }
  const query = new URLSearchParams({ ...params, school: params.school || session.school })
    .toString()
    .replace(/\+/g, '%20')
  const url = path + '?' + query
  if (reset === 'preserve') return Promise.resolve(wx.navigateTo({ url })).then(() => true)
  if (reset === 'replace') wx.redirectTo({ url })
  else if (reset) wx.reLaunch({ url })
  else wx.navigateTo({ url })
}

export function signIn(route: string, params: Record<string, string> = {}, reset = false) {
  rememberIntent(route, params, params.school || (meta(route)?.requireSchool ? session.school : ''))
  navigate('auth', {}, reset)
}
export function go(route: AnyRoute, params: Record<string, string>, reset: 'preserve'): Promise<boolean> | void
export function go(route: AnyRoute, params?: Record<string, string>, reset?: boolean | 'replace'): void
export function go(route: AnyRoute, params: Record<string, string> = {}, reset: Navigation = false) {
  const info = meta(route)
  if (!info) return
  const school = params.school || session.school
  if (!enabled(route, school)) return unavailable(reset === true)
  if (info.member && !session.principal) return signIn(route, params, reset === true)
  if (!info.consentExempt && session.principal?.consent_required) {
    rememberIntent(route, params, school)
    return navigate('consent', {}, true)
  }
  if (!allowed(route, school)) return unavailable(reset === true)
  if (info.requireSchool && !school) {
    rememberIntent(route, params, '')
    return requestSchool()
  }
  return navigate(route, params, reset)
}
function requestSchool() {
  const host = currentTabHost()
  if (host) host.chooseSchool()
  else navigate('discover', {})
}
function unavailable(reset: boolean) {
  if (reset) navigate('discover', {})
  wx.showToast({ title: t('notFound.disabled'), icon: 'none' })
}
export function restoreIntent(attempt = pendingIntent()?.attempt) {
  const target = pendingIntent()
  if (target?.attempt !== attempt) return
  if (session.principal?.consent_required && !(target && meta(target.route)?.consentExempt))
    return navigate('consent', {}, true)
  if (!target) return navigate('discover', {})
  const { route, school, tab, section, params } = target
  if (meta(route)?.requireSchool && !school && !session.school) return requestSchool()
  cancelIntent()
  if (school && !session.schools.some((s) => s.slug === school)) return unavailable(true)
  go(
    route,
    {
      ...params,
      ...(school ? { school } : {}),
      ...(tab ? { tab } : {}),
      ...(section ? { section } : {}),
    },
    true,
  )
}
