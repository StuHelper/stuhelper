import type { ChallengeHandler } from './http'
export interface RouteMeta {
  title: string
  menu?: boolean
  admin?: boolean
  capability?: string
}
export interface ClientRoute {
  path: string
  component: object
  meta: RouteMeta
}
export interface ClientExtension {
  id: string
  routes?: ClientRoute[]
  menus?: string[]
  overviewWidgets?: object[]
  contentOverlay?: object
  guardChallengeHandler?: ChallengeHandler
  i18nBundles?: Record<string, Record<string, string>>
}
