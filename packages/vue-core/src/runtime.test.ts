// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { HttpError } from '@stuhelper/client-core'
import {
  createShell,
  createStuHelperRouter,
  matchedRoute,
  errorKey,
  useSession,
  useRuntime,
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
      if (path.endsWith('/login')) role = 'admin'
      else if (path.endsWith('/logout')) role = ''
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
      const login = async () =>
        sessions[0].login.mutateAsync({ username: 'demo', password: 'demo' })
      await login()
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
