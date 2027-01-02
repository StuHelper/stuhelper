import type { components } from './generated/openapi.gen'
import type { ChallengeHandler, HttpClient } from './http'
export interface RouteMeta extends Record<PropertyKey, unknown> {
  title: string
  tabs?: readonly { id: string; title: string; permission?: string; globalScope?: boolean }[]
  menu?: boolean
  /** Section of the owning product's landing route. Child views may inherit it by section. */
  product?: string
  protectedContent?: boolean
  hasLocalComposeAction?: boolean
  layout?: 'me'
  /** Parent personal-center destination for highlighting and back navigation. */
  meParent?: string
  group?: string
  desktopOnly?: boolean
  preserveSchool?: boolean
  requireSchool?: boolean
  member?: boolean
  consentExempt?: boolean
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
  group?: 'content' | 'account' | 'services'
  /** Display order within its group. Lower numbers appear first. */
  order?: number
  detail?: string
}
export interface SecuritySectionItem extends Pick<MeNavItem, 'to' | 'icon' | 'tile' | 'detail'> {
  /** Optional label key override; defaults to the registered route's meta.title. */
  label?: string
  /** Section on the security page. Defaults to 'login'. */
  group?: 'login' | 'records'
}
export interface ProfileSectionSlot {
  id: string
  component: object
  order?: number
}
export type NotificationTarget = Pick<
  components['schemas']['Notification'],
  'target_status' | 'target_kind' | 'target_id' | 'target_code'
> & { params?: components['schemas']['NotificationParams']; title_key?: string }

export interface ClientExtension {
  id: string
  notificationRoute?: (target: NotificationTarget) => string | null
  signIn?: { component: object; capability?: string }
  routes?: ClientRoute[]
  meNavItems?: MeNavItem[]
  /** Linked rows on the security page. Titles and access come from the registered routes. */
  securitySections?: SecuritySectionItem[]
  profileSections?: ProfileSectionSlot[]
  groupCardCapability?: string
  teacherDisclosures?: (
    api: ReturnType<HttpClient['forQuery']>,
    school: string,
  ) => Promise<readonly string[]>
  communityTargets?: Record<string, {
    label: string
    search: (
      api: ReturnType<HttpClient['forQuery']>,
      school: string,
      query: { q?: string; id?: string },
    ) => Promise<{ id: string; name: string }[]>
  }>
  communityLinkRenderers?: Record<string, object>
  contentOverlay?: object
  guardChallengeHandler?: ChallengeHandler
  i18nBundles?: Record<string, Record<string, string>>
  loadI18nBundle?: (locale: string) => Promise<Record<string, string> | undefined>
  setup?: (ctx: ExtensionContext) => void | (() => void)
}
