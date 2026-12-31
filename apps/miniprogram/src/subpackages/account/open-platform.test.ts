import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { Binding, screen } from '../../runtime/page'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
  vi.resetModules()
})

type Call = { method: string; path: string; body?: unknown; key: string; query: URLSearchParams }
type Result = [number, unknown?, string?]
type Route = 'developerApps' | 'grants' | 'oauthAuthorize'
const apps = '/api/v1/me/developer-apps'
const hooks = apps + '/app/webhooks'
const notices = apps + '/public/notices'
const authorize = '/api/v1/oauth/authorize'
const oauth = {
  client_id: 'testclient123',
  code_challenge: 'x'.repeat(43),
  code_challenge_method: 'S256',
  response_type: 'code',
  scope: 'profile:read catalog:read',
  state: '  opaque+% state  ',
  redirect_uri: 'https://third.example.org/callback?p=1',
}
const preview = {
  app_id: 'app',
  client_id: oauth.client_id,
  redirect_uri: oauth.redirect_uri,
  name: 'Reader',
  description: 'Reader app',
  state: oauth.state,
  requested_scopes: oauth.scope.split(' '),
  already_granted_scopes: [],
}
const client = {
  id: 'app',
  client_id: oauth.client_id,
  name: 'Reader',
  client_type: 'confidential',
  description: 'Description',
  homepage_url: 'https://third.example.org',
  grant_types: ['authorization_code', 'refresh_token'],
  redirect_uris: [oauth.redirect_uri],
  allowed_scopes: ['profile:read', 'catalog:read'],
  revision: 4,
  state: 'active',
  secret_prefix: 'abc',
}
const hook = {
  id: 'hook',
  app_id: 'app',
  url: 'https://hooks.example.org/stu',
  revision: 1,
  description: 'hook',
  enabled: true,
  events: ['webhook.test', 'oauth.grant.revoked'],
}
const callback = oauth.redirect_uri + '&' + new URLSearchParams({ code: 'abc', state: oauth.state })
async function mount(
  route: Route,
  respond: (call: Call) => Result | Promise<Result>,
  {
    query = {},
    guest = false,
    enabled = true,
    supported = true,
  }: {
    query?: Record<string, string>
    guest?: boolean
    enabled?: boolean
    supported?: boolean
  } = {},
) {
  const register = vi.fn<(page: ReturnType<typeof screen> & Binding) => void>()
  const calls: Call[] = []
  const platform = {
    canIUse: () => supported,
    navigateTo: vi.fn(),
    reLaunch: vi.fn(),
    showToast: vi.fn(),
    removeStorageSync: vi.fn(),
    setStorageSync: vi.fn(),
    setClipboardData: vi.fn(),
    pageScrollTo: vi.fn(),
    request(o: WechatRequestOptions) {
      const url = new URL(o.url)
      const call = {
        path: url.pathname,
        method: o.header['X-HTTP-Method-Override'] || o.method,
        body: o.data ? JSON.parse(new TextDecoder().decode(o.data)) : undefined,
        key: o.header['idempotency-key'],
        query: url.searchParams,
      }
      calls.push(call)
      void Promise.resolve(respond(call)).then(([statusCode, data, policy = 'no-store']) => {
        if (!statusCode) return o.fail({ errMsg: 'offline' })
        o.success({
          statusCode,
          header: { 'Content-Type': 'application/json', 'Cache-Control': policy },
          data: new TextEncoder().encode(JSON.stringify(data)).buffer,
        })
      })
      return { abort: vi.fn() }
    },
  }
  vi.stubEnv('VITE_API_ORIGIN', 'https://stu.example.org')
  vi.stubGlobal('Page', register)
  vi.stubGlobal('wx', platform)
  const { session, clearViews, clearSession } = await import('../../runtime/session')
  if (!guest)
    session.principal = {
      id: 'member',
      username: 'me',
      display_name: '',
      grants: [],
      permissions: [],
      closure_effective_at: null,
      consent_required: false,
      is_super_admin: false,
    }
  session.capabilities = enabled ? ['open_platform'] : []
  if (route === 'developerApps') await import('./developerApps')
  if (route === 'grants') await import('./grants')
  if (route === 'oauthAuthorize') await import('./oauthAuthorize')
  const state: Record<string, unknown> = {}
  const page = Object.assign(register.mock.calls[0][0], {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, ready?: () => void) {
      Object.assign(state, structuredClone(patch))
      ready?.()
    },
  })
  page.onLoad(Object.fromEntries(Object.entries(query).map(([k, v]) => [k, encodeURIComponent(v)])))
  page.onShow()
  await vi.waitFor(() => {
    if (guest) expect(platform.reLaunch).toHaveBeenCalled()
    else expect(state).toMatchObject({ active: true, busy: false })
  })
  return { page, state, calls, platform, clearViews, clearSession, session }
}

