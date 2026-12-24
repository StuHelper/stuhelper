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
    'https://app.example.org:443/cb?code=1',
    'http://127.0.0.1/cb?code=1',
    'http://127.0.0.1:8787/cb?code=1',
    'http://127.0.0.2:8080/cb?code=1',
    'http://127.255.255.254:9000/cb',
    'http://localhost/cb',
    'http://localhost:3000/cb',
    'http://LOCALHOST:3000/cb',
    'http://[::1]/cb',
    'http://[::1]:8080/cb',
  ]
  const invalid = [
    'http://localhost:/cb',
    'http://127.0.0.1:/cb',
    'http://[::1]:/cb',
    'https://app.example.org:/cb',
    'https://[::1]:/cb',
    'http://[127.0.0.1]:8080/cb',
    'http://[localhost]:8080/cb',
    'http://128.0.0.1:8080/cb',
    'http://127.0.0.256/cb',
    'http://[::ffff:127.0.0.1]:8080/cb',
    'http://[0:0:0:0:0:0:0:1]:8080/cb',
    'http://127.1:8080/cb',
    'http://127.0.0.2:65536/cb',
    'http://127.0.0.2:0/cb',
    'http://127.0.0.2:080/cb',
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
  let whRotateCount = 0
  const seenKeys: string[] = []
  const seenRotateKeys: string[] = []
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
    if (url.pathname.endsWith('/rotate-secret') && r.method === 'POST') {
      whRotateCount += 1
      seenRotateKeys.push(r.headers.get('Idempotency-Key') ?? '')
      if (whRotateCount === 1) {
        return Response.json({ code: 'internal', detail: 'transient' }, { status: 503 })
      }
      // Simulate idempotent replay after lost response: omits signing_secret!
      return Response.json({
        id: '01944000-0000-7000-8000-00000000d101',
        app_id: createdApp.id,
        url: 'https://hooks.example.org/ev',
        description: '',
        events: ['webhook.test', 'oauth.grant.revoked'],
        secret_prefix: 'whsec_000001',
        enabled: true,
        revision: 2,
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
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

  // M3D-10 & M3D-12: Rotate webhook secret returns 503 -> closing modal prompts window.confirm,
  // clicking retry fires 2nd POST with SAME Idempotency-Key, replay omitting secret clears stale secret & shows replay hint!
  const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false)
  findButton(whDialog, zh['openPlatform.developers.rotateSecret'])!.click()
  await vi.waitFor(() => expect(whRotateCount).toBe(1))
  await vi.waitFor(() => expect(findButton(whDialog, zh['common.retryOriginal'])).toBeTruthy())

  // Attempt to close while rotation outcome is uncertain -> confirm called and dialog stays open!
  whDialog.querySelector<HTMLButtonElement>('.sheet-close')!.click()
  expect(confirmSpy).toHaveBeenCalledTimes(1)
  expect(document.querySelector('[role="dialog"]')).toBeTruthy()

  // Click retry -> 2nd POST reuses same Idempotency-Key, replay omits secret -> stale secret cleared & replay hint shown!
  findButton(whDialog, zh['common.retryOriginal'])!.click()
  await vi.waitFor(() => expect(whRotateCount).toBe(2))
  expect(seenRotateKeys[0]).toBeTruthy()
  expect(seenRotateKeys[1]).toBe(seenRotateKeys[0])
  await vi.waitFor(() =>
    expect(whDialog.textContent).toContain(zh['openPlatform.webhooks.secretReplayHint']),
  )
  expect(whDialog.querySelector('[data-testid="one-time-webhook-secret"]')).toBeNull()

  // Now rotation settled cleanly -> close succeeds without confirmation prompt.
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
                grant_id: '01944000-0000-7000-8000-00000000a101',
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

it('blocks concurrent sibling app and webhook secret rotations while an uncertain write is unresolved (R3-01)', async () => {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', '/developers')

  const appA = {
    id: '01944000-0000-7000-8000-00000000e101',
    owner_id: 'u1',
    client_id: 'shc_appa123456789012',
    name: 'App Alpha',
    description: '',
    homepage_url: '',
    client_type: 'confidential',
    secret_prefix: 'shs_aaaaaaaa',
    redirect_uris: ['https://alpha.example.org/cb'],
    allowed_scopes: ['profile:read'],
    grant_types: ['authorization_code'],
    state: 'active',
    decision_reason: '',
    revision: 1,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
  const appB = {
    ...appA,
    id: '01944000-0000-7000-8000-00000000e102',
    client_id: 'shc_appb123456789012',
    name: 'App Beta',
    secret_prefix: 'shs_bbbbbbbb',
  }
  const whA = {
    id: '01944000-0000-7000-8000-00000000f101',
    app_id: appA.id,
    url: 'https://hooks.example.org/alpha',
    description: '',
    events: ['webhook.test'],
    secret_prefix: 'whsec_000000',
    enabled: true,
    revision: 1,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
  const whB = {
    ...whA,
    id: '01944000-0000-7000-8000-00000000f102',
    url: 'https://hooks.example.org/beta',
  }

  const appRotateCalls: { path: string; key: string }[] = []
  const whRotateCalls: { path: string; key: string }[] = []

  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/me/developer-apps') && r.method === 'GET') {
      return Response.json({ items: [appA, appB], next_cursor: '' })
    }
    if (url.pathname.endsWith('/webhooks') && r.method === 'GET') {
      return Response.json([whA, whB])
    }
    if (url.pathname.includes('/webhooks/') && url.pathname.endsWith('/rotate-secret') && r.method === 'POST') {
      whRotateCalls.push({ path: url.pathname, key: r.headers.get('Idempotency-Key') ?? '' })
      if (whRotateCalls.length === 1) {
        return Response.json({ code: 'internal', detail: 'transient' }, { status: 503 })
      }
      return Response.json({ ...whA, revision: 2, signing_secret: 'whsec_000000_retried' })
    }
    if (url.pathname.endsWith('/rotate-secret') && r.method === 'POST') {
      appRotateCalls.push({ path: url.pathname, key: r.headers.get('Idempotency-Key') ?? '' })
      if (appRotateCalls.length === 1) {
        return Response.json({ code: 'internal', detail: 'transient' }, { status: 503 })
      }
      return Response.json({ ...appA, revision: 2, client_secret: 'shs_retried_secret_alpha' })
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

  await vi.waitFor(() => expect(host.textContent).toContain('App Beta'))
  const appRotateButtons = () =>
    Array.from(host.querySelectorAll<HTMLButtonElement>('button')).filter((b) =>
      b.textContent?.includes(zh['openPlatform.developers.rotateSecret']),
    )
  expect(appRotateButtons()).toHaveLength(2)

  // Rotate App A -> 503 uncertain: BOTH App A and App B rotate buttons must be disabled!
  appRotateButtons()[0]!.click()
  await vi.waitFor(() => expect(appRotateCalls).toHaveLength(1))
  await vi.waitFor(() => expect(appRotateButtons().every((b) => b.disabled)).toBe(true))
  // Attempting to click App B must NOT dispatch a new request or wipe App A's key.
  appRotateButtons()[1]!.click()
  await new Promise((r) => setTimeout(r, 20))
  expect(appRotateCalls).toHaveLength(1)

  // Retry via MutationNotice -> sends 2nd POST to App A with the EXACT SAME Idempotency-Key!
  const retryAppBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['common.retryOriginal']),
  )
  expect(retryAppBtn).toBeTruthy()
  retryAppBtn!.click()
  await vi.waitFor(() => expect(appRotateCalls).toHaveLength(2))
  expect(appRotateCalls[1]!.path).toContain(appA.id)
  expect(appRotateCalls[1]!.key).toBe(appRotateCalls[0]!.key)
  await vi.waitFor(() => expect(appRotateButtons().every((b) => !b.disabled)).toBe(true))

  // Now open App A webhooks sheet and repeat the same multi-object test for Webhooks A & B.
  const hooksBtns = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).filter((b) =>
    b.textContent?.includes(zh['openPlatform.webhooks.title']),
  )
  hooksBtns[0]!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy())
  const whDialog = document.querySelector<HTMLElement>('[role="dialog"]')!
  await vi.waitFor(() => expect(whDialog.textContent).toContain('https://hooks.example.org/beta'))
  const whRotateButtons = () =>
    Array.from(whDialog.querySelectorAll<HTMLButtonElement>('button')).filter((b) =>
      b.textContent?.includes(zh['openPlatform.developers.rotateSecret']),
    )
  expect(whRotateButtons()).toHaveLength(2)

  // Rotate Webhook A -> 503 uncertain: BOTH Webhook A and Webhook B rotate buttons disabled, close prompts confirm!
  const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false)
  whRotateButtons()[0]!.click()
  await vi.waitFor(() => expect(whRotateCalls).toHaveLength(1))
  await vi.waitFor(() => expect(whRotateButtons().every((b) => b.disabled)).toBe(true))
  whRotateButtons()[1]!.click()
  await new Promise((r) => setTimeout(r, 20))
  expect(whRotateCalls).toHaveLength(1)

  whDialog.querySelector<HTMLButtonElement>('.sheet-close')!.click()
  expect(confirmSpy).toHaveBeenCalledTimes(1)
  expect(document.querySelector('[role="dialog"]')).toBeTruthy()

  const retryWhBtn = Array.from(whDialog.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['common.retryOriginal']),
  )
  expect(retryWhBtn).toBeTruthy()
  retryWhBtn!.click()
  await vi.waitFor(() => expect(whRotateCalls).toHaveLength(2))
  expect(whRotateCalls[1]!.path).toContain(whA.id)
  expect(whRotateCalls[1]!.key).toBe(whRotateCalls[0]!.key)
  await vi.waitFor(() => expect(whRotateButtons().every((b) => !b.disabled)).toBe(true))
})

