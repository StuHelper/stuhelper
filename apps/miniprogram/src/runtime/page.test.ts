import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { screen } from './page'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

async function mount(
  load: () => Promise<unknown>,
  respond: (request: WechatRequestOptions) => [number, object?],
  code = '',
) {
  const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  vi.stubGlobal('wx', {
    reLaunch: vi.fn(),
    navigateBack: vi.fn(),
    removeStorageSync: vi.fn(),
    request(o: WechatRequestOptions) {
      const [statusCode, body] = respond(o)
      queueMicrotask(() => {
        if (!statusCode) return o.fail({ errMsg: 'offline' })
        o.success({
          statusCode,
          header: { 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(JSON.stringify(body)).buffer,
        })
      })
      return { abort: vi.fn() }
    },
  })
  await load()
  const { session } = await import('./session')
  if (code) {
    session.principal = {
      id: 'member', username: 'test', display_name: 'test', permissions: [], grants: [],
      closure_effective_at: null, consent_required: false, is_super_admin: false,
    }
  }
  const state: Record<string, unknown> = {}
  const page = Object.assign(register.mock.calls[0][0], {
    query: {},
    busy: false,
    setData(data: Record<string, unknown>) {
      Object.assign(state, data)
    },
  })
  page.onLoad({ code })
  page.onShow()
  await vi.waitFor(() => expect(state).toMatchObject({ active: true, busy: false, error: '' }))
  function change(field: string, value: string | null) {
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

it('submits an empty assessment when a review radio is unchecked', async () => {
  let submitted
  const { page, state, change } = await mount(
    () => import('../subpackages/catalog/editor'),
    (o) => {
      if (o.data) submitted = JSON.parse(new TextDecoder().decode(o.data))
      return [200, {
        short_code: 'review', revision: 1, body: 'ok', term_id: 'term', assessment_method: 'mixed',
        ratings: { quality: 4, difficulty: 4, grading: 4, workload: 4, recommendation: 4 },
      }]
    },
    'review',
  )
  change('assessment', null)
  expect(state.form).toMatchObject({ assessment: '' })
  await page.perform('publish')
  expect(submitted).toMatchObject({ assessment_method: '' })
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
