import {
  computed,
  createApp,
  inject,
  nextTick,
  ref,
  shallowReactive,
  shallowRef,
  watch,
  watchEffect,
  type Component,
  type InjectionKey,
} from 'vue'
import {
  QueryClient,
  focusManager,
  hashKey,
  VueQueryPlugin,
  useInfiniteQuery,
  useMutation,
  useQuery,
  type MutateOptions,
  type UseMutationReturnType,
  type Query,
  type QueryFunctionContext,
} from '@tanstack/vue-query'
export type { QueryFunctionContext } from '@tanstack/vue-query'
import { createI18n, useI18n } from 'vue-i18n'
import {
  createRouter,
  createWebHistory,
  useRoute,
  type RouteLocationNormalizedLoaded,
  type RouterScrollBehavior,
} from 'vue-router'
import { direction, type Bundles, type LocaleBundleSource } from '@stuhelper/i18n'
import {
  createScopedQueryClient,
  isUncertainMutation,
  isTerminalDenial,
  DenialCancellation,
  purgeQueryCache,
  HttpClient,
  HttpError,
  GuardChallengeCoordinator,
  type ClientExtension,
  type ClientRoute,
  type QueryScopeOptions,
  type RouteMeta,
  type components,
} from '@stuhelper/client-core'

export { isUncertainMutation }
export { useFormat, isolate } from './format'
export type ThemeChoice = 'system' | 'light' | 'dark'

type User = components['schemas']['Principal']
export interface AppOptions {
  extensions?: ClientExtension[]
  scrollBehavior?: RouterScrollBehavior
}
type Grant = components['schemas']['Grant']
export type GrantScope = Partial<Omit<Grant, 'permission'>> & { school_slug?: string }

// Omitted dimensions request the entire dimension. A narrower grant cannot
// authorize that request, even when another grant covers a different axis.
export function hasGrant(user: User | undefined, permission: string, scope: GrantScope = {}) {
  if (!user || (scope.school && scope.school_slug && scope.school !== scope.school_slug)) return false
  const target = { ...scope, school: scope.school ?? scope.school_slug }
  return user.is_super_admin || user.grants.some((g) => grantCovers(g, permission, target))
}

export function hasSchoolGrant(user: User | undefined, permission: string, school?: string) {
  if (school !== undefined) return hasGrant(user, permission, { school })
  return !!user && (
    user.is_super_admin ||
    user.grants.some((g) => !!g.school && grantCovers(g, permission, { school: g.school }))
  )
}

export function hasPermission(user: User | undefined, permission: string, globalOnly?: boolean) {
  if (globalOnly) return hasGrant(user, permission)
  return !!user && (user.is_super_admin || user.permissions.includes(permission))
}
export function routeAllowed(meta: RouteMeta, user?: User, capabilities: string[] = []) {
  return (
    (meta.authorize === undefined || (typeof meta.authorize === 'function' && meta.authorize(user))) &&
    (!meta.member || !!user) &&
    (!meta.permission || hasPermission(user, meta.permission, meta.globalScope)) &&
    (!meta.capability || capabilities.includes(meta.capability))
  )
}
export function deriveMenus(routes: ClientRoute[], user?: User, caps?: string[]) {
  return routes.filter((r) => r.meta.menu && routeAllowed(r.meta, user, caps))
}
export function errorCode(error: unknown) {
  return error instanceof HttpError ? error.code : 'internal'
}
export function errorKey(error: unknown) {
  return 'error.' + errorCode(error)
}
export function useErrorText() {
  const { t, te } = useI18n()
  return (error: unknown) => {
    const code = (typeof error === 'string' ? error : errorCode(error)).replace(/^error\./, '')
    const key = 'error.' + code
    if (te(key)) return t(key)
    for (const fallback of ['error.internal', 'page.errors.unavailable'])
      if (te(fallback)) return t(fallback)
    return code
  }
}
export function useDebouncedValue<T>(
  read: () => T,
  options:
    | number
    | {
        delay?: number
        immediate?: (next: T, prev: T) => boolean
        resetOn?: () => unknown
      } = {},
) {
  const {
    delay = 250,
    immediate,
    resetOn = () => undefined,
  } = typeof options === 'number' ? { delay: options } : options
  const value = shallowRef(read())
  // Route filters often rebuild a tuple on each keystroke. Compare its parts
  // so only changes to the actual scope bypass the debounce.
  const resetKey = computed<unknown>((previous) => {
    const next = resetOn()
    if (
      Array.isArray(next) &&
      Array.isArray(previous) &&
      next.length === previous.length &&
      next.every((part, i) => Object.is(part, previous[i]))
    )
      return previous
    return next
  })
  watch(
    [read, resetKey] as const,
    ([next, key], [, previousKey], cleanup) => {
      if (!Object.is(key, previousKey) || (immediate?.(next, value.value) ?? next === '')) {
        value.value = next
        return
      }
      const timer = setTimeout(() => {
        value.value = next
      }, delay)
      cleanup(() => clearTimeout(timer))
    },
    { flush: 'sync' },
  )
  return value
}
export function matchedRoute(
  route: Pick<RouteLocationNormalizedLoaded, 'matched' | 'meta'>,
  user?: User,
  caps?: string[],
) {
  if (
    !route.matched.length ||
    !route.matched.every((m) => routeAllowed(m.meta as RouteMeta, user, caps))
  )
    return
  return route.meta as RouteMeta
}
export function useNavigation() {
  const { routes, principal } = useRuntime()
  const route = useRoute()
  const { data } = useCapabilities()
  // Retain the last confirmed public capability list across 403 purges and offline logout.
  const loaded = computed<string[] | undefined>((previous) =>
    data.value ? (data.value.enabled ?? []) : previous,
  )
  const ready = computed(() => loaded.value !== undefined)
  const capabilities = computed(() => loaded.value ?? [])
  const menus = computed(() => deriveMenus(routes, principal.value, capabilities.value))
  const current = computed(() => matchedRoute(route, principal.value, capabilities.value))
  const localAuth = computed(() => capabilities.value.includes('auth.local'))
  const oidc = computed(() => capabilities.value.includes('auth.oidc'))
  return { menus, current, data, ready, localAuth, oidc }
}
export function oidcReauthenticateUrl(returnTo = location.pathname + location.search) {
  return '/api/v1/auth/phone/reauthenticate?return_to=' + encodeURIComponent(returnTo)
}

