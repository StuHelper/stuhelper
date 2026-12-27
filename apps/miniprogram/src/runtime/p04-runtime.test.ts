import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { screen } from './page'
import type { Schema } from './session'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.resetModules()
})

const member: Schema['Principal'] = {
  id: 'member',
  username: 'member',
  display_name: 'Member',
  permissions: [],
  grants: [],
  closure_effective_at: null,
  is_super_admin: false,
  consent_required: false,
}
const schools = ['east', 'west'].map((slug) => ({
  slug,
  name: slug,
  status: 'active',
})) as Schema['SchoolSummary'][]
function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((finish) => {
    resolve = finish
  })
  return { promise, resolve }
}
function respond(
  o: WechatRequestOptions,
  statusCode: number,
  body: unknown,
  header: Record<string, string> = {},
) {
  o.success({
    statusCode,
    header: { 'Content-Type': 'application/json', ...header },
    data: new TextEncoder().encode(JSON.stringify(body)).buffer,
  })
}
const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0))
async function runtime() {
  const storage = new Map<string, unknown>()
  const requests: WechatRequestOptions[] = []
  vi.stubGlobal('getCurrentPages', () => [])
  vi.stubGlobal('wx', {
    request(o: WechatRequestOptions) {
      requests.push(o)
      return { abort: vi.fn() }
    },
    getStorageSync: (key: string) => storage.get(key),
    setStorageSync: (key: string, value: unknown) => storage.set(key, value),
    removeStorageSync: (key: string) => storage.delete(key),
    navigateTo: vi.fn(),
    switchTab: vi.fn(),
    reLaunch: vi.fn(),
    showToast: vi.fn(),
    pageScrollTo: vi.fn(),
  })
  const state = await import('./session')
  const net = await import('./http')
  const boot = await import('./boot')
  const { screen } = await import('./page')
  const { registerMiniProgramExtensions } = await import('./extensions')
  const { session } = state
  Object.assign(session, {
    principal: { ...member },
    school: 'east',
    schools: [...schools],
    capabilities: ['catalog', 'community', 'notifications'],
    access: 'access',
    refresh: 'refresh',
  })
  const reads = (path: string) => requests.filter((r) => new URL(r.url).pathname.endsWith(path))
  const next = async (path: string, index = 0) => {
    await vi.waitFor(() => expect(reads(path).length).toBeGreaterThan(index), { interval: 5 })
    return reads(path)[index]
  }
  return {
    ...state,
    ...net,
    boot,
    screen,
    registerMiniProgramExtensions,
    requests,
    storage,
    reads,
    next,
  }
}
function mount(options: ReturnType<typeof screen>) {
  const state: Record<string, unknown> = { ...options.data }
  const page = Object.assign(options, {
    query: {},
    busy: false,
    setData(data: Record<string, unknown>, done?: () => void) {
      Object.assign(state, data)
      done?.()
    },
  })
  page.onLoad({})
  page.onShow()
  return { page, state }
}

