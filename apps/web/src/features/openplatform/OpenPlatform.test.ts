// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { createShell } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { provideAccess } from '../account/access'
import { isSafeOAuthRedirect } from './api'
import OAuthAuthorizeView from './OAuthAuthorizeView.vue'
import AuthorizedAppsView from './AuthorizedAppsView.vue'

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  localStorage.clear()
  history.replaceState({}, '', '/')
})

it('validates safe OAuth redirect URIs per RFC 8252', () => {
  expect(isSafeOAuthRedirect('https://app.example.org/cb?code=1')).toBe(true)
  expect(isSafeOAuthRedirect('http://127.0.0.1:8787/cb?code=1')).toBe(true)
  expect(isSafeOAuthRedirect('http://localhost:3000/cb')).toBe(true)
  expect(isSafeOAuthRedirect('http://[::1]:8080/cb')).toBe(true)
  expect(isSafeOAuthRedirect('http://evil.example.org/cb')).toBe(false)
  expect(isSafeOAuthRedirect('javascript:alert(1)')).toBe(false)
  expect(isSafeOAuthRedirect('not-a-url')).toBe(false)
})

it('renders OAuth consent preview and refuses unsafe redirect_to responses', async () => {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  const query =
    '?client_id=shc_testclient123456&redirect_uri=https%3A%2F%2Fapp.example.org%2Fcb&response_type=code&scope=profile%3Aread&state=state-12345678&code_challenge=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&code_challenge_method=S256'
  history.replaceState({}, '', '/oauth/authorize' + query)
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/oauth/authorize/preview')) {
      return Response.json({
        app_id: '01944000-0000-7000-8000-00000000b101',
        client_id: 'shc_testclient123456',
        name: 'Campus Reader',
        description: 'Reads course metadata',
        homepage_url: 'https://app.example.org',
        redirect_uri: 'https://app.example.org/cb',
        requested_scopes: ['profile:read'],
        already_granted_scopes: [],
        state: 'state-12345678',
      })
    }
    if (r.method === 'POST' && url.pathname.endsWith('/oauth/authorize')) {
      return Response.json({ redirect_to: 'javascript:alert(1)' })
    }
    return Response.json({})
  })

  const zh = messages.initial['zh-CN']
  const host = document.createElement('div')
  document.body.append(host)
  const app = createShell(
    defineComponent(() => {
      provideAccess()
      return () => h(RouterView)
    }),
    [{ path: '/oauth/authorize', component: OAuthAuthorizeView, meta: { title: 'openPlatform.authorize.title' } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)

  await vi.waitFor(() => expect(host.textContent).toContain('Campus Reader'))
  const approveBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['openPlatform.authorize.approve'],
  )
  expect(approveBtn).toBeTruthy()
  approveBtn!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['openPlatform.authorize.invalidParams']))
})

it('lists and revokes authorized apps in AuthorizedAppsView', async () => {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', '/me/apps')
  let revoked = false
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/me/oauth-grants') && r.method === 'GET') {
      return Response.json(
        revoked
          ? []
          : [
              {
                app_id: '01944000-0000-7000-8000-00000000b101',
                client_id: 'shc_testclient123456',
                name: 'Campus Reader',
                description: 'Reads course metadata',
                homepage_url: 'https://app.example.org',
                app_state: 'active',
                scopes: ['profile:read'],
                created_at: '2026-01-01T00:00:00Z',
                updated_at: '2026-01-01T00:00:00Z',
              },
            ],
      )
    }
    if (r.method === 'DELETE' && url.pathname.includes('/me/oauth-grants/')) {
      revoked = true
      return new Response(null, { status: 204 })
    }
    return Response.json({})
  })

  const zh = messages.initial['zh-CN']
  const host = document.createElement('div')
  document.body.append(host)
  const app = createShell(
    defineComponent(() => {
      provideAccess()
      return () => h(RouterView)
    }),
    [{ path: '/me/apps', component: AuthorizedAppsView, meta: { title: 'openPlatform.authorizedApps.title' } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)

  await vi.waitFor(() => expect(host.textContent).toContain('Campus Reader'))
  const revokeBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['openPlatform.authorizedApps.revoke']),
  )
  expect(revokeBtn).toBeTruthy()
  revokeBtn!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['openPlatform.authorizedApps.empty']))
})
