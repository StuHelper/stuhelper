// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, type Component } from 'vue'
import { RouterView } from 'vue-router'
import { createShell } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { provideAccess } from '../account/access'
import { answerConfirm, question } from '../../shared/ui/confirm'
import { isSafeOAuthRedirect } from './api'
import OAuthAuthorizeView from './OAuthAuthorizeView.vue'
import AuthorizedAppsView from './AuthorizedAppsView.vue'
import DeveloperAppsView from './DeveloperAppsView.vue'

let stop: (() => void) | undefined
afterEach(() => {
  answerConfirm(false)
  stop?.()
  stop = undefined
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  localStorage.clear()
  history.replaceState({}, '', '/')
})

function makeApp(overrides: Record<string, unknown> = {}) {
  return {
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
    ...overrides,
  }
}

function mountView(urlPath: string, routePath: string, component: Component, title: string) {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', urlPath)
  const zh = messages.initial['zh-CN']
  const host = document.createElement('div')
  document.body.append(host)
  const app = createShell(
    defineComponent(() => {
      provideAccess()
      return () => h(RouterView)
    }),
    [{ path: routePath, component, meta: { title } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)
  const findButton = (root: ParentNode, text: string) =>
    Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
      b.textContent?.includes(text),
    )
  return { host, zh, router: app.config.globalProperties.$router, findButton }
}

it('validates safe OAuth redirect URIs', () => {
  const valid = [
    'https://app.example.org/cb?code=1',
    'http://127.0.0.1:8787/cb?code=1',
    'http://127.0.0.2:8080/cb?code=1',
    'http://localhost:3000/cb',
    'http://[::1]:8080/cb',
  ]
  const invalid = [
    'http://evil.example.org/cb',
    'http://128.0.0.1:8080/cb',
    'https://app.example.org/cb#frag',
    'https://user:pass@app.example.org/cb',
    'javascript:alert(1)',
    'not-a-url',
  ]
  for (const uri of valid) {
    expect(isSafeOAuthRedirect(uri, 'public'), uri).toBe(true)
    expect(isSafeOAuthRedirect(uri, 'confidential'), uri).toBe(uri.startsWith('https:'))
  }
  for (const uri of invalid) expect(isSafeOAuthRedirect(uri), uri).toBe(false)
})

it('preserves opaque state with whitespace and ignores stale response after query change', async () => {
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
      seenStateInDecide = ((await r.json()) as { state: string }).state
      return new Promise<Response>((resolve) => {
        resolveDecideA = resolve
      })
    }
    return Response.json({})
  })

  const { host, zh, router, findButton } = mountView(
    queryA,
    '/oauth/authorize',
    OAuthAuthorizeView,
    'openPlatform.authorize.title',
  )
  await vi.waitFor(() => expect(host.textContent).toContain('Page A App'))
  expect(seenStateInPreview).toBe(stateA)

  findButton(host, zh['openPlatform.authorize.approve'])!.click()
  await vi.waitFor(() => expect(resolveDecideA).toBeDefined())
  expect(seenStateInDecide).toBe(stateA)

  await router.push(queryB)
  await vi.waitFor(() => expect(host.textContent).toContain('Page B App'))

  resolveDecideA!(Response.json({ redirect_to: 'javascript:alert(1)' }))
  await new Promise((r) => setTimeout(r, 25))
  expect(host.textContent).toContain('Page B App')
  expect(host.textContent).not.toContain(zh['openPlatform.authorize.invalidParams'])
})