it.each(['first', 'together', 'last'])(
  'keeps the exact denial through three sibling reads (%s)',
  async (order) => {
    const { api, http, session, screen, registerMiniProgramExtensions, requests, reads, next } =
      await runtime()
    const resolve = vi.fn(() => ({ label: 'home.chooseSchool', route: 'settings' }))
    registerMiniProgramExtensions([{ id: 'sample', onHttpError: resolve }])
    let thrown: unknown
    const { page, state } = mount(
      screen('discover', (v) => ({
        async load() {
          v.set({ private: 'old' })
          const { signal } = v
          const results = await Promise.allSettled([
            api().GET('/api/v1/me/next-class-day', {
              params: { query: { school: v.school } },
              signal,
            }),
            api().GET('/api/v1/profile/me', { signal }),
            api().GET('/api/v1/schools', { signal }),
          ])
          const failure = results.find((r) => r.status === 'rejected' && r.reason.status === 403)
          if (failure?.status === 'rejected') throw (thrown = failure.reason)
        },
      })),
    )
    const denied = await next('/next-class-day')
    expect(state).toMatchObject({ loadState: 'loading', ready: false })
    http.cache.set('private', 'tag', 'body')
    const siblings = requests.slice(1, 3)
    if (order === 'last') {
      siblings.forEach((o) => respond(o, 200, {}))
      await flush()
    }
    respond(
      denied,
      403,
      { code: 'eligibility_required' },
      {
        'X-Eligibility-Missing': 'a, b',
        'X-Reading-Slug': 'guide',
        'X-Entitlement-Feature': 'sample',
      },
    )
    if (order === 'together') siblings.forEach((o) => respond(o, 200, {}))
    const check = await next('/auth/session')
    expect(http.cache.size).toBe(0)
    expect(session.unreadStatus).toBe('unknown')
    expect(state.model).not.toHaveProperty('private')
    if (order === 'first') siblings.forEach((o) => respond(o, 200, {}))
    respond(check, 200, member)
    respond(await next('/unread-count'), 200, { count: 3 })
    await vi.waitFor(() => expect(session.unreadCount).toBe(3))
    expect(resolve).toHaveBeenCalledOnce()
    expect(resolve).toHaveBeenCalledWith(
      thrown,
      expect.objectContaining({ school: 'east', route: 'discover' }),
    )
    expect(thrown).toMatchObject({
      meta: { eligibilityMissing: ['a', 'b'], readingSlug: 'guide', entitlementFeature: 'sample' },
    })
    expect(state).toMatchObject({
      loadState: 'error',
      ready: false,
      errorAction: { route: 'settings' },
      unreadKnown: true,
    })
    expect(reads('/next-class-day')).toHaveLength(1)
    expect(reads('/auth/session')).toHaveLength(1)
    expect(reads('/unread-count')).toHaveLength(1)
    page.onUnload()
  },
)

it.each(['school', 'account', 'retry', 'hide', 'second-denial'])(
  'drops a stale error action after %s',
  async (event) => {
    const { api, screen, next, registerMiniProgramExtensions, selectSchool, clearSession } =
      await runtime()
    const late = deferred<void>()
    const resolve = vi.fn(() => ({ label: 'home.chooseSchool', route: 'settings' }))
    registerMiniProgramExtensions([{ id: 'sample', onHttpError: resolve }])
    let loads = 0
    const { page, state } = mount(
      screen('discover', (v) => ({
        async load() {
          if (++loads > 1) return v.set({ fresh: true })
          try {
            await api().GET('/api/v1/profile/me', { signal: v.signal })
          } catch (error) {
            await late.promise
            throw error
          }
        },
      })),
    )
    respond(await next('/profile/me'), 403, { code: 'forbidden' })
    respond(await next('/auth/session'), 200, member)
    respond(await next('/unread-count'), 200, { count: 2 })
    await flush()
    if (event === 'school') selectSchool('west')
    if (event === 'account') clearSession()
    if (event === 'retry') page.retry()
    if (event === 'hide') page.onHide()
    if (event === 'second-denial') {
      const read = api().GET('/api/v1/schools')
      respond(await next('/schools'), 403, {})
      await expect(read).rejects.toMatchObject({ status: 403 })
    }
    late.resolve()
    await flush()
    expect(resolve).not.toHaveBeenCalled()
    expect(state.errorAction).toBeNull()
    page.onUnload()
  },
)