it('validates client type and grant selection, snapshots a failed save and only replays the original key', async () => {
  let pending = true
  const { page, calls, state, platform, clearViews } = await mount('developerApps', (r) => {
    if (r.method === 'GET') return [200, { items: [] }]
    if (pending) {
      pending = false
      return [0]
    }
    return [200, { ...client, client_type: 'public', state: 'pending' }]
  })
  await page.perform('createApp')
  page.context!.fill({ name: ' X ', clientType: 'public', redirects: 'http://example.org' })
  await page.perform('saveApp')
  expect(calls).toHaveLength(1)
  page.context!.fill(
    { name: ' Reader ', redirects: 'http://127.0.0.1:4321/cb\n' },
    { client_credentials: true },
  )
  await page.perform('changeType')
  expect(page.context!.flags.client_credentials).toBe(false)
  await Promise.all([page.perform('saveApp'), page.perform('saveApp')])
  expect(state.model).toMatchObject({ uncertain: true })
  page.context!.fill({ name: 'Other' })
  await page.perform('saveApp')
  await page.perform('retryWrite')
  const writes = calls.filter((c) => c.method === 'POST')
  expect(writes).toHaveLength(2)
  expect(writes[0].key).toBeTruthy()
  expect(writes[1].key).toBe(writes[0].key)
  expect(writes[1].body).toEqual(writes[0].body)
  expect(writes[0].body).toEqual({
    name: 'Reader',
    client_type: 'public',
    redirect_uris: ['http://127.0.0.1:4321/cb'],
    allowed_scopes: ['profile:read', 'catalog:read'],
    grant_types: ['authorization_code', 'refresh_token'],
  })
  expect(state.model).toMatchObject({ mode: 'apps', uncertain: false })
  expect(platform.setClipboardData).not.toHaveBeenCalled()
  clearViews('background')
  expect(state.model).toEqual({})
})

it('keeps plaintext out of lists, refreshes after conflict and revocation, and erases a revealed key', async () => {
  let revision = 4
  const { page, calls, state, platform } = await mount('developerApps', (r) => {
    if (r.method === 'GET')
      return [
        200,
        {
          items: [
            { ...client, revision, client_secret: 'never-show' },
            { ...client, id: 'revoked', state: 'revoked' },
          ],
        },
      ]
    if (r.method === 'PATCH' && revision++ === 4) return [409, {}]
    if (r.method === 'PATCH') return [200, { ...client, revision }]
    if (r.method === 'DELETE') return [404, {}]
    return [200, { ...client, client_secret: 'only-once' }]
  })
  expect(JSON.stringify(state)).not.toContain('never-show')
  await page.perform('rotateApp', { id: 'revoked' })
  await page.perform('editApp', { id: 'revoked' })
  await page.perform('hooks', { id: 'revoked' })
  expect(calls).toHaveLength(1)
  for (const n of [4, 5]) {
    await page.perform('editApp', { id: 'app' })
    page.context!.fill({ description: '', homepage: '', name: ' Updated ' })
    await page.perform('saveApp')
    if (n === 4) {
      expect(state.model).toMatchObject({ mode: 'apps' })
    }
    const body = calls.filter((r) => r.method === 'PATCH').at(-1)?.body
    expect(body).toMatchObject({
      expected_revision: n,
      name: 'Updated',
      description: '',
      homepage_url: '',
    })
    expect(body).not.toHaveProperty('client_type')
  }
  await page.perform('rotateApp', { id: 'app' })
  expect(JSON.stringify(state)).not.toContain('only-once')
  await page.perform('reveal')
  expect(state.model).toMatchObject({ secret: 'only-once' })
  expect(platform.setClipboardData).not.toHaveBeenCalled()
  await page.perform('dismiss')
  expect(JSON.stringify(state)).not.toContain('only-once')
  await page.perform('revokeApp', { id: 'app' })
  expect(calls.slice(-2).map((c) => c.method)).toEqual(['DELETE', 'GET'])
  expect(state.error).toBe('')
})

