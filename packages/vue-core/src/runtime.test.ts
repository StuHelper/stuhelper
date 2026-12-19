// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { onlineManager } from '@tanstack/vue-query'
import { describe, expect, it, vi } from 'vitest'
import { HttpError } from '@stuhelper/client-core'
import {
  createShell,
  createStuHelperRouter,
  matchedRoute,
  errorKey,
  useSession,
  useRuntime,
  useScopedQuery,
  useScopedMutation,
} from './index'

describe('shared authentication', () => {
  it('synchronizes two components across login, demotion, logout and revocation', async () => {
    const sessions: ReturnType<typeof useSession>[] = []
    let runtime!: ReturnType<typeof useRuntime>
    let change!: ReturnType<typeof useScopedMutation<void>>
    let role = ''
    let checks = 0
    const user = { id: '1', name: 'Demo', role: 'admin' }
    vi.stubGlobal('fetch', async (r: Request) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/session')) {
        checks++
        return role
          ? Response.json({ ...user, role }, { headers: { 'Cache-Control': 'no-store' } })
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
        return () => h('span', session.principal.value?.role ?? '-')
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
          { id: '1', name: 'Admin', role: 'admin' },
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
          return Response.json({ id: '1', name: 'Member', role: 'member' })
        }
        queueMicrotask(secondHeaders)
        return new Response(
          new ReadableStream<Uint8Array>({
            start() {},
          }),
          { status: 403 },
        )
      })
      void runtime.http.api().GET('/api/v1/admin/policies').catch(() => {})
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
      await new Promise((r) => setTimeout(r, 20))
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
          ? Response.json({ id: '1', name: 'Admin', role: 'admin' }, { headers: { 'Cache-Control': 'no-store' } })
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
        return () => h('span', session.principal.value?.role ?? '-')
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

      // 4) Stale in-flight logout failing after a new login must not clear the new session or set logoutUnconfirmed.
      await session.login.mutateAsync({ username: 'demo', password: 'demo-secret' })
      await vi.waitFor(() => expect(host.textContent).toBe('admin'))
      logoutMode = 'hang'
      const stale = session.logout.mutateAsync()
      await vi.waitFor(() => expect(rejectStaleLogout).toBeDefined())
      await session.login.mutateAsync({ username: 'demo', password: 'demo-secret' })
      await vi.waitFor(() => expect(host.textContent).toBe('admin'))
      rejectStaleLogout()
      await stale
      expect(session.principal.value?.role).toBe('admin')
      expect(session.logoutUnconfirmed.value).toBe(false)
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
  const parent = { ...route.matched[0], meta: { admin: true } }
  expect(
    matchedRoute({ matched: [parent, ...route.matched], meta: route.meta }, undefined, ['courses']),
  ).toBeUndefined()
})
it('uses the domain error code and a generic fallback', () => {
  expect(errorKey(new HttpError(429, 'rate_limited'))).toBe('error.rate_limited')
  expect(errorKey(new Error('offline'))).toBe('error.internal')
})
