import type { ChallengeHandler, HttpClient } from './http'
export interface RouteMeta extends Record<PropertyKey, unknown> {
  title: string
  menu?: boolean
  desktopOnly?: boolean
  member?: boolean
  permission?: string
  capability?: string
}
export interface ClientRoute {
  path: string
  component: object
  meta: RouteMeta
}
export interface ExtensionContext {
  http: HttpClient
  onUnmount: (cleanup: () => void) => void
}
export interface ClientExtension {
  id: string
  routes?: ClientRoute[]
  contentOverlay?: object
  guardChallengeHandler?: ChallengeHandler
  i18nBundles?: Record<string, Record<string, string>>
  setup?: (ctx: ExtensionContext) => void | (() => void)
}