it('manages webhooks, blocks disabled test deliveries and paginates a queued test', async () => {
  let enabled = false
  const { page, state, calls } = await mount('developerApps', (r) => {
    if (r.path === apps) return [200, { items: [client] }]
    if (r.path === hooks && r.method === 'GET')
      return [200, [{ ...hook, enabled, signing_secret: 'list-secret' }]]
    if (r.path.endsWith('/test'))
      return [200, { id: 'test', webhook_id: hook.id, app_id: client.id, status: 'pending' }]
    if (r.path.endsWith('/deliveries'))
      return [
        200,
        {
          items: [
            {
              id: r.query.has('cursor') ? 'old' : 'test',
              app_id: client.id,
              webhook_id: hook.id,
              status: 'delivered',
            },
          ],
          next_cursor: r.query.has('cursor') ? undefined : 'next',
        },
      ]
    if (r.method === 'DELETE') return [204]
    if (r.method === 'PATCH') {
      if ((r.body as { enabled?: boolean }).enabled) enabled = true
      return [200, { ...hook, enabled }]
    }
    return [200, { ...hook, signing_secret: r.path === hooks ? 'created-once' : undefined }]
  })
  await page.perform('hooks', { id: 'app' })
  expect(JSON.stringify(state)).not.toContain('list-secret')
  await page.perform('testHook', { id: hook.id })
  await page.perform('deleteHook', { id: 'unknown' })
  await page.perform('createHook')
  page.context!.fill({ url: 'http://bad.example.org' })
  await page.perform('saveHook')
  expect(calls).toHaveLength(2)
  page.context!.fill({ url: hook.url })
  await page.perform('saveHook')
  await page.perform('reveal')
  expect(state.model).toMatchObject({ secret: 'created-once' })
  await page.perform('dismiss')
  await page.perform('editHook', { id: hook.id })
  page.context!.fill({ description: ' new ' }, { 'oauth.grant.revoked': false })
  await page.perform('saveHook')
  await page.perform('toggleHook', { id: hook.id })
  expect(calls.filter((r) => r.method === 'PATCH').map((r) => r.body)).toEqual([
    { description: 'new', expected_revision: 1, events: ['webhook.test'] },
    { enabled: true, expected_revision: 1 },
  ])
  await page.perform('rotateHook', { id: hook.id })
  expect(state.model).toMatchObject({ replay: 'openPlatform.webhooks.secretReplayHint' })
  await page.perform('dismiss')
  await page.perform('testHook', { id: hook.id })
  expect(state.model).toMatchObject({ mode: 'deliveries', more: true })
  await page.perform('more')
  expect(calls.at(-1)?.query.get('cursor')).toBe('next')
  expect(state.model).toMatchObject({ items: [{ id: 'test' }, { id: 'old' }], more: false })
  await page.perform('back')
  await page.perform('deleteHook', { id: hook.id })
  expect(calls.at(-2)).toMatchObject({ method: 'DELETE', path: hooks + '/hook' })
  expect(calls.filter((r) => r.method === 'POST' || r.method === 'PATCH').every((r) => r.key)).toBe(
    true,
  )
})