it('coalesces parallel denials, restores a true zero and keeps it on repeated school changes', async () => {
  const { session, recheck, onAuthError, next, reads, selectSchool, boot } = await runtime()
  onAuthError(403)
  onAuthError(403)
  const check = recheck()
  boot.resume()
  boot.resume()
  respond(await next('/auth/session'), 200, member)
  await Promise.all([check, boot.ready])
  respond(await next('/unread-count'), 200, { count: 0 })
  await flush()
  expect(reads('/auth/session')).toHaveLength(1)
  expect(reads('/unread-count')).toHaveLength(1)
  expect(session).toMatchObject({ unreadStatus: 'ready', unreadCount: 0 })
  for (const slug of ['west', 'east', 'west']) selectSchool(slug)
  expect(session).toMatchObject({ unreadStatus: 'ready', unreadCount: 0, schoolEpoch: 3 })
})
it.each([false, true])('never retries a denied unread read (recovery=%s)', async (recovery) => {
  const { session, api, refreshUnread, next, reads, http } = await runtime()
  if (recovery) {
    const denied = api().GET('/api/v1/profile/me')
    respond(await next('/profile/me'), 403, {})
    await expect(denied).rejects.toMatchObject({ status: 403 })
    respond(await next('/auth/session'), 200, member)
  }
  const read = recovery ? undefined : refreshUnread()
  const summary = await next('/unread-count')
  http.cache.set('s', 'e', 'data')
  respond(summary, 403, {})
  if (read) await expect(read).rejects.toMatchObject({ status: 403 })
  respond(await next('/auth/session', recovery ? 1 : 0), 200, member)
  await flush()
  expect(http.cache.size).toBe(0)
  expect(session.unreadStatus).toBe('unknown')
  expect(reads('/unread-count')).toHaveLength(1)
  expect(reads('/profile/me')).toHaveLength(recovery ? 1 : 0)
})
it.each(['background', 'logout', 'access', 'receipt'])(
  'rejects stale unread recovery after %s',
  async (event) => {
    const { session, onAuthError, refreshUnread, next, clearViews, clearSession } = await runtime()
    onAuthError(403)
    respond(await next('/auth/session'), 200, member)
    const stale = await next('/unread-count')
    if (event === 'receipt') {
      const latest = refreshUnread()
      respond(await next('/unread-count', 1), 200, { count: 1 })
      await latest
    } else if (event === 'logout') clearSession()
    else clearViews(event as 'background' | 'access')
    respond(stale, 200, { count: 20 })
    await flush()
    expect(session.unreadCount).not.toBe(20)
    expect(session.unreadStatus).toBe(event === 'receipt' ? 'ready' : 'unknown')
    if (event === 'receipt') expect(session.unreadCount).toBe(1)
  },
)
it.each([403, 500, 200])(
  'expires an invalid session without another check (%i)',
  async (status) => {
    const { session, onAuthError, next, reads } = await runtime()
    onAuthError(403)
    respond(await next('/auth/session'), status, { ...member, id: 'other' })
    await flush()
    expect(session.principal).toBeUndefined()
    expect(session.refresh).toBe('')
    expect(reads('/auth/session')).toHaveLength(1)
    expect(reads('/unread-count')).toHaveLength(0)
  },
)
it('suppresses recovery after consent is revoked', async () => {
  const { session, onAuthError, next, reads } = await runtime()
  onAuthError(403)
  respond(await next('/auth/session'), 200, { ...member, consent_required: true })
  await flush()
  expect(session.principal?.consent_required).toBe(true)
  expect(reads('/unread-count')).toHaveLength(0)
})