it('sends grant_id and Idempotency-Key on grant revoke and retires stale uncertain retry after re-authorization (R4-01)', async () => {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', '/me/apps')

  const appId = '01944000-0000-7000-8000-00000000b901'
  const grant1 = '01944000-0000-7000-8000-00000000a901'
  const grant2 = '01944000-0000-7000-8000-00000000a902'
  let currentGrants = [
    {
      grant_id: grant1,
      app_id: appId,
      client_id: 'shc_reauthapp1234567',
      name: 'Reauth App',
      description: '',
      homepage_url: 'https://reauth.example.org',
      app_state: 'active',
      scopes: ['profile:read'],
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    },
  ]
  const deleteCalls: { grantId: string | null; key: string | null }[] = []
  let failGetAfterDelete = true

  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/me/oauth-grants') && r.method === 'GET') {
      if (deleteCalls.length > 0 && failGetAfterDelete) {
        return Response.json({ code: 'internal' }, { status: 503 })
      }
      return Response.json(currentGrants)
    }
    if (r.method === 'DELETE' && url.pathname.includes('/me/oauth-grants/')) {
      deleteCalls.push({
        grantId: url.searchParams.get('grant_id'),
        key: r.headers.get('Idempotency-Key'),
      })
      if (deleteCalls.length === 1) {
        // Server commits revocation of grant1, then user re-authorizes with grant2, while client got 503.
        currentGrants = [{ ...currentGrants[0]!, grant_id: grant2, scopes: ['profile:read', 'catalog:read'] }]
        return Response.json({ code: 'internal' }, { status: 503 })
      }
      if (deleteCalls.length === 2) {
        // Part 2: first attempt to revoke grant2 returns 503 uncertain.
        return Response.json({ code: 'internal' }, { status: 503 })
      }
      // Part 2 retry with original Idempotency-Key + grant_id=grant2 -> succeeds.
      currentGrants = []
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

  await vi.waitFor(() => expect(host.textContent).toContain('Reauth App'))
  const revokeBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['openPlatform.authorizedApps.revoke']),
  )
  revokeBtn!.click()
  await vi.waitFor(() => expect(deleteCalls).toHaveLength(1))
  expect(deleteCalls[0]!.grantId).toBe(grant1)
  expect(deleteCalls[0]!.key).toBeTruthy()

  // While post-delete GET failed, uncertain notice shows frozen target + action context.
  await vi.waitFor(() => expect(host.textContent).toContain(zh['common.retryOriginal']))
  const uncertainAlert = host.querySelector<HTMLElement>('.notice-warning[role="alert"]')
  expect(uncertainAlert?.textContent).toContain('Reauth App')
  expect(uncertainAlert?.textContent).toContain(zh['openPlatform.authorizedApps.revoke'])

  // Part 1: When refreshed list arrives containing brand-new grant2 (grant1 gone), stale retry banner is retired automatically!
  failGetAfterDelete = false
  const refetchErrBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['common.retry']),
  )
  refetchErrBtn!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['openPlatform.scopes.catalog:read']))
  await vi.waitFor(() => expect(host.textContent).not.toContain(zh['common.retryOriginal']))
  expect(deleteCalls).toHaveLength(1)

  // Part 2: Trigger revoke on grant2 -> 503 (list stays offline) -> explicit retry sends SAME Idempotency-Key & grant_id=grant2!
  failGetAfterDelete = true
  const revokeBtn2 = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['openPlatform.authorizedApps.revoke']),
  )
  revokeBtn2!.click()
  await vi.waitFor(() => expect(deleteCalls).toHaveLength(2))
  expect(deleteCalls[1]!.grantId).toBe(grant2)
  await vi.waitFor(() => expect(host.textContent).toContain(zh['common.retryOriginal']))
  const retryOrig = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['common.retryOriginal']),
  )
  retryOrig!.click()
  await vi.waitFor(() => expect(deleteCalls).toHaveLength(3))
  expect(deleteCalls[2]!.grantId).toBe(grant2)
  expect(deleteCalls[2]!.key).toBe(deleteCalls[1]!.key)
})

