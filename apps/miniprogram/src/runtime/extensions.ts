import { routes, targets, corePath, type Route } from './core-routes'
import type { components, ChallengeHandler, HttpError, NotificationTarget } from '@stuhelper/client-core'

export type MiniProgramClearReason =
  | 'session'
  | 'school'
  | 'denied'
  | 'access'
  | 'forbidden'
  | 'background'

export interface MiniProgramRouteMeta {
  path: string
  title: string
  member?: boolean
  consentExempt?: boolean
  capability?: string
  permission?: string
  sensitive?: boolean
  requireSchool?: boolean
  creates?: boolean
  root?: string
  icon?: string
  menu?: boolean
}

export const mobileSlots = [
  'home.services',
  'square.sections',
  'groups.directory',
  'compose.actions',
  'schedule.actions',
  'profile.identity',
  'profile.services',
  'settings.sections',
] as const
export type MobileSlot = (typeof mobileSlots)[number]
export const mobileIcons = {
  sparkles: 'sparkles',
  calendar: 'calendarDays',
  school: 'graduationCap',
  book: 'bookOpen',
  users: 'usersRound',
  message: 'messageCircle',
  shield: 'shieldCheck',
  card: 'wallet',
  badge: 'idCard',
  link: 'link2',
  upload: 'cloudUpload',
  edit: 'penLine',
  settings: 'settings',
  camera: 'image',
  phone: 'smartphone',
  sync: 'refreshCw',
} as const satisfies Record<string, import('./sh-icons.gen').ShIconName>
export type MobileIcon = keyof typeof mobileIcons
export interface MiniProgramSlotEntry {
  slot: MobileSlot
  route: string
  labelKey?: string
  shortLabelKey?: string
  subtitleKey?: string
  icon: MobileIcon
  order: number
  params?: Readonly<Record<string, string>>
}
export interface MiniProgramAuthEntry {
  route: string
  label: string
  capability?: string
}

export interface MiniProgramErrorAction {
  label: string
  route: string
  params?: Record<string, string>
  message?: string
  messageParams?: Record<string, string>
}
export interface MiniProgramErrorContext {
  school: string
  route: string
  query: Record<string, string>
  update?: (action: MiniProgramErrorAction) => void
}

export type { NotificationTarget } from '@stuhelper/client-core'
export interface Destination {
  route: string
  params?: Record<string, string>
}
export interface MiniProgramExtension {
  authEntries?: MiniProgramAuthEntry[]
  groupCardCapability?: string
  notificationTarget?: (item: NotificationTarget) => Destination | undefined
  id: string
  routes?: Record<string, MiniProgramRouteMeta>
  entries?: readonly MiniProgramSlotEntry[]
  targets?: Record<string, string>
  communityTargets?: Readonly<Record<string, {
    labelKey: string
    caption?(card: components['schemas']['CommunityLinkedCard']): string | undefined
    search(
      school: string,
      query: { q?: string; id?: string },
      signal: AbortSignal,
    ): Promise<{ id: string; name: string }[]>
  }>>
  /** Suggest slugs only. The core validates the active directory and uniqueness. */
  resolveDefaultSchool?: (context: {
    signal: AbortSignal
    schools: readonly string[]
  }) => Promise<readonly string[]>
  guardChallengeHandler?: ChallengeHandler
  requestHeaders?: () => Record<string, string>
  onHttpError?: (
    error: HttpError,
    ctx: MiniProgramErrorContext,
  ) => MiniProgramErrorAction | undefined
  onClear?: (reason: MiniProgramClearReason) => void
  i18nBundles?: Record<string, Record<string, string>>
  loadI18nBundle?: (locale: string) => Promise<Record<string, string> | undefined>
}

const ROUTE_PATH_RE = /^\/(?:pages|subpackages)(?:\/[a-zA-Z0-9_-]+)+$/

export function normalizeMiniProgramRoutePath(raw: string): string | undefined {
  if (typeof raw !== 'string' || !raw) return undefined
  const path = raw.startsWith('/') ? raw : '/' + raw
  return ROUTE_PATH_RE.test(path) ? path : undefined
}

const registered: MiniProgramExtension[] = []