it.each([
  [[], ''],
  [['lost'], ''],
  [['west', 'west', 'lost'], 'west'],
  [['east', 'west'], ''],
] as [string[], string][])(
  'chooses only a single valid suggestion %j',
  async (suggestions, want) => {
    const { boot, session, next, registerMiniProgramExtensions, requests } = await runtime()
    session.school = ''
    const resolveDefaultSchool = vi.fn(async () => suggestions)
    registerMiniProgramExtensions([{ id: 'sample', resolveDefaultSchool }])
    const choice = boot.chooseInitialSchool()
    respond(await next('/profile/me'), 200, { preferred_school: 'inactive' })
    await choice
    expect(session.school).toBe(want)
    expect(resolveDefaultSchool).toHaveBeenCalledOnce()
    expect(requests.map((o) => o.method)).toEqual(['GET'])
  },
)
it.each(['manual', 'logout'])('ignores a delayed suggestion after %s', async (event) => {
  const { boot, session, next, selectSchool, clearSession, registerMiniProgramExtensions } =
    await runtime()
  session.school = ''
  const late = deferred<string[]>()
  const resolveDefaultSchool = vi.fn(() => late.promise)
  registerMiniProgramExtensions([{ id: 'test', resolveDefaultSchool }])
  const choice = boot.chooseInitialSchool()
  respond(await next('/profile/me'), 200, {})
  await vi.waitFor(() => expect(resolveDefaultSchool).toHaveBeenCalledOnce())
  if (event === 'manual') selectSchool('west')
  else clearSession()
  late.resolve(['east'])
  await choice
  expect(session.school).toBe(event === 'manual' ? 'west' : '')
})
it('checks explicit intent before identity-bound storage and rejects duplicate resolvers', async () => {
  const { boot, session, selectSchool, requests, registerMiniProgramExtensions } = await runtime()
  const { rememberIntent, cancelIntent } = await import('./intent')
  const extension = { id: 'test', resolveDefaultSchool: async () => ['west'] }
  expect(() => registerMiniProgramExtensions([extension, extension])).toThrow(
    /resolveDefaultSchool/,
  )
  selectSchool('west')
  rememberIntent('schedule', {}, 'east')
  await boot.chooseInitialSchool()
  expect(session.school).toBe('east')
  cancelIntent()
  session.school = ''
  await boot.chooseInitialSchool()
  expect(session.school).toBe('west')
  expect(requests).toHaveLength(0)
})
it('exposes a failed suggestion while leaving manual selection available', async () => {
  const { session, boot, next, selectSchool, registerMiniProgramExtensions } = await runtime()
  session.school = ''
  registerMiniProgramExtensions([
    {
      id: 'sample',
      async resolveDefaultSchool() {
        throw new TypeError('invalid')
      },
    },
  ])
  const choice = boot.chooseInitialSchool()
  respond(await next('/profile/me'), 200, {})
  await choice
  expect(session.school).toBe('')
  expect(session.schoolError).toBe('internal')
  selectSchool('west')
  expect(session.schoolError).toBe('')
})
it('only binds root tabs on show and ignores stale animation completions', async () => {
  const { screen } = await runtime()
  const { currentTabHost, observeTabHost } = await import('./tab-host')
  const { isTab } = await import('./routes')
  expect(isTab('create')).toBe(false)
  const setup = () => ({ load: vi.fn() })
  const other = mount(screen('settings', setup))
  expect(currentTabHost()).toBeUndefined()
  other.page.onUnload()
  for (const name of ['discover', 'catalog', 'feed', 'me']) {
    const { page, state } = mount(screen(name, setup))
    await flush()
    page.onShow()
    const render = vi.fn()
    const off = observeTabHost(render)
    expect(render).toHaveBeenCalledWith(expect.objectContaining({ current: name, hidden: false }))
    currentTabHost()!.compose()
    const compose = { detail: { panel: 'compose' as const, id: Number(state.panelId) } }
    expect(state.panel).toBe('compose')
    expect(currentTabHost()?.hidden).toBe(true)
    page.closeCompose()
    expect(currentTabHost()?.hidden).toBe(true)
    page.chooseSchool()
    const school = { detail: { panel: 'school' as const, id: Number(state.panelId) } }
    page.panelClosed(compose)
    expect(currentTabHost()?.hidden).toBe(true)
    page.dismissSchool()
    expect(currentTabHost()?.hidden).toBe(true)
    page.panelClosed(school)
    expect(currentTabHost()?.hidden).toBe(false)
    page.compose()
    page.closeCompose()
    page.onHide()
    expect(currentTabHost()).toBeUndefined()
    const second = mount(screen('me', setup))
    second.page.chooseSchool()
    page.panelClosed({ detail: { panel: 'compose', id: Number(state.panelId) } })
    page.onUnload()
    expect(currentTabHost()).toMatchObject({ current: 'me', hidden: true })
    second.page.onUnload()
    off()
  }
})
it('keeps the bar hidden during challenge and aborts the challenge on background', async () => {
  const { api, screen, registerMiniProgramExtensions, clearViews, next, reads } = await runtime()
  const { currentTabHost } = await import('./tab-host')
  const finish = deferred<'retry'>()
  let signal: AbortSignal | undefined
  registerMiniProgramExtensions([
    {
      id: 'sample',
      guardChallengeHandler: async (_, ctx) => {
        signal = ctx!.signal
        return finish.promise
      },
    },
  ])
  const { page, state } = mount(screen('discover', () => ({ load: vi.fn() })))
  page.compose()
  const close = { detail: { panel: 'compose' as const, id: Number(state.panelId) } }
  const request = api().GET('/api/v1/profile/me')
  respond(await next('/profile/me'), 403, {}, { 'X-Guard-Challenge': 'mode=member' })
  await vi.waitFor(() => expect(signal).toBeDefined())
  page.panelClosed(close)
  expect(state.panel).toBe('challenge')
  expect(currentTabHost()?.hidden).toBe(true)
  clearViews('background')
  expect(signal?.aborted).toBe(true)
  finish.resolve('retry')
  await expect(request).rejects.toMatchObject({ name: 'AbortError' })
  expect(reads('/profile/me')).toHaveLength(1)
  page.onUnload()
})