it('renders distinct frozen target and action context when concurrent different mutations are uncertain (R4-02)', async () => {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', '/developers')

  const appA = {
    id: '01944000-0000-7000-8000-00000000e201',
    owner_id: 'u1',
    client_id: 'shc_appa222222222222',
    name: 'App Alpha',
    description: '',
    homepage_url: '',
    client_type: 'confidential',
    secret_prefix: 'shs_aaaaaaaa',
    redirect_uris: ['https://alpha.example.org/cb'],
    allowed_scopes: ['profile:read'],
    grant_types: ['authorization_code'],
    state: 'active',
    decision_reason: '',
    revision: 1,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
  const appB = {
    ...appA,
    id: '01944000-0000-7000-8000-00000000e202',
    client_id: 'shc_appb222222222222',
    name: 'App Beta',
  }

  const calls: string[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/me/developer-apps') && r.method === 'GET') {
      return Response.json({ items: [appA, appB], next_cursor: '' })
    }
    if (r.method === 'DELETE' && url.pathname.includes('/me/developer-apps/')) {
      calls.push(`DELETE:${url.pathname}`)
      if (calls.filter((c) => c.startsWith('DELETE:')).length === 1) {
        return Response.json({ code: 'internal' }, { status: 503 })
      }
      return new Response(null, { status: 204 })
    }
    if (r.method === 'POST' && url.pathname.endsWith('/rotate-secret')) {
      calls.push(`ROTATE:${url.pathname}`)
      if (calls.filter((c) => c.startsWith('ROTATE:')).length === 1) {
        return Response.json({ code: 'internal' }, { status: 503 })
      }
      return Response.json({ ...appA, revision: 2, client_secret: 'shs_alpha_retried_secret' })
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

  await vi.waitFor(() => expect(host.textContent).toContain('App Beta'))

  // 1) Revoke App B -> 503 (submitted FIRST, rendered SECOND in template).
  const revokeButtons = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).filter((b) =>
    b.textContent?.includes(zh['openPlatform.developers.revokeApp']),
  )
  revokeButtons[1]!.click()
  await vi.waitFor(() => expect(calls).toHaveLength(1))

  // 2) Rotate App A secret -> 503 (submitted SECOND, rendered FIRST in template).
  const rotateButtons = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).filter((b) =>
    b.textContent?.includes(zh['openPlatform.developers.rotateSecret']),
  )
  rotateButtons[0]!.click()
  await vi.waitFor(() => expect(calls).toHaveLength(2))

  // Both uncertain alerts must be distinguishable by frozen target name + action!
  const alerts = Array.from(host.querySelectorAll<HTMLElement>('[role="alert"]'))
  expect(alerts).toHaveLength(2)
  expect(alerts[0]!.isEqualNode(alerts[1]!)).toBe(false)

  const alphaAlert = alerts.find((el) => el.textContent?.includes('App Alpha'))
  const betaAlert = alerts.find((el) => el.textContent?.includes('App Beta'))
  expect(alphaAlert?.textContent).toContain(zh['openPlatform.developers.rotateSecret'])
  expect(betaAlert?.textContent).toContain(zh['openPlatform.developers.revokeApp'])

  // Clicking Beta's specific retry button retries DELETE on App B, and Alpha's retries ROTATE on App A.
  betaAlert!.querySelector<HTMLButtonElement>('button')!.click()
  await vi.waitFor(() => expect(calls).toHaveLength(3))
  expect(calls[2]).toContain(`DELETE:/api/v1/me/developer-apps/${appB.id}`)

  alphaAlert!.querySelector<HTMLButtonElement>('button')!.click()
  await vi.waitFor(() => expect(calls).toHaveLength(4))
  expect(calls[3]).toContain(`ROTATE:/api/v1/me/developer-apps/${appA.id}/rotate-secret`)
})