it('limits receipts to public clients including revoked ones and follows the allowed transitions', async () => {
  let status = 'pending'
  const { page, calls } = await mount('developerApps', (r) => {
    if (r.path === apps)
      return [
        200,
        { items: [client, { ...client, id: 'public', client_type: 'public', state: 'revoked' }] },
      ]
    if (r.method === 'POST') status = (r.body as { acknowledgement: string }).acknowledgement
    const row = {
      id: 'notice',
      app_id: 'public',
      acknowledgement: status,
      scopes: ['catalog:read'],
    }
    return [200, r.method === 'GET' ? { items: [row] } : row]
  })
  await page.perform('notices', { id: client.id })
  expect(calls).toHaveLength(1)
  await page.perform('notices', { id: 'public' })
  page.context!.fill({ notice: '  task completed  ' })
  for (const next of [
    'retention_exception',
    'received',
    'received',
    'retention_exception',
    'deleted',
    'received',
  ])
    await page.perform('ack', { id: 'notice', next })
  const acks = calls.filter((r) => r.method === 'POST')
  expect(acks.map((r) => r.body)).toEqual([
    { acknowledgement: 'received', ack_note: 'task completed' },
    { acknowledgement: 'retention_exception' },
    { acknowledgement: 'deleted' },
  ])
  expect(acks.every((r) => r.path === notices + '/notice/acknowledge')).toBe(true)
})

it('drops late rotated secrets on session end', async () => {
  let finish!: (value: Result) => void
  const { page, state, clearSession } = await mount('developerApps', (r) =>
    r.method === 'GET'
      ? [200, { items: [client] }]
      : new Promise<Result>((resolve) => {
          finish = resolve
        }),
  )
  const write = page.perform('rotateApp', { id: client.id })
  await vi.waitFor(() => expect(finish).toBeDefined())
  clearSession()
  finish([200, { ...client, client_secret: 'late-secret' }])
  await write
  expect(state.model).toEqual({})
})

it('binds a partial revocation to the selected grant and recovers an already removed grant', async () => {
  const { page, state, calls } = await mount('grants', ({ method }) =>
    method === 'GET'
      ? [200, [{ app_id: 'app', grant_id: 'g', scopes: ['catalog:read', 'profile:read'] }]]
      : [404, {}],
  )
  await page.perform('partial', { id: 'g', scope: 'unrequested' })
  await page.perform('partial', { id: 'g' })
  await page.perform('partial', { id: 'g', scope: 'catalog:read' })
  await page.perform('full', { id: 'g' })
  expect(calls.map((r) => r.method)).toEqual(['GET', 'DELETE', 'GET', 'DELETE', 'GET'])
  expect(Object.fromEntries(calls[1].query)).toEqual({ grant_id: 'g', scopes: 'catalog:read' })
  expect(Object.fromEntries(calls[3].query)).toEqual({ grant_id: 'g' })
  expect(state.error).toBe('')
})

it.each([{ guest: true }, { enabled: false }])(
  'requires the member capability for authorization %j',
  async (config) => {
    const { calls } = await mount('oauthAuthorize', () => [200, preview], {
      ...config,
      query: oauth,
    })
    expect(calls).toHaveLength(0)
  },
)

