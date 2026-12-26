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
  if (code || options.query) {
    session.principal = {
      id: 'member', username: 'test', display_name: 'test', permissions: [], grants: [],
      closure_effective_at: null, consent_required: options.consent ?? false, is_super_admin: false,
    }
  }
  const state: Record<string, unknown> = {}
  const page = Object.assign(register.mock.calls[0][0], {
    query: {},
    busy: false,
    createSelectorQuery() {
      return {
        select() { return this },
        boundingClientRect() { return this },
        exec(callback: (nodes: object[]) => void) {
          callback([{ height: 300, bottom: 400 }, { height: 200, bottom: options.bottom?.() ?? 300 }])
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
    (o) => o.url.endsWith('/capabilities') ? [200, { enabled: ['auth.local'] }] : [status, {}],
  )
  const { t } = await import('./i18n')
  change('username', 'member')
  for (const [code, error] of [
    [429, 'rate_limited'], [403, 'forbidden'], [422, 'invalid'],
    [401, 'unauthorized'], [0, 'network'], [204, 'unauthorized'],
  ] as const) {
    status = code
    const attempt = page.perform('local')
    expect(state).toMatchObject({ active: true, busy: true, form: { username: 'member' } })
    await attempt
    expect(state).toMatchObject({
      active: true, busy: false, error: t('error.' + error),
      model: { local: true }, form: { username: 'member' },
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
      return [200, {
        short_code: 'review', target_kind: 'course', revision: 1, body: 'ok', term_id: 'term',
        ratings: { quality: 4, difficulty: 4, grading: 4, workload: 4, recommendation: 4 },
      }]
    },
    '', { query: { review: 'review-id' } },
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
      if (o.url.includes('/composer')) return [200, { terms: [], teachers: [], term_teacher_ids: {} }]
      if (o.data) submitted = JSON.parse(new TextDecoder().decode(o.data))
      return [200, {}]
    },
    '', { query: { school: 'east', kind: 'teacher', id: 'supervisor' } },
  )
  expect(state.model).toMatchObject({ isCourse: false })
  change('body', 'Mentoring')
  await page.perform('publish')
  expect(submitted).toEqual({
    kind: 'mentor', target_kind: 'teacher', target_id: 'supervisor',
    body: 'Mentoring', title: '', signed: false,
  })
  page.onUnload()
})

it('replaces loaded post images on retry', async () => {
  let submitted
  const { page, state } = await mount(
    () => import('../subpackages/community/publish'),
    (o) => {
      if (o.url.endsWith('/meta')) return [200, {}]
      if (o.data) submitted = JSON.parse(new TextDecoder().decode(o.data))
      return [200, {
        body: 'ok', channel: 'campus', revision: 1,
        images: [{ media_asset_id: 'asset', mime_type: 'image/png' }],
      }]
    },
    'post',
  )
  await page.perform('load')
  expect(state.model).toMatchObject({ images: ['image/png'] })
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
    session.school = 'east'
    session.principal = {
      id: 'member', username: 'test', display_name: 'test', permissions: [], grants: [],
      closure_effective_at: null, consent_required: false, is_super_admin: false,
    }
    const state: Record<string, unknown> = {}
    const page = Object.assign(register.mock.calls[0][0], {
      query: {},
      busy: false,
      setData(data: Record<string, unknown>) {
        Object.assign(state, data)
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

it('L2: clears revealed teacher homepage contacts and temporary portrait path on 403 and background', async () => {
  for (const reason of ['forbidden', 'background'] as const) {
    const unlink = vi.fn()
    const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
    vi.stubGlobal('Page', register)
    vi.stubGlobal('getCurrentPages', () => [{}, {}])
    vi.stubGlobal('wx', {
      reLaunch: vi.fn(),
      navigateBack: vi.fn(),
      removeStorageSync: vi.fn(),
      getFileSystemManager: () => ({ unlink }),
      downloadFile(o: { success: (res: { tempFilePath: string; statusCode: number }) => void }) {
        queueMicrotask(() => o.success({ tempFilePath: '/tmp/portrait.png', statusCode: 200 }))
        return { abort: vi.fn() }
      },
      request(o: WechatRequestOptions) {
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
              body_media: [],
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
    session.school = 'east'
    session.access = 'tok'
    session.principal = {
      id: 'member', username: 'test', display_name: 'test', permissions: [], grants: [],
      closure_effective_at: null, consent_required: false, is_super_admin: false,
    }
    const state: Record<string, unknown> = {}
    const page = Object.assign(register.mock.calls[0][0], {
      query: {},
      busy: false,
      setData(data: Record<string, unknown>) {
        Object.assign(state, data)
      },
    })
    page.onLoad({ kind: 'teacher', code: '1000000001', school: 'east' })
    page.onShow()
    await vi.waitFor(() =>
      expect(state.model).toMatchObject({ homepagePhoto: '/tmp/portrait.png', revealContacts: false }),
    )
    await page.perform('toggleContacts')
    expect(state.model).toMatchObject({
      homepagePhoto: '/tmp/portrait.png',
      revealContacts: true,
      homepage: { contacts_revealed: true },
    })

    clearViews(reason)
    expect(unlink).toHaveBeenCalledWith({ filePath: '/tmp/portrait.png' })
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
  title: 'Review guide', slug: 'review-faq', locale: 'zh-CN', html: '<p>Read this</p>',
  requires_reading: true, status: 'published', effective_date: '2026-12-01',
  version: 'v1', digest: 'a'.repeat(64),
}

it('requires a measured bottom AND the server deadline, resyncs 422 and resets on 409', async () => {
  vi.useFakeTimers()
  let bottom = 900, starts = 0, reads = 0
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
        return [200, {
          ...doc, available_at: new Date(Date.now() + (starts === 2 ? 3000 : 20000)).toISOString(),
        }]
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
    '', { query: { slug: guide.slug }, bottom: () => bottom },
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
    locale: 'zh-CN', version: 'v2', digest: doc.digest, scrolled_to_end: true,
  })
  expect(wx.navigateBack).toHaveBeenCalledOnce()
  page.onUnload()
})

it('allows short reading and normal documents during consent, cleans timers on exit', async () => {
  vi.useFakeTimers()
  const { page, state } = await mount(
    () => import('../subpackages/account/legalReading'),
    (o) => o.url.endsWith('/start')
      ? [200, { ...guide, available_at: new Date(Date.now() + 20000).toISOString() }]
      : [200, guide],
    '', { query: { slug: guide.slug }, consent: true },
  )
  expect(state.flags).toMatchObject({ scrolled: true, ready: false })
  vi.advanceTimersByTime(20000)
  expect(state.flags).toMatchObject({ ready: true })
  await page.perform('load')
  page.onUnload()
  expect(vi.getTimerCount()).toBe(0)
  const { go } = await import('./routes')
  go('legalReading', { slug: 'terms' })
  expect(wx.navigateTo).toHaveBeenCalledWith({ url: '/subpackages/account/legalReading?slug=terms&school=' })
  go('profile')
  expect(wx.reLaunch).toHaveBeenCalledWith({ url: '/pages/consent?school=' })
})

it('opens an ordinary terms document without starting a mandatory reading attempt', async () => {
  const { page, state } = await mount(
    () => import('../subpackages/account/legalReading'),
    (o) => {
      expect(o.url).toContain('/legal/documents/terms')
      return [200, { ...guide, slug: 'terms', requires_reading: false }]
    },
    '', { query: { slug: 'terms' }, consent: true },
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
      if (o.url.includes('/composer')) return [200, { terms: [], teachers: [], term_teacher_ids: {} }]
      if (o.url.endsWith('/session')) return [200, {
        id: 'member', username: 'test', display_name: 'test', permissions: [], grants: [],
        closure_effective_at: null, consent_required: false, is_super_admin: false,
      }]
      return [403, { code: 'reading_required' }, { 'X-Reading-Slug': 'new-guide' }]
    },
    '', { query: { school: 'east', kind: 'course', id: 'one' } },
  )
  change('body', 'Unsent review')
  change('term', 'term')
  for (const key of ['quality', 'difficulty', 'grading', 'workload', 'recommendation']) change(key, '4')
  await page.perform('publish')
  expect(wx.navigateTo).toHaveBeenCalledWith({ url: '/subpackages/account/legalReading?slug=new-guide&school=east' })
  page.onHide()
  page.onShow()
  expect(state.form).toMatchObject({ body: 'Unsent review' })
  page.onUnload()
})

it('uses each profile receipt revision and refreshes without repeating a conflicted write', async () => {
  const revisions: number[] = []
  const profile = {
    username: 'test', display_name: 'Name', avatar_url: '', bio: 'Initial',
    preferred_school: '', profile_revision: 1, group_card_consent: {}, privacy_settings: {},
  }
  const { page, state } = await mount(
    () => import('../subpackages/account/profile'),
    (o) => {
      if (o.url.endsWith('/session')) return [200, { id: 'member', grants: [], is_super_admin: false }]
      if (!o.data) return [200, profile]
      revisions.push(JSON.parse(new TextDecoder().decode(o.data)).expected_revision)
      if (revisions.length === 2) {
        profile.profile_revision = 5
        profile.bio = 'Remote edit'
        return [409, { code: 'conflict' }]
      }
      return [200, { ...profile, profile_revision: 2 }]
    },
    '', { query: {} },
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
      return [200, {
        version, accepted: false,
        documents: [{ document_key: 'terms', title: 'Terms', version, accepted: false }],
      }]
    },
    '', { query: {}, consent: true },
  )
  change('agree', true)
  await page.perform('agree')
  const { t } = await import('./i18n')
  expect(state.error).toBe(t('error.conflict'))
  expect(state.model).toMatchObject({ version: t('consent.version', { version: 'v2' }) })
  expect(state.flags).toMatchObject({ agree: false })
  await page.perform('agree')
  expect(submissions).toEqual([{ documents: [{ document_key: 'terms', version: 'v1' }] }])
  page.onUnload()
})

it('expands folded reviews and replies independently and collapses them again', async () => {
  const { page, state } = await mount(
    () => import('../subpackages/catalog/review'),
    (o) => o.url.includes('/replies')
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
        { id: 'owned', mine: true, state: 'withdrawn', kind: 'mentor', short_code: '1000000001' },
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

it.each(['spam', 'resolved'])('blocks replies and file selection on a %s ticket', async (status) => {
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
})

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
      if (o.url.includes('/reviews?')) return [200, { items: [] }]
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
