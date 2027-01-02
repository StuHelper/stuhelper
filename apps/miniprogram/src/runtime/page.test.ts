import { canvasBridge, previewResponse } from '../../test/preview'
import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { screen } from './page'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.resetModules()
})

async function mount(
  load: () => Promise<unknown>,
  respond: (request: WechatRequestOptions) => [number, object?, Record<string, string>?],
  code = '',
  options: {
    query?: Record<string, string>
    consent?: boolean
    bottom?: () => number
  } = {},
) {
  const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  vi.stubGlobal('wx', {
    reLaunch: vi.fn(),
    switchTab: vi.fn(),
    setStorageSync: vi.fn(),
    navigateTo: vi.fn(),
    showToast: vi.fn(),
    navigateBack: vi.fn(),
    removeStorageSync: vi.fn(),
    request(o: WechatRequestOptions) {
      const [statusCode, body, headers] = respond(o)
      queueMicrotask(() => {
        if (!statusCode) return o.fail({ errMsg: 'offline' })
        o.success({
          statusCode,
          header: { 'Content-Type': 'application/json', ...headers },
          data: new TextEncoder().encode(JSON.stringify(body)).buffer,
        })
      })
      return { abort: vi.fn() }
    },
  })
  await load()
  const { session } = await import('./session')
  session.capabilities = [
    'catalog',
    'community',
    'reviews',
    'resources',
    'groups',
    'open_platform',
    'feedback',
    'favorites',
    'legal',
    'notifications',
    'moderation',
    'search',
  ]
  session.school = 'east'
  session.schools = ['east', 'west'].map(slug => ({ slug, name: slug, status: 'active', my_schedule_enabled: true })) as typeof session.schools
  if (code || options.query) {
    session.principal = {
      id: 'member',
      username: 'test',
      display_name: 'test',
      permissions: [],
      grants: [],
      closure_effective_at: null,
      consent_required: options.consent ?? false,
      is_super_admin: false,
    }
  }
  const state: Record<string, unknown> = {}
  const page = Object.assign(register.mock.calls[0][0], {
    query: {},
    busy: false,
    createSelectorQuery() {
      return {
        select() {
          return this
        },
        boundingClientRect() {
          return this
        },
        exec(callback: (nodes: object[]) => void) {
          callback([
            { height: 300, bottom: 400 },
            { height: 200, bottom: options.bottom?.() ?? 300 },
          ])
        },
      } as unknown as WechatMiniprogram.SelectorQuery
    },
    setData(data: Record<string, unknown>, rendered?: () => void) {
      Object.assign(state, data)
      rendered?.()
    },
  })
  page.onLoad(options.query ?? { code })
  page.onShow()
  await vi.waitFor(() => expect(state).toMatchObject({ active: true, busy: false, error: '' }))
  function change(field: string, value: string | boolean | null) {
    const target = { id: field, dataset: { field }, offsetTop: 0, offsetLeft: 0 }
    page.change({ type: 'change', timeStamp: 0, target, currentTarget: target, detail: { value } })
  }
  return { page, state, change }
}

it('keeps the login form interactive and preserves the error from each failed attempt', async () => {
  let status = 429
  const { page, state, change } = await mount(
    () => import('../pages/auth'),
    (o) => (o.url.endsWith('/capabilities') ? [200, { enabled: ['auth.local'] }] : [status, {}]),
  )
  const { t } = await import('./i18n')
  change('username', 'member')
  for (const [code, error] of [
    [429, 'rate_limited'],
    [403, 'forbidden'],
    [422, 'invalid'],
    [401, 'unauthorized'],
    [0, 'network'],
    [204, 'unauthorized'],
  ] as const) {
    status = code
    const attempt = page.perform('local')
    expect(state).toMatchObject({ active: true, busy: true, form: { username: 'member' } })
    await attempt
    expect(state).toMatchObject({
      active: true,
      busy: false,
      error: t('error.' + error),
      model: { local: true },
      form: { username: 'member' },
    })
  }
  expect(wx.reLaunch).not.toHaveBeenCalled()
  page.onUnload()
})

it('omits the optional assessment when a review radio is unchecked', async () => {
  let submitted
  const { page, state, change } = await mount(
    () => import('../subpackages/catalog/editor'),
    (o) => {
      if (o.data) submitted = JSON.parse(new TextDecoder().decode(o.data))
      return [
        200,
        {
          short_code: 'review',
          target_kind: 'course',
          revision: 1,
          body: 'ok',
          term_id: 'term',
          ratings: { quality: 4, difficulty: 4, grading: 4, workload: 4, recommendation: 4 },
        },
      ]
    },
    '',
    { query: { review: 'review-id' } },
  )
  change('assessment', 'mixed')
  change('assessment', null)
  expect(state.form).toMatchObject({ assessment: '' })
  await page.perform('publish')
  expect(submitted).toMatchObject({ body: 'ok', expected_revision: 1 })
  expect(submitted).not.toHaveProperty('assessment_method')
  page.onUnload()
})

it('publishes a mentor review without any course fields', async () => {
  let submitted
  const { page, state, change } = await mount(
    () => import('../subpackages/catalog/editor'),
    (o) => {
      if (o.url.includes('/composer'))
        return [200, { terms: [], teachers: [], term_teacher_ids: {} }]
      if (o.data) submitted = JSON.parse(new TextDecoder().decode(o.data))
      return [200, {}]
    },
    '',
    { query: { school: 'east', kind: 'teacher', id: 'supervisor' } },
  )
  expect(state.model).toMatchObject({ isCourse: false })
  change('body', 'Mentoring')
  await page.perform('publish')
  expect(submitted).toEqual({
    kind: 'mentor',
    target_kind: 'teacher',
    target_id: 'supervisor',
    body: 'Mentoring',
    title: '',
    signed: false,
  })
  page.onUnload()
})

it('replaces loaded post images on retry', async () => {
  let submitted
  const { page, state } = await mount(
    () => import('../subpackages/community/publish'),
    (o) => {
      if (o.url.endsWith('/meta')) return [200, { posts_enabled: true, extension_channels: [] }]
      if (o.data) submitted = JSON.parse(new TextDecoder().decode(o.data))
      return [
        200,
        {
          body: 'ok',
          title: 'Title',
          school: 'east',
          zone: 'square',
          state: 'published',
          mine: true,
          tags: [],
          channel: 'campus',
          revision: 1,
          images: [{ media_asset_id: 'asset', mime_type: 'image/png' }],
        },
      ]
    },
    'post',
  )
  await page.perform('load')
  expect(state.model).toMatchObject({ images: ['1 · image/png'] })
  await page.perform('submit')
  expect(submitted).toMatchObject({ media_asset_ids: ['asset'] })
  page.onUnload()
})