it('previews a pasted URL only through the API, sends an explicit subset, and clears the callback on exit', async () => {
  const { page, state, calls, platform } = await mount('oauthAuthorize', (r) =>
    r.method === 'GET' ? [200, preview] : [200, { redirect_to: callback }],
  )
  const url = 'https://stu.example.org/oauth/authorize?' + new URLSearchParams(oauth)
  page.context!.fill({ request: url + '&state=other' })
  await page.perform('preview')
  expect(calls).toHaveLength(0)
  page.context!.fill({ request: url })
  await page.perform('preview')
  expect(calls[0].path).toBe(authorize + '/preview')
  expect(Object.fromEntries(calls[0].query)).toEqual(oauth)
  expect(state.model).toMatchObject({ preview: { name: preview.name } })
  expect(JSON.stringify(state)).not.toContain(oauth.code_challenge)
  expect(JSON.stringify(state)).not.toContain(oauth.state)
  page.context!.fill({}, { 'profile:read': false, 'catalog:read': false, unrequested: true })
  await page.perform('approve')
  expect(calls).toHaveLength(1)
  page.context!.fill({}, { 'catalog:read': true })
  await Promise.all([page.perform('approve'), page.perform('deny')])
  expect(calls).toHaveLength(2)
  expect(calls[1]).toMatchObject({
    path: authorize,
    method: 'POST',
    body: { ...oauth, decision: 'approve', granted_scopes: ['catalog:read'] },
  })
  expect(state.model).toMatchObject({ callback })
  expect(platform.setClipboardData).not.toHaveBeenCalled()
  expect(platform.navigateTo).not.toHaveBeenCalled()
  page.onHide()
  expect(state.model).toEqual({})
  expect(JSON.stringify(page.query)).not.toContain(oauth.state)
})

it('can deny a direct request without granting and never resubmits after a web-view error', async () => {
  const deny =
    oauth.redirect_uri +
    '&' +
    new URLSearchParams({ state: oauth.state, error: 'access_denied', error_description: 'Denied' })
  const { page, state, calls } = await mount(
    'oauthAuthorize',
    (r) => (r.method === 'GET' ? [200, preview] : [200, { redirect_to: deny }]),
    { query: oauth },
  )
  await page.perform('deny')
  expect(calls[1].body).toEqual({ ...oauth, decision: 'deny' })
  expect(state.model).toMatchObject({ callback: deny })
  await page.perform('callbackError')
  await page.perform('approve')
  expect(calls).toHaveLength(2)
  expect(state.model).toMatchObject({
    callback: '',
    notice: 'openPlatform.authorize.callbackUnavailable',
  })
})

it.each([
  { code_challenge_method: 'plain' },
  { code_challenge: 'invalid' },
  { state: 'short' },
  { redirect_uri: 'https://example.org/#fragment' },
  { response_type: 'token' },
])('does not preview invalid OAuth request %j', async (fields) => {
  const { page, calls } = await mount('oauthAuthorize', () => [200, preview], {
    query: { ...oauth, ...fields },
  })
  await page.perform('approve')
  expect(calls).toHaveLength(0)
})

it.each([
  callback.replace('third.', 'other.'),
  callback.replace('callback', 'changed'),
  callback + '#fragment',
  callback.replace('p=1', 'p=2'),
  callback + '&state=other',
  callback.replace('opaque', 'forged'),
  callback + '&target=other',
  callback.replace('https:', 'http:'),
  callback + '&error=access_denied',
  'javascript:example',
  'https://user@third.example.org/callback',
])('rejects callbacks outside the verified consent request %s', async (redirect_to) => {
  const { page, state, calls } = await mount(
    'oauthAuthorize',
    (r) => (r.method === 'GET' ? [200, preview] : [200, { redirect_to }]),
    { query: oauth },
  )
  await page.perform('approve')
  await page.perform('approve')
  expect(calls).toHaveLength(2)
  expect(state.model).toMatchObject({
    callback: '',
    notice: 'openPlatform.authorize.invalidParams',
  })
})

it('does not let a decision proceed when callback support is absent or the preview is inconsistent', async () => {
  const { page, calls } = await mount(
    'oauthAuthorize',
    () => [200, { ...preview, requested_scopes: ['unrequested'] }],
    { query: oauth },
  )
  await page.perform('approve')
  expect(calls).toHaveLength(1)
  page.onUnload()
  vi.resetModules()
  const unavailable = await mount('oauthAuthorize', () => [200, preview], {
    query: oauth,
    supported: false,
  })
  await unavailable.page.perform('approve')
  expect(unavailable.calls.some((r) => r.method === 'POST')).toBe(false)
  expect(unavailable.state.model).toMatchObject({
    notice: 'openPlatform.authorize.callbackUnavailable',
  })
})

