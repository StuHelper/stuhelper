import {
  computed,
  createApp,
  inject,
  ref,
  shallowRef,
  watch,
  watchEffect,
  type Component,
  type InjectionKey,
} from 'vue'
import {
  QueryClient,
  VueQueryPlugin,
  useInfiniteQuery,
  useMutation,
  useQuery,
} from '@tanstack/vue-query'
import { createI18n } from 'vue-i18n'
import {
  createRouter,
  createWebHistory,
  useRoute,
  type RouteLocationNormalizedLoaded,
} from 'vue-router'
import { direction, type Bundles } from '@stuhelper/i18n'
import {
  createScopedQueryClient,
  purgeQueryCache,
  HttpClient,
  HttpError,
  GuardChallengeCoordinator,
  Mutation,
  type ClientExtension,
  type ClientRoute,
  type RouteMeta,
  type components,
} from '@stuhelper/client-core'

export { useFormat, isolate } from './format'
export type ThemeChoice = 'system' | 'light' | 'dark'

type User = components['schemas']['Principal']
export interface AppOptions {
  extensions?: ClientExtension[]
}
export function routeAllowed(meta: RouteMeta, user?: User, capabilities: string[] = []) {
  return (
    (!meta.member || !!user) &&
    (!meta.permission || user?.is_super_admin || user?.permissions.includes(meta.permission)) &&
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
export function oidcLoginUrl(returnTo = location.pathname + location.search) {
  return '/api/v1/auth/oidc/login?return_to=' + encodeURIComponent(returnTo)
}
export function createStuHelperRouter(routes: ClientRoute[]) {
  return createRouter({
    history: createWebHistory(import.meta.env.BASE_URL),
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
function runtime(extensions: ClientExtension[], routes: ClientRoute[], messages: Bundles) {
  const principal = shallowRef<User>()
  const router = createStuHelperRouter(routes)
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
  const locale = ref(readStorage('locale') ?? 'zh-CN')
  if (!Object.hasOwn(messages, locale.value)) locale.value = 'zh-CN'
  const sessionEpoch = ref(0)
  const authSeq = ref(0)
  const sessionEnabled = ref(true)
  const logoutUnconfirmed = ref(false)
  function clearSession(refresh: boolean) {
    http.bindSession(undefined)
    observedToken = csrf()
    principal.value = undefined
    http.clear()
    purgeQueryCache(client.getQueryCache())
    client.getMutationCache().clear()
    sessionEnabled.value = refresh
    sessionEpoch.value++
  }
  function confirmSession(user: User, token: string) {
    if (!user?.id || token !== csrf()) {
      clearSession(!!user?.id)
      throw new DOMException('Session changed', 'AbortError')
    }
    const firstConfirmation = !principal.value
    const switched = !!principal.value && principal.value.id !== user.id
    if (switched) clearSession(true)
    observedToken = token
    http.bindSession(token)
    principal.value = user
    authSeq.value++
    // Initial confirmation also covers a return from the OIDC redirect.
    if (firstConfirmation || switched) notifyTabs()
  }
  async function refreshSession() {
    const token = csrf()
    const epoch = sessionEpoch.value
    const { data } = await http.api().GET('/api/v1/auth/session')
    if (epoch !== sessionEpoch.value) throw new DOMException('Session changed', 'AbortError')
    confirmSession(data!, token)
    return data
  }
  let recheckInFlight = false
  function handleAuthError(status: 401 | 403) {
    if (status === 401) {
      clearSession(false)
      return
    }
    // A verified scoped denial keeps the mounted editor and its mutation error.
    purgeQueryCache(client.getQueryCache())
    if (!principal.value || recheckInFlight) return
    recheckInFlight = true
    const seq = authSeq.value
    const epoch = sessionEpoch.value
    void refreshSession()
      .catch(() => {
        if (seq === authSeq.value && epoch === sessionEpoch.value) clearSession(false)
      })
      .finally(() => {
        recheckInFlight = false
      })
  }
  const client = createScopedQueryClient((config) => new QueryClient(config), handleAuthError)
  const csrf = () =>
    document.cookie
      .split('; ')
      .find((c) => c.startsWith('stuhelper_csrf='))
      ?.split('=')[1] ?? ''
  // A permissions-only session recheck must not recreate purged queries.
  const principalId = computed(() => principal.value?.id ?? '')
  const scope = () => ({
    principal: principalId.value,
    school: school.value,
    locale: locale.value,
  })
  const handler = extensions.find((e) => e.guardChallengeHandler)?.guardChallengeHandler
  const http = new HttpClient({
    scope,
    baseUrl: location.origin,
    csrf,
    guard: new GuardChallengeCoordinator(handler),
    onAuthError: handleAuthError,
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
  window.addEventListener('focus', syncTabs)
  window.addEventListener('pageshow', syncTabs)
  function disposeAuth() {
    channel?.close()
    window.removeEventListener('focus', syncTabs)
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
    authSeq,
    sessionEnabled,
    logoutUnconfirmed,
    clearSession,
    confirmSession,
    csrf,
    notifyTabs,
    refreshSession,
    client,
    extensions,
    routes,
    locales: Object.keys(messages),
  }
}
const key: InjectionKey<ReturnType<typeof runtime>> = Symbol('stuhelper')
export function useRuntime() {
  return inject(key)!
}
export function createShell(
  root: Component,
  base: ClientRoute[],
  source: Bundles,
  { extensions = [] }: AppOptions,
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
  const messages = structuredClone(source)
  for (const e of extensions)
    for (const locale in messages) Object.assign(messages[locale], e.i18nBundles?.[locale])
  const rt = runtime(extensions, routes, messages)
  const i18n = createI18n({
    legacy: false,
    flatJson: true,
    locale: rt.locale.value,
    fallbackLocale: 'zh-CN',
    messages,
  })
  watchEffect(() => {
    const locale = rt.locale.value
    document.documentElement.lang = locale
    document.documentElement.dir = direction(locale)
    writeStorage('locale', locale)
    i18n.global.locale.value = locale
  })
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
function useQueryScope(name: string, args: () => unknown) {
  const { http, scope, sessionEpoch } = useRuntime()
  const queryKey = computed(() => [name, sessionEpoch.value, scope(), args()])
  const authError = shallowRef<unknown>()
  let runSeq = 0
  watch(queryKey, () => {
    runSeq++
    authError.value = undefined
  })
  async function read<T>(load: () => Promise<T>) {
    const seq = ++runSeq
    authError.value = undefined
    try {
      return await load()
    } catch (err) {
      // purgeQueryCache clears in-flight queries on 403. Keep the denial on this observer.
      if (seq === runSeq && err instanceof HttpError && err.status === 403) authError.value = err
      throw err
    }
  }
  return { http, queryKey, authError, read }
}

export function useScopedQuery<T>(
  name: string,
  fetcher: (api: ReturnType<HttpClient['forQuery']>) => Promise<T>,
  args: () => unknown = () => null,
  options: { staleTime?: number; refetchOnWindowFocus?: boolean; refetchInterval?: number } = {},
) {
  const { http, queryKey, authError, read } = useQueryScope(name, args)
  const query = useQuery({
    ...options,
    queryKey,
    queryFn: (ctx) => read(() => fetcher(http.forQuery(ctx))),
  })
  return { ...query, error: computed(() => query.error.value ?? authError.value) }
}

export function useScopedPages<T extends { next_cursor?: string }>(options: {
  name: string
  args: () => unknown
  enabled?: () => boolean
  load: (api: ReturnType<HttpClient['forQuery']>, cursor?: string) => Promise<T>
}) {
  const { http, queryKey, authError, read } = useQueryScope(options.name, options.args)
  const query = useInfiniteQuery({
    queryKey,
    enabled: computed(() => options.enabled?.() ?? true),
    initialPageParam: '',
    queryFn: (ctx) => read(() => options.load(http.forQuery(ctx), ctx.pageParam || undefined)),
    getNextPageParam: (page) => page.next_cursor || undefined,
  })
  return { ...query, error: computed(() => query.error.value ?? authError.value) }
}
export { useScopedPages as useScopedInfiniteQuery }
function canonicalValue(value: unknown, seen: WeakSet<object>): unknown | symbol {
  if (value === undefined) return { __stuhelper_undef: true }
  if (value === null || typeof value === 'string' || typeof value === 'boolean') return value
  if (typeof value === 'number') return Number.isFinite(value) ? value : UNSERIALIZABLE
  if (typeof value !== 'object') return UNSERIALIZABLE
  if (seen.has(value)) return UNSERIALIZABLE
  seen.add(value)
  try {
    if (Array.isArray(value)) {
      const out: unknown[] = []
      for (const item of value) {
        const next = canonicalValue(item, seen)
        if (next === UNSERIALIZABLE) return UNSERIALIZABLE
        out.push(next)
      }
      return out
    }
    const proto = Object.getPrototypeOf(value)
    if (proto !== Object.prototype && proto !== null) return UNSERIALIZABLE
    const out: Record<string, unknown> = {}
    for (const k of Object.keys(value).sort()) {
      const v = (value as Record<string, unknown>)[k]
      if (v === undefined) continue
      const next = canonicalValue(v, seen)
      if (next === UNSERIALIZABLE) return UNSERIALIZABLE
      out[k] = next
    }
    return out
  } finally {
    seen.delete(value)
  }
}

const UNSERIALIZABLE = Symbol('unserializable')

function mutationFingerprint(value: unknown): string | undefined {
  const normalized = canonicalValue(value, new WeakSet<object>())
  if (normalized === UNSERIALIZABLE) return undefined
  return JSON.stringify(normalized)
}

export function useScopedMutation<T, Result = void>(
  fn: (http: HttpClient, input: T, key: string) => Promise<Result>,
) {
  const { http, sessionEpoch } = useRuntime()
  let pending: { fingerprint: string; key: string; epoch: number } | undefined
  const mutation = useMutation({
    mutationFn: async (input: T) => {
      const epoch = sessionEpoch.value
      const fingerprint = mutationFingerprint(input)
      const key =
        fingerprint !== undefined && pending?.fingerprint === fingerprint && pending.epoch === epoch
          ? pending.key
          : new Mutation(() => Promise.resolve()).key
      if (pending && pending.key !== key) pending = undefined
      try {
        const result = await fn(http, input, key)
        pending = undefined
        return result
      } catch (err) {
        const uncertain =
          err instanceof HttpError
            ? err.status >= 500
            : !(err instanceof DOMException && err.name === 'AbortError')
        if (uncertain && fingerprint !== undefined && sessionEpoch.value === epoch) {
          pending = { fingerprint, key, epoch }
        } else {
          pending = undefined
        }
        throw err
      }
    },
  })
  const rawReset = mutation.reset
  return {
    ...mutation,
    reset() {
      pending = undefined
      rawReset()
    },
  } as typeof mutation
}
export function useCapabilities() {
  const query = useScopedQuery(
    'capabilities',
    async (api) => (await api().GET('/api/v1/system/capabilities')).data!,
  )
  // Retain the last confirmed public capability list across 403 purges and offline logout.
  const data = computed<components['schemas']['Capabilities'] | undefined>(
    (previous) => query.data.value ?? previous,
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
    loading: computed(() => sessionEnabled.value && session.isPending.value),
  }
}
export { default as AccountForm } from './AccountForm.vue'
export { default as ContentGuardSlot } from './ContentGuardSlot.vue'