it('M4: locks review enrollment in miniprogram only when enrollment_verified is true', async () => {
  for (const verified of [false, true]) {
    const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
    vi.stubGlobal('Page', register)
    vi.stubGlobal('getCurrentPages', () => [{}, {}])
    vi.stubGlobal('wx', {
      reLaunch: vi.fn(),
      navigateBack: vi.fn(),
      removeStorageSync: vi.fn(),
      request(o: WechatRequestOptions) {
        queueMicrotask(() =>
          o.success({
            statusCode: 200,
            header: { 'Content-Type': 'application/json' },
            data: new TextEncoder().encode(
              JSON.stringify({
                terms: [{ id: 'term-1', name: '2026 Spring' }],
                teachers: [],
                term_teacher_ids: { 'term-1': [] },
                enrolled_teacher_ids: [],
                enrollment_status: verified ? 'enrolled' : 'unknown',
                enrollment_verified: verified,
                enrollment_sync_active: true,
              }),
            ).buffer,
          }),
        )
        return { abort: vi.fn() }
      },
    })
    await import('../subpackages/catalog/editor')
    const { session } = await import('./session')
    session.capabilities = ['catalog', 'reviews', 'resources']
    session.school = 'east'
    session.principal = {
      id: 'member',
      username: 'test',
      display_name: 'test',
      permissions: [],
      grants: [],
      closure_effective_at: null,
      consent_required: false,
      is_super_admin: false,
    }
    const state: Record<string, unknown> = {}
    const page = Object.assign(register.mock.calls[0][0], {
      query: {},
      busy: false,
      setData(data: Record<string, unknown>, ready?: () => void) {
        Object.assign(state, data)
        ready?.()
      },
    })
    page.onLoad({ kind: 'course', id: 'course-1', school: 'east' })
    page.onShow()
    await vi.waitFor(() => expect(state).toMatchObject({ active: true, busy: false, error: '' }))
    expect(state.model).toMatchObject({ isCourse: true, enrollmentLocked: verified })
    page.onUnload()
    vi.unstubAllGlobals()
    vi.resetModules()
  }
})

it('L2: clears revealed teacher homepage contacts and memory-only portrait and body images on 403 and background', async () => {
  for (const reason of ['forbidden', 'background'] as const) {
    const unlink = vi.fn()
    const { bridge, canvas, drawImage } = canvasBridge()
    const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
    vi.stubGlobal('Page', register)
    vi.stubGlobal('getCurrentPages', () => [{}, {}])
    vi.stubGlobal('wx', {
      reLaunch: vi.fn(),
      navigateBack: vi.fn(),
      removeStorageSync: vi.fn(),
      getFileSystemManager: () => ({ unlink }),
      ...bridge,
      request(o: WechatRequestOptions) {
        if (o.url.endsWith('/homepage/photo') || o.url.endsWith('/homepage/images/af')) {
          queueMicrotask(() => o.success(previewResponse()))
          return { abort: vi.fn() }
        }
        let body: object = { items: [] }
        if (o.url.includes('/catalog/teachers/')) {
          body = {
            school: { slug: 'east', name: 'East' },
            teacher: { id: 't-1', short_code: '1000000001', name: 'Prof' },
            courses: [],
          }
        } else if (o.url.includes('/homepage')) {
          const revealed = o.url.includes('reveal_contacts=true')
          body = {
            teacher_id: 't-1',
            teacher_short_code: '1000000001',
            page_visibility: 'visible',
            contacts_available: true,
            contacts_revealed: revealed,
            can_manage: false,
            profile: {
              name: 'Prof',
              email: revealed ? 'prof@faculty.example.edu' : '***',
              photo: {
                url: '/api/v1/schools/east/teachers/1000000001/homepage/photo',
                width: 64,
                height: 64,
              },
              supervisors: [],
              extra_fields: [],
              sections: [],
              body_media: [{ id: 'image', kind: 'image', asset_url: '/api/v1/schools/east/teachers/1000000001/homepage/images/af' }],
            },
          }
        }
        queueMicrotask(() =>
          o.success({
            statusCode: 200,
            header: { 'Content-Type': 'application/json' },
            data: new TextEncoder().encode(JSON.stringify(body)).buffer,
          }),
        )
        return { abort: vi.fn() }
      },
    })
    await import('../subpackages/catalog/subject')
    const { clearViews, session } = await import('./session')
    session.capabilities = ['catalog', 'reviews', 'resources']
    session.school = 'east'
    session.access = 'tok'
    session.principal = {
      id: 'member',
      username: 'test',
      display_name: 'test',
      permissions: [],
      grants: [],
      closure_effective_at: null,
      consent_required: false,
      is_super_admin: false,
    }
    const state: Record<string, unknown> = {}
    const page = Object.assign(register.mock.calls[0][0], {
      query: {},
      busy: false,
      setData(data: Record<string, unknown>, ready?: () => void) {
        Object.assign(state, data)
        ready?.()
      },
    })
    page.onLoad({ kind: 'teacher', code: '1000000001', school: 'east' })
    page.onShow()
    await vi.waitFor(() =>
      expect(state.model).toMatchObject({
        homepagePhoto: 320,
        revealContacts: false,
      }),
    )
    await page.perform('toggleContacts')
    expect(state.model).toMatchObject({
      homepagePhoto: 320,
      revealContacts: true,
      homepage: { contacts_revealed: true },
    })

    await page.perform('media', { id: 'image' })
    expect(drawImage).toHaveBeenCalledTimes(3)
    expect(bridge.downloadFile).not.toHaveBeenCalled()
    expect(wx.previewImage).not.toHaveBeenCalled()
    expect(canvas.width).toBe(1)
    clearViews(reason)
    expect(canvas.width).toBe(0)
    expect(unlink).not.toHaveBeenCalled()
    expect(state.model).toMatchObject({
      homepagePhoto: '',
      homepage: null,
      revealContacts: false,
    })

    page.onUnload()
    vi.unstubAllGlobals()
    vi.resetModules()
  }
})