it('locks an uncertain OAuth decision even when retrying a prior preview failure', async () => {
  let first = true
  const { page, state, calls } = await mount(
    'oauthAuthorize',
    (r) => {
      if (first) {
        first = false
        return [503, {}]
      }
      return r.method === 'GET' ? [200, preview] : [0]
    },
    { query: oauth },
  )
  await page.perform('load')
  await page.perform('approve')
  await page.perform('load')
  await page.perform('deny')
  expect(calls.map((r) => r.method)).toEqual(['GET', 'GET', 'POST'])
  expect(state.model).toMatchObject({ notice: 'openPlatform.authorize.uncertainHint' })
})

it('ignores a late OAuth response after the page is hidden', async () => {
  let finish!: (result: Result) => void
  const { page, state } = await mount(
    'oauthAuthorize',
    (r) =>
      r.method === 'GET'
        ? [200, preview]
        : new Promise<Result>((resolve) => {
            finish = resolve
          }),
    { query: oauth },
  )
  const decision = page.perform('approve')
  await vi.waitFor(() => expect(finish).toBeDefined())
  page.onHide()
  finish([200, { redirect_to: callback }])
  await decision
  expect(state.model).toEqual({})
  expect(page.query).not.toHaveProperty('code_challenge')
})

it('keeps a confirmed receipt current when appending later notices', async () => {
  const first = {
    id: 'first',
    app_id: 'public',
    acknowledgement: 'pending',
    scopes: ['profile:read'],
  }
  const { page, state } = await mount('developerApps', (r) => {
    if (r.path === apps)
      return [200, { items: [{ ...client, id: 'public', client_type: 'public' }] }]
    if (r.method === 'POST') return [200, { ...first, acknowledgement: 'deleted' }]
    if (r.query.get('cursor')) return [200, { items: [{ ...first, id: 'second' }] }]
    return [200, { items: [first], next_cursor: 'more' }]
  })
  await page.perform('notices', { id: 'public' })
  await page.perform('ack', { id: 'first', next: 'deleted' })
  await page.perform('more')
  expect(state.model).toMatchObject({
    items: [
      { id: 'first', acknowledgement: 'deleted', next: [] },
      { id: 'second', acknowledgement: 'pending', next: ['received', 'deleted'] },
    ],
  })
})

it('keeps pending applications from sending tests and clears a secret on backgrounding', async () => {
  const { page, calls, state, clearViews } = await mount('developerApps', (r) => {
    if (r.path === apps) return [200, { items: [{ ...client, state: 'pending' }] }]
    if (r.path === hooks) return [200, [hook]]
    return [200, { ...hook, signing_secret: 'rotated' }]
  })
  await page.perform('hooks', { id: 'app' })
  await page.perform('testHook', { id: 'hook' })
  expect(calls).toHaveLength(2)
  await page.perform('rotateHook', { id: 'hook' })
  await page.perform('reveal')
  expect(state.model).toMatchObject({ secret: 'rotated' })
  clearViews('background')
  expect(state.model).toEqual({})
  expect(page.context).toBeUndefined()
  expect(page.handlers).toBeUndefined()
})

it('limits delivery polling to ten refreshes and cancels the next refresh on exit', async () => {
  const { page, calls } = await mount('developerApps', (r) => {
    if (r.path === apps) return [200, { items: [client] }]
    if (r.path === hooks) return [200, [hook]]
    return [
      200,
      { items: [{ id: 'queued', webhook_id: 'hook', app_id: 'app', status: 'retrying' }] },
    ]
  })
  await page.perform('hooks', { id: 'app' })
  vi.useFakeTimers()
  await page.perform('deliveries', { id: 'hook' })
  await vi.advanceTimersByTimeAsync(45_000)
  expect(calls.filter((r) => r.path.endsWith('/deliveries'))).toHaveLength(11)
  await page.perform('load')
  page.onHide()
  await vi.advanceTimersByTimeAsync(10_000)
  expect(calls.filter((r) => r.path.endsWith('/deliveries'))).toHaveLength(12)
})