it('closes sheets, retries uncertain create/rotate with same Idempotency-Key, and renders webhook secrets in modal', async () => {
  const createdApp = makeApp()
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
      if (appPostCount === 1) return Response.json({ code: 'internal' }, { status: 503 })
      appsList = [createdApp]
      return Response.json(createdApp)
    }
    if (url.pathname.endsWith('/webhooks') && r.method === 'GET') return Response.json(webhooksList)
    if (url.pathname.endsWith('/webhooks') && r.method === 'POST') {
      if ((await r.json()).url === 'https://localhost/ev')
        return Response.json({ code: 'invalid' }, { status: 422 })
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
      if (whRotateCount === 1) return Response.json({ code: 'internal' }, { status: 503 })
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

  const { host, zh, findButton } = mountView(
    '/developers',
    '/developers',
    DeveloperAppsView,
    'openPlatform.developers.title',
  )
  await vi.waitFor(() => expect(host.textContent).toContain(zh['openPlatform.developers.createApp']))

  findButton(host, zh['openPlatform.developers.createApp'])!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy())
  document.querySelector<HTMLButtonElement>('[role="dialog"] .sheet-close')!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeNull())

  findButton(host, zh['openPlatform.developers.createApp'])!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy())
  const dialog = document.querySelector<HTMLElement>('[role="dialog"]')!
  const nameInput = dialog.querySelector<HTMLInputElement>('input[type="text"]')!
  nameInput.value = 'Retry App'
  nameInput.dispatchEvent(new Event('input'))
  const redirectInput = dialog.querySelectorAll<HTMLTextAreaElement>('textarea')[1]!
  expect(dialog.textContent).toContain(zh['openPlatform.fields.confidentialRedirectUris'])
  redirectInput.value = 'http://127.0.0.1:8080/cb'
  redirectInput.dispatchEvent(new Event('input'))
  dialog.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(dialog.querySelector('[role=alert]')?.textContent)
    .toContain(zh['openPlatform.fields.confidentialRedirectUris']))
  expect(appPostCount).toBe(0)
  redirectInput.value = 'https://app.example.org/cb'
  redirectInput.dispatchEvent(new Event('input'))
  dialog.querySelector<HTMLFormElement>('form')!.dispatchEvent(new Event('submit', { cancelable: true }))

  await vi.waitFor(() => expect(findButton(dialog, zh['common.retryOriginal'])).toBeTruthy())
  findButton(dialog, zh['common.retryOriginal'])!.click()
  await vi.waitFor(() => expect(appPostCount).toBe(2))
  expect(seenKeys[0]).toBeTruthy()
  expect(seenKeys[1]).toBe(seenKeys[0])
  await vi.waitFor(() => expect(host.textContent).toContain(zh['openPlatform.developers.secretReplayHint']))

  await vi.waitFor(() => expect(findButton(host, zh['openPlatform.webhooks.title'])).toBeTruthy())
  findButton(host, zh['openPlatform.webhooks.title'])!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy())
  const whDialog = document.querySelector<HTMLElement>('[role="dialog"]')!
  const urlInput = whDialog.querySelector<HTMLInputElement>('input[type="url"]')!
  expect(urlInput.dir).toBe('ltr')
  expect(whDialog.textContent).toContain(zh['openPlatform.webhooks.purpose'])
  urlInput.value = 'https://localhost/ev'
  urlInput.dispatchEvent(new Event('input'))
  whDialog.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(whDialog.querySelector('[role=alert]')?.textContent)
    .toContain(zh['openPlatform.webhooks.invalidUrl']))
  urlInput.value = 'https://hooks.example.org/ev'
  urlInput.dispatchEvent(new Event('input'))
  whDialog.querySelector<HTMLFormElement>('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() =>
    expect(whDialog.querySelector('[data-testid="one-time-webhook-secret"]')?.textContent).toBe('whsec_test_modal_val'),
  )

  expect(whDialog.querySelector('.op-secret-box strong')?.textContent).toBe(zh['openPlatform.webhooks.oneTimeSecretTitle'])
  findButton(whDialog, zh['openPlatform.developers.rotateSecret'])!.click()
  await vi.waitFor(() => expect(findButton(whDialog, zh['common.retryOriginal'])).toBeTruthy())

  whDialog.querySelector<HTMLButtonElement>('.sheet-close')!.click()
  await vi.waitFor(() => expect(question.value?.message).toBe(zh['common.leaveUncertain']))
  answerConfirm(false)
  expect(document.querySelector('[role="dialog"]')).toBeTruthy()

  findButton(whDialog, zh['common.retryOriginal'])!.click()
  await vi.waitFor(() => expect(whRotateCount).toBe(2))
  expect(seenRotateKeys[0]).toBeTruthy()
  expect(seenRotateKeys[1]).toBe(seenRotateKeys[0])
  await vi.waitFor(() => expect(whDialog.textContent).toContain(zh['openPlatform.webhooks.secretReplayHint']))
  expect(whDialog.querySelector('[data-testid="one-time-webhook-secret"]')).toBeNull()

  whDialog.querySelector<HTMLButtonElement>('.sheet-close')!.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeNull())
})