export function oidcLoginUrl(returnTo = location.pathname + location.search) {
  return '/api/v1/auth/oidc/login?return_to=' + encodeURIComponent(returnTo)
}
function isSafeRedirectUrl(raw: string) {
  try {
    const parsed = new URL(raw, location.origin)
    if (parsed.protocol === 'https:') return true
    if (
      parsed.protocol === 'http:' &&
      (parsed.hostname === '127.0.0.1' ||
        parsed.hostname === 'localhost' ||
        parsed.hostname === '::1' ||
        parsed.hostname === '[::1]')
    ) {
      return true
    }
    return false
  } catch {
    return false
  }
}
export function useOidcLogin() {
  const start = useScopedMutation<string | undefined, void>(async (http, returnTo) => {
    const target = returnTo ?? location.pathname + location.search
    const { data } = await http.api().POST('/api/v1/auth/oidc/start', {
      body: { return_to: target },
    })
    const url = data?.authorization_url ?? ''
    if (!isSafeRedirectUrl(url)) throw new HttpError(500, 'internal')
    location.assign(url)
  })
  function handleClick(event: MouseEvent, returnTo?: string) {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0)
      return
    event.preventDefault()
    if (!start.isPending.value) start.mutate(returnTo)
  }
  return { ...start, handleClick }
}
export function createStuHelperRouter(routes: ClientRoute[], scrollBehavior?: RouterScrollBehavior) {
  return createRouter({
    history: createWebHistory(import.meta.env.BASE_URL),
    scrollBehavior,
    routes: routes.map((r) => ({ ...r, meta: { ...r.meta } })),
  })
}
function normalizeSchool(raw: unknown) {
  const value = typeof raw === 'string' ? raw.trim() : ''
  return value && value !== '*' ? value : ''
}
export function readStorage(key: string) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}
export function writeStorage(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // Ignore blocked storage or full quota in restricted browser contexts.
  }
}
function grantCovers(grant: Grant, permission: string, scope: GrantScope) {
  const dimensions = ['school', 'campus', 'module', 'group_id'] as const
  return grant.permission === permission && dimensions.every(
    (key) => grant[key] === '*' || (grant[key] !== '' && grant[key] === (scope[key] || '*')),
  )
}
function privilegesShrank(previous: User, next: User) {
  return (
    (previous.is_super_admin && !next.is_super_admin) ||
    previous.permissions?.some((p) => !next.permissions?.includes(p)) ||
    previous.grants?.some(
      (g) => !next.grants?.some((n) => grantCovers(n, g.permission, g)),
    )
  )
}
function blockedByDenial(error: unknown): error is HttpError | DenialCancellation {
  return error instanceof DenialCancellation || (error instanceof HttpError && error.status === 403)
}
// A recovery belongs to the cached query, not to any one of its observers.
const recoveredDirectories = new WeakSet<object>()
function canAutoFetch(query: { state: { error: unknown } }) {
  return (
    !blockedByDenial(query.state.error) &&
    (!query.state.error || !recoveredDirectories.has(query))
  )
}
function runtime(extensions: ClientExtension[], routes: ClientRoute[], locales: readonly string[], scrollBehavior?: RouterScrollBehavior) {
  const activeSchool = ref('')
  const principal = shallowRef<User>()
  const router = createStuHelperRouter(routes, scrollBehavior)
  const school = computed({
    get() {
      return normalizeSchool(router.currentRoute.value.query.school)
    },
    set(value: string) {
      const normalized = normalizeSchool(value)
      const { query, hash } = router.currentRoute.value
      void router.replace({ query: { ...query, school: normalized || undefined }, hash })
    },
  })
  const themeKey = 'stuhelper.theme'
  const media = window.matchMedia?.('(prefers-color-scheme: dark)')
  const saved = readStorage(themeKey)
  const themeChoice = ref<ThemeChoice>(saved === 'dark' || saved === 'light' ? saved : 'system')
  const systemTheme = ref<'light' | 'dark'>(media?.matches ? 'dark' : 'light')
  const theme = computed(() =>
    themeChoice.value === 'system' ? systemTheme.value : themeChoice.value,
  )
  const syncTheme = () => {
    systemTheme.value = media?.matches ? 'dark' : 'light'
  }
  media?.addEventListener('change', syncTheme)
  const stopThemeWatch = watchEffect(() => {
    document.documentElement.dataset.theme = theme.value
    document.documentElement.classList.toggle('dark', theme.value === 'dark')
    document.documentElement.style.colorScheme = theme.value
  })
  function setThemeChoice(choice: ThemeChoice) {
    themeChoice.value = choice
    if (choice !== 'system') return writeStorage(themeKey, choice)
    try {
      localStorage.removeItem(themeKey)
    } catch {
      // Storage is optional.
    }
  }
  function toggleTheme() {
    setThemeChoice(theme.value === 'dark' ? 'light' : 'dark')
  }
  function disposeTheme() {
    media?.removeEventListener('change', syncTheme)
    stopThemeWatch()
  }
  const locale = ref('zh-CN')
  const loadedLocale = ref('zh-CN')
  const sessionEpoch = ref(0)
  const authSeq = ref(0)
  const sessionEnabled = ref(true)
  const logoutUnconfirmed = ref(false)
  const deniedQueries = shallowReactive(new Map<string, HttpError | DenialCancellation>())
  let interruptedDirectories = new Map<string, DenialCancellation>()
  const recovering = new WeakSet<Query>()
  let recoveryDenied = false
  function clearSession(refresh: boolean) {
    activeSchool.value = ''
    try {
      localStorage.removeItem('stuhelper.school')
      localStorage.removeItem('stuhelper.directory.grouped')
    } catch {
      /* Storage may be blocked. */
    }
    http.bindSession(undefined)
    observedToken = csrf()
    principal.value = undefined
    http.clear()
    purgeQueryCache(client.getQueryCache())
    client.getQueryCache().clear()
    deniedQueries.clear()
    interruptedDirectories.clear()
    recoveryDenied = false
    client.getMutationCache().clear()
    sessionEnabled.value = refresh
    sessionEpoch.value++
  }
  function recoverMountedQueries(
    expectedPrincipalId: string | undefined,
    directories?: ReadonlyMap<string, DenialCancellation>,
  ) {
    // Let route guards unmount newly forbidden pages before selecting active observers.
    const seq = authSeq.value
    const denial = denialSeq.value
    const epoch = sessionEpoch.value
    void nextTick(() => {
      if (
        seq !== authSeq.value ||
        denial !== denialSeq.value ||
        epoch !== sessionEpoch.value ||
        principal.value?.id !== expectedPrincipalId ||
        principal.value?.consent_required
      )
        return
      if (observedToken !== csrf()) return clearSession(true)
      void client.refetchQueries({
        type: 'active',
        predicate: (q) => {
          const recover = q.meta?.recoverAfterDenial
          if (
            q.state.data !== undefined ||
            q.state.status === 'error' ||
            q.state.fetchStatus !== 'idle' ||
            (q.meta?.publicDirectory && expectedPrincipalId && !directories) ||
            typeof recover !== 'function' ||
            !recover(q.state.dataUpdateCount > 0)
          )
            return false
          recovering.add(q)
          return true
        },
      })
      // A cancelled directory is disabled. Release only its own sentinel;
      // the observer's false -> enabled transition owns the single new fetch.
      if (!directories) return
      for (const [hash, error] of directories) {
        const q = cache.get(hash)
        const recover = q?.meta?.recoverAfterDenial
        if (
          !q?.meta?.publicDirectory ||
          q.queryKey[1] !== epoch ||
          deniedQueries.get(hash) !== error ||
          q.state.error !== error ||
          q.state.fetchStatus !== 'idle' ||
          !q.getObserversCount() ||
          typeof recover !== 'function' ||
          !recover(q.state.dataUpdateCount > 0)
        )
          continue
        deniedQueries.delete(hash)
        q.setState({ status: 'pending', error: null })
        recovering.add(q)
      }
    })
  }
  function confirmSession(user: User, token: string, afterDenial = false) {
    if (!user?.id || token !== csrf()) {
      clearSession(!!user?.id)
      throw new DOMException('Session changed', 'AbortError')
    }
    const previous = principal.value
    const firstConfirmation = !previous
    const switched = previous && (previous.id !== user.id || token !== observedToken)
    const shrank =
      previous &&
      (privilegesShrank(previous, user) || (!previous.consent_required && user.consent_required))
    const directories = interruptedDirectories
    interruptedDirectories = new Map()
    const allowRecovery = !recoveryDenied
    recoveryDenied = false
    // Compare grants by coverage, independent of their order in the session response.
    const gained =
      previous &&
      !switched &&
      !shrank &&
      (privilegesShrank(user, previous) || (previous.consent_required && !user.consent_required))
    if (switched) clearSession(true)
    else if (shrank || gained) {
      purgeQueryCache(client.getQueryCache())
      if (gained) deniedQueries.clear()
      else if (!afterDenial && !user.consent_required) {
        // An independent demotion invalidates the previous access scope's
        // denial records for future mounts. Keep live observers disabled.
        for (const [hash, error] of deniedQueries)
          if (error instanceof HttpError) deniedQueries.delete(hash)
      }
      if (shrank) http.clear()
      else http.purgeCache()
      if (gained) sessionEpoch.value++
    }
    observedToken = token
    http.bindSession(token)
    principal.value = user
    authSeq.value++
    // Initial confirmation also covers a return from the OIDC redirect.
    if (firstConfirmation || switched) notifyTabs()
    if (!switched && !gained && allowRecovery && (shrank || afterDenial))
      recoverMountedQueries(user.id, previous && !shrank && afterDenial ? directories : undefined)
  }
  const denialSeq = ref(0)
  async function refreshSession(afterDenial = false) {
    const token = csrf()
    const epoch = sessionEpoch.value
    const seq = authSeq.value
    try {
      for (;;) {
        const denial = denialSeq.value
        try {
          const { data } = await http.api().GET('/api/v1/auth/session')
          if (epoch !== sessionEpoch.value || seq !== authSeq.value)
            throw new DOMException('Session changed', 'AbortError')
          if (denial !== denialSeq.value) continue
          confirmSession(data!, token, afterDenial)
          return data
        } catch (error) {
          // Another scoped denial can invalidate this HTTP read while retaining
          // the same login. Only repeat reads superseded by that cache purge.
          if (
            error instanceof DOMException &&
            error.name === 'AbortError' &&
            denial !== denialSeq.value &&
            seq === authSeq.value &&
            epoch === sessionEpoch.value
          )
            continue
          throw error
        }
      }
    } catch (error) {
      if (seq === authSeq.value && epoch === sessionEpoch.value) clearSession(false)
      throw error
    }
  }
  let recheck: { epoch: number; seq: number } | undefined
  function handleAuthError(status: 401 | 403) {
    if (status === 401) {
      clearSession(false)
      return
    }
    // A verified scoped denial keeps the mounted editor and its mutation error.
    purgeQueryCache(client.getQueryCache(), status)
    denialSeq.value++
    const epoch = sessionEpoch.value
    const seq = authSeq.value
    if (!principal.value) {
      if (!sessionEnabled.value) {
        const directories = interruptedDirectories
        interruptedDirectories = new Map()
        if (!recoveryDenied) recoverMountedQueries(undefined, directories)
        recoveryDenied = false
        return
      }
      const sessionQuery = client.getQueryCache().find({ queryKey: ['session', epoch] })
      if (!sessionQuery) return
      if (sessionQuery.state.status === 'error') {
        clearSession(false)
        return
      }
    }
    if (recheck?.epoch === epoch && recheck.seq === seq) return
    const current = { epoch, seq }
    recheck = current
    // Fold denials delivered in the same turn into a single session read.
    void Promise.resolve()
      .then(() => {
        if (seq === authSeq.value && epoch === sessionEpoch.value) return refreshSession(true)
      })
      .catch(() => {})
      .finally(() => {
        if (recheck === current) recheck = undefined
      })
  }
  const client = createScopedQueryClient((config) => new QueryClient(config), (status) => {
    // Errors thrown directly by a query or mutation bypass the HTTP header handler.
    if (status === 403) http.purgeCache()
    handleAuthError(status)
  })
  // A purge can briefly remove a parent and its children, or change a derived
  // school key. Carry only the error across that gap, never the response data.
  const cache = client.getQueryCache()
  cache.subscribe((event) => {
    const { type, query } = event
    if (!query.meta?.recoverAfterDenial || query.queryKey[1] !== sessionEpoch.value) return
    const key = query.queryHash
    if (type === 'observerRemoved') {
      // A query rebuilt from a stored 403 never received its own no-store
      // header. Discard its retired error when the last observer detaches.
      if (!query.getObserversCount() && blockedByDenial(query.state.error) && !deniedQueries.has(key))
        cache.remove(query)
      return
    }
    if (type !== 'updated' && type !== 'added') return
    if (type === 'added') {
      const error = deniedQueries.get(key)
      if (error) query.setState({ status: 'error', error })
    } else if (cache.get(key) === query) {
      const { error, fetchStatus } = query.state
      if (query.meta.publicDirectory && event.action.type === 'fetch') {
        if (recovering.has(query)) recoveredDirectories.add(query)
        else recoveredDirectories.delete(query)
      }
      if (recovering.has(query)) {
        if (error instanceof HttpError && error.status === 403) recoveryDenied = true
        if (fetchStatus === 'idle') {
          recovering.delete(query)
          // Losing the last observer reverts an interrupted fetch to pending.
          // Leave a retryable error instead of spending the same budget on remount.
          if (
            recoveredDirectories.has(query) &&
            !query.getObserversCount() &&
            query.state.status === 'pending'
          ) {
            query.setState({ status: 'error', error: new DOMException('Read cancelled', 'AbortError') })
            return
          }
        }
      }
      if (blockedByDenial(error)) {
        // A later data-only purge must not republish a retired denial.
        if (event.action.type === 'setState' && !('error' in event.action.state)) return
        if (
          query.meta.publicDirectory &&
          error instanceof DenialCancellation &&
          deniedQueries.get(key) !== error
        )
          interruptedDirectories.set(key, error)
        deniedQueries.set(key, error)
      } else deniedQueries.delete(key)
    }
  })
  function updateDenial(error: HttpError, key: readonly unknown[], previous?: HttpError) {
    // A delayed problem body may arrive after its original observer detached.
    if (!previous) return
    const hash = hashKey(key)
    if (deniedQueries.get(hash) === previous) deniedQueries.set(hash, error)
    const current = cache.get(hash)
    if (current?.state.error === previous) current.setState({ error })
  }
  const confirmedCapabilities = shallowRef<components['schemas']['Capabilities'] | undefined>()
  const csrf = () =>
    document.cookie
      .split('; ')
      .find((c) => c.startsWith('stuhelper_csrf='))
      ?.split('=')[1] ?? ''
  // Reconfirming the same access must keep the same observer keys.
  const principalId = computed(() => principal.value?.id ?? '')
  const scope = (includeFallback = true) => ({
    principal: principalId.value,
    school: school.value || (includeFallback ? activeSchool.value : ''),
    locale: locale.value,
  })
  const challengeHandlers = extensions.filter((e) => e.guardChallengeHandler)
  if (challengeHandlers.length > 1) {
    throw new Error('Duplicate guardChallengeHandler extension registration')
  }
  const handler = challengeHandlers[0]?.guardChallengeHandler
  const guard = new GuardChallengeCoordinator(handler)
  const http = new HttpClient({
    scope,
    baseUrl: location.origin,
    csrf,
    guard,
    onAuthError: handleAuthError,
    onSessionDenied: () => clearSession(false),
    onSessionMismatch: () => clearSession(true),
  })
  let observedToken = csrf()
  function syncTabs() {
    if (csrf() !== observedToken) clearSession(true)
  }
  let channel: BroadcastChannel | undefined
  try {
    channel = new window.BroadcastChannel('stuhelper:auth')
    channel.onmessage = syncTabs
  } catch {
    // Some storage partitions disable BroadcastChannel. Cookie checks still apply.
  }
  function notifyTabs() {
    observedToken = csrf()
    channel?.postMessage('changed')
  }
  function onFocus() {
    syncTabs()
    // Returning from another window need not change document visibility.
    focusManager.onFocus()
  }
  window.addEventListener('focus', onFocus)
  window.addEventListener('pageshow', syncTabs)
  function disposeAuth() {
    guard.reset()
    channel?.close()
    window.removeEventListener('focus', onFocus)
    window.removeEventListener('pageshow', syncTabs)
  }
  return {
    http,
    router,
    theme,
    toggleTheme,
    systemTheme,
    themeChoice,
    setThemeChoice,
    disposeTheme,
    disposeAuth,
    scope,
    locale,
    school,
    principal,
    sessionEpoch,
    denialEpoch: computed(() => denialSeq.value),
    authSeq,
    sessionEnabled,
    logoutUnconfirmed,
    clearSession,
    confirmSession: (user: User, token: string) => confirmSession(user, token),
    csrf,
    notifyTabs,
    refreshSession: () => refreshSession(),
    directoryBlocked: (key: readonly unknown[]) => deniedQueries.has(hashKey(key)),
    updateDenial,
    client,
    extensions,
    routes,
    activeSchool,
    confirmedCapabilities,
    loadedLocale,
    locales,
  }
}
const key: InjectionKey<ReturnType<typeof runtime>> = Symbol('stuhelper')
export function useRuntime() {
  return inject(key)!
}
export function createShell(
  root: Component,
  base: ClientRoute[],
  source: Bundles | LocaleBundleSource,
  { extensions = [], scrollBehavior }: AppOptions,
) {
  const byPath = new Map<string, ClientRoute>()
  for (const r of extensions.flatMap((e) => e.routes ?? [])) byPath.set(r.path, r)
  const replaced = new Set<string>()
  const merged = base.map((r) => {
    const override = byPath.get(r.path)
    if (!override) return r
    replaced.add(r.path)
    return override
  })
  const added = [...byPath.values()].filter((r) => !replaced.has(r.path))
  const catchAll = merged.findIndex((r) => r.path.includes(':pathMatch'))
  const routes =
    catchAll === -1
      ? merged.concat(added)
      : [...merged.slice(0, catchAll), ...added, ...merged.slice(catchAll)]
  const lazy = typeof source.load === 'function' ? (source as LocaleBundleSource) : undefined
  const initial = lazy?.initial ?? (source as Bundles)
  const rt = runtime(extensions, routes, lazy?.locales ?? Object.keys(initial), scrollBehavior)
  const merge = (locale: string, base: Record<string, string>) => {
    const merged = { ...base }
    for (const extension of extensions) Object.assign(merged, extension.i18nBundles?.[locale])
    return merged
  }
  const messages: Bundles = {}
  for (const locale in initial) messages[locale] = merge(locale, initial[locale])
  const i18n = createI18n({
    legacy: false,
    locale: 'zh-CN',
    fallbackLocale: 'zh-CN',
    messages,
    // Dotted keys are literal. A leaf can also be a prefix (capability.auth.local).
    messageResolver: (messages, path) =>
      typeof messages === 'object' && messages !== null && Object.hasOwn(messages, path)
        ? (messages as Record<string, string>)[path]
        : null,
  })
  const pending = new Map<string, Promise<void>>()
  let localeSeq = 0
  let reverting = false
  function revertLocale() {
    // The synchronous watcher restores the document without persisting a failed switch.
    reverting = true
    rt.locale.value = rt.loadedLocale.value
    reverting = false
  }
  function activate(locale: string) {
    rt.loadedLocale.value = locale
    i18n.global.locale.value = locale
    writeStorage('locale', locale)
  }
  const savedLocale = readStorage('locale')
  if (savedLocale && rt.locales.includes(savedLocale)) rt.locale.value = savedLocale
  const stopLocale = watch(
    rt.locale,
    async (locale) => {
      const seq = ++localeSeq
      if (!rt.locales.includes(locale)) return revertLocale()
      document.documentElement.lang = locale
      document.documentElement.dir = direction(locale)
      if (reverting) return
      if (!i18n.global.availableLocales.includes(locale)) {
        if (!lazy) return revertLocale()
        try {
          let request = pending.get(locale)
          if (!request) {
            request = Promise.all([
              lazy.load(locale),
              ...extensions.map((ext) => ext.loadI18nBundle?.(locale) ?? Promise.resolve(undefined)),
            ])
              .then(([bundle, ...extBundles]) => {
                const combined = merge(locale, bundle)
                for (const extra of extBundles) if (extra) Object.assign(combined, extra)
                i18n.global.setLocaleMessage(locale, combined)
              })
              .finally(() => pending.delete(locale))
            pending.set(locale, request)
          }
          await request
        } catch {
          if (seq === localeSeq) revertLocale()
          return
        }
      }
      if (seq === localeSeq) activate(locale)
    },
    { immediate: true, flush: 'sync' },
  )
  if (import.meta.env.VITE_E2E === '1') {
    Object.assign(window, {
      l1Empty: () =>
        rt.client
          .getQueryCache()
          .getAll()
          .every((q) => q.state.data === undefined) && rt.http.cache.size === 0,
      sessionCached: () =>
        rt.client
          .getQueryCache()
          .getAll()
          .some((q) => q.queryKey[0] === 'session' && q.state.data !== undefined),
    })
  }
  const app = createApp(root)
    .provide(key, rt)
    .use(i18n)
    .use(rt.router)
    .use(VueQueryPlugin, { queryClient: rt.client })
  for (const extension of extensions) {
    const cleanup = extension.setup?.({
      http: rt.http,
      onRoute: (listener) => {
        const stop = rt.router.afterEach((to, _from, failure) => {
          if (failure) return
          listener({ matchedPath: to.matched.at(-1)?.path ?? '' })
        })
        app.onUnmount(stop)
        return stop
      },
      onUnmount: (fn) => app.onUnmount(fn),
    })
    if (typeof cleanup === 'function') app.onUnmount(cleanup)
  }
  app.onUnmount(() => {
    localeSeq++
    stopLocale()
  })
  app.onUnmount(rt.disposeTheme)
  app.onUnmount(rt.disposeAuth)
  return app
}
export function useTheme() {
  const { theme, toggleTheme, themeChoice, systemTheme, setThemeChoice } = useRuntime()
  return { theme, toggle: toggleTheme, themeChoice, systemTheme, setThemeChoice }
}
export function useSchoolScope() {
  return useRuntime().school
}
// School-specific queries carry the school in their arguments. Resolving the
// account preference must not invalidate the queries used to resolve it.
function useQueryScope(name: string, args: () => unknown, publicDirectory = false) {
  const { http, scope, principal, locale, sessionEpoch, updateDenial, directoryBlocked } = useRuntime()
  const queryKey = computed<readonly unknown[]>(() => [
    name,
    sessionEpoch.value,
    publicDirectory ? { principal: principal.value?.id ?? '', locale: locale.value } : scope(false),
    args(),
  ])
  return { http, queryKey, updateDenial, directoryBlocked }
}