it('drops a preview when the provider refuses and clears its raw query before leaving', async () => {
  const { page, state, calls } = await mount(
    'oauthAuthorize',
    (r) => {
      if (r.path.endsWith('/session'))
        return [
          200,
          {
            id: 'member',
            grants: [],
            permissions: [],
            consent_required: false,
            is_super_admin: false,
            closure_effective_at: null,
          },
        ]
      return r.method === 'GET' ? [200, preview] : [403, { code: 'forbidden' }]
    },
    { query: oauth },
  )
  await page.perform('approve')
  expect(page.query).toEqual({})
  expect(state.model).toEqual({})
  expect(state.error).toBeTruthy()
  expect(calls.filter((call) => call.method === 'POST')).toHaveLength(1)
})

it('ignores incorrect OAuth sites, malformed escapes and requests with conflicting response fields', async () => {
  const { page, calls } = await mount('oauthAuthorize', () => [200, preview])
  const url = 'https://stu.example.org/oauth/authorize?' + new URLSearchParams(oauth)
  for (const bad of [
    url.replace('stu.example.org', 'unknown.example.org'),
    url.replace('/oauth/authorize', '/other'),
    url.replace('https://', 'https:///'),
    url.replace('opaque', '%ZZ'),
    url + '&code=unexpected',
  ]) {
    page.context!.fill({ request: bad })
    await page.perform('preview')
    expect(calls).toHaveLength(0)
  }
})

it('sends several selected scopes as one query value, never turning an empty or complete selection into full revocation', async () => {
  const scopes = ['catalog:read', 'profile:read', 'groups:read']
  const { page, calls } = await mount('grants', ({ method }) =>
    method === 'GET' ? [200, [{ app_id: 'app', grant_id: 'g', scopes }]] : [204],
  )
  await page.perform('partial', { id: 'g' })
  page.context!.fill({}, Object.fromEntries(scopes.map((s) => ['g_' + s, true])))
  await page.perform('partial', { id: 'g' })
  expect(calls).toHaveLength(1)
  page.context!.fill({}, { 'g_groups:read': false })
  await page.perform('partial', { id: 'g' })
  expect(calls[1].query.getAll('scopes')).toEqual(['catalog:read,profile:read'])
  expect(calls[1].query.get('grant_id')).toBe('g')
  expect(page.context!.flags).toEqual({})
})

it('requires no-store before handling a response with a one-time secret', async () => {
  const { page, state } = await mount('developerApps', (r) =>
    r.method === 'GET'
      ? [200, { items: [client] }]
      : [200, { ...client, client_secret: 'private-value' }, 'private'],
  )
  await page.perform('rotateApp', { id: 'app' })
  await page.perform('reveal')
  expect(state.model).toMatchObject({ uncertain: true })
  expect(JSON.stringify(state)).not.toContain('private-value')
})

it('does not start a second rotation after the replay window or a failed follow-up read', async () => {
  let first = true
  const { page, state, calls } = await mount('developerApps', (r) => {
    if (r.method === 'POST') return [503, {}]
    if (first) {
      first = false
      return [200, { items: [client] }]
    }
    return [503, {}]
  })
  vi.useFakeTimers()
  await page.perform('rotateApp', { id: 'app' })
  vi.advanceTimersByTime(600_001)
  await page.perform('retryWrite')
  await page.perform('retryWrite')
  expect(calls.map((call) => call.method)).toEqual(['GET', 'POST', 'GET'])
  expect(state.model).toMatchObject({ uncertain: false, items: [] })
})

it('blocks an altered callback path even when URL normalization would conceal the change', async () => {
  const { page, state } = await mount(
    'oauthAuthorize',
    (r) =>
      r.method === 'GET'
        ? [200, preview]
        : [200, { redirect_to: callback.replace('/callback', '/x/../callback') }],
    { query: oauth },
  )
  await page.perform('approve')
  expect(state.model).toMatchObject({
    callback: '',
    notice: 'openPlatform.authorize.invalidParams',
  })
})