const guide = {
  title: 'Review guide',
  slug: 'review-faq',
  locale: 'zh-CN',
  html: '<p>Read this</p>',
  requires_reading: true,
  status: 'published',
  effective_date: '2026-12-01',
  version: 'v1',
  digest: 'a'.repeat(64),
}

it('requires a measured bottom AND the server deadline, resyncs 422 and resets on 409', async () => {
  vi.useFakeTimers()
  let bottom = 900,
    starts = 0,
    reads = 0
  let doc = guide
  const confirmations: object[] = []
  const { page, state } = await mount(
    () => import('../subpackages/account/legalReading'),
    (o) => {
      if (o.url.includes('/documents/')) {
        reads++
        expect(new URL(o.url).searchParams.get('locale')).toBe('zh-CN')
        return [200, doc]
      }
      const body = JSON.parse(new TextDecoder().decode(o.data))
      if (o.url.endsWith('/start')) {
        starts++
        expect(body).toEqual({ locale: 'zh-CN' })
        return [
          200,
          {
            ...doc,
            available_at: new Date(Date.now() + (starts === 2 ? 3000 : 20000)).toISOString(),
          },
        ]
      }
      expect(o.url).toMatch(/\/legal\/reading\/review-faq\/confirm$/)
      confirmations.push(body)
      if (confirmations.length === 1) return [422, { code: 'invalid' }]
      if (confirmations.length === 2) {
        bottom = 900
        doc = { ...guide, version: 'v2', digest: 'b'.repeat(64) }
        return [409, { code: 'conflict' }]
      }
      return [200, { confirmed: true }]
    },
    '',
    { query: { slug: guide.slug }, bottom: () => bottom },
  )
  const { t } = await import('./i18n')
  expect(state.model).toMatchObject({ doc: guide })
  expect(state.form).toMatchObject({ label: t('legal.readingGate.waitSeconds', { seconds: 20 }) })
  await page.perform('confirmReading')
  vi.advanceTimersByTime(20000)
  expect(state.flags).toMatchObject({ ready: false, scrolled: false })
  await page.perform('measure')
  await page.perform('confirmReading')
  expect(confirmations).toHaveLength(0)
  bottom = 400
  await page.perform('measure')
  expect(state.flags).toMatchObject({ ready: true, scrolled: true })
  await page.perform('confirmReading')
  expect(state.error).toBe('')
  expect(reads).toBe(1)
  expect(state.flags).toMatchObject({ ready: false, scrolled: true })
  expect(state.form).toMatchObject({ label: t('legal.readingGate.waitSeconds', { seconds: 3 }) })
  vi.advanceTimersByTime(3000)
  await page.perform('confirmReading')
  expect(state.error).toBe(t('error.conflict'))
  expect(state.flags).toMatchObject({ ready: false, scrolled: false })
  expect(state.model).toMatchObject({ doc })
  expect(reads).toBe(2)
  expect(starts).toBe(3)
  bottom = 400
  await page.perform('measure')
  vi.advanceTimersByTime(19000)
  await page.perform('confirmReading')
  expect(confirmations).toHaveLength(2)
  vi.advanceTimersByTime(1000)
  await page.perform('confirmReading')
  expect(confirmations.at(-1)).toEqual({
    locale: 'zh-CN',
    version: 'v2',
    digest: doc.digest,
    scrolled_to_end: true,
  })
  expect(wx.navigateBack).toHaveBeenCalledOnce()
  page.onUnload()
})

it('allows short reading and normal documents during consent, cleans timers on exit', async () => {
  vi.useFakeTimers()
  const { page, state } = await mount(
    () => import('../subpackages/account/legalReading'),
    (o) =>
      o.url.endsWith('/start')
        ? [200, { ...guide, available_at: new Date(Date.now() + 20000).toISOString() }]
        : [200, guide],
    '',
    { query: { slug: guide.slug }, consent: true },
  )
  expect(state.flags).toMatchObject({ scrolled: true, ready: false })
  vi.advanceTimersByTime(20000)
  expect(state.flags).toMatchObject({ ready: true })
  await page.perform('load')
  page.onUnload()
  expect(vi.getTimerCount()).toBe(0)
  const { go } = await import('./routes')
  go('legalReading', { slug: 'terms' })
  expect(wx.navigateTo).toHaveBeenCalledWith({
    url: '/subpackages/account/legalReading?slug=terms&school=east',
  })
  go('profile')
  expect(wx.reLaunch).toHaveBeenCalledWith({ url: '/pages/consent?school=east' })
})

it('opens an ordinary terms document without starting a mandatory reading attempt', async () => {
  const { page, state } = await mount(
    () => import('../subpackages/account/legalReading'),
    (o) => {
      expect(o.url).toContain('/legal/documents/terms')
      return [200, { ...guide, slug: 'terms', requires_reading: false }]
    },
    '',
    { query: { slug: 'terms' }, consent: true },
  )
  expect(state.model).toMatchObject({ doc: { html: guide.html, requires_reading: false } })
  await page.perform('back')
  expect(wx.navigateBack).toHaveBeenCalledOnce()
  page.onUnload()
})

it('routes reading_required by the response slug and retains the unsent review on return', async () => {
  const { page, state, change } = await mount(
    () => import('../subpackages/catalog/editor'),
    (o) => {
      if (o.url.endsWith('/reviews/presentation')) return [200, { rating_texts: {} }]
      if (o.url.includes('/composer'))
        return [200, { terms: [{ id: 'term', name: 'Term' }], teachers: [{ id: 't' }], term_teacher_ids: { term: ['t'] } }]
      if (o.url.endsWith('/unread-count')) return [200, { count: 1 }]
      if (o.url.endsWith('/session'))
        return [
          200,
          {
            id: 'member',
            username: 'test',
            display_name: 'test',
            permissions: [],
            grants: [],
            closure_effective_at: null,
            consent_required: false,
            is_super_admin: false,
          },
        ]
      return [403, { code: 'reading_required' }, { 'X-Reading-Slug': 'new-guide' }]
    },
    '',
    { query: { school: 'east', kind: 'course', id: 'one' } },
  )
  change('body', 'Unsent review')
  change('term', 'term')
  for (const key of ['quality', 'difficulty', 'grading', 'workload', 'recommendation'])
    change(key, '4')
  await page.perform('publish')
  expect(wx.navigateTo).toHaveBeenCalledWith({
    url: '/subpackages/account/legalReading?slug=new-guide&school=east',
  })
  page.onHide()
  page.onShow()
  await vi.waitFor(() => expect(state.model).toMatchObject({ teachers: [{ id: 't' }] }))
  expect(state.form).toMatchObject({ body: 'Unsent review', term: 'term' })
  page.onUnload()
})