// The cancellation remains in QueryCache to prevent automatic replay.
// Only the query which actually received a denial should render an alert.
function queryFailure(query: { error: { value: unknown }; isError: { value: boolean } }) {
  const cancellation = computed(() =>
    query.error.value instanceof DenialCancellation ? query.error.value : undefined,
  )
  return {
    cancellation,
    error: computed(() => cancellation.value ? undefined : query.error.value ?? undefined),
    isError: computed(() => !cancellation.value && query.isError.value),
  }
}

export function useScopedQuery<T>(
  name: string,
  fetcher: (api: ReturnType<HttpClient['forQuery']>, ctx: QueryFunctionContext) => Promise<T>,
  args: () => unknown = () => null,
  options: QueryScopeOptions & {
    staleTime?: number
    retryOnMount?: boolean
    refetchOnWindowFocus?: boolean
    refetchInterval?: number
    onDenied?: (error: HttpError, queryKey: readonly unknown[], previous?: HttpError) => void
  } = {},
) {
  const { publicDirectory, recoverAfterDenial = () => true, onDenied, ...queryOptions } = options
  const { http, queryKey, updateDenial, directoryBlocked } = useQueryScope(name, args, publicDirectory)
  const query = useQuery(() => ({
    ...queryOptions,
    queryKey,
    enabled: publicDirectory && directoryBlocked(queryKey.value) ? false : canAutoFetch,
    refetchOnMount: (query: object) => !recoveredDirectories.has(query),
    meta: {
      publicDirectory,
      recoverAfterDenial: recoverAfterDenial === false ? () => false : recoverAfterDenial,
      onDenied(error: HttpError, key: readonly unknown[], previous?: HttpError) {
        updateDenial(error, key, previous)
        onDenied?.(error, key, previous)
      },
    },
    queryFn: (ctx) => fetcher(http.forQuery(ctx), ctx),
  }))
  return { ...query, queryKey, ...queryFailure(query) }
}