export function registerMiniProgramExtensions(extensions: readonly MiniProgramExtension[] = []) {
  const next: MiniProgramExtension[] = []
  const known = new Set(Object.keys(routes))
  const paths = new Set((Object.keys(routes) as Route[]).map(corePath))
  const contributions = new Set<string>()
  const kinds = new Set(Object.keys(targets))
  let guardHandlers = 0
  let schoolResolvers = 0
  for (const ext of extensions) {
    if (ext.resolveDefaultSchool && ++schoolResolvers > 1)
      throw new Error('Duplicate resolveDefaultSchool extension registration')
    if (ext.guardChallengeHandler) {
      guardHandlers++
      if (guardHandlers > 1) {
        throw new Error('Duplicate guardChallengeHandler extension registration')
      }
    }
    if (ext.routes) {
      for (const [route, routeMeta] of Object.entries(ext.routes)) {
        const path = normalizeMiniProgramRoutePath(routeMeta.path)
        if (!path) {
          throw new Error(`Invalid extension route path for ${route}`)
        }
        if (known.has(route) || paths.has(path)) throw new Error('Duplicate route ' + route)
        known.add(route)
        paths.add(path)
      }
    }
    next.push(ext)
  }
  for (const ext of next) {
    for (const [kind, route] of Object.entries(ext.targets ?? {})) {
      if (kinds.has(kind) || !known.has(route)) throw new Error('Invalid target ' + kind)
      kinds.add(kind)
    }
    for (const entry of ext.entries ?? []) {
      const { slot, route, order, icon, params } = entry
      const key = slot + ':' + route
      if (
        !mobileSlots.includes(slot) ||
        !known.has(route) ||
        !Number.isInteger(order) ||
        !Object.hasOwn(mobileIcons, icon) ||
        (entry.shortLabelKey !== undefined && typeof entry.shortLabelKey !== 'string') ||
        Object.keys(entry).some(
          (k) => !['slot', 'route', 'labelKey', 'shortLabelKey', 'subtitleKey', 'icon', 'order', 'params'].includes(k),
        ) ||
        Object.entries(params ?? {}).some(
          ([k, v]) =>
            !['mode', 'section', 'tab', 'kind', 'channel', 'mine'].includes(k) ||
            typeof v !== 'string' ||
            !/^[a-zA-Z0-9_-]+$/.test(v),
        )
      )
        throw new Error('Invalid mobile slot entry ' + key)
      if (contributions.has(key)) throw new Error('Duplicate mobile slot entry ' + key)
      contributions.add(key)
    }
  }
  registered.length = 0
  registered.push(...next)
}

export function miniProgramExtensions(): readonly MiniProgramExtension[] {
  return registered
}

export function extensionGuardChallengeHandler(): ChallengeHandler | undefined {
  return registered.find((ext) => ext.guardChallengeHandler)?.guardChallengeHandler
}

export function extensionRouteMeta(route: string): MiniProgramRouteMeta | undefined {
  for (const ext of registered) {
    if (ext.routes && Object.hasOwn(ext.routes, route)) return ext.routes[route]
  }
  return undefined
}

// Expose only the text and link identifiers needed by the template. A
// missing or mismatched card must never fall through to the legacy fields.
export function communityCard(
  post: Pick<
    Extract<components['schemas']['CommunityPost'], { title: string }>,
    'linked_card' | 'linked_kind' | 'linked_id' | 'unavailable_reason'
  >,
) {
  const card = post.linked_card
  if (!card) return
  if (post.unavailable_reason || !card.available ||
      post.linked_kind !== card.kind || post.linked_id !== card.id)
    return { available: false }
  const provider = registered.find(ext =>
    ext.communityTargets && Object.hasOwn(ext.communityTargets, card.kind),
  )?.communityTargets?.[card.kind]
  const fallback = typeof card.meta?.caption === 'string' ? card.meta.caption : ''
  return {
    available: true, id: card.id, code: card.code, kind: card.kind, title: card.title,
    subtitle: provider?.caption?.(card) || card.subtitle || fallback,
  }
}

export function extensionTargetRoute(kind: string): string | undefined {
  for (const ext of registered) {
    if (ext.targets && Object.hasOwn(ext.targets, kind)) return ext.targets[kind]
  }
  return undefined
}

export function extensionRequestHeaders(): Record<string, string> {
  const merged: Record<string, string> = {}
  for (const ext of registered) {
    const headers = ext.requestHeaders?.()
    if (!headers) continue
    for (const [name, value] of Object.entries(headers)) {
      if (value) merged[name] = value
    }
  }
  return merged
}

export function resolveExtensionHttpError(
  error: HttpError,
  ctx: MiniProgramErrorContext,
): MiniProgramErrorAction | undefined {
  for (const ext of registered) {
    const action = ext.onHttpError?.(error, ctx)
    if (action) return action
  }
  return undefined
}

export function notifyExtensionClear(reason: MiniProgramClearReason) {
  for (const ext of registered) {
    try {
      ext.onClear?.(reason)
    } catch (error) {
      console.error('Extension cleanup failed', ext.id, error)
    }
  }
}