it('reprojects the active settings section without losing form, view or offset', async () => {
  const { screen } = await runtime()
  const { setLocale, setTheme, t } = await import('./i18n')
  const load = vi.fn()
  const { page, state } = mount(
    screen('settings', (v) => ({
      load() {
        load()
        v.fill({ q: 'unsent' })
        v.set({ label: t('nav.settings') })
      },
      project() {
        v.set({ label: t('nav.settings') })
      },
    })),
  )
  await flush()
  const context = Reflect.get(page, 'context')
  page.onPageScroll({ scrollTop: 420 })
  const heights = [-20, 10, -20, 0]
  Object.assign(page, {
    createSelectorQuery: () => ({
      selectAll() {
        return this
      },
      boundingClientRect() {
        return this
      },
      exec(fn: (r: unknown[]) => void) {
        fn([[{ top: heights.shift(), bottom: 145 }]])
      },
    }),
  })
  await setLocale('en-US')
  expect(state).toMatchObject({ heading: t('nav.settings'), model: { label: t('nav.settings') } })
  expect(wx.pageScrollTo).toHaveBeenCalledWith({ duration: 0, scrollTop: 450 })
  setTheme('dark')
  await flush()
  expect(Reflect.get(page, 'context')).toBe(context)
  expect(load).toHaveBeenCalledOnce()
  expect(state).toMatchObject({
    theme: 'dark',
    form: { q: 'unsent' },
    ready: true,
    loadState: 'ready',
  })
  page.onUnload()
})
it.each(['js', 'transport'])(
  'classifies a boot %s failure and keeps typed first-frame controls',
  async (kind) => {
    const { boot, screen, session } = await runtime()
    const { t } = await import('./i18n')
    const diagnostic = vi.spyOn(console, 'error').mockImplementation(() => {})
    const error = new TypeError('setup failed')
    session.refresh = ''
    Object.assign(wx, {
      request(o: WechatRequestOptions) {
        if (kind === 'js') throw error
        queueMicrotask(() => o.fail({ errMsg: 'offline' }))
        return { abort: vi.fn() }
      },
    })
    boot.launch()
    const options = screen('auth', () => ({ load: vi.fn() }))
    expect(options.data).toMatchObject({
      school: '',
      placeholder: '',
      q: '',
      options: [],
      error: '',
      ready: false,
      loadState: 'loading',
    })
    const { page, state } = mount(options)
    await expect(boot.ready).rejects.toBeDefined()
    await flush()
    expect(state).toMatchObject({
      loadState: 'error',
      ready: false,
      error: t(kind === 'js' ? 'error.internal' : 'error.network'),
    })
    if (kind === 'js') expect(diagnostic).toHaveBeenCalledWith(expect.any(String), error)
    page.onUnload()
  },
)

