import type { ChallengeHandler, HttpClient } from './http'
export interface RouteMeta extends Record<PropertyKey, unknown> {
  title: string
  menu?: boolean
  desktopOnly?: boolean
  preserveSchool?: boolean
  member?: boolean
  permission?: string
  globalScope?: boolean
  capability?: string
}
export interface ClientRoute {
  path: string
  component: object
  meta: RouteMeta
}
export interface RouteView {
  matchedPath: string
}
export interface ExtensionContext {
  http: HttpClient
  onRoute: (listener: (route: RouteView) => void) => () => void
  onUnmount: (cleanup: () => void) => void
}
export interface MeNavItem {
  to: string
  label: string
  capability?: string
  icon?: object
  tile?: string
  group?: 'account' | 'content'
  detail?: string
}
export interface ProfileSectionSlot {
  id: string
  component: object
  order?: number
}
export interface ClientExtension {
  id: string
  routes?: ClientRoute[]
  meNavItems?: MeNavItem[]
  profileSections?: ProfileSectionSlot[]
  communityLinkRenderers?: Record<string, object>
  contentOverlay?: object
  guardChallengeHandler?: ChallengeHandler
  i18nBundles?: Record<string, Record<string, string>>
  loadI18nBundle?: (locale: string) => Promise<Record<string, string> | undefined>
  setup?: (ctx: ExtensionContext) => void | (() => void)
}