it('blocks sibling app actions while an uncertain mutation awaits retry', async () => {
  const appA = makeApp({ id: '01944000-0000-7000-8000-00000000e101', name: 'App Alpha' })
  const appB = makeApp({ id: '01944000-0000-7000-8000-00000000e102', name: 'App Beta' })
  const rotateCalls: { path: string; key: string }[] = []

  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/me/developer-apps') && r.method === 'GET') {
      return Response.json({ items: [appA, appB], next_cursor: '' })
    }
    if (url.pathname.endsWith('/rotate-secret') && r.method === 'POST') {
      rotateCalls.push({ path: url.pathname, key: r.headers.get('Idempotency-Key') ?? '' })
      if (rotateCalls.length === 1) return Response.json({ code: 'internal' }, { status: 503 })
      return Response.json({ ...appA, client_secret: 'shs_retried_alpha' })
    }
    return Response.json({})
  })

  const { host, zh, findButton } = mountView(
    '/developers',
    '/developers',
    DeveloperAppsView,
    'openPlatform.developers.title',
  )
  await vi.waitFor(() => expect(host.textContent).toContain('App Beta'))

  const cards = Array.from(host.querySelectorAll<HTMLElement>('article.op-card'))
  findButton(cards[0]!, zh['openPlatform.developers.rotateSecret'])!.click()
  await vi.waitFor(() => expect(findButton(host, zh['common.retryOriginal'])).toBeTruthy())

  expect(findButton(cards[1]!, zh['openPlatform.developers.rotateSecret'])!.disabled).toBe(true)
  expect(findButton(cards[1]!, zh['openPlatform.developers.revokeApp'])!.disabled).toBe(true)

  findButton(host, zh['common.retryOriginal'])!.click()
  await vi.waitFor(() => expect(rotateCalls).toHaveLength(2))
  expect(rotateCalls[0]!.path).toContain(appA.id)
  expect(rotateCalls[1]!.path).toContain(appA.id)
  expect(rotateCalls[1]!.key).toBe(rotateCalls[0]!.key)
})

it('revokes authorized apps with grant_id and retries uncertain failures cleanly', async () => {
  let deleteCalls = 0
  const seenGrantIds: (string | null)[] = []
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
      deleteCalls += 1
      seenGrantIds.push(url.searchParams.get('grant_id'))
      if (deleteCalls === 1) return Response.json({ code: 'internal' }, { status: 503 })
      revoked = true
      return new Response(null, { status: 204 })
    }
    return Response.json({})
  })

  const { host, zh, findButton } = mountView(
    '/me/apps',
    '/me/apps',
    AuthorizedAppsView,
    'openPlatform.authorizedApps.title',
  )
  await vi.waitFor(() => expect(host.textContent).toContain('Campus Reader'))
  findButton(host, zh['openPlatform.authorizedApps.revoke'])!.click()
  await vi.waitFor(() => expect(findButton(host, zh['common.retryOriginal'])).toBeTruthy())
  findButton(host, zh['common.retryOriginal'])!.click()

  await vi.waitFor(() => expect(host.textContent).toContain(zh['openPlatform.authorizedApps.empty']))
  expect(seenGrantIds).toEqual([
    '01944000-0000-7000-8000-00000000a101',
    '01944000-0000-7000-8000-00000000a101',
  ])
})

it('withdraws one scope without accidentally revoking the whole grant', async () => {
  const urls: URL[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session'))
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    if (r.method === 'DELETE') {
      urls.push(url)
      return new Response(null, { status: 204 })
    }
    if (url.pathname.endsWith('/me/oauth-grants'))
      return Response.json([{ ...makeApp(), app_id: 'app', grant_id: 'grant', app_state: 'active',
        scopes: urls.length ? ['catalog:read'] : ['profile:read', 'catalog:read'] }])
    return Response.json({})
  })
  const { host } = mountView('/me/apps', '/me/apps', AuthorizedAppsView, 'openPlatform.authorizedApps.title')
  await vi.waitFor(() => expect(host.querySelectorAll('.tag button')).toHaveLength(2))
  host.querySelector<HTMLButtonElement>('.tag button')!.click()
  await vi.waitFor(() => expect(host.querySelectorAll('.tag button')).toHaveLength(0))
  expect(urls).toHaveLength(1)
  expect(urls[0].searchParams.get('grant_id')).toBe('grant')
  expect(urls[0].searchParams.getAll('scopes')).toEqual(['profile:read'])
})

