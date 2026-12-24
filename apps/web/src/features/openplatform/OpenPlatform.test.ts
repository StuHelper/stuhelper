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
import DeveloperAppsView from './DeveloperAppsView.vue'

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

it('validates safe OAuth redirect URIs matching backend loopback & RFC 8252 contract (M3D-14)', () => {
  const valid = [
    'https://app.example.org/cb?code=1',
    'http://127.0.0.1:8787/cb?code=1',
    'http://127.0.0.2:8080/cb?code=1',
    'http://127.255.255.254:9000/cb',
    'http://localhost:3000/cb',
    'http://LOCALHOST:3000/cb',
    'http://[::1]:8080/cb',
  ]
  const invalid = [
    'http://128.0.0.1:8080/cb',
    'http://127.0.0.256/cb',
    'http://evil.example.org/cb',
    'https://app.example.org/cb#frag',
    'https://user:pass@app.example.org/cb',
    'http://user@127.0.0.1/cb',
    'javascript:alert(1)',
    'not-a-url',
  ]
  for (const uri of valid) expect(isSafeOAuthRedirect(uri), uri).toBe(true)
  for (const uri of invalid) expect(isSafeOAuthRedirect(uri), uri).toBe(false)
})

it('preserves opaque state with whitespace and ignores stale response after query change (M3D-11, M3D-13)', async () => {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  const stateA = '  state-alpha-01  '
  const queryA =
    '/oauth/authorize?' +
    new URLSearchParams({
      client_id: 'shc_testclient123456',
      redirect_uri: 'http://127.0.0.2:8080/cb',
      response_type: 'code',
      scope: 'profile:read',
      state: stateA,
      code_challenge: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      code_challenge_method: 'S256',
    }).toString()
  const queryB =
    '/oauth/authorize?' +
    new URLSearchParams({
      client_id: 'shc_testclient999999',
      redirect_uri: 'http://127.0.0.2:8080/cb',
      response_type: 'code',
      scope: 'catalog:read',
      state: 'state-beta-02',
      code_challenge: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
      code_challenge_method: 'S256',
    }).toString()

  history.replaceState({}, '', queryA)
  let resolveDecideA: ((res: Response) => void) | undefined
  let seenStateInPreview = ''
  let seenStateInDecide = ''

  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/oauth/authorize/preview')) {
      const cid = url.searchParams.get('client_id')
      if (cid === 'shc_testclient123456') {
        seenStateInPreview = url.searchParams.get('state') ?? ''
        return Response.json({
          app_id: '01944000-0000-7000-8000-00000000b101',
          client_id: cid,
          name: 'Page A App',
          description: '',
          homepage_url: '',
          redirect_uri: 'http://127.0.0.2:8080/cb',
          requested_scopes: ['profile:read'],
          already_granted_scopes: [],
          state: seenStateInPreview,
        })
      }
      return Response.json({
        app_id: '01944000-0000-7000-8000-00000000b202',
        client_id: cid,
        name: 'Page B App',
        description: '',
        homepage_url: '',
        redirect_uri: 'http://127.0.0.2:8080/cb',
        requested_scopes: ['catalog:read'],
        already_granted_scopes: [],
        state: 'state-beta-02',
      })
    }
    if (r.method === 'POST' && url.pathname.endsWith('/oauth/authorize')) {
      const body = (await r.json()) as { state: string }
      seenStateInDecide = body.state
      return new Promise<Response>((resolve) => {
        resolveDecideA = resolve
      })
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

  await vi.waitFor(() => expect(host.textContent).toContain('Page A App'))
  expect(seenStateInPreview).toBe(stateA)

  const approveBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['openPlatform.authorize.approve'],
  )
  approveBtn!.click()
  await vi.waitFor(() => expect(resolveDecideA).toBeDefined())
  expect(seenStateInDecide).toBe(stateA)

  // Navigate same component to query B BEFORE query A's POST resolves.
  await app.config.globalProperties.$router.push(queryB)
  await vi.waitFor(() => expect(host.textContent).toContain('Page B App'))

  // Now resolve stale query A with an unsafe redirect_to -> MUST NOT show error on Page B!
  resolveDecideA!(Response.json({ redirect_to: 'javascript:alert(1)' }))
  await new Promise((r) => setTimeout(r, 30))
  expect(host.textContent).toContain('Page B App')
  expect(host.textContent).not.toContain(zh['openPlatform.authorize.invalidParams'])
})