export function useScopedPages<T extends { next_cursor?: string }>(options: {
  name: string
  args: () => unknown
  enabled?: () => boolean
  load: (api: ReturnType<HttpClient['forQuery']>, cursor?: string) => Promise<T>
}) {
  const { client } = useRuntime()
  const { http, queryKey, updateDenial } = useQueryScope(options.name, options.args)
  const query = useInfiniteQuery(() => ({
    queryKey,
    enabled: (options.enabled?.() ?? true) ? canAutoFetch : false,
    initialPageParam: '',
    meta: { recoverAfterDenial: () => true, onDenied: updateDenial },
    queryFn: (ctx) => options.load(http.forQuery(ctx), ctx.pageParam || undefined),
    getNextPageParam: (page) => page.next_cursor || undefined,
  }))
  watch(query.error, (error) => {
    if (error instanceof HttpError && error.code === 'directory_cursor_stale')
      void client.resetQueries({ queryKey: queryKey.value, exact: true })
  })
  return { ...query, queryKey, ...queryFailure(query) }
}
export { useScopedPages as useScopedInfiniteQuery }
export type JsonValue =
  string | number | boolean | null | { [key: string]: JsonValue | undefined } | readonly JsonValue[]
export type MutationInput = JsonValue | void | undefined

function canonicalValue(value: unknown, seen: WeakSet<object>): unknown {
  if (
    value === null ||
    typeof value === 'string' ||
    typeof value === 'boolean' ||
    (typeof value === 'number' && Number.isFinite(value))
  )
    return value
  if (typeof value !== 'object' || seen.has(value) || Object.getOwnPropertySymbols(value).length)
    throw new TypeError('Mutation input must be JSON serializable')
  seen.add(value)
  try {
    if (Array.isArray(value)) return Array.from(value, (item) => canonicalValue(item, seen))
    const proto = Object.getPrototypeOf(value)
    if (proto !== Object.prototype && proto !== null)
      throw new TypeError('Mutation input must be a plain object')
    const out: Record<string, unknown> = Object.create(null)
    for (const key of Object.keys(value).sort()) {
      const item = (value as Record<string, unknown>)[key]
      if (item !== undefined) out[key] = canonicalValue(item, seen)
    }
    return out
  } finally {
    seen.delete(value)
  }
}
export function jsonValue(value: unknown): JsonValue {
  return canonicalValue(value, new WeakSet()) as JsonValue
}
export function useScopedMutation<T extends MutationInput = void, Result = void>(
  fn: (http: HttpClient, input: T, key: string) => Promise<Result>,
  options: {
    sensitive?: boolean
    /** A non-secret edit revision for operations whose payload lives outside variables. */
    retryIdentity?: () => number | string
  } = {},
) {
  const { http, sessionEpoch, scope } = useRuntime()
  type Retry = { fingerprint: string; key: string; epoch: number }
  type Call = Readonly<{ epoch: number; signal: AbortSignal; seq: number }>
  // Only the invocation handle goes into MutationCache. Never serialize
  // inputs or retry fingerprints with an observer.
  const submissions = new WeakMap<Call, { input: T; retry: Retry } | { error: unknown }>()
  type Callbacks = MutateOptions<Result, Error, T>
  let pending: Retry | undefined
  let generation = 0

  // TanStack can await onMutate before invoking mutationFn. Each invocation
  // must carry its own original session, even when reset() detaches the observer.
  function capture(input: T): Call {
    const epoch = sessionEpoch.value
    const call = Object.freeze({ epoch, signal: http.binarySignal, seq: ++generation })
    const previous = pending
    pending = undefined
    try {
      const snapshot = input === undefined ? input : (jsonValue(input) as T)
      const identity = options.retryIdentity?.()
      const { principal, school } = scope()
      const fingerprint = JSON.stringify([principal, school, input !== undefined, snapshot, identity])
      const reuse =
        previous?.epoch === epoch &&
        previous.fingerprint === fingerprint &&
        (input !== undefined || identity !== undefined)
      const retry: Retry = {
        fingerprint,
        epoch,
        key: reuse ? previous.key : crypto.randomUUID(),
      }
      submissions.set(call, { input: snapshot, retry })
    } catch (error) {
      // Preserve mutateAsync's rejected promise and mutate's observer error.
      submissions.set(call, { error })
    }
    return call
  }
  function current(call: Call) {
    return !call.signal.aborted && sessionEpoch.value === call.epoch
  }
  function callbacks(call: Call, options?: Callbacks): MutateOptions<Result, Error, Call> | undefined {
    const submission = submissions.get(call)
    if (!options || !submission || 'error' in submission) return
    return {
      onSuccess(data, _, result, context) {
        if (current(call)) options.onSuccess?.(data, submission.input, result, context)
      },
      onError(error, _, result, context) {
        if (current(call)) options.onError?.(error, submission.input, result, context)
      },
      onSettled(data, error, _, result, context) {
        if (current(call)) options.onSettled?.(data, error, submission.input, result, context)
      },
    }
  }
  const mutation = useMutation<Result, Error, Call>({
    ...(options.sensitive ? { networkMode: 'always' as const, retry: false, gcTime: 0 } : {}),
    mutationFn: async (call) => {
      const submission = submissions.get(call)
      if (!submission || !current(call)) throw new DOMException('Session changed', 'AbortError')
      if ('error' in submission) throw submission.error
      const { input, retry } = submission
      let uncertain = false
      try {
        const result = await fn(http, input, retry.key)
        if (!current(call)) throw new DOMException('Session changed', 'AbortError')
        return result
      } catch (error) {
        // An unhandled stale denial would purge the successor via MutationCache.
        if (!current(call) && isTerminalDenial(error) && !error.handled)
          throw new DOMException('Session changed', 'AbortError')
        uncertain = isUncertainMutation(error)
        throw error
      } finally {
        if (uncertain && call.seq === generation && current(call)) pending = retry
      }
    },
  })
  return {
    ...mutation,
    variables: computed(() => {
      const call = mutation.variables.value
      const submission = call && current(call) ? submissions.get(call) : undefined
      return submission && 'input' in submission ? submission.input : undefined
    }),
    mutate(variables: T, options?: Callbacks) {
      const call = capture(variables)
      mutation.mutate(call, callbacks(call, options))
    },
    mutateAsync(variables: T, options?: Callbacks) {
      const call = capture(variables)
      return mutation.mutateAsync(call, callbacks(call, options))
    },
    reset() {
      generation++
      pending = undefined
      mutation.reset()
    },
  } as UseMutationReturnType<Result, Error, T, unknown>
}
export function useCapabilities() {
  const { confirmedCapabilities } = useRuntime()
  const query = useScopedQuery(
    'capabilities',
    async (api) => {
      const result = (await api().GET('/api/v1/system/capabilities')).data!
      confirmedCapabilities.value = result
      return result
    },
    undefined,
    { publicDirectory: true, recoverAfterDenial: (previouslyLoaded) => !previouslyLoaded },
  )
  // Retain the last confirmed public capability list across 403 purges,
  // school switches, and offline logout, shared across component mounts.
  const data = computed<components['schemas']['Capabilities'] | undefined>(
    () => query.data.value ?? confirmedCapabilities.value,
  )
  const has = (cap: string) => data.value?.enabled?.includes(cap) ?? false
  return { ...query, data, has }
}
export function useSession() {
  const {
    principal,
    http,
    sessionEpoch,
    authSeq,
    sessionEnabled,
    logoutUnconfirmed,
    clearSession,
    confirmSession,
    csrf,
    notifyTabs,
    refreshSession,
  } = useRuntime()
  const session = useQuery({
    queryKey: computed(() => ['session', sessionEpoch.value] as const),
    enabled: sessionEnabled,

    queryFn: async (ctx) => {
      const token = csrf()
      const user = (await http.forQuery(ctx)().GET('/api/v1/auth/session')).data!
      if (ctx.queryKey[1] === sessionEpoch.value && !ctx.signal.aborted) {
        confirmSession(user, token)
      }
      return user
    },
  })
  // Keep passwords out of TanStack Mutation variables and MutationCache; disable offline pause/retry.
  const loginSecrets = new WeakMap<object, () => string>()
  const rawLogin = useMutation<void, unknown, { username: string }>({
    networkMode: 'always',
    retry: false,
    gcTime: 0,
    mutationFn: async (vars) => {
      const take = loginSecrets.get(vars)
      loginSecrets.delete(vars)
      if (!take) throw new HttpError(401, 'unauthorized')
      const credentials = { username: vars.username, password: take() }
      try {
        await http.api().POST('/api/v1/auth/login', { body: credentials })
      } finally {
        credentials.password = ''
      }
      authSeq.value++
      logoutUnconfirmed.value = false
      rawLogout.reset()
      clearSession(true)
      notifyTabs()
    },
  })
  function prepareLogin(body: components['schemas']['CredentialsBody']) {
    let secret = body.password
    body.password = ''
    const vars = { username: body.username }
    loginSecrets.set(vars, () => {
      const value = secret
      secret = ''
      return value
    })
    return vars
  }
  const login = {
    isPending: rawLogin.isPending,
    isPaused: rawLogin.isPaused,
    error: rawLogin.error,
    variables: rawLogin.variables,
    reset: rawLogin.reset,
    mutate: (body: components['schemas']['CredentialsBody']) => rawLogin.mutate(prepareLogin(body)),
    mutateAsync: async (body: components['schemas']['CredentialsBody']) => {
      const vars = prepareLogin(body)
      try {
        await rawLogin.mutateAsync(vars)
      } finally {
        loginSecrets.delete(vars)
      }
    },
  }
  // Clear local session state immediately so offline/failed logout cannot leave sensitive views visible.
  // Track logout races with authSeq instead of sessionEpoch because 401/403 cleanup bumps sessionEpoch.
  const rawLogout = useMutation<void, unknown, number>({
    networkMode: 'always',
    retry: false,
    gcTime: 0,
    mutationFn: async (logoutSeq) => {
      try {
        await http.api().POST('/api/v1/auth/logout')
        if (authSeq.value === logoutSeq) {
          logoutUnconfirmed.value = false
          notifyTabs()
        }
      } catch (err) {
        if (err instanceof DOMException && err.name === 'AbortError') return
        if (authSeq.value !== logoutSeq) return
        if (err instanceof HttpError && err.status === 401) {
          logoutUnconfirmed.value = false
          return
        }
        logoutUnconfirmed.value = true
        throw err
      }
    },
  })
  function startLogout() {
    authSeq.value++
    const seq = authSeq.value
    clearSession(false)
    return seq
  }
  const logout = {
    isPending: rawLogout.isPending,
    error: rawLogout.error,
    reset: rawLogout.reset,
    mutate: () => {
      rawLogout.mutate(startLogout())
    },
    mutateAsync: async () => {
      await rawLogout.mutateAsync(startLogout())
    },
  }
  return {
    principal,
    login,
    logout,
    logoutUnconfirmed,
    refresh: refreshSession,
    loading: computed(() => !principal.value && sessionEnabled.value && session.isPending.value),
  }
}
export { default as AccountForm } from './AccountForm.vue'
export { default as ContentGuardSlot } from './ContentGuardSlot.vue'
export { useBinaryPreview } from './binaryPreview'