it('only offers member deletion acknowledgements to public clients', async () => {
  const app = makeApp({ client_type: 'public' })
  const confidential = makeApp({ id: 'confidential' })
  const notice = {
    id: 'notice', app_id: app.id, acknowledgement: 'pending', ack_note: '',
    scopes: ['profile:read'], user_ref: 'pairwise-subject', reason: 'revocation',
    created_at: '2026-02-01T00:00:00Z',
  }
  const transitions: string[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    const { pathname } = new URL(r.url)
    if (pathname.endsWith('/auth/session'))
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    if (pathname.endsWith('/me/developer-apps')) return Response.json({ items: [confidential, app] })
    if (pathname.endsWith('/' + app.id + '/notices')) return Response.json({ items: [notice] })
    if (pathname.endsWith('/' + app.id + '/notices/notice/acknowledge') && r.method === 'POST') {
      notice.acknowledgement = (await r.json()).acknowledgement
      transitions.push(notice.acknowledgement)
      return Response.json(notice)
    }
    return Response.json({})
  })
  const { host, zh, findButton } = mountView('/developers', '/developers', DeveloperAppsView, 'openPlatform.developers.title')
  await vi.waitFor(() => expect(host.querySelectorAll('article')).toHaveLength(2))
  const [server, browser] = host.querySelectorAll('article')
  expect(server.textContent).toContain('/api/v1/open/notices')
  expect(findButton(server, zh['openPlatform.notices.title'])).toBeUndefined()
  expect(browser.textContent).not.toContain('/api/v1/open/notices')
  findButton(browser, zh['openPlatform.notices.title'])!.click()
  const actions = () => document.querySelectorAll<HTMLButtonElement>('[role=dialog] article .op-actions button')
  await vi.waitFor(() => expect(document.body.textContent).toContain('pairwise-subject'))
  for (const [index, count] of [2, 2, 1].entries()) {
    await vi.waitFor(() => {
      expect(actions()).toHaveLength(count)
      expect(actions()[0].disabled).toBe(false)
    })
    actions()[0].click()
    await vi.waitFor(() => expect(transitions).toHaveLength(index + 1))
  }
  await vi.waitFor(() => expect(actions()).toHaveLength(0))
  expect(transitions).toEqual(['received', 'retention_exception', 'deleted'])
})

it('localizes webhook deliveries and stops fetching them before deleting the selected endpoint', async () => {
  const app = makeApp()
  const hook = { id: 'hook', url: 'https://hooks.example.org/ev', enabled: true, events: ['webhook.test'] }
  let deleted = false
  let deliveryRequests = 0
  vi.stubGlobal('fetch', async (r: Request) => {
    const { pathname } = new URL(r.url)
    if (pathname.endsWith('/auth/session'))
      return Response.json({ id: 'u1', username: 'alice', display_name: 'Alice', grants: [], permissions: [] })
    if (pathname.endsWith('/me/developer-apps')) return Response.json({ items: [app] })
    if (pathname.endsWith('/webhooks')) return Response.json(deleted ? [] : [hook])
    if (pathname.endsWith('/hook/deliveries')) {
      deliveryRequests++
      return Response.json({ items: ['network_error', 'disabled'].map((error_code, i) => ({
        id: String(i), event_type: 'webhook.test', created_at: app.created_at, error_code,
        status: i ? 'failed' : 'retrying', attempt_count: i ? 0 : 3,
      })) })
    }
    if (pathname.endsWith('/webhooks/hook') && r.method === 'DELETE') {
      deleted = true
      return new Response(null, { status: 204 })
    }
    return Response.json({})
  })
  const { host, zh, findButton } = mountView('/developers', '/developers', DeveloperAppsView, 'openPlatform.developers.title')
  await vi.waitFor(() => expect(host.textContent).toContain(app.name))
  findButton(host, zh['openPlatform.webhooks.title'])!.click()
  await vi.waitFor(() => expect(document.body.textContent).toContain(hook.url))
  const dialog = document.querySelector<HTMLElement>('[role=dialog]')!
  findButton(dialog, zh['openPlatform.webhooks.deliveries'])!.click()
  await vi.waitFor(() => expect(dialog.textContent).toContain(zh['openPlatform.deliveryErrors.network_error']))
  expect(dialog.textContent).toContain(zh['openPlatform.deliveryErrors.disabled'])
  for (const count of ['0', '3'])
    expect(dialog.textContent).toContain(zh['openPlatform.webhooks.attempts'].replace('{count}', count))
  findButton(dialog, zh['openPlatform.webhooks.delete'])!.click()
  await vi.waitFor(() => expect(dialog.textContent).toContain(zh['openPlatform.webhooks.empty']))
  expect(dialog.querySelector('h3')).toBeNull()
  expect(deliveryRequests).toBe(1)
})