it('invalidates the view at the response boundary before reading the error body', async () => {
  const { screen, http, api, session, next } = await runtime()
  const reading = deferred<void>()
  const original = Response.prototype.json
  vi.spyOn(Response.prototype, 'json').mockImplementation(async function (this: Response) {
    if (this.status === 403) await reading.promise
    return original.call(this)
  })
  session.unreadCount = 7
  session.unreadStatus = 'ready'
  const { state, page } = mount(
    screen('discover', (v) => ({
      async load() {
        v.set({ preview: 'protected' })
        await api().GET('/api/v1/profile/me', { signal: v.signal })
      },
    })),
  )
  const read = await next('/profile/me')
  http.cache.set('one', 'tag', 'body')
  respond(read, 403, { code: 'reading_required' }, { 'X-Reading-Slug': 'guide' })
  const check = await next('/auth/session')
  expect(http.cache.size).toBe(0)
  expect(session.unreadCount).toBeNull()
  expect(state.model).not.toHaveProperty('preview')
  expect(state).toMatchObject({ loadState: 'error', unreadKnown: false, errorAction: null })
  reading.resolve()
  await flush()
  expect(state.errorAction).toMatchObject({ route: 'legalReading', params: { slug: 'guide' } })
  respond(check, 200, member)
  respond(await next('/unread-count'), 200, { count: 7 })
  await flush()
  page.onUnload()
})
it('preserves nonzero account data when a refresh crosses a school purge', async () => {
  const { session, refreshUnread, selectSchool, next } = await runtime()
  const first = refreshUnread()
  respond(await next('/unread-count'), 200, { count: 7 })
  await first
  selectSchool('west')
  expect(session).toMatchObject({ unreadCount: 7, unreadStatus: 'ready' })
  const pending = refreshUnread()
  const old = await next('/unread-count', 1)
  selectSchool('east')
  respond(old, 200, { count: 6 })
  await pending.catch(() => {})
  expect(session).toMatchObject({ unreadCount: 7, unreadStatus: 'ready' })
})
it('rechecks after a refused summary but never revives it via a concurrent resume', async () => {
  const { session, refreshUnread, next, reads, boot } = await runtime()
  const pending = refreshUnread()
  respond(await next('/unread-count'), 403, {})
  await expect(pending).rejects.toMatchObject({ status: 403 })
  boot.resume()
  respond(await next('/auth/session'), 200, member)
  await boot.ready
  await flush()
  expect(session.unreadStatus).toBe('unknown')
  expect(reads('/unread-count')).toHaveLength(1)
})
it('revokes an old credential and refuses to install an otherwise valid recheck', async () => {
  const { session, recheck, next } = await runtime()
  const request = recheck()
  const check = await next('/auth/session')
  session.refresh = 'different'
  respond(check, 200, member)
  await expect(request).rejects.toMatchObject({ status: 401 })
  expect(session.principal).toBeUndefined()
  expect(session.access).toBe('')
})
it('does not inherit a stored guest choice after login', async () => {
  const { session, boot, login, storage, next, schoolStorageKey } = await runtime()
  session.principal = undefined
  session.school = session.refresh = session.access = ''
  storage.set(schoolStorageKey(), 'east')
  await boot.chooseInitialSchool()
  expect(session.school).toBe('east')
  storage.set('school:member:' + member.id, 'west')
  const task = login(async () => ({
    data: {
      access_token: 'new',
      refresh_token: 'newer',
      expires_in: 1,
      refresh_expires_in: 1,
      token_type: 'Bearer',
    },
  }))
  respond(await next('/auth/session'), 200, member)
  await task
  await boot.chooseInitialSchool()
  expect(session.school).toBe('west')
})
it('prevents a stale tab from cancelling a new challenge', async () => {
  const { api, screen, next, registerMiniProgramExtensions } = await runtime()
  const finish = deferred<'retry'>()
  let signal: AbortSignal | undefined
  registerMiniProgramExtensions([
    {
      id: 'sample',
      guardChallengeHandler: async (_, ctx) => {
        signal = ctx!.signal
        return finish.promise
      },
    },
  ])
  const first = mount(screen('discover', () => ({ load: vi.fn() })))
  const second = mount(screen('me', () => ({ load: vi.fn() })))
  const request = api().GET('/api/v1/profile/me')
  respond(await next('/profile/me'), 403, {}, { 'X-Guard-Challenge': 'mode=member' })
  await vi.waitFor(() => expect(signal).toBeDefined())
  first.page.onHide()
  first.page.onUnload()
  expect(signal?.aborted).toBe(false)
  finish.resolve('retry')
  respond(await next('/profile/me', 1), 200, {})
  await request
  second.page.onUnload()
})

