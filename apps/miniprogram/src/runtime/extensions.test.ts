import { canvasBridge, png, previewResponse } from '../../test/preview'
import { afterEach, expect, it, vi } from 'vitest'
import {
  createWechatTransport,
  type WechatRequestOptions,
} from '@stuhelper/client-core/miniprogram'
import type { screen } from './page'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

const memberPrincipal = {
  id: 'member-1',
  username: 'demo',
  display_name: 'Demo',
  permissions: [],
  grants: [],
  closure_effective_at: null,
  consent_required: false,
  is_super_admin: false,
}

it.each(['', 'invalid', 'en-US'])('E06-003 boots with empty extensions and a bad or failed stored locale %s', async (locale) => {
  if (locale === 'en-US') vi.doMock('../subpackages/locales/en-US', () => { throw new Error('offline') })
  const navigateTo = vi.fn()
  const downloadHeaders: Record<string, string>[] = []
  const downloadFile = vi.fn()
  vi.stubGlobal('wx', {
    getStorageSync: (key: string) => key === 'locale' ? locale : '' ,
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
    navigateTo,
    reLaunch: vi.fn(),
    switchTab: vi.fn(),
    getFileSystemManager: () => ({ unlink: vi.fn() }),
    openDocument: vi.fn(),
    downloadFile,
    request(o: WechatRequestOptions) {
      if (o.url.endsWith('/preview')) {
        downloadHeaders.push(o.header)
        queueMicrotask(() => o.success(previewResponse()))
        return { abort: vi.fn() }
      }
      queueMicrotask(() =>
        o.success({
          statusCode: 200,
          header: { 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(
            o.url.endsWith('/capabilities')
              ? JSON.stringify({ enabled: [] })
              : JSON.stringify([{ slug: 'east', name: 'East', status: 'active' }]),
          ).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })
  const boot = await import('./boot')
  const { go, meta, openTarget } = await import('./routes')
  const { clearViews, session } = await import('./session')
  const { withMemoryPreview } = await import('./image-canvas')
  const { ui } = await import('./i18n')

  boot.launch([])
  await boot.ready
  if (locale === 'en-US') vi.doUnmock('../subpackages/locales/en-US')
  expect(ui.loadedLocale).toBe('zh-CN')
  expect(session.schools).toHaveLength(1)
  expect(meta('unknownExtRoute')).toBeUndefined()
  go('unknownExtRoute')
  openTarget('unknownKind', '123')
  expect(navigateTo).not.toHaveBeenCalled()

  session.access = 'core-token'
  await withMemoryPreview({ path: '/api/v1/admin/resources/versions/a/files/f/preview' },
    new AbortController().signal, vi.fn())
  expect(downloadHeaders).toMatchObject([
    { authorization: 'Bearer core-token', 'accept-language': 'zh-CN', 'cache-control': 'no-store' },
  ])
  expect(downloadFile).not.toHaveBeenCalled()
  clearViews('background')
})

it('wires extension routes, targets, mobile slots, and locale bundles including fallback', async () => {
  const navigateTo = vi.fn()
  const reLaunch = vi.fn()
  const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
  const registeredPages: ReturnType<typeof screen>[] = []
  vi.stubGlobal('Page', (options: ReturnType<typeof screen>) => registeredPages.push(options))
  vi.stubGlobal('wx', {
    getStorageSync: () => '',
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
    navigateTo,
    reLaunch,
    switchTab: vi.fn(),
    request(o: WechatRequestOptions) {
      queueMicrotask(() =>
        o.success({
          statusCode: 200,
          header: { 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(
            o.url.endsWith('/capabilities')
              ? JSON.stringify({ enabled: ['ext.sample'] })
              : o.url.endsWith('/unread-count')
                ? JSON.stringify({ count: 2 })
                : JSON.stringify([{ slug: 'east', name: 'East', status: 'active' }]),
          ).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })

  const boot = await import('./boot')
  const { session } = await import('./session')
  const { allowed, go, meta, openTarget } = await import('./routes')
  const { setLocale, t, ui } = await import('./i18n')

  boot.launch([
    {
      id: 'ext-sample',
      routes: {
        extHome: {
          path: '/subpackages/ext-pkg/home',
          title: 'ext.homeTitle',
          member: true,
          capability: 'ext.sample',
        },
        extDetail: {
          path: 'subpackages/ext-pkg/detail',
          title: 'ext.detailTitle',
          member: true,
          capability: 'ext.sample',
        },
      },
      entries: [
        { slot: 'home.services', route: 'extHome', icon: 'book', order: 1 },
        { slot: 'profile.services', route: 'extHome', icon: 'book', order: 2 },
      ],
      targets: { ext_item: 'extDetail' },
      i18nBundles: {
        'zh-CN': {
          'ext.homeTitle': 'ExtZH',
          'ext.detailTitle': 'DetailZH',
          'brand.name': 'HijackedZH',
          'nav.me': 'HijackedMeZH',
        },
        'en-US': {
          'ext.homeTitle': 'ExtEN',
          'brand.name': 'HijackedEN',
        },
      },
      async loadI18nBundle(locale) {
        if (locale === 'ar-EG') return { 'ext.homeTitle': 'ExtAR', 'brand.name': 'HijackedAR' }
        if (locale === 'fr-FR') throw new Error('missing bundle')
        return undefined
      },
    },
  ])
  await boot.ready
  expect(t('ext.homeTitle')).toBe('ExtZH')
  expect(ui.msg['brand.name']).not.toBe('HijackedZH')
  expect(ui.msg['nav.me']).not.toBe('HijackedMeZH')
  expect(meta('extHome')?.path).toBe('/subpackages/ext-pkg/home')

  // Logged out: member extension route redirects to auth.
  expect(allowed('extHome')).toBe(false)
  go('extHome', { tab: 'all' })
  expect(navigateTo).toHaveBeenCalledWith({ url: '/pages/auth?school=east' })

  // Logged in: route navigation and target resolution use extension paths.
  session.principal = memberPrincipal
  expect(allowed('extHome')).toBe(true)
  navigateTo.mockClear()
  go('extHome', { tab: 'all' })
  expect(navigateTo).toHaveBeenCalledWith({
    url: '/subpackages/ext-pkg/home?tab=all&school=east',
  })

  openTarget('ext_item', 'item-42', 'east')
  expect(navigateTo).toHaveBeenLastCalledWith({
    url: '/subpackages/ext-pkg/detail?kind=ext_item&code=item-42&school=east',
  })

  // Async locale bundle merges in parallel with core locale, preserves zh-CN fallback in ui.msg,
  // protects core keys from override, and warns on failure without breaking core switch.
  await setLocale('en-US')
  expect(ui.msg['ext.homeTitle']).toBe('ExtEN')
  expect(ui.msg['ext.detailTitle']).toBe('DetailZH')
  expect(ui.msg['brand.name']).toBe('StuHelper')

  await setLocale('ar-EG')
  expect(ui.dir).toBe('rtl')
  expect(ui.msg['ext.homeTitle']).toBe('ExtAR')
  expect(ui.msg['ext.detailTitle']).toBe('DetailZH')
  expect(ui.msg['brand.name']).not.toBe('HijackedAR')
  expect(t('ext.homeTitle')).toBe('ExtAR')
  expect(t('ext.detailTitle')).toBe('DetailZH')

  await setLocale('fr-FR')
  expect(ui.loadedLocale).toBe('fr-FR')
  expect(ui.msg['ext.homeTitle']).toBe('ExtZH')
  expect(ui.msg['ext.detailTitle']).toBe('DetailZH')
  expect(ui.msg['brand.name']).not.toBe('HijackedZH')
  expect(warn).toHaveBeenCalled()

  // Discover and Me pages render capability-gated extension entries.
  await import('../pages/discover')
  const discoverState: Record<string, unknown> = {}
  const discoverPage = Object.assign(registeredPages[0], {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>) {
      Object.assign(discoverState, patch)
    },
  })
  discoverPage.onLoad({})
  discoverPage.onShow()
  await vi.waitFor(() => expect(discoverState).toMatchObject({ active: true, busy: false }))
  const discoverLinks = (discoverState.model as { links: Array<{ value: string }> }).links
  expect(discoverLinks.map((l) => l.value)).toContain('extHome')
  expect(discoverLinks.map((l) => l.value)).not.toContain('extDisabled')
  discoverPage.onUnload()

  warn.mockRestore()
})

it('protects picking, clears sensitive state, wires error actions, headers, and local file reads', async () => {
  const clearReasons: string[] = []
  const navigateTo = vi.fn()
  const unlink = vi.fn()
  const downloadHeaders: Record<string, string>[] = []
  const requestHeaders: Record<string, string>[] = []
  let activePass = 'pass-initial'

  const rawPng = new Uint8Array(png())
  const { bridge, canvas } = canvasBridge()
  let chooseResolve!: (value: { tempFiles: Array<{ tempFilePath: string; size: number }> }) => void
  let failWithMeta = false

  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  vi.stubGlobal('wx', {
    getStorageSync: () => '',
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
    navigateTo,
    reLaunch: vi.fn(),
    switchTab: vi.fn(),
    chooseMedia: () =>
      new Promise((resolve) => {
        chooseResolve = resolve
      }),
    getFileSystemManager: () => ({
      unlink,
      statSync: (p: string) => ({ size: p === '/tmp/huge.png' ? 5_000_000 : rawPng.byteLength }),
      readFileSync: (p: string) =>
        p === '/tmp/huge.png' ? new ArrayBuffer(5_000_000) : rawPng.buffer.slice(0),
    }),
    ...bridge,
    request(o: WechatRequestOptions) {
      if (o.url.endsWith('/images/abc-1/preview')) {
        downloadHeaders.push(o.header)
        queueMicrotask(() => o.success(previewResponse()))
        return { abort: vi.fn() }
      }
      requestHeaders.push({ ...o.header })
      queueMicrotask(() => {
        if (o.url.endsWith('/auth/session')) {
          o.success({
            statusCode: 200,
            header: { 'Content-Type': 'application/json' },
            data: new TextEncoder().encode(JSON.stringify(memberPrincipal)).buffer,
          })
          return
        }
        if (failWithMeta) {
          o.success({
            statusCode: 403,
            header: {
              'Content-Type': 'application/json',
              'X-Eligibility-Missing': 'step_a, step_b',
              'X-Entitlement-Feature': 'unlock_item',
              'X-Reading-Slug': 'guide-doc',
            },
            data: new TextEncoder().encode(JSON.stringify({ code: 'eligibility_required' })).buffer,
          })
          return
        }
        o.success({
          statusCode: 200,
          header: { 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(JSON.stringify({ enabled: ['ext.sample'] })).buffer,
        })
      })
      return { abort: vi.fn() }
    },
  })

  const { registerMiniProgramExtensions } = await import('./extensions')
  const { syncExtensionPrimaryLocale } = await import('./i18n')
  const { screen } = await import('./page')
  const { api } = await import('./http')
  const { clearViews, session } = await import('./session')
  const { readLocalFileBytes } = await import('./files')

  registerMiniProgramExtensions([
    {
      id: 'ext-sensitive',
      routes: {
        extSensitive: {
          path: '/subpackages/ext-pkg/sensitive',
          title: 'ext.sensitiveTitle',
          member: true,
          sensitive: true,
        },
        extGuide: {
          path: '/subpackages/ext-pkg/guide',
          title: 'ext.guideTitle',
          member: true,
        },
      },
      i18nBundles: {
        'zh-CN': {
          'ext.sensitiveTitle': 'Sensitive',
          'ext.guideTitle': 'Guide',
          'ext.actionLabel': 'Resolve now',
          'ext.actionMessage': 'Action required',
        },
      },
      requestHeaders: () => ({
        ...(activePass ? { 'X-Ext-Pass': activePass } : {}),
        Authorization: 'Bearer spoofed',
        'Accept-Language': 'fr-FR',
      }),
      onHttpError(error, ctx) {
        if (error.code === 'eligibility_required' && error.meta?.eligibilityMissing?.length) {
          return {
            label: 'ext.actionLabel',
            message: 'ext.actionMessage',
            route: 'extGuide',
            params: { from: ctx.route, missing: error.meta.eligibilityMissing.join(',') },
          }
        }
        return undefined
      },
      onClear(reason) {
        clearReasons.push(reason)
        if (reason === 'background' || reason === 'denied') activePass = ''
      },
    },
  ])
  syncExtensionPrimaryLocale()

  session.principal = memberPrincipal
  session.access = 'real-token'
  session.school = 'east'

  const state: Record<string, unknown> = {}
  let capturedView: Parameters<Parameters<typeof screen>[1]>[0] | undefined
  const pageOptions = screen('extSensitive', (v) => {
    capturedView = v
    return {
      async load() {
        await api().GET('/api/v1/system/capabilities')
        const { imageCanvas } = await import('./image-canvas')
        const preview = await imageCanvas(v, 'ext-preview').show({
          path: '/api/v1/ext/items/images/abc-1/preview', mime: 'image/png', size: rawPng.byteLength,
        }, 0, { preview: 1 })
        v.fill({ secret: 'top-secret' })
        v.set({ secretData: 'private-record', preview })
      },
      async pickPhoto() {
        await v.pick(true)
      },
      async triggerDenied() {
        await api().GET('/api/v1/system/capabilities')
      },
    }
  })
  const page = Object.assign(pageOptions, {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, ready?: () => void) {
      Object.assign(state, patch)
      ready?.()
    },
  })

  page.onLoad({ school: 'west' })
  page.onShow()
  await vi.waitFor(() =>
    expect(state.model).toMatchObject({
      secretData: 'private-record',
      preview: 320,
    }),
  )
  // The same scoped headers apply to JSON and in-memory previews.
  expect(requestHeaders[0]['x-ext-pass']).toBe('pass-initial')
  expect(requestHeaders[0].authorization).toBe('Bearer real-token')
  expect(downloadHeaders[0]).toMatchObject({
    'x-ext-pass': 'pass-initial', authorization: 'Bearer real-token', 'accept-language': 'zh-CN',
  })
  expect(bridge.downloadFile).not.toHaveBeenCalled()
  expect(canvas.width).toBe(1)

  // Generic picking protection keeps page context intact during camera/picker hide & background.
  const pickingPromise = page.perform('pickPhoto')
  page.onHide()
  clearViews('background')
  expect(state.form).toMatchObject({ secret: 'top-secret' })
  chooseResolve({ tempFiles: [{ tempFilePath: '/tmp/photo.png', size: rawPng.byteLength }] })
  await pickingPromise

  // 403 during busy fully resets sensitive page (aborts v.signal, blocks late v.set, releases handlers)
  // while still rendering extension errorAction and falling back to query.school in runErrorAction.
  const staleView = capturedView!
  expect(staleView.signal.aborted).toBe(false)
  failWithMeta = true
  await page.perform('triggerDenied')
  expect(staleView.signal.aborted).toBe(true)
  expect(() => staleView.set({ secretData: 'leaked-after-403' })).toThrow()
  expect(unlink).not.toHaveBeenCalled()
  expect(canvas.width).toBe(0)
  expect(state.model).toEqual({})
  expect(state.form).toEqual({})
  expect(state.active).toBe(true)
  expect(state.busy).toBe(false)
  expect(state.error).toBe('Action required')
  expect(state.errorAction).toMatchObject({
    label: 'Resolve now',
    route: 'extGuide',
  })
  page.runErrorAction()
  expect(navigateTo).toHaveBeenCalledWith({
    url: '/subpackages/ext-pkg/guide?from=extSensitive&missing=step_a%2Cstep_b&school=west',
  })

  // Retry cleanly recreates context after reset; background outside picking detaches sensitive page.
  failWithMeta = false
  // After reset, perform() on the cleared page is a no-op until retry() rebuilds context/handlers.
  await page.perform('load')
  expect(state.model).toEqual({})
  page.retry()
  await vi.waitFor(() => expect(state.model).toMatchObject({ secretData: 'private-record' }))
  expect(capturedView).not.toBe(staleView)
  clearViews('background')
  expect(state.model).toEqual({})
  expect(clearReasons).toContain('forbidden')
  expect(clearReasons).toContain('background')
  expect(activePass).toBe('')

  // readLocalFileBytes enforces maxBytes and reads raw bytes cleanly.
  const bytes = readLocalFileBytes('/tmp/photo.png', 1024)
  expect(Array.from(new Uint8Array(bytes))).toEqual(Array.from(rawPng))
  expect(() => readLocalFileBytes('/tmp/huge.png', 1024)).toThrowError(
    expect.objectContaining({ status: 413, code: 'payload_too_large' }),
  )
  expect(() => readLocalFileBytes('', 1024)).toThrowError(
    expect.objectContaining({ status: 400, code: 'invalid' }),
  )

  // Binary image upload through createWechatTransport keeps exact bytes.
  let uploadedBytes: Uint8Array | undefined
  const transport = createWechatTransport({
    request(o) {
      uploadedBytes = new Uint8Array(o.data!)
      queueMicrotask(() =>
        o.success({
          statusCode: 200,
          header: { 'Content-Type': 'application/json' },
          data: new TextEncoder().encode('{"ok":true}').buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })
  await transport(
    new Request('http://127.0.0.1/api/v1/ext/upload', {
      method: 'POST',
      headers: { 'Content-Type': 'image/png' },
      body: bytes,
    }),
  )
  expect(Array.from(uploadedBytes ?? [])).toEqual(Array.from(rawPng))
  page.onUnload()
})

it('loads dynamic extension_channels and linked query parameters in community publish', async () => {
  const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
  let submittedBody: Record<string, unknown> | undefined
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  vi.stubGlobal('wx', {
    reLaunch: vi.fn(),
    navigateBack: vi.fn(),
    removeStorageSync: vi.fn(),
    request(o: WechatRequestOptions) {
      if (o.data) submittedBody = JSON.parse(new TextDecoder().decode(o.data))
      queueMicrotask(() =>
        o.success({
          statusCode: 200,
          header: { 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(
            JSON.stringify(
              o.url.endsWith('/meta')
                ? {
                    allow_anonymous: true,
                    posts_enabled: true,
                    moderation_mode: 'published',
                    extension_channels: [
                      {
                        channel: 'custom_channel',
                        label_key: 'ext.customChannel',
                        zone: 'mutual_aid',
                        linked_kinds: ['custom_item'],
                      },
                    ],
                  }
                : { id: 'p-1', short_code: '1234567890', revision: 1, state: 'published' },
            ),
          ).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })

  const { registerMiniProgramExtensions } = await import('./extensions')
  const { syncExtensionPrimaryLocale } = await import('./i18n')
  const { session } = await import('./session')
  registerMiniProgramExtensions([
    {
      id: 'ext-chan',
      i18nBundles: { 'zh-CN': { 'ext.customChannel': 'Custom Channel' } },
    },
  ])
  syncExtensionPrimaryLocale()
  session.principal = memberPrincipal
  session.school = 'east'
  session.capabilities = ['community']

  await import('../subpackages/community/publish')
  const state: Record<string, unknown> = {}
  const page = Object.assign(register.mock.calls[0][0], {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, ready?: () => void) {
      Object.assign(state, patch)
      ready?.()
    },
  })
  page.onLoad({
    school: 'east',
    channel: 'custom_channel',
    linked_kind: 'custom_item',
    linked_id: 'item-99',
  })
  page.onShow()
  await vi.waitFor(() => expect(state).toMatchObject({ active: true, busy: false }))
  const model = state.model as { channels: Array<{ value: string; label: string }> }
  expect(model.channels).toContainEqual({ value: 'custom_channel', label: 'Custom Channel' })
  expect(state.form).toMatchObject({ channel: 'custom_channel' })

  const change = (field: string, value: string) => {
    const target = { id: field, dataset: { field }, offsetTop: 0, offsetLeft: 0 }
    page.change({ type: 'change', timeStamp: 0, target, currentTarget: target, detail: { value } })
  }
  change('title', 'Linked post')
  change('body', 'Post details')
  change('location', 'Hall A')
  await page.perform('submit')

  expect(submittedBody).toMatchObject({
    channel: 'custom_channel',
    zone: 'mutual_aid',
    linked_kind: 'custom_item',
    linked_id: 'item-99',
    title: 'Linked post',
    body: 'Post details',
    mutual_aid: { location: 'Hall A' },
  })
  page.onUnload()
})

it('rejects duplicate challenge handler registration', async () => {
  const { registerMiniProgramExtensions } = await import('./extensions')
  expect(() =>
    registerMiniProgramExtensions([
      { id: 'ext-a', guardChallengeHandler: async () => 'cancel' },
      { id: 'ext-b', guardChallengeHandler: async () => 'cancel' },
    ]),
  ).toThrow('Duplicate')
})

it('rejects invalid extension route paths and limits wx.switchTab to core tabs', async () => {
  const navigateTo = vi.fn()
  const reLaunch = vi.fn()
  const switchTab = vi.fn()
  vi.stubGlobal('wx', {
    getStorageSync: () => '',
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
    navigateTo,
    reLaunch,
    switchTab,
  })

  const { registerMiniProgramExtensions } = await import('./extensions')
  const { go } = await import('./routes')
  const { session } = await import('./session')
  session.principal = memberPrincipal
  session.school = 'east'

  for (const badPath of [
    '//evil',
    '//pages/evil',
    '/subpackages/ext/../secret',
    'subpackages/ext/home?injected=1',
    '/subpackages/ext/home#frag',
    '/other/home',
    'other/home',
    '/pages',
    '',
  ]) {
    expect(() =>
      registerMiniProgramExtensions([
        {
          id: 'ext-bad',
          routes: { bad: { path: badPath, title: 'ext.bad' } },
        },
      ]),
    ).toThrow(/Invalid extension route path/)
  }

  const mutableRoute = {
    path: '/subpackages/ext-pkg/tab',
    title: 'ext.tab',
    menu: true,
    member: true,
  }
  registerMiniProgramExtensions([
    {
      id: 'ext-tab',
      routes: { extTab: mutableRoute },
    },
  ])

  // Extension route with menu: true must NOT call wx.switchTab.
  go('extTab')
  expect(switchTab).not.toHaveBeenCalled()
  expect(navigateTo).toHaveBeenCalledWith({
    url: '/subpackages/ext-pkg/tab?school=east',
  })

  go('extTab', {}, true)
  expect(switchTab).not.toHaveBeenCalled()
  expect(reLaunch).toHaveBeenCalledWith({
    url: '/subpackages/ext-pkg/tab?school=east',
  })

  // Core 4 tabs still call wx.switchTab.
  go('discover')
  expect(switchTab).toHaveBeenCalledWith({ url: '/pages/discover' })

  // Mutating an extension route path after registration is also rejected at navigation time.
  navigateTo.mockClear()
  reLaunch.mockClear()
  switchTab.mockClear()
  mutableRoute.path = '//evil/redirect'
  go('extTab')
  expect(navigateTo).not.toHaveBeenCalled()
  expect(reLaunch).not.toHaveBeenCalled()
  expect(switchTab).not.toHaveBeenCalled()
})

it('maps a card entry to its glyph and gates creation on both core and extension routes', async () => {
  const { registerMiniProgramExtensions } = await import('./extensions')
  const { allowed, slotEntries } = await import('./routes')
  const { session } = await import('./session')
  registerMiniProgramExtensions([
    {
      id: 'example',
      routes: {
        newItem: { title: 'new', path: '/subpackages/sample/new', member: true, creates: true },
      },
      entries: [{ slot: 'compose.actions', route: 'newItem', icon: 'card', order: 1 }],
    },
  ])
  session.principal = memberPrincipal
  session.capabilities = ['reviews']
  expect(allowed('editor')).toBe(true)
  expect(allowed('newItem')).toBe(true)
  expect(slotEntries('compose.actions')).toMatchObject([{ icon: 'wallet' }])
  session.principal = { ...memberPrincipal, closure_effective_at: '2030-01-01T00:00:00Z' }
  expect(allowed('editor')).toBe(false)
  expect(allowed('newItem')).toBe(false)
  expect(allowed('drafts')).toBe(true)
  expect(slotEntries('compose.actions')).toEqual([])
})

it('derives all eight slot permissions from registered routes and rejects collisions', async () => {
  const { registerMiniProgramExtensions, mobileSlots } = await import('./extensions')
  const { slotEntries } = await import('./routes')
  const { session } = await import('./session')
  const routes = {
    sample: {
      title: 'sample',
      path: '/subpackages/sample/home',
      member: true,
      capability: 'sample',
    },
  }
  const entries = mobileSlots.map((slot) => ({
    slot,
    route: 'sample',
    icon: 'book' as const,
    order: 1,
  }))
  const ext = { id: 'example', routes, entries }
  registerMiniProgramExtensions([ext])
  expect(entries).toHaveLength(8)
  session.principal = memberPrincipal
  for (const slot of mobileSlots) expect(slotEntries(slot)).toEqual([])
  session.capabilities = ['sample']
  for (const slot of mobileSlots) expect(slotEntries(slot)[0].value).toBe('sample')
  for (const entry of [
    { ...entries[0], slot: 'bad' },
    { ...entries[0], route: 'missing' },
    { ...entries[0], permission: 'widen' },
    { ...entries[0], params: { token: 'secret' } },
  ]) {
    expect(() =>
      registerMiniProgramExtensions([{ ...ext, entries: [entry as (typeof entries)[number]] }]),
    ).toThrow()
  }
  expect(() =>
    registerMiniProgramExtensions([{ ...ext, entries: [...entries, entries[0]] }]),
  ).toThrow()
  expect(() =>
    registerMiniProgramExtensions([{ id: 'override', routes: { me: routes.sample } }]),
  ).toThrow()
  expect(() =>
    registerMiniProgramExtensions([
      { id: 'override', routes: { alias: { ...routes.sample, path: '/pages/me' } } },
    ]),
  ).toThrow()
})

it('purges a sensitive extension on ordinary hide and never stages its input for authentication', async () => {
  vi.stubGlobal('wx', { navigateTo: vi.fn() })
  const { registerMiniProgramExtensions } = await import('./extensions')
  registerMiniProgramExtensions([
    {
      id: 'sensitive',
      routes: {
        sensitive: {
          title: 'example',
          path: '/subpackages/example/input',
          sensitive: true,
          member: true,
        },
      },
    },
  ])
  const { session } = await import('./session')
  const { go } = await import('./routes')
  const { pendingIntent } = await import('./intent')
  go('sensitive', { id: 'private', mode: 'action' })
  expect(pendingIntent()).toBeUndefined()
  session.principal = memberPrincipal
  const { screen } = await import('./page')
  const state: Record<string, unknown> = {}
  const page = Object.assign(
    screen('sensitive', (v) => ({
      load() {
        v.set({ secret: 'example' })
        v.fill({ entry: 'private' })
      },
    })),
    {
      query: {},
      busy: false,
      setData(patch: object) {
        Object.assign(state, patch)
      },
    },
  )
  page.onLoad({})
  page.onShow()
  await vi.waitFor(() => expect(state.model).toMatchObject({ secret: 'example' }))
  page.onHide()
  expect(state.model).toEqual({})
  expect(state.form).toEqual({})
  page.onUnload()
})