it('closes sheets via @close, wires uncertain retry, shows secret replay hint, and shows webhook secret inside modal (M3D-07, M3D-10, M3D-12)', async () => {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', '/developers')

  const createdApp = {
    id: '01944000-0000-7000-8000-00000000c101',
    owner_id: 'u1',
    client_id: 'shc_retryapp12345678',
    name: 'Retry App',
    description: '',
    homepage_url: '',
    client_type: 'confidential',
    secret_prefix: 'shs_12345678',
    redirect_uris: ['https://app.example.org/cb'],
    allowed_scopes: ['profile:read', 'catalog:read'],
    grant_types: ['authorization_code', 'refresh_token'],
    state: 'active',
    decision_reason: '',
    revision: 1,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }

  let appPostCount = 0
  const seenKeys: string[] = []
  let appsList: unknown[] = []
  let webhooksList: unknown[] = []

  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/me/developer-apps') && r.method === 'GET') {
      return Response.json({ items: appsList, next_cursor: '' })
    }
    if (url.pathname.endsWith('/me/developer-apps') && r.method === 'POST') {
      appPostCount += 1
      seenKeys.push(r.headers.get('Idempotency-Key') ?? '')
      if (appPostCount === 1) {
        return Response.json({ code: 'internal', detail: 'transient' }, { status: 503 })
      }
      appsList = [createdApp]
      // Simulate idempotent replay omitting one-time client_secret.
      return Response.json(createdApp)
    }
    if (url.pathname.endsWith('/webhooks') && r.method === 'GET') {
      return Response.json(webhooksList)
    }
    if (url.pathname.endsWith('/webhooks') && r.method === 'POST') {
      const createdWh = {
        id: '01944000-0000-7000-8000-00000000d101',
        app_id: createdApp.id,
        url: 'https://hooks.example.org/ev',
        description: '',
        events: ['webhook.test', 'oauth.grant.revoked'],
        secret_prefix: 'whsec_000000',
        signing_secret: 'whsec_test_modal_val',
        enabled: true,
        revision: 1,
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      }
      webhooksList = [createdWh]
      return Response.json(createdWh)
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
    [{ path: '/developers', component: DeveloperAppsView, meta: { title: 'openPlatform.developers.title' } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)

  await vi.waitFor(() => expect(host.textContent).toContain(zh['openPlatform.developers.createApp']))
  const findButton = (root: ParentNode, text: string) =>
    Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
      b.textContent?.includes(text),
    )

  // Open Create App dialog and close it via the sheet close button (M3D-10).
  findButton(host, zh['openPlatform.developers.createApp'])!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy())
  const closeBtn = document.querySelector<HTMLButtonElement>('[role="dialog"] .sheet-close')
  closeBtn!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeNull())

  // Re-open, fill name + redirect URI, trigger 503 uncertain error, click retry (M3D-12).
  findButton(host, zh['openPlatform.developers.createApp'])!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy())
  const dialog = document.querySelector<HTMLElement>('[role="dialog"]')!
  const nameInput = dialog.querySelector<HTMLInputElement>('input[type="text"]')!
  nameInput.value = 'Retry App'
  nameInput.dispatchEvent(new Event('input'))
  const redirectInput = dialog.querySelectorAll<HTMLTextAreaElement>('textarea')[1]!
  redirectInput.value = 'https://app.example.org/cb'
  redirectInput.dispatchEvent(new Event('input'))

  const form = dialog.querySelector<HTMLFormElement>('form')!
  form.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(appPostCount).toBe(1))
  await vi.waitFor(() => expect(findButton(dialog, zh['common.retryOriginal'])).toBeTruthy())

  // Click retry -> 2nd POST with SAME Idempotency-Key succeeds and shows secretReplayHint!
  findButton(dialog, zh['common.retryOriginal'])!.click()
  await vi.waitFor(() => expect(appPostCount).toBe(2))
  expect(seenKeys[0]).toBeTruthy()
  expect(seenKeys[1]).toBe(seenKeys[0])
  await vi.waitFor(() =>
    expect(host.textContent).toContain(zh['openPlatform.developers.secretReplayHint']),
  )

  // Open Webhooks sheet, create webhook -> one-time secret appears INSIDE the open dialog (M3D-10)!
  await vi.waitFor(() => expect(findButton(host, zh['openPlatform.webhooks.title'])).toBeTruthy())
  findButton(host, zh['openPlatform.webhooks.title'])!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy())
  const whDialog = document.querySelector<HTMLElement>('[role="dialog"]')!
  const urlInput = whDialog.querySelector<HTMLInputElement>('input[type="url"]')!
  urlInput.value = 'https://hooks.example.org/ev'
  urlInput.dispatchEvent(new Event('input'))
  whDialog.querySelector<HTMLFormElement>('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() =>
    expect(whDialog.querySelector('[data-testid="one-time-webhook-secret"]')?.textContent).toBe(
      'whsec_test_modal_val',
    ),
  )

  // Close Webhooks sheet via close button (M3D-10).
  whDialog.querySelector<HTMLButtonElement>('.sheet-close')!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeNull())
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