it('restores the public shell when the stored session itself is denied first', async () => {
  const { session, storage, boot, next, reads } = await runtime()
  session.principal = undefined
  session.school = ''
  storage.set('refresh', 'stored')
  boot.launch()
  const result = boot.ready.catch((error) => error)
  respond(await next('/auth/session'), 403, {})
  await flush()
  respond(await next('/capabilities'), 200, { enabled: ['catalog'] })
  respond(await next('/schools'), 200, schools)
  expect(await result).toBeUndefined()
  expect(session.principal).toBeUndefined()
  expect(session.schools).toEqual(schools)
  expect(session.capabilities).toEqual(['catalog'])
  expect(reads('/auth/session')).toHaveLength(1)
  expect(reads('/unread-count')).toHaveLength(0)
})
it('clears a refused write immediately even when the editor is waiting for the error body', async () => {
  const { screen, api, next, reads, mutation } = await runtime()
  const { session } = await import('./session')
  session.capabilities.push('reviews')
  const { state, page } = mount(
    screen('editor', (v) => ({
      load() {
        v.set({ preview: 'protected' })
      },
      async publish() {
        await api().POST('/api/v1/notifications/read-all', { params: mutation(), body: {} })
      },
    })),
  )
  await flush()
  const write = page.perform('publish')
  respond(await next('/read-all'), 403, { code: 'forbidden' })
  await write
  expect(state.model).not.toHaveProperty('preview')
  expect(state.loadState).toBe('error')
  expect(reads('/read-all')).toHaveLength(1)
  page.onUnload()
})
it.each(['denied', 'unload', 'success'])(
  'limits workbench recovery to a mounted permitted summary (%s)',
  async (event) => {
    const { screen, api, next, session, reads } = await runtime()
    session.capabilities.push('moderation')
    session.principal = { ...member, is_super_admin: true }
    const summary = deferred<Record<string, unknown>>()
    const recoverWaiting = vi.fn(() => summary.promise)
    const { state, page } = mount(
      screen(
        'me',
        (v) => ({
          async load() {
            v.set({ waiting: 'stale' })
            if (event === 'denied')
              await api().GET('/api/v1/admin/moderation/summary', {
                params: { query: { school: v.school } },
                signal: v.signal,
              })
            else await api().GET('/api/v1/profile/me', { signal: v.signal })
          },
        }),
        { recoverWaiting, publicModel: () => ({ links: ['public'] }) },
      ),
    )
    respond(await next(event === 'denied' ? '/moderation/summary' : '/profile/me'), 403, {})
    const check = await next('/auth/session')
    expect(state.model).toEqual({ links: ['public'] })
    respond(check, 200, session.principal)
    respond(await next('/unread-count'), 200, { count: 4 })
    await flush()
    expect(recoverWaiting).toHaveBeenCalledTimes(event === 'denied' ? 0 : 1)
    if (event === 'unload') page.onUnload()
    summary.resolve({ waiting: 'fresh' })
    await flush()
    if (event === 'success') expect(state.model).toEqual({ links: ['public'], waiting: 'fresh' })
    else expect(state.model).not.toHaveProperty('waiting')
    expect(reads('/moderation/summary')).toHaveLength(event === 'denied' ? 1 : 0)
    if (event !== 'unload') page.onUnload()
  },
)