it('uses each profile receipt revision and refreshes without repeating a conflicted write', async () => {
  const revisions: number[] = []
  const profile = {
    username: 'test',
    display_name: 'Name',
    avatar_url: '',
    bio: 'Initial',
    preferred_school: '',
    profile_revision: 1,
    group_card_consent: {},
    privacy_settings: {},
  }
  const { page, state } = await mount(
    () => import('../subpackages/account/profile'),
    (o) => {
      if (o.url.endsWith('/session'))
        return [
          200,
          {
            id: 'member',
            grants: [],
            is_super_admin: false,
            consent_required: false,
            closure_effective_at: null,
          },
        ]
      if (!o.data) return [200, profile]
      revisions.push(JSON.parse(new TextDecoder().decode(o.data)).expected_revision)
      if (revisions.length === 2) {
        profile.profile_revision = 5
        profile.bio = 'Remote edit'
        return [409, { code: 'conflict' }]
      }
      return [200, { ...profile, profile_revision: 2 }]
    },
    '',
    { query: {} },
  )
  await page.perform('save')
  await page.perform('save')
  expect(revisions).toEqual([1, 2])
  expect(state.form).toMatchObject({ bio: 'Remote edit' })
  const { t } = await import('./i18n')
  expect(state.error).toBe(t('error.conflict'))
  await page.perform('save')
  expect(revisions).toEqual([1, 2, 5])
  page.onUnload()
})

it('reloads the current terms after a consent conflict and requires a new selection', async () => {
  const submissions: object[] = []
  let version = 'v1'
  const { page, state, change } = await mount(
    () => import('../pages/consent'),
    (o) => {
      if (o.data) {
        submissions.push(JSON.parse(new TextDecoder().decode(o.data)))
        version = 'v2'
        return [409, { code: 'conflict' }]
      }
      return [
        200,
        {
          version,
          accepted: false,
          documents: [
            { document_key: 'terms', title: 'Terms', version, accepted: false },
            { document_key: 'privacy', title: '', version: 'p2', accepted: version !== 'v1' },
            { document_key: 'notice', title: 'Already read', version: 'n1', accepted: true },
          ],
        },
      ]
    },
    '',
    { query: {}, consent: true },
  )
  const { t } = await import('./i18n')
  const terms = 'Terms (' + t('consent.version', { version: 'v1' }) + ')'
  const privacy = t('consent.documents.privacy') + ' (' + t('consent.version', { version: 'p2' }) + ')'
  expect(state.model).toMatchObject({ agreement: t('consent.agree', { name: terms + '\u3001' + privacy }) })
  change('agree', true)
  await page.perform('agree')
  expect(state.error).toBe(t('error.conflict'))
  expect(state.model).toMatchObject({ version: t('consent.version', { version: 'v2' }) })
  expect(state.flags).toMatchObject({ agree: false })
  await page.perform('agree')
  expect(submissions).toEqual([{ documents: [
    { document_key: 'terms', version: 'v1' },
    { document_key: 'privacy', version: 'p2' },
  ] }])
  expect(state.model).toMatchObject({
    agreement: t('consent.agree', { name: 'Terms (' + t('consent.version', { version: 'v2' }) + ')' }),
  })
  page.onUnload()
})

it('expands folded reviews and replies independently and collapses them again', async () => {
  const { page, state } = await mount(
    () => import('../subpackages/catalog/review'),
    (o) =>
      o.url.includes('/replies')
        ? [200, { items: [{ id: 'reply', folded: true, body: 'Reply' }] }]
        : [200, { id: 'root', state: 'published', short_code: '123', folded: true, body: 'Body' }],
    '123',
  )
  expect(state.model).toMatchObject({ expanded: {} })
  await page.perform('toggleReview', { id: 'root' })
  expect(state.model).toMatchObject({ expanded: { root: true } })
  await page.perform('toggleReview', { id: 'reply' })
  await page.perform('toggleReview', { id: 'root' })
  expect(state.model).toMatchObject({ expanded: { root: false, reply: true } })
  page.onUnload()
})

it('loads a withdrawn review only by owner ID and enables editing', async () => {
  const requests: string[] = []
  const { page, state } = await mount(
    () => import('../subpackages/catalog/review'),
    (o) => {
      requests.push(new URL(o.url).pathname)
      return [
        200,
        { id: 'owned', mine: true, state: 'withdrawn', can_republish: true, kind: 'mentor', short_code: '1000000001' },
      ]
    },
    '',
    { query: { mine: '1', id: 'owned' } },
  )
  expect(requests).toEqual(['/api/v1/me/reviews/owned'])
  expect(state.model).toMatchObject({ edit: true, discussion: false })
  page.onUnload()
})

it('uses the typed action input to save a withdrawn mentor edit without course data', async () => {
  let body
  const { page, change } = await mount(
    () => import('../subpackages/catalog/editor'),
    (o) => {
      if (o.method === 'POST') body = JSON.parse(new TextDecoder().decode(o.data))
      return [
        200,
        {
          id: 'owned',
          kind: 'mentor',
          target_kind: 'teacher',
          mine: true,
          state: 'withdrawn',
          can_republish: true,
          revision: 3,
          short_code: '1000000001',
          body: 'old',
        },
      ]
    },
    '',
    { query: { review: 'owned' } },
  )
  change('body', 'updated')
  await page.perform('publish', { mode: 'save' })
  expect(body).toEqual({
    action: 'save_withdrawn',
    expected_revision: 3,
    input: { title: '', body: 'updated', signed: false },
  })
  page.onUnload()
})

it('loads a pending resource with exact owner filter and never calls the public route', async () => {
  const requests: string[] = []
  const { page, state } = await mount(
    () => import('../subpackages/resources/resource'),
    (o) => {
      requests.push(o.url)
      return [
        200,
        {
          items: [
            {
              short_code: '1000000001',
              id: 'a',
              mine: true,
              state: 'pending',
              version: { state: 'pending', files: [] },
            },
          ],
        },
      ]
    },
    '',
    { query: { mine: '1', code: '1000000001' } },
  )
  expect(requests).toHaveLength(1)
  expect(requests[0]).toMatch(/\/me\/resources\?short_code=1000000001$/)
  expect(state.model).toMatchObject({ canDownload: false, canWithdraw: true, canEdit: false })
  page.onUnload()
})

