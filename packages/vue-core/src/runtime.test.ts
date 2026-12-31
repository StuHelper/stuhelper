// @vitest-environment jsdom
import { deferred } from '../../test-utils/deferred'
import { useI18n } from 'vue-i18n'
import { defineComponent, h, nextTick, ref, watch } from 'vue'
import { onlineManager } from '@tanstack/vue-query'
import { describe, expect, it, vi } from 'vitest'
import { DenialCancellation, HttpError, purgeQueryCache } from '@stuhelper/client-core'
import {
  createShell,
  createStuHelperRouter,
  matchedRoute,
  routeAllowed,
  hasGrant,
  hasSchoolGrant,
  errorKey,
  useSession,
  useTheme,
  useBinaryPreview,
  useSchoolScope,
  useNavigation,
  useRuntime,
  useScopedQuery,
  useScopedPages,
  useScopedMutation,
  type MutationInput,
  ContentGuardSlot,
  useErrorText,
} from './index'

describe('shared authentication', () => {
  it('synchronizes two components across login, demotion, logout and revocation', async () => {
    const sessions: ReturnType<typeof useSession>[] = []
    let runtime!: ReturnType<typeof useRuntime>
    let change!: ReturnType<typeof useScopedMutation<void>>
    let role = ''
    let checks = 0
    const user = { id: '1', display_name: 'Demo', permissions: [], grants: [] }
    vi.stubGlobal('fetch', async (r: Request) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/session')) {
        checks++
        return role
          ? Response.json(
              { ...user, username: 'demo', is_super_admin: role === 'admin' },
              { headers: { 'Cache-Control': 'no-store' } },
            )
          : Response.json({ code: 'unauthorized' }, { status: 401 })
      }
      if (path.endsWith('/login')) {
        const body = (await r.json()) as { password: string }
        if (body.password !== 'demo-secret')
          return Response.json({ code: 'unauthorized' }, { status: 401 })
        role = 'admin'
      } else if (path.endsWith('/logout')) role = ''
      else
        return Response.json(
          { code: role ? 'forbidden' : 'unauthorized' },
          { status: role ? 403 : 401 },
        )
      return new Response(null, { status: 204 })
    })
    const Child = defineComponent({
      setup() {
        const session = useSession()
        sessions.push(session)
        runtime = useRuntime()
        change = useScopedMutation(async (http) => {
          await http.api().GET('/api/v1/admin/policies')
        })
        return () => {
          const user = session.principal.value
          return h('span', user ? (user.is_super_admin ? 'admin' : 'member') : '-')
        }
      },
    })
    const host = document.createElement('div')
    const root = defineComponent(() => () => h('div', [h(Child), h(Child)]))
    const app = createShell(
      root,
      [{ path: '/', component: Child, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      app.mount(host)
      await vi.waitFor(() => expect(sessions.every((s) => !s.loading.value)).toBe(true))
      expect(checks).toBe(1)

      // Failed login keeps domain error intact and never stores password in Mutation variables.
      const badInput = { username: 'demo', password: 'wrong-secret' }
      await expect(sessions[0].login.mutateAsync(badInput)).rejects.toMatchObject({ status: 401 })
      expect(badInput.password).toBe('')
      expect('password' in (sessions[0].login.variables.value ?? {})).toBe(false)
      expect(JSON.stringify(sessions[0].login.variables.value ?? {})).not.toContain('wrong-secret')
      expect(sessions[0].login.error.value).toMatchObject({ status: 401 })

      const login = async () =>
        sessions[0].login.mutateAsync({ username: 'demo', password: 'demo-secret' })
      await login()
      expect('password' in (sessions[0].login.variables.value ?? {})).toBe(false)
      expect(JSON.stringify(sessions[0].login.variables.value ?? {})).not.toContain('demo-secret')
      await vi.waitFor(() => expect(host.textContent).toBe('adminadmin'))
      expect(checks).toBe(2)
      runtime.client.setQueryData(['policies'], 'restricted')
      role = 'member'
      await expect(change.mutateAsync()).rejects.toMatchObject({ status: 403 })
      expect(runtime.client.getQueryData(['policies'])).toBeUndefined()
      await vi.waitFor(() => expect(host.textContent).toBe('membermember'))
      expect(checks).toBe(3)
      await sessions[1].logout.mutateAsync()
      await vi.waitFor(() => expect(host.textContent).toBe('--'))
      await login()
      await vi.waitFor(() => expect(host.textContent).toBe('adminadmin'))
      role = ''
      await expect(change.mutateAsync()).rejects.toMatchObject({ status: 401 })
      await vi.waitFor(() => expect(host.textContent).toBe('--'))
      expect(runtime.principal.value).toBeUndefined()
      expect(checks).toBe(4)
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('purges L1 cache immediately on 403 response headers even if page unmounts before body completes', async () => {
    let runtime!: ReturnType<typeof useRuntime>
    let headersArrived!: () => void
    const onHeaders = new Promise<void>((resolve) => {
      headersArrived = resolve
    })
    vi.stubGlobal('fetch', async (r: Request) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/session')) {
        return Response.json(
          { id: '1', username: 'admin', is_super_admin: true, permissions: [], grants: [] },
          { headers: { 'Cache-Control': 'no-store' } },
        )
      }
      headersArrived()
      const stalled = new ReadableStream<Uint8Array>({
        start() {
          // Never closes before component unmount / abort.
        },
      })
      return new Response(stalled, {
        status: 403,
        headers: { 'Content-Type': 'application/problem+json' },
      })
    })
    const Page = defineComponent({
      setup() {
        useSession()
        runtime = useRuntime()
        useScopedQuery('audit', async (api) => (await api().GET('/api/v1/admin/audit-logs')).data!)
        return () => h('div')
      },
    })
    const host = document.createElement('div')
    const app = createShell(
      Page,
      [{ path: '/', component: Page, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      app.mount(host)
      await onHeaders
      runtime.client.setQueryData(['sensitive'], 'cached-secret')
      // Trigger another 403 whose body never finishes, then unmount immediately upon headers.
      let secondHeaders!: () => void
      const waitSecond = new Promise<void>((resolve) => {
        secondHeaders = resolve
      })
      vi.stubGlobal('fetch', async (r: Request) => {
        if (new URL(r.url).pathname.endsWith('/session')) {
          return Response.json({
            id: '1',
            username: 'member',
            is_super_admin: false,
            permissions: [],
            grants: [],
          })
        }
        queueMicrotask(secondHeaders)
        return new Response(
          new ReadableStream<Uint8Array>({
            start() {},
          }),
          { status: 403 },
        )
      })
      void runtime.http
        .api()
        .GET('/api/v1/admin/policies')
        .catch(() => {})
      await waitSecond
      app.unmount()
      expect(runtime.client.getQueryData(['sensitive'])).toBeUndefined()
    } finally {
      vi.unstubAllGlobals()
    }
  })
  it('rejects offline login immediately without pausing, keeping password, or replaying on reconnect', async () => {
    let runtime!: ReturnType<typeof useRuntime>
    let session!: ReturnType<typeof useSession>
    let loginCalls = 0
    vi.stubGlobal('fetch', async (r: Request) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/session')) return Response.json({ code: 'unauthorized' }, { status: 401 })
      if (path.endsWith('/login')) {
        loginCalls++
        throw new TypeError('Failed to fetch')
      }
      return new Response(null, { status: 204 })
    })
    const Page = defineComponent({
      setup() {
        runtime = useRuntime()
        session = useSession()
        return () => h('div')
      },
    })
    const host = document.createElement('div')
    const app = createShell(
      Page,
      [{ path: '/', component: Page, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      app.mount(host)
      await vi.waitFor(() => expect(session.loading.value).toBe(false))
      onlineManager.setOnline(false)
      const creds = { username: 'demo', password: 'offline-secret' }
      await expect(session.login.mutateAsync(creds)).rejects.toThrow()
      expect(loginCalls).toBe(1)
      expect(creds.password).toBe('')
      expect(session.login.isPaused.value).toBe(false)
      expect('password' in (session.login.variables.value ?? {})).toBe(false)
      for (const m of runtime.client.getMutationCache().getAll()) {
        expect(m.state.isPaused).toBe(false)
        expect(JSON.stringify(m.state.variables ?? {})).not.toContain('offline-secret')
      }
      onlineManager.setOnline(true)
      await runtime.client.resumePausedMutations()
      expect(loginCalls).toBe(1)
    } finally {
      onlineManager.setOnline(true)
      app.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('clears local session immediately on offline logout, supports retry (204/401), and ignores stale logout failure after new login', async () => {
    let runtime!: ReturnType<typeof useRuntime>
    let session!: ReturnType<typeof useSession>
    let sessionChecks = 0
    let logoutMode: 'fail' | 'ok' | '401' | 'hang' = 'fail'
    let rejectStaleLogout!: () => void
    let loggedIn = true
    vi.stubGlobal('fetch', async (r: Request) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/session')) {
        sessionChecks++
        return loggedIn
          ? Response.json(
              { id: '1', username: 'admin', is_super_admin: true, permissions: [], grants: [] },
              { headers: { 'Cache-Control': 'no-store' } },
            )
          : Response.json({ code: 'unauthorized' }, { status: 401 })
      }
      if (path.endsWith('/login')) {
        loggedIn = true
        return new Response(null, { status: 204 })
      }
      if (path.endsWith('/logout')) {
        if (logoutMode === 'fail') throw new TypeError('Failed to fetch')
        if (logoutMode === '401') return Response.json({ code: 'unauthorized' }, { status: 401 })
        if (logoutMode === 'hang') {
          return new Promise<Response>((_, reject) => {
            rejectStaleLogout = () => reject(new TypeError('Late network error'))
          })
        }
        loggedIn = false
        return new Response(null, { status: 204 })
      }
      return new Response(null, { status: 204 })
    })
    const Page = defineComponent({
      setup() {
        runtime = useRuntime()
        session = useSession()
        return () => h('span', session.principal.value?.username ?? '-')
      },
    })
    const host = document.createElement('div')
    const app = createShell(
      Page,
      [{ path: '/', component: Page, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      app.mount(host)
      await vi.waitFor(() => expect(host.textContent).toBe('admin'))
      const checksBeforeLogout = sessionChecks
      runtime.client.setQueryData(['audit'], 'secret-rows')

      // 1) Offline logout clears local state synchronously and flags server unconfirmed without probing old session.
      onlineManager.setOnline(false)
      const pendingFail = session.logout.mutateAsync()
      expect(session.principal.value).toBeUndefined()
      expect(runtime.client.getQueryData(['audit'])).toBeUndefined()
      await expect(pendingFail).rejects.toThrow()
      expect(session.logoutUnconfirmed.value).toBe(true)
      expect(sessionChecks).toBe(checksBeforeLogout)

      // 2) Retry returning 204 clears logoutUnconfirmed.
      onlineManager.setOnline(true)
      logoutMode = 'ok'
      await session.logout.mutateAsync()
      expect(session.logoutUnconfirmed.value).toBe(false)

      // 3) Retry returning 401 (already revoked server-side) also clears logoutUnconfirmed.
      logoutMode = 'fail'
      await expect(session.logout.mutateAsync()).rejects.toThrow()
      expect(session.logoutUnconfirmed.value).toBe(true)
      logoutMode = '401'
      await session.logout.mutateAsync()
      expect(session.logoutUnconfirmed.value).toBe(false)

      // 4) Stale in-flight logout failing with network error after a new login must not clear the new session or set logoutUnconfirmed.
      await session.login.mutateAsync({ username: 'demo', password: 'demo-secret' })
      await vi.waitFor(() => expect(host.textContent).toBe('admin'))
      logoutMode = 'hang'
      const stale = session.logout.mutateAsync()
      await vi.waitFor(() => expect(rejectStaleLogout).toBeDefined())
      await session.login.mutateAsync({ username: 'demo', password: 'demo-secret' })
      await vi.waitFor(() => expect(host.textContent).toBe('admin'))
      rejectStaleLogout()
      await stale
      expect(session.principal.value?.username).toBe('admin')
      expect(session.logoutUnconfirmed.value).toBe(false)
    } finally {
      onlineManager.setOnline(true)
      app.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('handles the full logout HTTP response matrix and race conditions', async () => {
    let runtime!: ReturnType<typeof useRuntime>
    let session!: ReturnType<typeof useSession>
    let sessionChecks = 0
    let loggedIn = true
    let responder: () => Promise<Response> = async () => new Response(null, { status: 204 })

    vi.stubGlobal('fetch', async (r: Request) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/session')) {
        sessionChecks++
        return loggedIn
          ? Response.json(
              { id: '1', username: 'admin', is_super_admin: true, permissions: [], grants: [] },
              { headers: { 'Cache-Control': 'no-store' } },
            )
          : Response.json({ code: 'unauthorized' }, { status: 401 })
      }
      if (path.endsWith('/login')) {
        loggedIn = true
        return new Response(null, { status: 204 })
      }
      if (path.endsWith('/logout')) return responder()
      return new Response(null, { status: 204 })
    })

    const Page = defineComponent({
      setup() {
        runtime = useRuntime()
        session = useSession()
        return () => h('span', session.principal.value?.username ?? '-')
      },
    })
    const host = document.createElement('div')
    const app = createShell(
      Page,
      [{ path: '/', component: Page, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    const cases: Array<{
      name: string
      respond: () => Promise<Response>
      expectUnconfirmed: boolean
      expectError?: { status: number; code: string }
      expectNetworkReject?: boolean
    }> = [
      {
        name: '204 success',
        respond: async () => {
          loggedIn = false
          return new Response(null, { status: 204 })
        },
        expectUnconfirmed: false,
      },
      {
        name: '401 unauthorized (already revoked)',
        respond: async () => Response.json({ code: 'unauthorized' }, { status: 401 }),
        expectUnconfirmed: false,
      },
      {
        name: '403 csrf (server session remains live)',
        respond: async () => Response.json({ code: 'csrf' }, { status: 403 }),
        expectUnconfirmed: true,
        expectError: { status: 403, code: 'csrf' },
      },
      {
        name: '403 forbidden',
        respond: async () => Response.json({ code: 'forbidden' }, { status: 403 }),
        expectUnconfirmed: true,
        expectError: { status: 403, code: 'forbidden' },
      },
      {
        name: '500 internal',
        respond: async () => Response.json({ code: 'internal' }, { status: 500 }),
        expectUnconfirmed: true,
        expectError: { status: 500, code: 'internal' },
      },
      {
        name: 'network error',
        respond: async () => {
          throw new TypeError('Failed to fetch')
        },
        expectUnconfirmed: true,
        expectNetworkReject: true,
      },
    ]

    try {
      app.mount(host)
      await vi.waitFor(() => expect(host.textContent).toBe('admin'))

      for (const tc of cases) {
        if (!session.principal.value) {
          await session.login.mutateAsync({ username: 'demo', password: 'demo-secret' })
          await vi.waitFor(() => expect(host.textContent).toBe('admin'))
        }
        runtime.client.setQueryData(['audit'], `secret-${tc.name}`)
        const checksBefore = sessionChecks
        responder = tc.respond
        const attempt = session.logout.mutateAsync()
        // Always clears local state synchronously before the HTTP request settles.
        expect(session.principal.value).toBeUndefined()
        expect(runtime.client.getQueryData(['audit'])).toBeUndefined()
        if (tc.expectError) {
          await expect(attempt).rejects.toMatchObject(tc.expectError)
        } else if (tc.expectNetworkReject) {
          await expect(attempt).rejects.toThrow(TypeError)
        } else {
          await attempt
        }
        expect(session.logoutUnconfirmed.value).toBe(tc.expectUnconfirmed)
        expect(sessionChecks).toBe(checksBefore)
      }

      // Stale logout resolving with 403 csrf after a newer login must be aborted without touching the new session.
      await session.login.mutateAsync({ username: 'demo', password: 'demo-secret' })
      await vi.waitFor(() => expect(host.textContent).toBe('admin'))
      let resolveStale403!: (r: Response) => void
      responder = () =>
        new Promise<Response>((resolve) => {
          resolveStale403 = resolve
        })
      const stale403 = session.logout.mutateAsync()
      await vi.waitFor(() => expect(resolveStale403).toBeDefined())
      await session.login.mutateAsync({ username: 'demo', password: 'demo-secret' })
      await vi.waitFor(() => expect(host.textContent).toBe('admin'))
      resolveStale403(Response.json({ code: 'csrf' }, { status: 403 }))
      await stale403
      expect(session.principal.value?.username).toBe('admin')
      expect(session.logoutUnconfirmed.value).toBe(false)

      // Earlier hanging logout superseded by a newer 204 logout must not flip logoutUnconfirmed back to true.
      let rejectEarlier!: () => void
      responder = () =>
        new Promise<Response>((_, reject) => {
          rejectEarlier = () => reject(new TypeError('Late offline failure'))
        })
      const earlier = session.logout.mutateAsync()
      await vi.waitFor(() => expect(rejectEarlier).toBeDefined())
      responder = async () => {
        loggedIn = false
        return new Response(null, { status: 204 })
      }
      await session.logout.mutateAsync()
      expect(session.logoutUnconfirmed.value).toBe(false)
      rejectEarlier()
      await earlier
      expect(session.logoutUnconfirmed.value).toBe(false)
    } finally {
      onlineManager.setOnline(true)
      app.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('purges L1 on scoped 403 and consent_required without looping or wiping mutation errors, and keeps oidc option after offline logout', async () => {
    let runtime!: ReturnType<typeof useRuntime>
    let session!: ReturnType<typeof useSession>
    let nav!: ReturnType<typeof useNavigation>
    let sessionChecks = 0
    let consentRequired = false
    let loggedIn = true
    let failMode: 'forbidden' | 'consent' = 'forbidden'
    vi.stubGlobal('fetch', async (r: Request) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/capabilities')) {
        return Response.json({ enabled: ['auth', 'auth.oidc', 'auth.local'] })
      }
      if (path.endsWith('/session')) {
        sessionChecks++
        return loggedIn
          ? Response.json(
              {
                id: '1',
                username: 'school-admin',
                display_name: 'School Admin',
                is_super_admin: false,
                permissions: ['platform.policies.read'],
                grants: [
                  {
                    permission: 'platform.policies.read',
                    school: 'east',
                    campus: '*',
                    module: '*',
                    group_id: '*',
                  },
                ],
                consent_required: consentRequired,
                closure_effective_at: null,
              },
              { headers: { 'Cache-Control': 'no-store' } },
            )
          : Response.json({ code: 'unauthorized' }, { status: 401 })
      }
      if (path.endsWith('/policies')) {
        return failMode === 'consent'
          ? Response.json({ code: 'consent_required' }, { status: 403 })
          : Response.json({ code: 'forbidden' }, { status: 403 })
      }
      if (path.endsWith('/logout')) throw new TypeError('Failed to fetch')
      return new Response(null, { status: 204 })
    })
    let mut!: ReturnType<typeof useScopedMutation<void>>
    const Page = defineComponent({
      setup() {
        runtime = useRuntime()
        session = useSession()
        nav = useNavigation()
        mut = useScopedMutation(async (http) => {
          await http.api().GET('/api/v1/admin/policies')
        })
        return () => h('span', session.principal.value?.username ?? '-')
      },
    })
    const host = document.createElement('div')
    const app = createShell(
      Page,
      [{ path: '/', component: Page, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      app.mount(host)
      await vi.waitFor(() => expect(host.textContent).toBe('school-admin'))
      await vi.waitFor(() => expect(nav.oidc.value).toBe(true))
      expect(nav.localAuth.value).toBe(true)

      // Scoped 403 purges L1 immediately, probes /session at most once, stays mounted, and keeps mutation error.
      runtime.client.setQueryData(['policies'], 'east-only')
      const beforeForbidden = sessionChecks
      await expect(mut.mutateAsync()).rejects.toMatchObject({ status: 403, code: 'forbidden' })
      expect(runtime.client.getQueryData(['policies'])).toBeUndefined()
      await vi.waitFor(() => expect(sessionChecks).toBe(beforeForbidden + 1))
      expect(session.principal.value?.username).toBe('school-admin')
      expect(mut.error.value).toMatchObject({ status: 403, code: 'forbidden' })

      // consent_required updates principal.consent_required in place without looping.
      failMode = 'consent'
      consentRequired = true
      const beforeConsent = sessionChecks
      await expect(mut.mutateAsync()).rejects.toMatchObject({
        status: 403,
        code: 'consent_required',
      })
      await vi.waitFor(() => expect(session.principal.value?.consent_required).toBe(true))
      expect(sessionChecks).toBe(beforeConsent + 1)

      // Offline logout preserves ready, localAuth and oidc sign-in options after cache purge.
      onlineManager.setOnline(false)
      loggedIn = false
      await expect(session.logout.mutateAsync()).rejects.toThrow()
      expect(nav.ready.value).toBe(true)
      expect(nav.localAuth.value).toBe(true)
      expect(nav.oidc.value).toBe(true)
    } finally {
      onlineManager.setOnline(true)
      app.unmount()
      vi.unstubAllGlobals()
    }
  })
})
it('authorizes resolved parameter routes, including parent requirements', () => {
  const router = createStuHelperRouter([
    { path: '/courses/:id', component: {}, meta: { title: 'common.home', capability: 'courses' } },
  ])
  const route = router.resolve('/courses/12')
  expect(matchedRoute(route, undefined, ['courses'])?.title).toBe('common.home')
  expect(matchedRoute(route)).toBeUndefined()
  expect(matchedRoute({ matched: [], meta: {} })).toBeUndefined()
  const parent = { ...route.matched[0], meta: { permission: 'platform.roles.read' } }
  expect(
    matchedRoute({ matched: [parent, ...route.matched], meta: route.meta }, undefined, ['courses']),
  ).toBeUndefined()
})
it('uses the domain error code and a generic fallback', () => {
  expect(errorKey(new HttpError(429, 'rate_limited'))).toBe('error.rate_limited')
  expect(errorKey(new Error('offline'))).toBe('error.internal')
})

it('requires the route permission and enabled capability for delegated admins', () => {
  const meta = { title: 'common.home', permission: 'platform.audit.read', capability: 'audit' }
  const member = {
    id: '1',
    username: 'demo',
    display_name: 'Demo',
    permissions: [],
    grants: [],
    is_super_admin: false,
    closure_effective_at: null,
    consent_required: false,
  }
  expect(routeAllowed(meta, member, ['audit'])).toBe(false)
  expect(routeAllowed(meta, { ...member, permissions: [meta.permission] }, ['audit'])).toBe(true)
  expect(routeAllowed(meta, { ...member, is_super_admin: true }, ['audit'])).toBe(true)
  expect(routeAllowed(meta, { ...member, is_super_admin: true }, [])).toBe(false)
})

it('tracks system appearance until an explicit theme is saved, and restores it on remount', async () => {
  const media = Object.assign(new EventTarget(), { matches: true })
  vi.stubGlobal('matchMedia', () => media)
  let appearance!: ReturnType<typeof useTheme>
  const root = defineComponent(() => {
    appearance = useTheme()
    return () => h('div')
  })
  const mount = () => {
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    app.mount(document.createElement('div'))
    return app
  }
  let app = mount()
  try {
    expect(document.documentElement.dataset.theme).toBe('dark')
    media.matches = false
    media.dispatchEvent(new Event('change'))
    expect(appearance.theme.value).toBe('light')
    appearance.toggle()
    expect(localStorage.getItem('stuhelper.theme')).toBe('dark')
    app.unmount()
    app = mount()
    expect(document.documentElement.style.colorScheme).toBe('dark')
    expect(appearance.theme.value).toBe('dark')
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
    localStorage.removeItem('stuhelper.theme')
  }
})

it('uses the route as the only school source and preserves unrelated query and hash', async () => {
  let rt!: ReturnType<typeof useRuntime>
  let school!: ReturnType<typeof useSchoolScope>
  const root = defineComponent(() => {
    rt = useRuntime()
    school = useSchoolScope()
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  app.mount(document.createElement('div'))
  try {
    await rt.router.isReady()
    await rt.router.push('/?school=east&view=all#top')
    expect(rt.scope().school).toBe('east')
    school.value = 'west'
    await vi.waitFor(() =>
      expect(rt.router.currentRoute.value.fullPath).toBe('/?school=west&view=all#top'),
    )
    await rt.router.push('/?school=%20*%20&view=all#top')
    expect(rt.scope().school).toBe('')
    school.value = '*'
    await vi.waitFor(() => expect(rt.router.currentRoute.value.query.school).toBeUndefined())
    await rt.router.push('/')
    expect(school.value).toBe('')
  } finally {
    app.unmount()
  }
})

it('clears stale 403 authError when queryKey changes to a disabled query', async () => {
  const keyArg = ref('denied')
  let pages!: ReturnType<typeof useScopedPages<{ next_cursor: string }>>
  vi.stubGlobal('fetch', async () => Response.json({ code: 'forbidden' }, { status: 403 }))
  const root = defineComponent(() => {
    pages = useScopedPages({
      name: 'test-pages',
      args: () => keyArg.value,
      enabled: () => keyArg.value !== 'off',
      load: async () => {
        throw new HttpError(403, 'forbidden')
      },
    })
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  app.mount(document.createElement('div'))
  try {
    await vi.waitFor(() => expect(pages.error.value).toBeInstanceOf(HttpError))
    keyArg.value = 'off'
    await vi.waitFor(() => expect(pages.error.value).toBeUndefined())
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

describe('useScopedMutation idempotency retry reuse', () => {
  function mountMutation<T extends MutationInput>(
    run: (http: ReturnType<typeof useRuntime>['http'], input: T, key: string) => Promise<void>,
    options?: Parameters<typeof useScopedMutation<T>>[1],
  ) {
    let runtime!: ReturnType<typeof useRuntime>
    let mut!: ReturnType<typeof useScopedMutation<T>>
    const root = defineComponent(() => {
      runtime = useRuntime()
      mut = useScopedMutation(run, options)
      return () => h('div')
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    app.mount(document.createElement('div'))
    return { runtime, mut, unmount: () => app.unmount() }
  }

  it.each([false, true])('never executes queued writes or callbacks after session clear (synchronous reset %s)', async (reset) => {
    const run = vi.fn(async () => {})
    const callbacks = { onSuccess: vi.fn(), onError: vi.fn(), onSettled: vi.fn() }
    const ctx = mountMutation<void>(run)
    const stop = reset ? watch(ctx.runtime.sessionEpoch, () => ctx.mut.reset(), { flush: 'sync' }) : undefined
    try {
      const first = ctx.mut.mutateAsync(undefined, callbacks)
      ctx.mut.mutate(undefined, callbacks)
      const last = ctx.mut.mutateAsync(undefined, callbacks)
      ctx.runtime.clearSession(false)
      await expect(first).rejects.toMatchObject({ name: 'AbortError' })
      await expect(last).rejects.toMatchObject({ name: 'AbortError' })
      expect(run).not.toHaveBeenCalled()
      for (const callback of Object.values(callbacks)) expect(callback).not.toHaveBeenCalled()
      await ctx.mut.mutateAsync(undefined, callbacks)
      expect(run).toHaveBeenCalledOnce()
      expect(callbacks.onSuccess).toHaveBeenCalledOnce()
      expect(callbacks.onSettled).toHaveBeenCalledOnce()
      expect(callbacks.onError).not.toHaveBeenCalled()
    } finally {
      stop?.()
      ctx.unmount()
    }
  })

  it('does not rebind a detached write to the next session or consume its invocation', async () => {
    const seen: string[] = []
    const ctx = mountMutation<string>(async (_, id) => { seen.push(id) })
    try {
      const first = ctx.mut.mutateAsync('old')
      ctx.mut.reset()
      ctx.runtime.clearSession(false)
      const next = ctx.mut.mutateAsync('new')
      await expect(first).rejects.toMatchObject({ name: 'AbortError' })
      await next
      expect(seen).toEqual(['new'])
    } finally { ctx.unmount() }
  })

  it.each(['success', 'error'])('suppresses per-call callbacks on a late %s', async (outcome) => {
    const started = deferred<void>()
    const finish = deferred<void>()
    const ctx = mountMutation<void>(async () => {
      started.resolve()
      return finish.promise
    })
    const callbacks = { onSuccess: vi.fn(), onError: vi.fn(), onSettled: vi.fn() }
    try {
      const result = ctx.mut.mutateAsync(undefined, callbacks)
      await started.promise
      ctx.runtime.clearSession(false)
      if (outcome === 'success') finish.resolve()
      else finish.reject(new Error('late'))
      await expect(result).rejects.toBeDefined()
      for (const callback of Object.values(callbacks)) expect(callback).not.toHaveBeenCalled()
    } finally { ctx.unmount() }
  })

  it('captures independent JSON snapshots and passes the public variables to callbacks', async () => {
    const seen: number[] = []
    const ctx = mountMutation<{ nested: { value: number } }>(async (_, input) => {
      seen.push(input.nested.value)
    })
    const input = ref({ nested: { value: 1 } })
    const success = vi.fn()
    const settled = vi.fn()
    try {
      const first = ctx.mut.mutateAsync(input.value)
      input.value.nested.value++
      const next = ctx.mut.mutateAsync(input.value, { onSuccess: success, onSettled: settled })
      input.value.nested.value++
      await Promise.all([first, next])
      expect(seen).toEqual([1, 2])
      expect(ctx.mut.variables.value).toEqual({ nested: { value: 2 } })
      expect(success.mock.calls[0][1]).toEqual(ctx.mut.variables.value)
      expect(settled.mock.calls[0][2]).toEqual(ctx.mut.variables.value)
    } finally { ctx.unmount() }
  })

  it.each([[0, true], [408, true], [409, false], [429, false], [503, true], ['abort', false]] as const)(
    'classifies %s consistently for manual retries', async (status, reuse) => {
      const keys: string[] = []
      const ctx = mountMutation<string>(async (_, _input, key) => {
        keys.push(key)
        if (keys.length === 1)
          throw status === 'abort' ? new DOMException('Cancelled', 'AbortError') : new HttpError(status, 'failed')
      })
      try {
        await expect(ctx.mut.mutateAsync('one')).rejects.toBeDefined()
        await ctx.mut.mutateAsync('one')
        expect(keys[0] === keys[1]).toBe(reuse)
      } finally { ctx.unmount() }
    },
  )

  it('binds sensitive closure retries to a non-secret edit revision', async () => {
    let revision = 0
    const keys: string[] = []
    const ctx = mountMutation<void>(async (_http, _input, key) => {
      keys.push(key)
      throw new HttpError(408, 'timeout')
    }, { sensitive: true, retryIdentity: () => revision })
    try {
      await expect(ctx.mut.mutateAsync()).rejects.toMatchObject({ status: 408 })
      await expect(ctx.mut.mutateAsync()).rejects.toMatchObject({ status: 408 })
      revision++
      await expect(ctx.mut.mutateAsync()).rejects.toMatchObject({ status: 408 })
      expect(keys[0]).toBe(keys[1])
      expect(keys[1]).not.toBe(keys[2])
      expect(ctx.mut.variables.value).toBeUndefined()
    } finally { ctx.unmount() }
  })

  it('uses fresh keys for unversioned void closures without caching secrets in MutationCache', async () => {
    let reason = 'private-first'
    const keys: string[] = []
    const ctx = mountMutation<void>(async (http, _input, key) => {
      await http.api().PUT('/api/v1/admin/policies/{key}', {
        params: { path: { key: 'one' }, header: { 'Idempotency-Key': key } },
        body: { expected_revision: 1, reason, value: true },
      })
    }, { sensitive: true })
    vi.stubGlobal('fetch', async (request: Request) => {
      keys.push(request.headers.get('Idempotency-Key')!)
      throw new TypeError('network')
    })
    const send = async () => {
      await expect(ctx.mut.mutateAsync()).rejects.toThrow('network')
      for (const mutation of ctx.runtime.client.getMutationCache().getAll())
        expect(JSON.stringify(mutation.state)).not.toContain('private-')
    }
    try {
      await send()
      reason = 'private-edited'
      await send()
      expect(keys[0]).toBeTruthy()
      expect(keys[1]).not.toBe(keys[0])
    } finally {
      ctx.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('does not let a late unhandled denial purge the new session', async () => {
    const started = deferred<void>()
    const finish = deferred<void>()
    const ctx = mountMutation<string>(async () => {
      started.resolve()
      return finish.promise
    })
    try {
      const result = ctx.mut.mutateAsync('old')
      await started.promise
      expect(ctx.mut.variables.value).toBe('old')
      ctx.runtime.clearSession(false)
      ctx.runtime.client.setQueryData(['next'], 'new')
      finish.reject(new HttpError(403, 'forbidden'))
      await expect(result).rejects.toMatchObject({ name: 'AbortError' })
      expect(ctx.runtime.client.getQueryData(['next'])).toBe('new')
      expect(ctx.mut.variables.value).toBeUndefined()
    } finally { ctx.unmount() }
  })

  it('checks the session again between success and settled callbacks', async () => {
    const ctx = mountMutation<string>(async () => {})
    const settled = vi.fn()
    try {
      await ctx.mut.mutateAsync('ok', {
        onSuccess: () => ctx.runtime.clearSession(false),
        onSettled: settled,
      })
      expect(settled).not.toHaveBeenCalled()
    } finally { ctx.unmount() }
  })

  it.each(['network', '503'])(
    'reuses the write key after a concurrent preview denial and %s',
    async (mode) => {
      const keys: string[] = []
      const response = deferred<Response>()
      const ctx = mountMutation<{ id: string }>(async (http, { id }, key) => {
        await http.api().POST('/api/v1/resources/{id}/submit', {
          params: { path: { id }, header: { 'Idempotency-Key': key } },
          body: { expected_revision: 1 },
        })
      })
      const rt = ctx.runtime
      const user = {
        id: 'one',
        username: 'one',
        display_name: 'One',
        permissions: [],
        grants: [],
        is_super_admin: false,
        consent_required: false,
        closure_effective_at: null,
      }
      document.cookie = 'stuhelper_csrf=stable; Path=/'
      rt.confirmSession(user, rt.csrf())
      vi.stubGlobal('fetch', async (r: Request) => {
        if (r.url.endsWith('/session')) return Response.json(user)
        if (r.method === 'GET') return new Response(null, { status: 403 })
        keys.push(r.headers.get('Idempotency-Key')!)
        return keys.length === 1 ? response.promise : Response.json({ revision: 2 })
      })
      try {
        const first = ctx.mut.mutateAsync({ id: 'resource' })
        await vi.waitFor(() => expect(keys).toHaveLength(1))
        await expect(
          rt.http.preview('/api/v1/groups/images/abc', new AbortController().signal),
        ).rejects.toMatchObject({ status: 403 })
        await vi.waitFor(() => expect(rt.authSeq.value).toBe(2))
        if (mode === '503') response.resolve(new Response(null, { status: 503 }))
        else response.reject(new TypeError('network'))
        await expect(first).rejects.toMatchObject(
          mode === '503' ? { status: 503 } : { name: 'TypeError' },
        )
        await ctx.mut.mutateAsync({ id: 'resource' })
        expect(keys[0]).toBeTruthy()
        expect(keys[1]).toBe(keys[0])
      } finally {
        ctx.unmount()
        vi.unstubAllGlobals()
        document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
      }
    },
  )

  it('reuses key on network and 5xx retries with canonical key order, and rotates on success', async () => {
    const keys: string[] = []
    let outcome: 'network' | '503' | 'ok' = 'network'
    const ctx = mountMutation<{ a: number; b: number }>(async (_http, _input, key) => {
      keys.push(key)
      if (outcome === 'network') throw new TypeError('Failed to fetch')
      if (outcome === '503') throw new HttpError(503, 'internal')
    })
    try {
      await expect(ctx.mut.mutateAsync({ b: 2, a: 1 })).rejects.toThrow(TypeError)
      await expect(ctx.mut.mutateAsync({ a: 1, b: 2 })).rejects.toThrow(TypeError)
      expect(keys[1]).toBe(keys[0])

      outcome = '503'
      await expect(ctx.mut.mutateAsync({ b: 2, a: 1 })).rejects.toMatchObject({ status: 503 })
      expect(keys[2]).toBe(keys[0])

      outcome = 'ok'
      await ctx.mut.mutateAsync({ a: 1, b: 2 })
      expect(keys[3]).toBe(keys[0])

      await ctx.mut.mutateAsync({ a: 1, b: 2 })
      expect(keys[4]).not.toBe(keys[0])
    } finally {
      ctx.unmount()
    }
  })

  it('rotates key on changed payload, 4xx error, explicit reset and session change', async () => {
    const keys: string[] = []
    let nextError: Error | undefined
    const ctx = mountMutation<{ value: number }>(async (_http, _input, key) => {
      keys.push(key)
      if (nextError) throw nextError
    })
    try {
      nextError = new HttpError(503, 'internal')
      await expect(ctx.mut.mutateAsync({ value: 1 })).rejects.toMatchObject({ status: 503 })
      await expect(ctx.mut.mutateAsync({ value: 2 })).rejects.toMatchObject({ status: 503 })
      expect(keys[1]).not.toBe(keys[0])

      nextError = new HttpError(409, 'conflict')
      await expect(ctx.mut.mutateAsync({ value: 2 })).rejects.toMatchObject({ status: 409 })
      expect(keys[2]).toBe(keys[1])
      await expect(ctx.mut.mutateAsync({ value: 2 })).rejects.toMatchObject({ status: 409 })
      expect(keys[3]).not.toBe(keys[2])

      nextError = new HttpError(422, 'invalid')
      await expect(ctx.mut.mutateAsync({ value: 2 })).rejects.toMatchObject({ status: 422 })
      nextError = undefined
      await ctx.mut.mutateAsync({ value: 2 })
      expect(keys[5]).not.toBe(keys[4])

      nextError = new HttpError(503, 'internal')
      await expect(ctx.mut.mutateAsync({ value: 3 })).rejects.toMatchObject({ status: 503 })
      ctx.mut.reset()
      nextError = undefined
      await ctx.mut.mutateAsync({ value: 3 })
      expect(keys[7]).not.toBe(keys[6])

      nextError = new HttpError(503, 'internal')
      await expect(ctx.mut.mutateAsync({ value: 4 })).rejects.toMatchObject({ status: 503 })
      ctx.runtime.clearSession(false)
      nextError = undefined
      await ctx.mut.mutateAsync({ value: 4 })
      expect(keys[9]).not.toBe(keys[8])
    } finally {
      ctx.unmount()
    }
  })

  it('rejects non-serializable values before performing a write', async () => {
    const run = vi.fn()
    const ctx = mountMutation<MutationInput>(run)
    try {
      const cycle: Record<string, unknown> = {}
      cycle.self = cycle
      for (const input of [() => {}, Symbol(), new Date(), { fn: () => {} }, NaN, cycle]) {
        await expect(ctx.mut.mutateAsync(input as MutationInput)).rejects.toThrow(TypeError)
      }
      expect(run).not.toHaveBeenCalled()
    } finally {
      ctx.unmount()
    }
  })
})

it('lets extension routes override matching base paths while preserving other routes', () => {
  let routes: ReturnType<typeof useRuntime>['routes'] = []
  const BaseHome = defineComponent(() => () => h('span', 'base-home'))
  const BaseAbout = defineComponent(() => () => h('span', 'base-about'))
  const ExtHome = defineComponent(() => () => h('span', 'ext-home'))
  const ExtExtra = defineComponent(() => () => h('span', 'ext-extra'))
  const Root = defineComponent({
    setup() {
      routes = useRuntime().routes
      return () => h('div')
    },
  })
  const app = createShell(
    Root,
    [
      { path: '/', component: BaseHome, meta: { title: 'common.home' } },
      { path: '/about', component: BaseAbout, meta: { title: 'common.language' } },
      { path: '/:pathMatch(.*)*', component: BaseHome, meta: { title: 'error.not_found' } },
    ],
    { 'zh-CN': {} },
    {
      extensions: [
        {
          id: 'test.web',
          routes: [
            { path: '/', component: ExtHome, meta: { title: 'common.theme' } },
            { path: '/extra', component: ExtExtra, meta: { title: 'common.cancel' } },
          ],
        },
      ],
    },
  )
  app.mount(document.createElement('div'))
  try {
    expect(routes.map((r) => [r.path, r.meta.title])).toEqual([
      ['/', 'common.theme'],
      ['/about', 'common.language'],
      ['/extra', 'common.cancel'],
      ['/:pathMatch(.*)*', 'error.not_found'],
    ])
  } finally {
    app.unmount()
  }
})

describe('session confirmation boundaries', () => {
  it('reconciles channel, focus and pageshow changes and disposes listeners', async () => {
    let signal!: () => void
    const close = vi.fn()
    vi.stubGlobal(
      'BroadcastChannel',
      class {
        constructor(name: string) {
          expect(name).toBe('stuhelper:auth')
        }
        set onmessage(cb: () => void) {
          signal = cb
        }
        postMessage = vi.fn()
        close = close
      },
    )
    let id = 'one'
    document.cookie = 'stuhelper_csrf=one'
    vi.stubGlobal('fetch', async () => Response.json({ id }))
    let rt!: ReturnType<typeof useRuntime>
    const root = defineComponent(() => {
      rt = useRuntime()
      useSession()
      return () => h('div')
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      app.mount(document.createElement('div'))
      await vi.waitFor(() => expect(rt.principal.value?.id).toBe(id))
      for (const event of ['channel', 'focus', 'pageshow']) {
        rt.client.setQueryData(['private'], id)
        const epoch = rt.sessionEpoch.value
        id = event
        document.cookie = 'stuhelper_csrf=' + id
        if (event === 'channel') signal()
        else window.dispatchEvent(new Event(event))
        expect(rt.client.getQueryData(['private'])).toBeUndefined()
        expect(rt.sessionEpoch.value).toBeGreaterThan(epoch)
        await vi.waitFor(() => expect(rt.principal.value?.id).toBe(id))
      }
    } finally {
      app.unmount()
      document.cookie = 'stuhelper_csrf=; Max-Age=0'
      vi.unstubAllGlobals()
    }
    expect(close).toHaveBeenCalledOnce()
  })

  it.each(['switch', 'offline', 'server', 'lost'])(
    'purges stale state on 403 recheck: %s',
    async (mode) => {
      let initial = true
      vi.stubGlobal('fetch', async (request: Request) => {
        if (!request.url.endsWith('/session')) return Response.json({}, { status: 403 })
        if (initial) return Response.json({ id: 'one' })
        if (mode === 'offline') throw new TypeError('network')
        if (mode === 'server') return Response.json({}, { status: 503 })
        if (mode === 'lost') return Response.json({}, { status: 401 })
        return Response.json({ id: 'two' })
      })
      let rt!: ReturnType<typeof useRuntime>
      const root = defineComponent(() => {
        rt = useRuntime()
        useSession()
        return () => h('div')
      })
      const app = createShell(
        root,
        [{ path: '/', component: root, meta: { title: 'common.home' } }],
        { 'zh-CN': {} },
        {},
      )
      try {
        app.mount(document.createElement('div'))
        await vi.waitFor(() => expect(rt.principal.value?.id).toBe('one'))
        initial = false
        const epoch = rt.sessionEpoch.value
        rt.client.setQueryData(['profile'], 'old')
        rt.client.getMutationCache().build(rt.client, { mutationKey: ['private'] })
        await expect(rt.http.api().GET('/api/v1/admin/policies')).rejects.toThrow()
        await vi.waitFor(() => expect(rt.sessionEpoch.value).toBeGreaterThan(epoch))
        expect(rt.principal.value?.id).toBe(mode === 'switch' ? 'two' : undefined)
        expect(rt.client.getQueryData(['profile'])).toBeUndefined()
        expect(rt.client.getMutationCache().getAll()).toHaveLength(0)
      } finally {
        app.unmount()
        vi.unstubAllGlobals()
      }
    },
  )
})

describe('runtime boundaries', () => {
  const grant = {
    permission: 'items.read',
    school: 'east',
    campus: '*',
    module: 'items',
    group_id: '*',
  }
  const user = {
    id: 'u',
    username: 'user',
    display_name: 'User',
    permissions: ['items.read'],
    grants: [grant],
    is_super_admin: true,
    consent_required: false,
    closure_effective_at: null,
  }
  describe('public directory recovery', () => {
    function mountBatch(
      mode: 'recover' | 'denied' | 'both' | 'rejected-recovery' | 'pending' | 'network' = 'recover',
    ) {
      const session = deferred<Response>()
      const stalled = deferred<Response>()
      const body = deferred<{ code: string }>()
      const visible = ref(true)
      const args = ref(0)
      let rt!: ReturnType<typeof useRuntime>
      let directory!: ReturnType<typeof useScopedQuery>
      let ordinary!: ReturnType<typeof useScopedQuery>
      let direct!: ReturnType<typeof useScopedQuery>
      let checks = 0
      let schools = 0
      let reads = 0
      const loaded = vi.fn(async () => 'public')
      const adjacent = vi.fn(() => stalled.promise)
      const optOut = vi.fn(() => stalled.promise)
      const denied = () => {
        const response = new Response(null, { status: 403 })
        response.json = () => body.promise
        return response
      }
      vi.stubGlobal('fetch', async (request: Request) => {
        if (request.url.endsWith('/session'))
          return ++checks === 1 ? session.promise : Response.json(user)
        if (request.url.endsWith('/schools')) {
          schools++
          if (schools === 1) return mode === 'denied' || mode === 'both' ? denied() : stalled.promise
          if (schools === 2) {
            if (mode === 'rejected-recovery') return denied()
            if (mode === 'pending') return stalled.promise
            if (mode === 'network') throw new TypeError('offline')
          }
          return Response.json([{ slug: 'west' }])
        }
        if (request.url.endsWith('/images/abc')) return new Response(null, { status: 403 })
        if (++reads > 1) return Response.json({})
        return denied()
      })
      const Directory = defineComponent(() => {
        directory = useScopedQuery(
          'directory',
          async (api) => (await api().GET('/api/v1/schools')).data!,
          () => args.value,
          { publicDirectory: true },
        )
        return () => h('span')
      })
      const root = defineComponent(() => {
        rt = useRuntime()
        rt.confirmSession(user, rt.csrf())
        rt.http.cache.set('private', 'tag', 'private')
        rt.client.setQueryData(['private'], 'secret')
        useScopedQuery('loaded', loaded)
        ordinary = useScopedQuery('ordinary', adjacent)
        useScopedQuery('opt-out', optOut, undefined, {
          publicDirectory: true,
          recoverAfterDenial: () => false,
        })
        if (mode !== 'denied')
          direct = useScopedQuery('direct', async (api) => (await api().GET('/api/v1/admin/policies')).data!)
        return () => h('div', visible.value && rt.principal.value?.id === user.id
          ? [h(Directory), h(Directory)]
          : [])
      })
      const app = createShell(
        root,
        [{ path: '/', component: root, meta: { title: 'common.home' } }],
        { 'zh-CN': {} },
        {},
      )
      app.mount(document.createElement('div'))
      return {
        rt, visible, args, session, body, adjacent, optOut, loaded,
        get directory() { return directory },
        get direct() { return direct },
        get ordinary() { return ordinary },
        counts: () => ({ schools, reads, checks }),
        close() {
          app.unmount()
          history.replaceState({}, '', '/')
          body.resolve({ code: 'forbidden' })
          stalled.resolve(Response.json([]))
          session.resolve(Response.json(user))
          vi.unstubAllGlobals()
        },
      }
    }

    it('clears both caches on headers and releases exactly one sibling request after confirmation', async () => {
      const batch = mountBatch()
      try {
        const { rt } = batch
        await vi.waitFor(() => expect(batch.counts().checks).toBe(1))
        expect(rt.http.cache.size).toBe(0)
        expect(rt.client.getQueryCache().getAll().every((q) => q.state.data === undefined)).toBe(true)
        expect(batch.direct.error.value).toBeInstanceOf(HttpError)
        expect(batch.directory.cancellation.value).toBeInstanceOf(DenialCancellation)
        expect(batch.ordinary.cancellation.value).toBeInstanceOf(DenialCancellation)
        for (const sibling of [batch.directory, batch.ordinary]) {
          expect(sibling.error.value).toBeUndefined()
          expect(sibling.isError.value).toBe(false)
          expect(rt.client.getQueryState(sibling.queryKey.value)?.error).toBe(sibling.cancellation.value)
        }
        expect(batch.direct.isError.value).toBe(true)
        const key = batch.directory.queryKey.value
        expect(key[2]).toEqual({ principal: user.id, locale: 'zh-CN' })
        expect(batch.counts()).toEqual({ schools: 1, reads: 1, checks: 1 })
        batch.session.resolve(Response.json(user))
        await vi.waitFor(() => expect(batch.directory.data.value).toEqual([{ slug: 'west' }]))
        expect(batch.directory.error.value).toBeUndefined()
        expect(batch.counts()).toEqual({ schools: 2, reads: 1, checks: 1 })
        expect(batch.adjacent).toHaveBeenCalledOnce()
        expect(batch.optOut).toHaveBeenCalledOnce()
        expect(batch.ordinary.cancellation.value).toBeInstanceOf(DenialCancellation)
        await rt.router.replace('/?school=east')
        expect(batch.directory.queryKey.value).toEqual(key)
        expect(batch.counts().schools).toBe(2)
      } finally {
        batch.close()
      }
    })

    it.each(['denied', 'both'] as const)('never replays a directly denied directory (%s)', async (mode) => {
      const batch = mountBatch(mode)
      try {
        await vi.waitFor(() => expect(batch.counts().checks).toBe(1))
        expect(batch.directory.error.value).toBeInstanceOf(HttpError)
        batch.session.resolve(Response.json(user))
        await vi.waitFor(() => expect(batch.rt.authSeq.value).toBe(2))
        batch.body.resolve({ code: 'forbidden' })
        batch.visible.value = false
        await nextTick()
        batch.visible.value = true
        await nextTick()
        expect(batch.directory.error.value).toMatchObject({ status: 403 })
        expect(batch.counts().schools).toBe(1)
      } finally {
        batch.close()
      }
    })

    it.each(['revoked', 'switch', 'consent', 'offline', 'unmounted', 'different-key'] as const)(
      'discards the cancelled directory budget on %s',
      async (change) => {
        const batch = mountBatch()
        try {
          await vi.waitFor(() => expect(batch.counts().checks).toBe(1))
          if (change === 'unmounted') batch.visible.value = false
          if (change === 'different-key') batch.args.value++
          if (change === 'offline') batch.session.reject(new TypeError('offline'))
          else batch.session.resolve(Response.json({
            ...user,
            id: change === 'switch' ? 'other' : user.id,
            is_super_admin: change !== 'revoked',
            consent_required: change === 'consent',
          }))
          await vi.waitFor(() => expect(batch.rt.authSeq.value > 1 || !batch.rt.principal.value).toBe(true))
          await nextTick()
          expect(batch.counts().schools).toBe(change === 'different-key' ? 2 : 1)
          if (change === 'unmounted' || change === 'different-key') {
            batch.visible.value = true
            batch.args.value = 0
            await nextTick()
            expect(batch.directory.cancellation.value).toBeInstanceOf(DenialCancellation)
          }
        } finally {
          batch.close()
        }
      },
    )

    it.each(['pending', 'network', 'recover'] as const)(
      'does not revive a spent directory budget on remount (%s)',
      async (mode) => {
        const batch = mountBatch(mode)
        try {
          await vi.waitFor(() => expect(batch.counts().checks).toBe(1))
          batch.session.resolve(Response.json(user))
          await vi.waitFor(() => expect(batch.counts().schools).toBe(2))
          batch.visible.value = false
          await nextTick()
          batch.visible.value = true
          await nextTick()
          expect(batch.counts().schools).toBe(2)
          if (mode !== 'recover') {
            await batch.directory.refetch()
            expect(batch.counts().schools).toBe(3)
            expect(batch.directory.data.value).toEqual([{ slug: 'west' }])
          }
        } finally {
          batch.close()
        }
      },
    )

    it('ignores confirmation superseded while its response body was streaming', async () => {
      const batch = mountBatch()
      const stream = new TransformStream<Uint8Array, Uint8Array>()
      const writer = stream.writable.getWriter()
      try {
        await vi.waitFor(() => expect(batch.counts().checks).toBe(1))
        batch.session.resolve(new Response(stream.readable, {
          headers: { 'Content-Type': 'application/json' },
        }))
        await writer.write(new TextEncoder().encode(JSON.stringify({ ...user, id: 'superseded' })))
        await expect(batch.rt.http.preview('/api/v1/groups/images/abc', new AbortController().signal))
          .rejects.toMatchObject({ status: 403 })
        await expect(writer.closed).rejects.toMatchObject({ name: 'AbortError' })
        await vi.waitFor(() => expect(batch.counts().checks).toBe(2))
        expect(batch.rt.principal.value?.id).toBe(user.id)
        expect(batch.counts().schools).toBe(2)
      } finally {
        batch.close()
      }
    })

    it('does not start a second recovery wave when the recovery itself returns 403', async () => {
      const batch = mountBatch('rejected-recovery')
      try {
        await vi.waitFor(() => expect(batch.counts().checks).toBe(1))
        batch.session.resolve(Response.json(user))
        await vi.waitFor(() => expect(batch.rt.authSeq.value).toBe(3))
        expect(batch.directory.error.value).toMatchObject({ status: 403 })
        expect(batch.counts()).toEqual({ schools: 2, checks: 2, reads: 1 })
        expect(batch.loaded).toHaveBeenCalledTimes(2)
        expect(batch.adjacent).toHaveBeenCalledOnce()
        expect(batch.optOut).toHaveBeenCalledOnce()
        expect(batch.rt.client.getQueryData(['private'])).toBeUndefined()
      } finally {
        batch.close()
      }
    })
  })

  it('requires one covering grant, including every resource dimension', () => {
    const broad = { ...user, is_super_admin: false, grants: [{ ...grant, module: '*' }] }
    expect(hasSchoolGrant(broad, grant.permission)).toBe(true)
    expect(hasGrant(broad, grant.permission, { school_slug: 'east' })).toBe(true)
    expect(hasGrant(broad, grant.permission, { school: 'west' })).toBe(false)
    const scoped = { ...broad, grants: [
      { ...grant, module: 'a', group_id: 'red' },
      { ...grant, module: 'b', group_id: 'blue' },
    ] }
    const target = { school: 'east', module: 'a', group_id: 'red' }
    expect(hasSchoolGrant(scoped, grant.permission)).toBe(false)
    expect(hasGrant(scoped, grant.permission, { ...target, module: 'b' })).toBe(false)
    expect(hasGrant(scoped, grant.permission, target)).toBe(true)
    expect(hasGrant(scoped, 'items.write', target)).toBe(false)
    expect(hasGrant(scoped, grant.permission, { ...target, school_slug: 'west' })).toBe(false)
    expect(routeAllowed({ title: 'test', authorize: () => false }, scoped)).toBe(false)
  })
  it.each([
    ['unchanged', user, false],
    ['wider', { ...user, grants: [{ ...grant, school: '*' }] }, false],
    ['demoted', { ...user, is_super_admin: false }, true],
    ['narrowed', { ...user, grants: [{ ...grant, campus: 'north' }] }, true],
    ['permission removed', { ...user, permissions: [] }, true],
    ['grant removed', { ...user, grants: [] }, true],
    ['offline', null, true],
  ] as const)('rechecks %s grants on scoped denial', async (_, refreshed, revoked) => {
    let rt!: ReturnType<typeof useRuntime>
    const root = defineComponent(() => {
      rt = useRuntime()
      return () => h('div')
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    vi.stubGlobal('fetch', async (request: Request) => {
      if (request.url.endsWith('/session')) {
        if (!refreshed) throw new TypeError('offline')
        return Response.json(refreshed)
      }
      return new Response(null, { status: 403 })
    })
    try {
      app.mount(document.createElement('div'))
      rt.confirmSession(user, rt.csrf())
      const binary = rt.http.binarySignal
      rt.client.setQueryData(['secret'], 'cached')
      const seq = rt.authSeq.value
      await rt.http
        .api()
        .GET('/api/v1/schools')
        .catch(() => {})
      expect(rt.client.getQueryData(['secret'])).toBeUndefined()
      await vi.waitFor(() => expect(rt.authSeq.value > seq || !rt.principal.value).toBe(true))
      expect(binary.aborted).toBe(revoked)
      expect(rt.principal.value?.id).toBe(refreshed?.id)
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
    }
  })
  it('keeps the exact scoped denial through a school key change until manual retry', async () => {
    let rt!: ReturnType<typeof useRuntime>
    let detail!: ReturnType<typeof useScopedQuery>
    let allowed = false
    let reads = 0
    let checks = 0
    const problem = deferred<void>()
    const member = { ...user, is_super_admin: false, permissions: ['read', 'list'] }
    vi.stubGlobal('fetch', async (request: Request) => {
      const path = new URL(request.url).pathname
      if (path.endsWith('/session')) {
        checks++
        return Response.json({ ...member, permissions: ['list', 'read'] })
      }
      if (path.endsWith('/schools')) return Response.json([{ slug: 'east' }])
      reads++
      if (allowed) return Response.json({ items: [] })
      // Bound a regression without starving the test runner's event loop.
      if (reads > 1) return new Response(null, { status: 500 })
      const response = new Response(null, {
        status: 403,
        headers: { 'Cache-Control': 'no-store', 'X-Eligibility-Missing': 'content_access' },
      })
      response.json = async () => {
        await problem.promise
        request.signal.throwIfAborted()
        return { code: 'eligibility_required' }
      }
      return response
    })
    const root = defineComponent(() => {
      rt = useRuntime()
      rt.confirmSession(member, rt.csrf())
      const schools = useScopedQuery(
        'schools',
        async (api) => (await api().GET('/api/v1/schools')).data!,
      )
      const school = () => schools.data.value?.[0]?.slug
      detail = useScopedQuery(
        'catalog',
        async (api) => {
          const slug = school()
          if (!slug) return null
          return (
            await api().GET('/api/v1/schools/{school}/courses', {
              params: { path: { school: slug } },
            })
          ).data!
        },
        school,
        { refetchOnWindowFocus: true },
      )
      return () => h('div', [school(), ' ', detail.error.value && errorKey(detail.error.value)])
    })
    const host = document.createElement('div')
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      app.mount(host)
      await vi.waitFor(() => {
        expect(rt.authSeq.value).toBeGreaterThan(1)
        expect(rt.client.isFetching()).toBe(0)
        expect(host.textContent).toContain('east')
      })
      expect(reads).toBe(1)
      expect(checks).toBe(1)
      expect(rt.sessionEpoch.value).toBe(0)
      expect(detail.status.value).toBe('error')
      expect(detail.error.value).toMatchObject({ status: 403 })
      problem.resolve()
      await vi.waitFor(() => expect(host.textContent).toBe('east error.eligibility_required'))
      expect(detail.error.value).toMatchObject({
        status: 403,
        code: 'eligibility_required',
        meta: { eligibilityMissing: ['content_access'] },
      })
      window.dispatchEvent(new Event('focus'))
      await rt.client.refetchQueries({ type: 'active', queryKey: ['catalog'] })
      expect(reads).toBe(1)
      allowed = true
      await detail.refetch()
      expect(reads).toBe(2)
      expect(detail.error.value).toBeUndefined()
      expect(detail.data.value).toEqual({ items: [] })
    } finally {
      problem.resolve()
      app.unmount()
      vi.unstubAllGlobals()
    }
  })

  it.each(['consent', 'grant', 'login'] as const)(
    'does not replay a denied query or its cancelled sibling before a new %s',
    async (change) => {
      let rt!: ReturnType<typeof useRuntime>
      let denied!: ReturnType<typeof useScopedQuery>
      const member = { ...user, is_super_admin: false, consent_required: change === 'consent' }
      let current = member
      const sibling = deferred<Response>()
      let checks = 0
      let reads = 0
      let adjacent = 0
      vi.stubGlobal('fetch', async (request: Request) => {
        const path = new URL(request.url).pathname
        if (path.endsWith('/session')) {
          checks++
          return Response.json(current)
        }
        if (path.endsWith('/schools')) return ++adjacent === 1 ? sibling.promise : Response.json([])
        if (++reads > 1) return Response.json({ items: [] })
        return Response.json({ code: 'eligibility_required' }, { status: 403 })
      })
      const root = defineComponent(() => {
        rt = useRuntime()
        rt.confirmSession(member, rt.csrf())
        useScopedPages({
          name: 'adjacent',
          args: () => null,
          load: async (api) => ({
            items: (await api().GET('/api/v1/schools')).data!,
            next_cursor: '',
          }),
        })
        denied = useScopedQuery(
          'denied',
          async (api) => (await api().GET('/api/v1/admin/policies')).data!,
        )
        return () => h('div', errorKey(denied.error.value))
      })
      const host = document.createElement('div')
      const app = createShell(
        root,
        [{ path: '/', component: root, meta: { title: 'common.home' } }],
        { 'zh-CN': {} },
        {},
      )
      try {
        app.mount(host)
        await vi.waitFor(() => expect(rt.authSeq.value).toBe(2))
        expect(checks).toBe(1)
        expect(reads).toBe(1)
        expect(adjacent).toBe(1)
        expect(host.textContent).toBe('error.eligibility_required')
        expect(denied.error.value).toMatchObject({ status: 403, code: 'eligibility_required' })
        expect(rt.sessionEpoch.value).toBe(0)
        if (change === 'consent') current = { ...member, consent_required: false }
        if (change === 'grant') current = { ...member, grants: [{ ...grant, school: '*' }] }
        if (change === 'login') document.cookie = 'stuhelper_csrf=renewed; Path=/'
        await rt.refreshSession()
        await vi.waitFor(() => expect(denied.data.value).toEqual({ items: [] }))
        expect(rt.sessionEpoch.value).toBe(1)
        expect(reads).toBe(2)
        expect(adjacent).toBe(2)
        expect(denied.error.value).toBeUndefined()
      } finally {
        sibling.resolve(Response.json([]))
        if (change === 'login') document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
        app.unmount()
        vi.unstubAllGlobals()
      }
    },
  )

  it.each([false, true])(
    'recovers mounted queries once without retrying the denied observer (demotion %s)',
    async (demote) => {
      const session = deferred<Response>()
      let rt!: ReturnType<typeof useRuntime>
      let denied!: ReturnType<typeof useScopedQuery>
      const fixed = vi.fn(async () => 'fresh')
      const pages = vi.fn(async () => ({ items: ['ok'], next_cursor: '' }))
      const disabled = vi.fn(async () => ({ next_cursor: '' }))
      let denials = 0
      let checks = 0
      vi.stubGlobal('fetch', async (request: Request) => {
        if (request.url.endsWith('/session')) {
          checks++
          return session.promise
        }
        if (request.url.endsWith('/policies')) {
          if (++denials === 1) return Response.json({})
          return Response.json({ code: 'forbidden' }, { status: 403 })
        }
        throw new Error(request.url)
      })
      const root = defineComponent(() => {
        rt = useRuntime()
        rt.confirmSession(user, rt.csrf())
        const detail = useScopedQuery('detail', fixed)
        const votes = useScopedPages({ name: 'votes', args: () => '', load: pages })
        useScopedPages({ name: 'disabled', args: () => '', enabled: () => false, load: disabled })
        denied = useScopedQuery(
          'denied',
          async (api) => (await api().GET('/api/v1/admin/policies')).data!,
        )
        return () => h('div', [detail.data.value, votes.data.value?.pages[0].items[0]])
      })
      const app = createShell(
        root,
        [{ path: '/', component: root, meta: { title: 'common.home' } }],
        { 'zh-CN': {} },
        {},
      )
      const host = document.createElement('div')
      try {
        app.mount(host)
        await vi.waitFor(() => expect(host.textContent).toBe('freshok'))
        rt.http.cache.set('key', 'etag', 'old')
        void denied.refetch()
        await vi.waitFor(() => expect(checks).toBe(1))
        expect(host.textContent).toBe('')
        expect(rt.http.cache.size).toBe(0)
        expect(
          rt.client
            .getQueryCache()
            .getAll()
            .every((q) => q.state.data === undefined),
        ).toBe(true)
        expect(fixed).toHaveBeenCalledOnce()
        session.resolve(Response.json({ ...user, is_super_admin: !demote }))
        await vi.waitFor(() => expect(host.textContent).toBe('freshok'))
        expect(denied.error.value).toMatchObject({ status: 403 })
        expect(denied.status.value).toBe('error')
        expect(denials).toBe(2)
        expect(checks).toBe(1)
        expect(fixed).toHaveBeenCalledTimes(2)
        expect(pages).toHaveBeenCalledTimes(2)
        expect(disabled).not.toHaveBeenCalled()
      } finally {
        app.unmount()
        vi.unstubAllGlobals()
      }
    },
  )

  it('keeps a no-store denial through its own demotion and retires it on a later privilege change', async () => {
    let rt!: ReturnType<typeof useRuntime>
    const visible = ref(true)
    const member = { ...user, is_super_admin: false }
    let permissions = ['read', 'list']
    let reads = 0
    vi.stubGlobal('fetch', async (request: Request) => {
      if (request.url.endsWith('/session')) return Response.json({ ...member, permissions })
      reads++
      return Response.json({}, {
        status: reads < 3 ? 403 : 200,
        headers: { 'Cache-Control': 'no-store' },
      })
    })
    const Child = defineComponent(() => {
      useScopedQuery('status', async (api) => (await api().GET('/api/v1/admin/policies')).data!)
      return () => h('span')
    })
    const root = defineComponent(() => {
      rt = useRuntime()
      rt.confirmSession({ ...member, permissions: [...permissions, 'edit'] }, rt.csrf())
      return () => visible.value ? h(Child) : null
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    async function remount() {
      visible.value = false
      await nextTick()
      visible.value = true
      await nextTick()
    }
    try {
      app.mount(document.createElement('div'))
      await vi.waitFor(() => expect(rt.authSeq.value).toBe(2))
      await remount()
      expect(reads).toBe(1)
      for (const next of [['read'], []]) {
        const before = reads
        permissions = next
        await rt.refreshSession()
        await nextTick()
        expect(rt.sessionEpoch.value).toBe(0)
        expect(reads).toBe(before)
        // Clearing data while the old observer is still mounted must not
        // carry its retired denial forward into the next observer.
        purgeQueryCache(rt.client.getQueryCache(), 403)
        await remount()
        await vi.waitFor(() => expect(reads).toBe(before + 1))
        if (reads === 2) await vi.waitFor(() => expect(rt.authSeq.value).toBe(4))
      }
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('purges L1 caches and aborts in-flight reads when direct confirmSession shrinks privileges', async () => {
    const inFlight = deferred<Response>()
    const started = deferred<void>()
    let rt!: ReturnType<typeof useRuntime>
    const root = defineComponent(() => {
      rt = useRuntime()
      return () => h('div')
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    vi.stubGlobal('fetch', async () => {
      started.resolve()
      return inFlight.promise
    })
    try {
      app.mount(document.createElement('div'))
      rt.confirmSession(user, rt.csrf())
      const epoch = rt.sessionEpoch.value
      const binary = rt.http.binarySignal
      rt.client.setQueryData(['secret'], 'cached')
      rt.http.cache.set('etag-key', '"v1"', '{"secret":true}')
      const pendingRead = rt.http.api().GET('/api/v1/schools')
      await started.promise
      rt.confirmSession({ ...user, is_super_admin: false, grants: [] }, rt.csrf())
      expect(rt.sessionEpoch.value).toBe(epoch)
      expect(rt.client.getQueryData(['secret'])).toBeUndefined()
      expect(rt.http.cache.size).toBe(0)
      expect(binary.aborted).toBe(true)
      inFlight.resolve(Response.json([{ slug: 'east' }], { headers: { ETag: '"v2"' } }))
      await expect(pendingRead).rejects.toMatchObject({ name: 'AbortError' })
      expect(rt.http.cache.size).toBe(0)
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
    }
  })
  it('coalesces simultaneous scoped denials before starting the session check', async () => {
    let rt!: ReturnType<typeof useRuntime>
    let checks = 0
    vi.stubGlobal('fetch', async (request: Request) => {
      if (!request.url.endsWith('/session')) return new Response(null, { status: 403 })
      checks++
      return Response.json(user)
    })
    const root = defineComponent(() => {
      rt = useRuntime()
      rt.confirmSession(user, rt.csrf())
      return () => h('div')
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      app.mount(document.createElement('div'))
      const requests = ['a', 'b'].map((id) =>
        rt.http.preview('/api/v1/groups/images/' + id, new AbortController().signal),
      )
      const results = await Promise.allSettled(requests)
      for (const result of results)
        expect(result).toMatchObject({ status: 'rejected', reason: { status: 403 } })
      await vi.waitFor(() => expect(rt.authSeq.value).toBe(2))
      expect(checks).toBe(1)
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
    }
  })
  it('rechecks the same session when parallel preview denials supersede the first read', async () => {
    const first = deferred<Response>()
    const started = deferred<void>()
    let checks = 0
    let rt!: ReturnType<typeof useRuntime>
    const root = defineComponent(() => {
      rt = useRuntime()
      return () => h('div')
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    vi.stubGlobal('fetch', async (request: Request) => {
      if (!request.url.endsWith('/session')) return new Response(null, { status: 403 })
      if (++checks > 1) return Response.json(user)
      started.resolve()
      return first.promise
    })
    try {
      app.mount(document.createElement('div'))
      rt.confirmSession(user, rt.csrf())
      const binary = rt.http.binarySignal
      const deny = () => rt.http.preview('/api/v1/groups/images/abc', new AbortController().signal)
      await expect(deny()).rejects.toMatchObject({ status: 403 })
      await started.promise
      await expect(deny()).rejects.toMatchObject({ status: 403 })
      first.resolve(Response.json(user))
      await vi.waitFor(() => expect(rt.authSeq.value).toBe(2))
      expect(binary.aborted).toBe(false)
      expect(checks).toBe(2)
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
    }
  })
  it('drops school fallback and local directory preferences on logout', () => {
    let rt!: ReturnType<typeof useRuntime>
    const root = defineComponent(() => {
      rt = useRuntime()
      return () => h('div')
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    app.mount(document.createElement('div'))
    try {
      rt.activeSchool.value = 'west'
      expect(rt.scope().school).toBe('west')
      const keys = ['stuhelper.school', 'stuhelper.directory.grouped']
      for (const key of keys) localStorage.setItem(key, 'previous')
      rt.clearSession(false)
      expect(rt.scope().school).toBe('')
      for (const key of keys) expect(localStorage.getItem(key)).toBeNull()
    } finally {
      app.unmount()
    }
  })
  it('deduplicates pending locale imports, ignores late switches and retries failed bundles', async () => {
    const en = deferred<Record<string, string>>()
    const ar = deferred<Record<string, string>>()
    const load = vi.fn((locale: string) => (locale === 'ar-EG' ? ar.promise : en.promise))
    let rt!: ReturnType<typeof useRuntime>
    const root = defineComponent(() => {
      rt = useRuntime()
      const { t } = useI18n()
      return () => h('span', t('common.home') + ' ' + t('common.language'))
    })
    localStorage.setItem('locale', 'en-US')
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      {
        initial: { 'zh-CN': { 'common.home': 'default', 'common.language': 'base' } },
        locales: ['zh-CN', 'en-US', 'ar-EG', 'fr-FR'],
        load,
      },
      { extensions: [{ id: 'test', i18nBundles: { 'ar-EG': { 'common.language': 'extended' } } }] },
    )
    const host = document.createElement('div')
    try {
      app.mount(host)
      expect(host.textContent).toBe('default base')
      rt.locale.value = 'ar-EG'
      rt.locale.value = 'en-US'
      rt.locale.value = 'ar-EG'
      expect(load).toHaveBeenCalledTimes(2)
      ar.resolve({ 'common.home': 'rtl' })
      await vi.waitFor(() => expect(host.textContent).toBe('rtl extended'))
      en.resolve({ 'common.home': 'English', 'common.language': 'en' })
      await en.promise
      expect(document.documentElement.dir).toBe('rtl')
      expect(rt.scope().locale).toBe('ar-EG')
      rt.locale.value = 'en-US'
      await vi.waitFor(() => expect(host.textContent).toBe('English en'))
      expect(load).toHaveBeenCalledTimes(2)
      expect(document.documentElement.dir).toBe('ltr')
      load.mockRejectedValueOnce(new Error('offline'))
      rt.locale.value = 'fr-FR'
      await vi.waitFor(() => expect(rt.locale.value).toBe('en-US'))
      load.mockResolvedValueOnce({ 'common.home': 'French', 'common.language': 'fr' })
      rt.locale.value = 'fr-FR'
      await vi.waitFor(() => expect(host.textContent).toBe('French fr'))
      expect(document.documentElement.lang).toBe('fr-FR')
    } finally {
      app.unmount()
      localStorage.removeItem('locale')
    }
  })
  it('mounts the overlay alongside content and delegates challenges to the extension', async () => {
    let rt!: ReturnType<typeof useRuntime>
    const handler = vi.fn(async () => 'retry' as const)
    const root = defineComponent(() => {
      rt = useRuntime()
      return () => h(ContentGuardSlot, null, { default: () => 'content' })
    })
    const app = createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {
        extensions: [
          {
            id: 'guard',
            contentOverlay: defineComponent(() => () => h('b', 'overlay')),
            guardChallengeHandler: handler,
          },
        ],
      },
    )
    const host = document.createElement('div')
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response(null, { status: 403, headers: { 'X-Guard-Challenge': 'required' } }),
        )
        .mockResolvedValueOnce(Response.json([])),
    )
    try {
      app.mount(host)
      expect(host.textContent).toBe('contentoverlay')
      expect((await rt.http.api().GET('/api/v1/schools')).data).toEqual([])
      expect(handler).toHaveBeenCalledOnce()
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
    }
  })
  it.each([
    [{ 'error.internal': 'fallback', 'page.errors.unavailable': 'unavailable' }, 'fallback'],
    [{ 'page.errors.unavailable': 'unavailable' }, 'unavailable'],
    [{}, 'unknown'],
  ] as [Record<string, string>, string][])(
    'translates codes and picks a safe fallback with %j',
    (messages, expected) => {
      let error!: ReturnType<typeof useErrorText>
      const root = defineComponent(() => {
        error = useErrorText()
        return () => h('div')
      })
      const app = createShell(
        root,
        [{ path: '/', component: root, meta: { title: 'common.home' } }],
        { 'zh-CN': { ...messages, 'error.forbidden': 'denied' } },
        {},
      )
      app.mount(document.createElement('div'))
      try {
        expect(error('error.forbidden')).toBe('denied')
        expect(error(new HttpError(403, 'forbidden'))).toBe('denied')
        expect(error('unknown')).toBe(expected)
        expect(error(new Error('secret'))).not.toContain('secret')
      } finally {
        app.unmount()
      }
    },
  )
})

it('uses the saved RTL locale for the first render and request while its bundle is pending', async () => {
  const bundle = deferred<Record<string, string>>()
  const response = deferred<Response>()
  const requests: Request[] = []
  vi.stubGlobal('fetch', (request: Request) => {
    requests.push(request)
    return response.promise
  })
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    useScopedQuery('schools', async (api) => (await api().GET('/api/v1/schools')).data!)
    return () => h('div')
  })
  localStorage.setItem('locale', 'ar-EG')
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    {
      initial: { 'zh-CN': {} },
      locales: ['zh-CN', 'ar-EG'],
      load: () => bundle.promise,
    },
    {},
  )
  try {
    app.mount(document.createElement('div'))
    expect(document.documentElement.lang).toBe('ar-EG')
    expect(document.documentElement.dir).toBe('rtl')
    expect(rt.scope().locale).toBe('ar-EG')
    await vi.waitFor(() => expect(requests).toHaveLength(1))
    expect(requests[0].headers.get('Accept-Language')).toBe('ar-EG')
    bundle.resolve({})
    await vi.waitFor(() => expect(rt.loadedLocale.value).toBe('ar-EG'))
    response.resolve(Response.json([]))
    await vi.waitFor(() => expect(rt.client.isFetching()).toBe(0))
    expect(requests).toHaveLength(1)
    expect(requests[0].signal.aborted).toBe(false)
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
    localStorage.removeItem('locale')
  }
})

it('preserves a saved locale on transient failure, restores direction and allows retry', async () => {
  const load = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({})
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    return () => h('div')
  })
  localStorage.setItem('locale', 'ar-EG')
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { initial: { 'zh-CN': {} }, locales: ['zh-CN', 'ar-EG'], load },
    {},
  )
  try {
    app.mount(document.createElement('div'))
    await vi.waitFor(() => expect(rt.locale.value).toBe('zh-CN'))
    expect(rt.scope().locale).toBe('zh-CN')
    expect(document.documentElement.lang).toBe('zh-CN')
    expect(document.documentElement.dir).toBe('ltr')
    expect(localStorage.getItem('locale')).toBe('ar-EG')
    rt.locale.value = 'ar-EG'
    await vi.waitFor(() => expect(rt.loadedLocale.value).toBe('ar-EG'))
    expect(document.documentElement.dir).toBe('rtl')
    expect(load).toHaveBeenCalledTimes(2)
  } finally {
    app.unmount()
    localStorage.removeItem('locale')
  }
})

it('rebinds a mounted binary preview after revocation, retry and URL changes', async () => {
  const url = ref('/api/v1/admin/resources/versions/1234567890/files/abc/preview')
  const first = deferred<Blob>()
  let rt!: ReturnType<typeof useRuntime>
  let preview!: ReturnType<typeof useBinaryPreview>
  const root = defineComponent(() => {
    rt = useRuntime()
    vi.spyOn(rt.http, 'preview')
      .mockReturnValueOnce(first.promise)
      .mockResolvedValueOnce(new Blob(['retry']))
      .mockResolvedValueOnce(new Blob(['changed']))
    preview = useBinaryPreview(() => url.value)
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app.mount(document.createElement('div'))
    expect(preview.loading.value).toBe(true)
    rt.http.revokeBinaries()
    expect(preview.loading.value).toBe(false)
    await preview.load()
    first.resolve(new Blob(['stale']))
    await first.promise
    expect(preview.text.value).toBe('retry')
    rt.http.clear()
    expect(preview.text.value).toBe('')
    url.value = '/api/v1/admin/resources/versions/1234567890/files/def/preview'
    await vi.waitFor(() => expect(preview.text.value).toBe('changed'))
    url.value = ''
    await preview.load()
    expect(preview.loading.value).toBe(false)
    expect(preview.text.value).toBe('')
  } finally {
    app.unmount()
  }
})

it('restarts initial session loading on startup-race 403 and stops cleanly if /session itself returns 403', async () => {
  const firstSession = deferred<Response>()
  let sessionCalls = 0
  let deniedCalls = 0
  let blockSession = false
  vi.stubGlobal('fetch', (r: Request) => {
    const path = new URL(r.url).pathname
    if (path.endsWith('/session')) {
      sessionCalls++
      if (blockSession) return Promise.resolve(Response.json({ code: 'forbidden' }, { status: 403 }))
      if (sessionCalls === 1) return firstSession.promise
      return Promise.resolve(
        Response.json(
          {
            id: 'u1',
            username: 'member',
            display_name: 'Member',
            is_super_admin: false,
            permissions: [],
            grants: [],
            consent_required: false,
            closure_effective_at: null,
          },
          { headers: { 'Cache-Control': 'no-store' } },
        ),
      )
    }
    if (path.endsWith('/search')) {
      deniedCalls++
      if (deniedCalls === 1)
        return Promise.resolve(Response.json({ code: 'forbidden' }, { status: 403 }))
      return Promise.resolve(Response.json({ items: [] }))
    }
    return Promise.resolve(Response.json([]))
  })
  let session!: ReturnType<typeof useSession>
  let rt!: ReturnType<typeof useRuntime>
  const Page = defineComponent(() => {
    rt = useRuntime()
    session = useSession()
    useScopedQuery(
      'startup-search',
      async (api) => (await api().GET('/api/v1/search', { params: { query: { q: 'test' } } })).data!,
    )
    return () => h('span', session.loading.value ? 'loading' : (session.principal.value?.username ?? 'guest'))
  })
  const host = document.createElement('div')
  const app = createShell(
    Page,
    [{ path: '/', component: Page, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app.mount(host)
    // Concurrent 403 on /search during initial /session fetch must restart session cleanly without deadlocking loading.
    await vi.waitFor(() => expect(host.textContent).toBe('member'))
    expect(session.loading.value).toBe(false)
    expect(rt.client.getQueryData(['session', rt.sessionEpoch.value])).toBeUndefined()
    expect(sessionCalls).toBe(2)
    expect(deniedCalls).toBeGreaterThanOrEqual(1)
  } finally {
    firstSession.resolve(Response.json({ code: 'unauthorized' }, { status: 401 }))
    app.unmount()
  }

  // If /session itself returns 403, clearSession(false) stops immediately without looping.
  sessionCalls = 0
  blockSession = true
  let blockedSession!: ReturnType<typeof useSession>
  const Blocked = defineComponent(() => {
    blockedSession = useSession()
    return () => h('span', blockedSession.loading.value ? 'loading' : 'guest')
  })
  const host2 = document.createElement('div')
  const app2 = createShell(
    Blocked,
    [{ path: '/', component: Blocked, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app2.mount(host2)
    await vi.waitFor(() => expect(host2.textContent).toBe('guest'))
    expect(blockedSession.loading.value).toBe(false)
    await new Promise((r) => setTimeout(r, 20))
    expect(sessionCalls).toBe(1)
  } finally {
    app2.unmount()
    vi.unstubAllGlobals()
  }
})

it('recovers mounted public queries for guests after a 403 without looping denied queries', async () => {
  let schoolCalls = 0
  let deniedCalls = 0
  const triggerDenied = ref(false)
  vi.stubGlobal('fetch', (r: Request) => {
    const path = new URL(r.url).pathname
    if (path.endsWith('/session')) {
      return Promise.resolve(Response.json({ code: 'unauthorized' }, { status: 401 }))
    }
    if (path.endsWith('/schools')) {
      schoolCalls++
      return Promise.resolve(Response.json([{ id: 's1', slug: 'east', name: 'East' }]))
    }
    if (path.endsWith('/search')) {
      deniedCalls++
      if (deniedCalls === 1)
        return Promise.resolve(Response.json({ code: 'forbidden' }, { status: 403 }))
      return Promise.resolve(Response.json({ items: [] }))
    }
    return Promise.resolve(Response.json({ enabled: [] }))
  })
  let schools!: ReturnType<typeof useScopedQuery<{ slug: string }[]>>
  let denied!: ReturnType<typeof useScopedQuery<unknown>>
  let session!: ReturnType<typeof useSession>
  const Page = defineComponent(() => {
    session = useSession()
    schools = useScopedQuery('guest-schools', async (api) => (await api().GET('/api/v1/schools')).data!)
    denied = useScopedQuery(
      'guest-denied',
      async (api) => {
        if (!triggerDenied.value) return null
        return (await api().GET('/api/v1/search', { params: { query: { q: 'test' } } })).data!
      },
      () => triggerDenied.value,
    )
    return () => h('span', schools.data.value?.[0]?.slug ?? 'empty')
  })
  const host = document.createElement('div')
  const app = createShell(
    Page,
    [{ path: '/', component: Page, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app.mount(host)
    await vi.waitFor(() => expect(session.loading.value).toBe(false))
    await vi.waitFor(() => expect(host.textContent).toBe('east'))
    const before = schoolCalls
    triggerDenied.value = true
    await vi.waitFor(() => expect(denied.error.value).toMatchObject({ status: 403 }))
    await vi.waitFor(() => expect(schoolCalls).toBe(before + 1))
    await vi.waitFor(() => expect(host.textContent).toBe('east'))
    await new Promise((r) => setTimeout(r, 20))
    expect(deniedCalls).toBe(1)
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('clears loading immediately on 403 headers when startup recheck or explicit refreshSession fails', async () => {
  const firstSession = deferred<Response>()
  const closeBodies: (() => void)[] = []
  const hanging403 = () =>
    new Response(
      new ReadableStream({
        start(controller) {
          let closed = false
          closeBodies.push(() => {
            if (!closed) {
              closed = true
              controller.close()
            }
          })
        },
      }),
      { status: 403, headers: { 'Content-Type': 'application/json' } },
    )
  let sessionCalls = 0
  vi.stubGlobal('fetch', (r: Request) => {
    const path = new URL(r.url).pathname
    if (path.endsWith('/session')) {
      sessionCalls++
      if (sessionCalls === 1) return firstSession.promise
      return Promise.resolve(hanging403())
    }
    if (path.endsWith('/search')) {
      return Promise.resolve(Response.json({ code: 'forbidden' }, { status: 403 }))
    }
    return Promise.resolve(Response.json([]))
  })
  let session!: ReturnType<typeof useSession>
  let rt!: ReturnType<typeof useRuntime>
  const Page = defineComponent(() => {
    rt = useRuntime()
    session = useSession()
    useScopedQuery(
      'startup-recheck-403',
      async (api) => (await api().GET('/api/v1/search', { params: { query: { q: 'x' } } })).data!,
    )
    return () => h('span', session.loading.value ? 'loading' : (session.principal.value?.username ?? 'guest'))
  })
  const host = document.createElement('div')
  const app = createShell(
    Page,
    [{ path: '/', component: Page, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app.mount(host)
    // Even while the recheck /session 403 body hangs, loading clears immediately and late initial 200 is ignored.
    await vi.waitFor(() => expect(session.loading.value).toBe(false))
    expect(host.textContent).toBe('guest')
    expect(rt.sessionEnabled.value).toBe(false)
    firstSession.resolve(
      Response.json({
        id: 'stale',
        username: 'stale',
        display_name: 'Stale',
        is_super_admin: false,
        permissions: [],
        grants: [],
        consent_required: false,
        closure_effective_at: null,
      }),
    )
    await new Promise((r) => setTimeout(r, 20))
    expect(rt.principal.value).toBeUndefined()
    expect(sessionCalls).toBe(2)

    // Explicit refreshSession() receiving 403 must clear cleanly without spawning a recursive /session probe.
    const before = sessionCalls
    const explicit = rt.refreshSession()
    await vi.waitFor(() => expect(sessionCalls).toBe(before + 1))
    expect(rt.principal.value).toBeUndefined()
    for (const close of closeBodies) close()
    await expect(explicit).rejects.toMatchObject({ status: 403 })
    await new Promise((r) => setTimeout(r, 20))
    expect(sessionCalls).toBe(before + 1)
  } finally {
    for (const close of closeBodies) close()
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('rejects a POST receipt when 401 lands across post-stream microtask offsets while keeping scoped 403 writes', async () => {
  for (const offset of [2, 5]) {
    for (const status of [401, 403] as const) {
      const callbacks: [string, number][] = []
      const bodyReading = deferred<void>()
      let pushAndClose!: () => void
      const getPending = deferred<Response>()
      const payload = '{"revision":2}'
      const stream = new ReadableStream(
        {
          start(controller) {
            pushAndClose = () => {
              controller.enqueue(new TextEncoder().encode(payload))
              controller.close()
            }
          },
          pull() {
            bodyReading.resolve()
          },
        },
        { highWaterMark: 0 },
      )
      const user = {
        id: 'a',
        username: 'alice',
        display_name: 'Alice',
        is_super_admin: false,
        permissions: [],
        grants: [],
        consent_required: false,
        closure_effective_at: null,
      }
      vi.stubGlobal('fetch', (r: Request) => {
        const path = new URL(r.url).pathname
        if (path.endsWith('/auth/session')) {
          return Promise.resolve(
            Response.json(user, { headers: { 'Cache-Control': 'no-store' } }),
          )
        }
        if (r.method === 'POST') {
          return Promise.resolve(
            new Response(stream, {
              status: 200,
              headers: {
                'Content-Type': 'application/json',
                'Content-Length': String(payload.length),
              },
            }),
          )
        }
        return getPending.promise
      })
      let rt!: ReturnType<typeof useRuntime>
      let mut!: ReturnType<typeof useScopedMutation<void, number>>
      const Page = defineComponent(() => {
        rt = useRuntime()
        useSession()
        mut = useScopedMutation<void, number>(async (http, _, key) => {
          const signal = http.binarySignal
          const { data } = await http.api().POST('/api/v1/resources/{id}/submit', {
            params: { path: { id: 'one' }, header: { 'Idempotency-Key': key } },
            body: { expected_revision: 1 },
          })
          signal.throwIfAborted()
          callbacks.push([rt.principal.value?.id ?? 'guest', data!.revision])
          return data!.revision
        })
        return () => h('div')
      })
      const app = createShell(
        Page,
        [{ path: '/', component: Page, meta: { title: 'common.home' } }],
        { 'zh-CN': {} },
        {},
      )
      try {
        document.cookie = 'stuhelper_csrf=same; Path=/'
        app.mount(document.createElement('div'))
        await vi.waitFor(() => expect(rt.principal.value?.id).toBe('a'))
        const read = rt.http.api().GET('/api/v1/schools').catch(() => {})
        const write = mut.mutateAsync()
        // Wait until openapi-fetch actually pulls from the wrapped response stream.
        await bodyReading.promise
        pushAndClose()
        for (let i = 0; i < offset; i++) await Promise.resolve()
        getPending.resolve(new Response(null, { status }))
        await read
        if (status === 401) {
          await expect(write).rejects.toMatchObject({ name: 'AbortError' })
          expect(callbacks).toEqual([])
          expect(mut.isError.value).toBe(true)
          expect(mut.isSuccess.value).toBe(false)
        } else {
          await expect(write).resolves.toBe(2)
          expect(callbacks).toEqual([['a', 2]])
          expect(mut.isSuccess.value).toBe(true)
        }
      } finally {
        app.unmount()
        vi.unstubAllGlobals()
        document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
      }
    }
  }
})

it('aborts a nested useScopedMutation when the session clears during TanStack pending scheduling', async () => {
  for (const mode of ['clear', 'scoped403'] as const) {
    let innerPosts = 0
    const user = {
      id: 'a',
      username: 'alice',
      display_name: 'Alice',
      is_super_admin: false,
      permissions: [],
      grants: [],
      consent_required: false,
      closure_effective_at: null,
    }
    vi.stubGlobal('fetch', (r: Request) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/auth/session')) {
        return Promise.resolve(Response.json(user, { headers: { 'Cache-Control': 'no-store' } }))
      }
      if (path.endsWith('/publish')) {
        innerPosts++
        return Promise.resolve(Response.json({ id: 'rev-1', state: 'published' }))
      }
      if (path.endsWith('/schools')) {
        return Promise.resolve(new Response(null, { status: 403 }))
      }
      return Promise.resolve(Response.json({ id: 'draft-1', revision: 2 }))
    })
    let rt!: ReturnType<typeof useRuntime>
    let outer!: ReturnType<typeof useScopedMutation<void, string>>
    let inner!: ReturnType<typeof useScopedMutation<void, string>>
    const Page = defineComponent(() => {
      rt = useRuntime()
      useSession()
      inner = useScopedMutation<void, string>(async (http, _, key) => {
        const signal = http.binarySignal
        const { data } = await http.api().POST('/api/v1/me/review-drafts/{id}/publish', {
          params: { path: { id: 'draft-1' }, header: { 'Idempotency-Key': key } },
          body: { expected_revision: 2 },
        })
        signal.throwIfAborted()
        return data!.id
      })
      outer = useScopedMutation<void, string>(async (http) => {
        const signal = http.binarySignal
        await http.api().PATCH('/api/v1/me/review-drafts/{id}', {
          params: { path: { id: 'draft-1' } },
          body: { expected_revision: 1, payload: { body: 'hello' } },
        })
        signal.throwIfAborted()
        return inner.mutateAsync()
      })
      return () => h('div')
    })
    const app = createShell(
      Page,
      [{ path: '/', component: Page, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    try {
      document.cookie = 'stuhelper_csrf=same; Path=/'
      app.mount(document.createElement('div'))
      await vi.waitFor(() => expect(rt.principal.value?.id).toBe('a'))
      let pendingCount = 0
      const unsub = rt.client.getMutationCache().subscribe((event) => {
        if (event.type === 'added') {
          pendingCount++
          // Second mutation is inner publish entering pending before mutationFn executes.
          if (pendingCount === 2) {
            if (mode === 'clear') rt.clearSession(false)
            else void rt.http.api().GET('/api/v1/schools').catch(() => {})
          }
        }
      })
      try {
        if (mode === 'clear') {
          await expect(outer.mutateAsync()).rejects.toMatchObject({ name: 'AbortError' })
          expect(innerPosts).toBe(0)
          expect(rt.sessionEpoch.value).toBe(1)
        } else {
          await expect(outer.mutateAsync()).resolves.toBe('rev-1')
          expect(innerPosts).toBe(1)
          expect(rt.sessionEpoch.value).toBe(0)
        }
      } finally {
        unsub()
      }
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
      document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    }
  }
})

it('runs extension setup with shared http client, route templates, ignores failed/duplicate navigations, and disposes cleanups on unmount', async () => {
  const events: string[] = []
  const routesSeen: string[] = []
  let sawHttp = false
  let rt!: ReturnType<typeof useRuntime>
  const Page = defineComponent(() => {
    rt = useRuntime()
    return () => h('div', 'ok')
  })
  const app = createShell(
    Page,
    [
      { path: '/', component: Page, meta: { title: 'common.home' } },
      { path: '/@:username', component: Page, meta: { title: 'common.profile' } },
      { path: '/blocked', component: Page, meta: { title: 'common.blocked' } },
    ],
    { 'zh-CN': {} },
    {
      extensions: [
        {
          id: 'test.setup',
          setup({ http, onRoute, onUnmount }) {
            sawHttp = typeof http.api === 'function'
            events.push('setup')
            onRoute((view) => routesSeen.push(view.matchedPath))
            onUnmount(() => events.push('onUnmount'))
            return () => events.push('returnCleanup')
          },
        },
      ],
    },
  )
  const host = document.createElement('div')
  app.mount(host)
  const removeGuard = rt.router.beforeEach((to) => (to.path === '/blocked' ? false : true))
  await rt.router.push('/@alice?q=secret')
  const countAfterFirst = routesSeen.length
  // Duplicate navigation and guard-rejected navigation must NOT emit onRoute
  await rt.router.push('/@alice?q=secret').catch(() => {})
  await rt.router.push('/blocked').catch(() => {})
  removeGuard()
  expect(sawHttp).toBe(true)
  expect(events).toEqual(['setup'])
  expect(routesSeen).toHaveLength(countAfterFirst)
  expect(routesSeen).toContain('/@:username')
  expect(routesSeen).not.toContain('/blocked')
  expect(routesSeen.join(' ')).not.toContain('alice')
  expect(routesSeen.join(' ')).not.toContain('secret')
  app.unmount()
  expect(events).toEqual(['setup', 'onUnmount', 'returnCleanup'])
})

it('enforces globalScope on routeAllowed for 4D wildcard grants only', () => {
  const meta = {
    title: 'test.reports.title',
    permission: 'test.reports.read',
    globalScope: true,
    capability: 'test.reports',
  }
  const baseUser = {
    id: 'u1',
    username: 'u1',
    display_name: 'U1',
    is_super_admin: false,
    consent_required: false,
    closure_effective_at: null,
    permissions: ['test.reports.read'],
    grants: [],
  }
  expect(routeAllowed(meta, baseUser, ['test.reports'])).toBe(false)
  expect(
    routeAllowed(
      meta,
      {
        ...baseUser,
        grants: [
          {
            permission: 'test.reports.read',
            school: 'school-a',
            campus: '*',
            module: '*',
            group_id: '*',
          },
        ],
      },
      ['test.reports'],
    ),
  ).toBe(false)
  expect(
    routeAllowed(
      meta,
      {
        ...baseUser,
        grants: [
          {
            permission: 'test.reports.read',
            school: '*',
            campus: 'campus-a',
            module: '*',
            group_id: '*',
          },
        ],
      },
      ['test.reports'],
    ),
  ).toBe(false)
  expect(
    routeAllowed(
      meta,
      {
        ...baseUser,
        grants: [
          {
            permission: 'test.reports.read',
            school: '*',
            campus: '*',
            module: '*',
            group_id: '*',
          },
        ],
      },
      ['test.reports'],
    ),
  ).toBe(true)
  expect(routeAllowed(meta, { ...baseUser, is_super_admin: true }, ['test.reports'])).toBe(true)
})

it('rejects duplicate guardChallengeHandler extension registrations', () => {
  const root = defineComponent(() => () => h('div'))
  expect(() =>
    createShell(
      root,
      [{ path: '/', component: root, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {
        extensions: [
          { id: 'guard-a', guardChallengeHandler: async () => 'cancel' },
          { id: 'guard-b', guardChallengeHandler: async () => 'retry' },
        ],
      },
    ),
  ).toThrow('Duplicate guardChallengeHandler extension registration')
})

it('preserves newer uncertain Idempotency-Key when an older pre-reset mutation settles late', async () => {
  history.replaceState({}, '', '/')
  for (const oldOutcome of ['resolve', 'uncertain'] as const) {
    let settleOld!: () => void
    const keysByInput: Record<string, string[]> = { a: [], b: [] }
    let mut!: ReturnType<typeof useScopedMutation<{ target: 'a' | 'b' }, string>>
    const Page = defineComponent(() => {
      mut = useScopedMutation(async (_http, input, key) => {
        keysByInput[input.target].push(key)
        if (input.target === 'a') {
          return new Promise<string>((resolve, reject) => {
            settleOld = () =>
              oldOutcome === 'resolve' ? resolve('old-ok') : reject(new TypeError('old network fail'))
          })
        }
        if (keysByInput.b.length === 1) {
          throw new TypeError('b uncertain fail')
        }
        return 'b-ok'
      })
      return () => h('div', 'ok')
    })
    const app = createShell(
      Page,
      [{ path: '/', component: Page, meta: { title: 'common.home' } }],
      { 'zh-CN': {} },
      {},
    )
    const host = document.createElement('div')
    app.mount(host)
    try {
      const oldPromise = mut.mutateAsync({ target: 'a' }).catch(() => {})
      await vi.waitFor(() => expect(settleOld).toBeTruthy())

      // Simulate navigating to a different resource: reset() then mutate B (fails uncertainly).
      mut.reset()
      await expect(mut.mutateAsync({ target: 'b' })).rejects.toBeInstanceOf(TypeError)
      expect(keysByInput.b).toHaveLength(1)

      // Late A settles (either succeeds or fails uncertainly) BEFORE B retries!
      settleOld()
      await oldPromise

      // Retrying B MUST still reuse B's original Idempotency-Key!
      await expect(mut.mutateAsync({ target: 'b' })).resolves.toBe('b-ok')
      expect(keysByInput.b).toHaveLength(2)
      expect(keysByInput.b[1]).toBe(keysByInput.b[0])
    } finally {
      app.unmount()
    }
  }
})

it('aborts the active challenge panel on shell unmount even when its handler never settles', async () => {
  const opened = deferred<AbortSignal>()
  const page = defineComponent(() => () => h('div'))
  const app = createShell(page, [{ path: '/', component: page, meta: { title: 'common.home' } }],
    { 'zh-CN': {} }, { extensions: [{
      id: 'guard',
      guardChallengeHandler: async (_, ctx) => {
        opened.resolve(ctx!.signal)
        return new Promise(() => {})
      },
    }] })
  vi.stubGlobal('fetch', async () =>
    new Response(null, { status: 403, headers: { 'X-Guard-Challenge': 'mode=member' } }))
  app.mount(document.createElement('div'))
  try {
    const pending = app.runWithContext(() => useRuntime().http.api().GET('/api/v1/schools'))
    const signal = await opened.promise
    expect(signal.aborted).toBe(false)
    app.unmount()
    expect(signal.aborted).toBe(true)
    await expect(pending).rejects.toMatchObject({ name: 'AbortError' })
  } finally { vi.unstubAllGlobals() }
})