it('starts a new account recovery for a later independent workbench denial', async () => {
  const { session, api, next, reads, onAuthError } = await runtime()
  onAuthError(403)
  respond(await next('/auth/session'), 200, member)
  respond(await next('/unread-count'), 200, { count: 5 })
  await flush()
  expect(session.unreadCount).toBe(5)
  const summary = api().GET('/api/v1/admin/moderation/summary', {
    params: { query: { school: 'east' } },
  })
  respond(await next('/moderation/summary'), 403, {})
  await expect(summary).rejects.toMatchObject({ status: 403 })
  respond(await next('/auth/session', 1), 200, member)
  await flush()
  expect(reads('/unread-count')).toHaveLength(2)
  respond(reads('/unread-count')[1], 200, { count: 4 })
  await flush()
  expect(session.unreadCount).toBe(4)
})
it('does not reload a refused view on a duplicate show', async () => {
  const { api, screen, next, reads } = await runtime()
  const { page } = mount(
    screen('discover', (v) => ({
      load: () => api().GET('/api/v1/profile/me', { signal: v.signal }),
    })),
  )
  respond(await next('/profile/me'), 403, {})
  respond(await next('/auth/session'), 200, member)
  respond(await next('/unread-count'), 200, { count: 2 })
  await flush()
  page.onShow()
  await flush()
  expect(reads('/profile/me')).toHaveLength(1)
  page.onUnload()
})

it('keeps ownership through a pending challenge without briefly showing the dock', async () => {
  const { api, screen, registerMiniProgramExtensions, next } = await runtime()
  const { observeTabHost } = await import('./tab-host')
  const { page } = mount(screen('discover', () => ({ load: vi.fn() })))
  const hidden: boolean[] = []
  const off = observeTabHost((host) => hidden.push(!!host?.hidden))
  let pass = 0
  registerMiniProgramExtensions([
    { id: 'sample', guardChallengeHandler: async () => (++pass === 1 ? 'pending' : 'retry') },
  ])
  const request = api().GET('/api/v1/profile/me')
  respond(await next('/profile/me'), 403, {}, { 'X-Guard-Challenge': 'mode=member' })
  respond(await next('/profile/me', 1), 200, {})
  await request
  expect(hidden).toEqual([false, true, false])
  off()
  page.onUnload()
})

it('shows a refused suggestion without probing schools or retrying the rejected read', async () => {
  const { session, api, boot, next, reads, registerMiniProgramExtensions } = await runtime()
  session.school = ''
  registerMiniProgramExtensions([
    {
      id: 'sample',
      async resolveDefaultSchool({ signal }) {
        await api().GET('/api/v1/schools', { signal })
        return ['east']
      },
    },
  ])
  const choice = boot.chooseInitialSchool()
  respond(await next('/profile/me'), 200, {})
  respond(await next('/schools'), 403, { code: 'forbidden' })
  await choice
  expect(session.school).toBe('')
  expect(session.schoolError).toBe('forbidden')
  expect(wx.showToast).toHaveBeenCalledOnce()
  expect(reads('/schools')).toHaveLength(1)
})