it('keeps partial grant removal distinct from full revocation and binds the grant revision', async () => {
  const urls: URL[] = []
  const { page } = await mount(
    () => import('../subpackages/account/grants'),
    (o) => {
      if (o.method === 'DELETE') {
        urls.push(new URL(o.url))
        return [204]
      }
      return [200, [{ app_id: 'app', grant_id: 'grant', scopes: ['catalog:read', 'profile:read'] }]]
    },
    '',
    { query: {} },
  )
  await page.perform('partial', { id: 'grant' })
  await page.perform('partial', { id: 'grant', scope: 'other' })
  await page.perform('partial', { id: 'grant', scope: 'catalog:read' })
  await page.perform('full', { id: 'grant' })
  expect(urls.map((u) => [u.pathname, Object.fromEntries(u.searchParams)])).toEqual([
    ['/api/v1/me/oauth-grants/app', { grant_id: 'grant', scopes: 'catalog:read' }],
    ['/api/v1/me/oauth-grants/app', { grant_id: 'grant' }],
  ])
  page.onUnload()
})

it.each(['spam', 'resolved'])(
  'blocks replies and file selection on a %s ticket',
  async (status) => {
    const methods: string[] = []
    const { page, state, change } = await mount(
      () => import('../subpackages/account/feedback'),
      (o) => {
        methods.push(o.method)
        return [200, { id: 'ticket', state: status, messages: [] }]
      },
      '',
      { query: { id: 'ticket' } },
    )
    expect(state.model).toMatchObject({ canReply: false })
    const chooseMessageFile = vi.fn()
    Object.assign(wx, { chooseMessageFile })
    change('body', 'Follow-up')
    await page.perform('send')
    await page.perform('attach')
    expect(chooseMessageFile).not.toHaveBeenCalled()
    expect(methods).toEqual(['GET'])
    page.onUnload()
  },
)

it('enforces the ZIP count and byte limits independently before requesting a ticket', async () => {
  vi.stubGlobal('wx', {})
  const { overBatch } = await import('../subpackages/resources/owner')
  const tiny = { size_bytes: 1 }
  expect(overBatch(Array(50).fill(tiny))).toBe(false)
  expect(overBatch(Array(51).fill(tiny))).toBe(true)
  expect(overBatch([{ size_bytes: 2 ** 31 - 1 }, tiny])).toBe(false)
  expect(overBatch([{ size_bytes: 2 ** 31 }, tiny])).toBe(true)
})

it('shows the task receipt immediately after a resource report', async () => {
  const showModal = vi.fn()
  const posted: unknown[] = []
  const { page, change } = await mount(
    () => import('../subpackages/resources/resource'),
    (o) => {
      if (o.method === 'POST') {
        posted.push(JSON.parse(new TextDecoder().decode(o.data)))
        return [200, { task_id: 'receipt-number' }]
      }
      return [
        200,
        {
          id: 'resource',
          state: 'published',
          mine: false,
          version: { state: 'published', files: [] },
        },
      ]
    },
    '1000000001',
  )
  Object.assign(wx, { showModal })
  change('reason', 'Needs correction')
  await page.perform('request', { kind: 'report' })
  expect(posted).toEqual([{ kind: 'report', reason: 'Needs correction', category: 'wrong_info' }])
  expect(showModal).toHaveBeenCalledWith(
    expect.objectContaining({ content: expect.stringContaining('receipt-number') }),
  )
  page.onUnload()
})

it('limits note edits to the verified teacher returned for this course', async () => {
  const writes: string[] = []
  let editable = false
  const { page, change } = await mount(
    () => import('../subpackages/catalog/subject'),
    (o) => {
      if (o.url.includes('/catalog/courses/'))
        return [
          200,
          {
            school: { slug: 'east' },
            course: { id: 'target', short_code: '1000000001' },
            teachers: [],
          },
        ]
      if (o.url.endsWith('/teacher-notes')) {
        if (o.method !== 'GET') writes.push(o.method)
        return [
          200,
          {
            items: [],
            can_edit: editable,
            editable_teacher_id: editable ? 'instructor' : undefined,
          },
        ]
      }
      if (o.url.endsWith('/visit')) return [200, {}]
      if (o.url.includes('/reviews')) return [200, { items: [] }]
      return [200, []]
    },
    '1000000001',
  )
  await page.perform('note')
  await page.perform('deleteNote')
  expect(writes).toEqual([])
  editable = true
  await page.perform('load')
  change('assessment', 'Presentation')
  await page.perform('note')
  await page.perform('deleteNote')
  expect(writes).toEqual(['PUT', 'DELETE'])
  page.onUnload()
})

it('uses the school review list for text queries when search is disabled', async () => {
  const reads: string[] = []
  const { page, change } = await mount(
    () => import('../pages/catalog'),
    (o) => {
      reads.push(new URL(o.url).pathname)
      return [200, { items: [] }]
    },
    '',
    { query: { tab: 'review' } },
  )
  const { session } = await import('./session')
  session.capabilities = ['reviews']
  change('q', 'Physics')
  await page.perform('load')
  expect(reads.at(-1)).toBe('/api/v1/schools/east/reviews')
  session.capabilities.push('search')
  change('q', 'Physics')
  await page.perform('load')
  expect(reads.at(-1)).toBe('/api/v1/search')
  page.onUnload()
})

