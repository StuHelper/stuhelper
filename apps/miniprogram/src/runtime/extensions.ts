import type { ChallengeHandler, HttpError, NotificationTarget } from '@stuhelper/client-core'

export type MiniProgramClearReason = 'session' | 'denied' | 'access' | 'forbidden' | 'background'

export interface MiniProgramRouteMeta {
  path: string
  title: string
  member?: boolean
  capability?: string
  permission?: string
  sensitive?: boolean
  root?: string
  icon?: string
  menu?: boolean
}

export interface MiniProgramMeEntry {
  route: string
  label: string
  capability?: string
}

export interface MiniProgramErrorAction {
  label: string
  route: string
  params?: Record<string, string>
  message?: string
}

export type { NotificationTarget } from '@stuhelper/client-core'
export interface Destination {
  route: string
  params?: Record<string, string>
}
export interface MiniProgramExtension {
  authEntries?: MiniProgramMeEntry[]
  notificationTarget?: (item: NotificationTarget) => Destination | undefined
  id: string
  routes?: Record<string, MiniProgramRouteMeta>
  meEntries?: MiniProgramMeEntry[]
  discoverEntries?: MiniProgramMeEntry[]
  targets?: Record<string, string>
  guardChallengeHandler?: ChallengeHandler
  requestHeaders?: () => Record<string, string>
  onHttpError?: (
    error: HttpError,
    ctx: { school: string; route: string; query: Record<string, string> },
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
  let guardHandlers = 0
  for (const ext of extensions) {
    if (ext.guardChallengeHandler) {
      guardHandlers++
      if (guardHandlers > 1) {
        throw new Error('Duplicate guardChallengeHandler extension registration')
      }
    }
    if (ext.routes) {
      for (const [route, routeMeta] of Object.entries(ext.routes)) {
        if (!normalizeMiniProgramRoutePath(routeMeta.path)) {
          throw new Error(`Invalid extension route path for ${route}`)
        }
      }
    }
    next.push(ext)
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
  ctx: { school: string; route: string; query: Record<string, string> },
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
    } catch {
      /* Extension cleanup must not interrupt session teardown. */
    }
  }
}