it('carries the seven opaque OAuth parameters through login and consent exactly once, in memory', async () => {
  const { page, platform, session, clearSession } = await mount('oauthAuthorize', () => [200, preview], {
    guest: true, query: { ...oauth, ignored: 'unused' },
  })
  const { pendingIntent, cancelIntent, rememberIntent } = await import('../../runtime/intent')
  const { restoreIntent } = await import('../../runtime/routes')
  expect(pendingIntent()?.params).toEqual(oauth)
  session.principal = {
    id: 'me', display_name: 'Reader', username: 'reader', consent_required: true,
    is_super_admin: false, permissions: [], grants: [], closure_effective_at: null,
  }
  restoreIntent()
  expect(platform.reLaunch).toHaveBeenLastCalledWith({ url: expect.stringContaining('/pages/consent?') })
  expect(pendingIntent()?.params).toEqual(oauth)
  session.principal.consent_required = false
  restoreIntent()
  const url = new URL(platform.reLaunch.mock.calls.at(-1)![0].url, 'https://stu.example.org')
  expect(url.pathname).toBe('/subpackages/account/oauthAuthorize')
  for (const [key, value] of Object.entries(oauth)) expect(url.searchParams.get(key)).toBe(value)
  expect(pendingIntent()).toBeUndefined()
  rememberIntent('oauthAuthorize', oauth, '')
  cancelIntent()
  expect(pendingIntent()).toBeUndefined()
  rememberIntent('oauthAuthorize', oauth, '')
  clearSession()
  expect(pendingIntent()).toBeUndefined()
  expect(platform.setStorageSync).not.toHaveBeenCalled()
  page.onUnload()
})

it('retries the active developer view without erasing edited fields or rotating another secret', async () => {
  const { page, calls, state } = await mount('developerApps', (r) => {
    if (r.path === apps) return [200, { items: [client] }]
    if (r.method === 'GET') return [200, [hook]]
    return [200, { ...hook, signing_secret: 'only-once' }]
  })
  await page.perform('editApp', { id: client.id })
  page.context!.fill({ name: 'Changed' })
  await page.perform('load')
  expect(state.form).toMatchObject({ name: 'Changed' })
  expect(state.model).toMatchObject({ mode: 'app', editing: true })
  await page.perform('back')
  await page.perform('hooks', { id: client.id })
  const before = calls.length
  await page.perform('load')
  expect(calls).toHaveLength(before + 1)
  expect(calls.at(-1)?.path).toContain('/webhooks')
  await page.perform('editHook', { id: hook.id })
  page.context!.fill({ description: 'Local' })
  await page.perform('load')
  expect(state.form).toMatchObject({ description: 'Local' })
  expect(state.model).toMatchObject({ mode: 'hook', editing: true })
  await page.perform('back')
  await page.perform('rotateHook', { id: hook.id })
  await page.perform('reveal')
  expect(state.model).toMatchObject({ mode: 'secret', secret: 'only-once' })
  await page.perform('load')
  expect(state.model).toMatchObject({ mode: 'secret', label: hook.url, secret: '' })
  expect(calls.filter((r) => r.method === 'POST')).toHaveLength(1)
  page.onUnload()
})

it('refreshes webhooks without leaking signing secrets after revision conflict', async () => {
  let revision = 1
  const { page, state } = await mount('developerApps', (r) => {
    if (r.path === apps) return [200, { items: [client] }]
    if (r.method === 'PATCH' && revision++ === 1) return [409, { code: 'conflict' }]
    if (r.path === hooks) return [200, [{ ...hook, revision, description: 'Remote', signing_secret: 'secret-only' }]]
    return [200, hook]
  })
  await page.perform('hooks', { id: client.id })
  await page.perform('editHook', { id: hook.id })
  page.context!.fill({ description: 'Local' })
  await page.perform('saveHook')
  expect(state.model).toMatchObject({ mode: 'hooks' })
  expect(JSON.stringify(state)).not.toContain('secret-only')
  page.onUnload()
})