it.each(['session', 'school', 'access', 'denied', 'forbidden', 'background'] as const)(
  'keeps a hidden tab alive only until %s',
  async (reason) => {
    const { page, state, change } = await mount(
      () => import('../pages/catalog'),
      () => [
        200,
        {
          items: [{ id: 'c', name: 'Physics', short_code: '1000000001' }],
          facets: { departments: [] },
        },
      ],
      'member',
    )
    change('q', 'Physics')
    const { clearViews } = await import('./session')
    const before = state.model
    page.onHide()
    expect(state.model).toBe(before)
    expect(state.form).toMatchObject({ q: 'Physics' })
    page.onShow()
    await vi.waitFor(() =>
      expect(state.model).toMatchObject({ items: [expect.objectContaining({ name: 'Physics' })] }),
    )
    expect(state.form).toMatchObject({ q: 'Physics' })
    page.onHide()
    clearViews(reason)
    expect(state.model).toEqual({})
    expect(state.form).toEqual({})
    page.onUnload()
  },
)
it.each(['discover', 'catalog', 'feed', 'me'])(
  'renders %s as a guest without protected requests',
  async (name) => {
    const requests: string[] = []
    const { page, state } = await mount(
      () => import('../pages/' + name + '.ts'),
      (o) => {
        requests.push(o.url)
        return [200, {}]
      },
    )
    expect(state.guest).toBe(true)
    expect(requests).toEqual([])
    expect(wx.navigateTo).not.toHaveBeenCalled()
    page.onUnload()
  },
)
it('distinguishes inactive capabilities, closing accounts and guest creation shortcuts', async () => {
  const { page } = await mount(
    () => import('../pages/me'),
    () => [200, {}],
  )
  const { session, selectSchool } = await import('./session')
  const { creationActions } = await import('./routes')
  expect(creationActions()).toHaveLength(3)
  session.capabilities = []
  expect(creationActions()).toHaveLength(0)
  session.principal = {
    id: 'a',
    username: 'a',
    display_name: 'A',
    closure_effective_at: '2030-01-01',
    consent_required: false,
    is_super_admin: false,
    grants: [],
    permissions: [],
  }
  session.capabilities = ['catalog', 'reviews', 'community', 'resources']
  expect(creationActions()).toHaveLength(0)
  session.access = 'current'
  const epoch = session.sessionEpoch
  selectSchool('west')
  expect(session.sessionEpoch).toBe(epoch)
  expect(session.access).toBe('current')
  page.onUnload()
})

it('keeps a protected short code through login, consent and first school choice, once', async () => {
  const { page } = await mount(
    () => import('../pages/me'),
    () => [200, { count: 1 }],
  )
  const { session, selectSchool } = await import('./session')
  const { go, restoreIntent } = await import('./routes')
  const { pendingIntent, rememberIntent, cancelIntent, takeTab } = await import('./intent')
  const { finishAuthentication } = await import('./boot')
  session.school = ''
  go('editor', {
    mode: 'pick',
    password: 'secret',
    url: 'https://example.org',
    access_token: 'secret',
    target: 'preview',
  })
  expect(wx.navigateTo).toHaveBeenCalledWith({ url: '/pages/auth?school=' })
  page.onHide() // The auth page now owns the visible stack.
  const first = pendingIntent()!
  expect(first.params).toEqual({ mode: 'pick' })
  session.principal = {
    id: 'x',
    username: 'x',
    display_name: 'x',
    is_super_admin: false,
    grants: [],
    permissions: [],
    consent_required: true,
    closure_effective_at: null,
  }
  await finishAuthentication()
  expect(wx.reLaunch).toHaveBeenCalledWith({ url: '/pages/consent?school=' })
  session.principal.consent_required = false
  await finishAuthentication()
  expect(wx.switchTab).toHaveBeenCalledWith({ url: '/pages/discover' })
  expect(pendingIntent()).toBe(first)
  selectSchool('east')
  restoreIntent(first.attempt)
  expect(wx.reLaunch).toHaveBeenLastCalledWith({
    url: '/subpackages/catalog/editor?mode=pick&school=east',
  })
  expect(pendingIntent()).toBeUndefined()
  restoreIntent(first.attempt)
  expect(wx.reLaunch).toHaveBeenCalledTimes(2)
  go('feed', { section: 'posts', mine: '1' })
  expect(takeTab('feed')).toEqual({ section: 'posts', mine: '1' })
  expect(takeTab('feed')).toBeUndefined()
  rememberIntent('quick', { target: 'private' }, 'east')
  expect(pendingIntent()).toBeUndefined()
  rememberIntent('subject', { code: '1000000001', kind: 'course', mode: 'secret' }, 'east')
  expect(pendingIntent()?.params).toEqual({ kind: 'course', code: '1000000001' })
  selectSchool('west')
  expect(pendingIntent()).toBeUndefined()
  rememberIntent('post', { code: '1000000002' }, 'west')
  cancelIntent()
  expect(pendingIntent()).toBeUndefined()
  page.onUnload()
})

it('discards a cancelled login response without installing tokens or restoring old navigation', async () => {
  const { page } = await mount(
    () => import('../pages/me'),
    () => [200, {}],
  )
  const { session } = await import('./session')
  const { go } = await import('./routes')
  const { pendingIntent, cancelIntent } = await import('./intent')
  const { login } = await import('./http')
  go('subject', { code: '1234567890', kind: 'course' })
  const result = login(async () => ({
    data: {
      access_token: 'unused',
      refresh_token: 'unused',
      expires_in: 1,
      refresh_expires_in: 1,
      token_type: 'Bearer',
    },
  }))
  cancelIntent()
  await result
  expect(pendingIntent()).toBeUndefined()
  expect(session.refresh).toBe('')
  expect(session.principal).toBeUndefined()
  expect(wx.reLaunch).not.toHaveBeenCalled()
  page.onUnload()
})

it.each([
  ['east', 'west', 2, 'east', 0],
  ['invalid', 'west', 2, 'west', 1],
  ['', 'inactive', 2, '', 1],
  ['', 'inactive', 1, 'east', 1],
] as const)(
  'selects a school from local %s and preferred %s with %i active schools',
  async (stored, preferred, count, chosen, reads) => {
    const requests: string[] = []
    const { page } = await mount(
      () => import('../pages/me'),
      (o) => {
        requests.push(o.url)
        if (new URL(o.url).pathname.endsWith('/favorites/items')) return [200, { items: [] }]
        return [200, { preferred_school: preferred }]
      },
      'member',
    )
    page.onUnload()
    const { session } = await import('./session')
    const { chooseInitialSchool } = await import('./boot')
    session.schools = ['east', 'west']
      .slice(0, count)
      .map((slug) => ({ slug, name: slug, status: 'active' })) as typeof session.schools
    session.school = stored
    await chooseInitialSchool()
    expect(session.school).toBe(chosen)
    expect(requests.filter((url) => url.endsWith('/profile/me'))).toHaveLength(reads)
  },
)

