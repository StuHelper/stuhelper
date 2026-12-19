import {
  computed,
  createApp,
  inject,
  ref,
  shallowRef,
  watchEffect,
  onMounted,
  onUnmounted,
  type Component,
  type InjectionKey,
} from 'vue'
import { QueryClient, VueQueryPlugin, useMutation, useQuery } from '@tanstack/vue-query'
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
export function errorKey(error: unknown) {
  return error instanceof HttpError ? 'error.' + error.code : 'error.internal'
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
  // Public feature flags survive a scoped denial so the user can switch schools.
  const capabilities = computed<string[]>((previous) =>
    data.value ? (data.value.enabled ?? []) : (previous ?? []),
  )
  const menus = computed(() => deriveMenus(routes, principal.value, capabilities.value))
  const current = computed(() => matchedRoute(route, principal.value, capabilities.value))
  // Public sign-in options remain available when offline logout purges session queries.
  const localAuth = computed<boolean>(
    (previous) => data.value?.enabled?.includes('auth.local') ?? previous ?? false,
  )
  const oidc = computed<boolean>(
    (previous) => data.value?.enabled?.includes('auth.oidc') ?? previous ?? false,
  )
  return { menus, current, data, localAuth, oidc }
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
function runtime(extensions: ClientExtension[], routes: ClientRoute[], messages: Bundles) {
  const principal = shallowRef<User>()
  const router = createStuHelperRouter(routes)
  const school = computed({
    get() {
      const value = router.currentRoute.value.query.school
      return typeof value === 'string' && value !== '*' ? value.trim() : ''
    },
    set(value: string) {
      const { query, hash } = router.currentRoute.value
      void router.replace({ query: { ...query, school: value.trim() || undefined }, hash })
    },
  })
  const forbidden = ref(false)
  router.afterEach(() => {
    forbidden.value = false
  })
  const theme = ref<'dark' | 'light'>('light')
  const locale = ref(localStorage.getItem('locale') ?? 'zh-CN')
  if (!Object.hasOwn(messages, locale.value)) locale.value = 'zh-CN'
  const sessionEpoch = ref(0)
  const authSeq = ref(0)
  const sessionEnabled = ref(true)
  const logoutUnconfirmed = ref(false)
  function clearSession(refresh: boolean) {
    forbidden.value = false
    principal.value = undefined
    http.clear()
    purgeQueryCache(client.getQueryCache())
    client.getMutationCache().clear()
    sessionEnabled.value = refresh
    sessionEpoch.value++
  }
  let recheckInFlight = false
  function sameGrants(a: User['grants'], b: User['grants']) {
    if (a.length !== b.length) return false
    return a.every(
      (g, i) =>
        g.permission === b[i].permission &&
        g.school === b[i].school &&
        g.campus === b[i].campus &&
        g.module === b[i].module &&
        g.group_id === b[i].group_id,
    )
  }
  function principalChanged(prev: User, next: User) {
    return (
      prev.id !== next.id ||
      prev.username !== next.username ||
      prev.is_super_admin !== next.is_super_admin ||
      prev.consent_required !== next.consent_required ||
      prev.permissions.length !== next.permissions.length ||
      prev.permissions.some((p, i) => p !== next.permissions[i]) ||
      !sameGrants(prev.grants, next.grants)
    )
  }
  function handleAuthError(status: 401 | 403) {
    if (status === 401) {
      clearSession(false)
      return
    }
    forbidden.value = true
    // Purge L1 immediately on 403 without unmounting the page or looping on scoped/consent errors.
    http.clear()
    purgeQueryCache(client.getQueryCache())
    if (!principal.value || recheckInFlight) return
    recheckInFlight = true
    const beforeAuthSeq = authSeq.value
    void http
      .api()
      .GET('/api/v1/auth/session')
      .then(({ data }) => {
        if (!data || authSeq.value !== beforeAuthSeq || !principal.value) return
        if (principalChanged(principal.value, data)) {
          principal.value = data
          authSeq.value++
        }
      })
      .catch(() => {
        // 401 is already handled by HttpClient.onAuthError; ignore transient or aborted rechecks.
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
  })
  return {
    http,
    router,
    forbidden,
    theme,
    scope,
    locale,
    school,
    principal,
    sessionEpoch,
    authSeq,
    sessionEnabled,
    logoutUnconfirmed,
    clearSession,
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
  const routes = base.concat(extensions.flatMap((e) => e.routes ?? []))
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
    localStorage.setItem('locale', locale)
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
  return createApp(root)
    .provide(key, rt)
    .use(i18n)
    .use(rt.router)
    .use(VueQueryPlugin, { queryClient: rt.client })
}
export function useTheme() {
  const { theme } = useRuntime()
  const key = 'stuhelper.theme'
  const system = window.matchMedia?.('(prefers-color-scheme: dark)')
  const sync = () => {
    const saved = localStorage.getItem(key)
    theme.value = saved === 'dark' || saved === 'light' ? saved : system?.matches ? 'dark' : 'light'
  }
  sync()
  watchEffect(() => {
    document.documentElement.dataset.theme = theme.value
    document.documentElement.style.colorScheme = theme.value
  })
  onMounted(() => system?.addEventListener('change', sync))
  onUnmounted(() => system?.removeEventListener('change', sync))
  function toggle() {
    theme.value = theme.value === 'dark' ? 'light' : 'dark'
    localStorage.setItem(key, theme.value)
  }
  return { theme, toggle }
}
export function useSchoolScope() {
  return useRuntime().school
}
export function useScopedQuery<T>(
  name: string,
  fetcher: (api: ReturnType<HttpClient['forQuery']>) => Promise<T>,
  args: () => unknown = () => null,
) {
  const { http, scope, sessionEpoch } = useRuntime()
  return useQuery({
    queryKey: computed(() => [name, sessionEpoch.value, scope(), args()]),
    queryFn: (ctx) => fetcher(http.forQuery(ctx)),
  })
}
export function useScopedMutation<T>(
  fn: (http: HttpClient, input: T, key: string) => Promise<void>,
) {
  const { http } = useRuntime()
  return useMutation({
    mutationFn: (input: T) => new Mutation((key) => fn(http, input, key)).replay(),
  })
}
export function useCapabilities() {
  return useScopedQuery(
    'capabilities',
    async (api) => (await api().GET('/api/v1/system/capabilities')).data!,
  )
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
  } = useRuntime()
  const session = useQuery({
    queryKey: computed(() => ['session', sessionEpoch.value] as const),
    enabled: sessionEnabled,

    queryFn: async (ctx) => {
      const user = (await http.forQuery(ctx)().GET('/api/v1/auth/session')).data!
      if (ctx.queryKey[1] === sessionEpoch.value && !ctx.signal.aborted) {
        principal.value = user
        authSeq.value++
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
        if (authSeq.value === logoutSeq) logoutUnconfirmed.value = false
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
    refresh: () => session.refetch({ throwOnError: true }),
    loading: computed(() => sessionEnabled.value && session.isPending.value),
  }
}
export { default as AccountForm } from './AccountForm.vue'
export { default as LanguagePicker } from './LanguagePicker.vue'
export { default as ContentGuardSlot } from './ContentGuardSlot.vue'