it('shares one unread source across tabs and clears its count synchronously on denial', async () => {
  const reads: string[] = []
  const { page, state } = await mount(
    () => import('../pages/me'),
    (o) => {
      reads.push(o.url)
      return [200, { count: 103 }]
    },
  )
  const { session, clearViews, clearSession } = await import('./session')
  const { refreshUnread } = await import('./http')
  await refreshUnread()
  session.principal = {
    id: 'u',
    username: 'u',
    display_name: 'U',
    closure_effective_at: null,
    consent_required: false,
    is_super_admin: false,
    grants: [],
    permissions: [],
  }
  session.capabilities = []
  await refreshUnread()
  expect(reads).toEqual([])
  session.capabilities = ['notifications']
  await refreshUnread()
  expect(state).toMatchObject({ unread: 103, unreadKnown: true })
  expect(session.unreadCount).toBe(103)
  expect(reads).toHaveLength(1)
  page.onHide()
  clearViews('forbidden')
  expect(state).toMatchObject({ unreadKnown: false, unreadLabel: '' })
  const response = refreshUnread()
  clearViews('background')
  await response
  expect(session.unreadStatus).toBe('unknown')
  await refreshUnread()
  clearSession(true)
  expect(session.unreadStatus).toBe('unknown')
  expect(state).toMatchObject({ unreadKnown: false, unreadLabel: '' })
  page.onUnload()
})

it('marks an unavailable notification read on open, then refreshes on deletion and read-all', async () => {
  const reads: string[] = []
  const { page } = await mount(
    () => import('../subpackages/account/notifications'),
    (o) => {
      const path = new URL(o.url).pathname
      reads.push(o.method + ' ' + path)
      if (path.endsWith('/unread-count')) return [200, { count: 2, by_box: { system: 2 } }]
      if (path.endsWith('/preferences'))
        return [200, { revision: 2, like_enabled: true, reply_enabled: true }]
      if (path.endsWith('/notifications'))
        return [200, { items: [{ id: 'note', target_status: 'unavailable', read_at: null }] }]
      return [204]
    },
    'member',
  )
  await page.perform('open', { id: 'note' })
  expect(reads).toContain('POST /api/v1/notifications/note/read')
  expect(wx.navigateTo).not.toHaveBeenCalled()
  await page.perform('remove', { id: 'note' })
  await page.perform('all')
  expect(reads.filter((r) => r.endsWith('/unread-count'))).toHaveLength(4)
  page.onUnload()
})

it('keeps completed lessons, distinguishes unavailable schedules and uses the server time zone', async () => {
  const lesson = {
    course_id: 'c',
    course_name: 'Example',
    course_short_code: '1234567890',
    starts_at: '2026-12-22T02:00:00Z',
    ends_at: '2026-12-22T03:00:00Z',
    teachers: [],
    location: '302',
    start_period: 1,
    end_period: 2,
  }
  const day = {
    state: 'empty' as const,
    reason: '',
    date: null,
    items: [],
    today_date: '2026-12-22',
    tomorrow_date: '2026-12-23',
    today_items: [lesson],
    tomorrow_items: [],
    time_zone: 'Asia/Shanghai',
  }
  const { page, state } = await mount(
    () => import('../pages/discover'),
    (o) => (o.url.includes('next-class-day') ? [200, day] : [200, { items: [] }]),
    'member',
  )
  const { classDays, courseTone } = await import('../pages/discover')
  const tones = new Set(Array.from({ length: 10 }, (_, i) => courseTone('123456789' + i)))
  expect(tones).toEqual(new Set([1, 2, 3, 4, 5, 6, 7, 8]))
  const live = classDays({ ...day, today_items: [{ ...lesson, course_short_code: '1234567891' }, lesson] },
    Date.parse('2026-12-22T02:15:00Z'))
  expect(live[0].items[1]).toMatchObject({ tone: courseTone(lesson.course_short_code), ongoing: true })
  const days = classDays(day, Date.parse('2026-12-22T04:00:00Z'))
  expect(days[0].items[0]).toMatchObject({
    clock: '10:00',
    finished: true,
    course_short_code: '1234567890',
  })
  expect(state.model).toMatchObject({ state: 'empty', day: 0 })
  expect(classDays({ ...day, state: 'unavailable', time_zone: '' })).toEqual([])
  expect(classDays({ ...day, time_zone: '', today_items: [] })).toEqual([])
  expect(
    classDays({ ...day, state: 'available', date: '2026-12-28', items: [lesson] }),
  ).toHaveLength(3)
  page.onUnload()
})

it('does not turn group-only grants into a workbench and wipes a loaded waiting count on revocation', async () => {
  let summaries = 0
  const { page, state } = await mount(
    () => import('../pages/me'),
    (o) => {
      if (o.url.includes('/moderation/summary')) {
        summaries++
        return [200, { waiting: 8 }]
      }
      return [200, { items: [] }]
    },
    'member',
  )
  const { session, clearViews } = await import('./session')
  const grant = {
    permission: 'moderation.decide',
    school: 'east',
    campus: '*',
    module: 'groups',
    group_id: 'specific',
  }
  session.principal!.grants = [grant]
  await page.perform('load')
  expect(summaries).toBe(0)
  expect(state.model).toMatchObject({ workbench: false })
  session.principal!.grants = [{ ...grant, group_id: '*' }]
  await page.perform('load')
  expect(summaries).toBe(1)
  expect(state.model).toMatchObject({ workbench: true, waiting: expect.any(String) })
  page.onHide()
  session.principal!.grants = []
  clearViews('access')
  expect(state.model).toEqual({})
  page.onUnload()
})

it('uses the physical right capsule inset in both directions and measures it after resize', async () => {
  const register = vi.fn()
  vi.stubGlobal('Component', register)
  vi.stubGlobal('getCurrentPages', () => [])
  let windowWidth = 375
  vi.stubGlobal('wx', {
    getWindowInfo: () => ({ windowWidth, statusBarHeight: 24 }),
    getMenuButtonBoundingClientRect: () => ({ left: 281, top: 30, height: 32 }),
  })
  await import('../components/sh-navbar/index')
  const { lifetimes, methods, pageLifetimes } = register.mock.calls[0][0]
  const setData = vi.fn()
  const nav = { ...methods, setData, triggerEvent: vi.fn(), data: { dir: 'ltr' } }
  lifetimes.attached.call(nav)
  expect(setData).toHaveBeenCalledWith({ height: 44, top: 24, rightReserve: 106 })
  expect(nav.triggerEvent).toHaveBeenCalledWith('measure', { height: 68 })
  nav.data.dir = 'rtl'
  windowWidth = 430
  pageLifetimes.resize.call(nav)
  expect(setData).toHaveBeenLastCalledWith({ height: 44, top: 24, rightReserve: 161 })
})

it('shows four real tabs plus one independent create action and sends re-taps to the current root', async () => {
  const register = vi.fn()
  vi.stubGlobal('Component', register)
  const { bindTabHost, releaseTabHost } = await import('./tab-host')
  const current = { setData: vi.fn(), compose: vi.fn(), retap: vi.fn(), chooseSchool: vi.fn() }
  bindTabHost(current, 'me')
  vi.stubGlobal('wx', { switchTab: vi.fn() })
  const { session } = await import('./session')
  session.capabilities = ['catalog', 'community', 'reviews', 'resources', 'notifications']
  await import('../custom-tab-bar/index')
  const { methods, lifetimes } = register.mock.calls[0][0]
  const setData = vi.fn()
  const bar = { ...methods, setData }
  lifetimes.attached.call(bar)
  expect(setData).toHaveBeenNthCalledWith(1, { current: 'me', hidden: false })
  const values = () => setData.mock.lastCall![0].items.map((i: { value: string }) => i.value)
  expect(values()).toEqual(['discover', 'catalog', 'create', 'feed', 'me'])
  for (const route of ['create', 'me'])
    methods.select.call(bar, { currentTarget: { dataset: { route } } })
  expect(current.retap).toHaveBeenCalledOnce()
  expect(current.compose).toHaveBeenCalledOnce()
  expect(wx.switchTab).not.toHaveBeenCalled()
  session.principal = {
    id: 'a',
    username: 'a',
    display_name: 'A',
    closure_effective_at: '2030-01-01',
    consent_required: false,
    is_super_admin: false,
    grants: [],
    permissions: [],
  }
  bar.sync()
  expect(values()).toEqual(['discover', 'catalog', 'feed', 'me'])
  session.capabilities = ['groups']
  bar.sync()
  expect(values()).toEqual(['discover', 'feed', 'me'])
  lifetimes.detached.call(bar)
  releaseTabHost(current)
})

it('keeps the school preference write separate and sends the latest profile revision', async () => {
  const writes: object[] = []
  const { page, state } = await mount(
    () => import('../pages/me'),
    (o) => {
      if (o.data) writes.push(JSON.parse(new TextDecoder().decode(o.data)))
      return [200, { profile_revision: 42, items: [] }]
    },
    'member',
  )
  const register = vi.fn()
  vi.stubGlobal('Component', register)
  await import('../components/sh-school-sheet/index')
  const { session } = await import('./session')
  session.school = 'west'
  page.chooseSchool()
  const id = state.panelId
  expect(id).toBeGreaterThan(0)
  const { data, methods, observers } = register.mock.calls[0][0]
  const sheetData = { ...data, visible: true, panelId: id }
  const sheet = {
    ...methods,
    data: sheetData,
    triggerEvent: vi.fn(),
    setData: (patch: object) => Object.assign(sheetData, patch),
  }
  observers['visible, panelId'].call(sheet, true, id)
  sheet.choose({ currentTarget: { dataset: { school: 'east' } } })
  expect(sheet.triggerEvent).toHaveBeenCalledWith('select', { school: 'east', id })
  expect(writes).toHaveLength(0)
  await sheet.save()
  expect(writes).toEqual([{ preferred_school: 'west', expected_revision: 42 }])
  page.onUnload()
})

it.each(['saved', 'new', 'signedOut'] as const)(
  'favorites preserve an existing folder and recheck the session before writing (%s)',
  async (scenario) => {
    const id = '01944000-0000-7000-8000-000000000001'
    const writes: string[] = []
    const { session } = await import('./session')
    const { page } = await mount(
      async () => {
        const { screen, favorite } = await import('./page')
        Page(screen('subject', (v) => ({
          load() {},
          save: () => favorite(v, 'course', id),
        })))
      },
      (o) => {
        const url = new URL(o.url)
        if (url.pathname.endsWith('/favorites/items')) {
          expect(url.searchParams.get('kind')).toBe('course')
          expect(url.searchParams.get('target_ids')).toBe(id)
          if (scenario === 'signedOut') session.sessionEpoch++
          return [200, { items: scenario === 'saved'
            ? [{ target_id: id, target_kind: 'course', folder_id: 'custom' }]
            : [] }]
        }
        writes.push(url.pathname)
        return [200, {}]
      },
      '1234567890',
    )
    await page.perform('save')
    expect(writes).toEqual(scenario === 'new' ? ['/api/v1/favorites/targets/set'] : [])
    if (scenario === 'saved') {
      expect(wx.navigateTo).toHaveBeenCalledWith(expect.objectContaining({
        url: expect.stringContaining('target_id=' + id),
      }))
    } else expect(wx.navigateTo).not.toHaveBeenCalled()
    page.onUnload()
  },
)

it('E06-002 E06-004 keeps the protected destination on mandatory consent and rebuilds on access changes', async () => {
  const { rememberIntent, pendingIntent } = await import('./intent')
  const { session, clearViews } = await import('./session')
  rememberIntent('schedule', {}, 'east')
  const { page, state } = await mount(() => import('../pages/consent'), () =>
    [200, { accepted: false, documents: [{ title: 'Terms', document_key: 'terms', version: '1' }] }],
  '', { consent: true, query: {} })
  expect(state.consentRequired).toBe(true)
  clearViews('access')
  await vi.waitFor(() => expect(state).toMatchObject({ active: true, ready: true, consentRequired: true }))
  expect(pendingIntent()?.route).toBe('schedule')
  session.schools = [{ slug: 'east', name: 'East', status: 'active', my_schedule_enabled: true } as typeof session.schools[number]]
  session.principal!.consent_required = false
  clearViews('access')
  await vi.waitFor(() => expect(wx.reLaunch).toHaveBeenCalledWith({ url: expect.stringContaining('/schedule?') }))
  expect(pendingIntent()).toBeUndefined()
  page.onUnload()
})
it('E07-032 returns from the public profile with unsaved inputs and clears on revocation', async () => {
  const { page, state, change } = await mount(() => import('../subpackages/account/profile'), () => [200, {
    username: 'member', display_name: 'Member', bio: 'Old', profile_revision: 1, avatar_url: '',
    preferred_school: '', group_card_consent: {}, privacy_settings: {},
  }], '', { query: {} })
  change('bio', 'Unsent')
  const opened = page.link({ currentTarget: { dataset: { route: 'publicProfile', username: 'member' } } } as unknown as Parameters<typeof page.link>[0])
  page.onHide()
  await opened
  page.onShow()
  expect(state.form).toMatchObject({ bio: 'Unsent' })
  const { clearViews } = await import('./session')
  clearViews('forbidden')
  expect(state.form).toEqual({})
  page.onUnload()
})
