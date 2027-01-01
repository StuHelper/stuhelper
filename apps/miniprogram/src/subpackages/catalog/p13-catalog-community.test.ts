import { readFileSync } from 'node:fs'
import { afterEach, expect, it, vi } from 'vitest'
import { formatDateOnly, formatInstant, formatIsoWeekday } from '@stuhelper/client-core'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { screen } from '../../runtime/page'
import type { Schema } from '../../runtime/session'

const pages = {
  catalog: () => import('../../pages/catalog'),
  feed: () => import('../../pages/feed'),
  schedule: () => import('./schedule'),
  subject: () => import('./subject'),
  compare: () => import('./compare'),
  recent: () => import('./recent'),
  drafts: () => import('./drafts'),
  editor: () => import('./editor'),
  review: () => import('./review'),
  post: () => import('../community/post'),
}
type PageName = keyof typeof pages
const wxml = (name: PageName) => {
  const path =
    name === 'catalog' || name === 'feed'
      ? '../../pages/'
      : name === 'post'
        ? '../community/'
        : './'
  return readFileSync(new URL(path + name + '.wxml', import.meta.url), 'utf8')
}
const member: Schema['Principal'] = {
  id: 'member',
  username: 'test',
  display_name: 'Member',
  grants: [],
  permissions: [],
  closure_effective_at: null,
  consent_required: false,
  is_super_admin: false,
}
type Request = { url: URL; method: string; body?: unknown }

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

// Exercise screen, the generated client, and its real denial/abort path at the WeChat bridge.
async function mount(
  name: PageName,
  respond: (request: Request) => [number, unknown],
  query: Record<string, string> = {},
) {
  const requests: Request[] = []
  const register = vi.fn<(page: ReturnType<typeof screen>) => void>()
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  vi.stubGlobal('wx', {
    showToast: vi.fn(),
    navigateBack: vi.fn(),
    pageScrollTo: vi.fn(),
    request(o: WechatRequestOptions) {
      const request = {
        url: new URL(o.url),
        method: o.header['X-HTTP-Method-Override'] || o.method,
        body: o.data && JSON.parse(new TextDecoder().decode(o.data)),
      }
      requests.push(request)
      const [statusCode, data] = request.url.pathname.endsWith('/auth/session')
        ? ([200, member] as const)
        : respond(request)
      queueMicrotask(() =>
        o.success({
          statusCode,
          header: { 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(JSON.stringify(data)).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })
  const { session } = await import('../../runtime/session')
  const { ui, t } = await import('../../runtime/i18n')
  // Isolate interpolation from the separate dictionary handoff.
  ui.msg = {
    ...ui.msg,
    'academic.draft.context': '{school} / {target}',
    'academic.draft.targetUnavailable': 'Unavailable',
    'community.replyPlaceholder': 'Comment',
  }
  Object.assign(session, {
    school: 'east',
    principal: member,
    schools: [
      { slug: 'west', name: 'West', my_schedule_enabled: true },
      { slug: 'east', name: 'East', my_schedule_enabled: true },
    ],
    capabilities: ['catalog', 'community', 'reviews', 'resources', 'groups'],
  })
  await pages[name]()
  const entry = register.mock.calls[0][0]
  const state: Record<string, unknown> = { ...entry.data }
  const page = Object.assign(entry, {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, done?: () => void) {
      Object.assign(state, patch)
      done?.()
    },
  })
  page.onLoad(query)
  page.onShow()
  const settled = () =>
    vi.waitFor(
      () => {
        expect(state.loadState).toMatch(/^(ready|error)$/)
        expect(state.busy).toBe(false)
      },
      { interval: 5 },
    )
  await settled()
  return { page, state, t, requests, settled, model: () => state.model as Record<string, unknown> }
}

it('keeps ISO weekday values, school-local times and enrollment keys through term changes', async () => {
  const lesson = {
    course_id: 'c',
    starts_at: '2026-12-27T00:30:00Z',
    ends_at: '2026-12-27T01:30:00Z',
  }
  const next = {
    state: 'available',
    date: '2026-12-26',
    time_zone: 'America/New_York',
    items: [lesson],
  }
  const { page, model, state, t, requests } = await mount('schedule', ({ url }) => {
    if (url.pathname.endsWith('/terms'))
      return [
        200,
        [
          { id: 'a', name: 'A' },
          { id: 'b', name: 'B' },
        ],
      ]
    if (url.pathname.endsWith('/next-class-day')) return [200, next]
    const term = url.searchParams.get('term_id')
    return [
      200,
      {
        items: [1, 7].map((weekday) => ({
          enrollment: { id: term + '-' + weekday },
          meetings: [{ weekday }],
        })),
      },
    ]
  })
  expect(model().dayOptions).toEqual(
    Array.from({ length: 8 }, (_, day) => ({
      value: String(day),
      label: day ? formatIsoWeekday(day, 'zh-CN') : t('schedule.allDays'),
    })),
  )
  expect(model().next).toMatchObject({
    date: formatDateOnly(next.date, 'zh-CN'),
    items: [
      { start: formatInstant(lesson.starts_at, 'zh-CN', next.time_zone, { timeStyle: 'short' }) },
    ],
  })
  expect(model().items).toMatchObject([{ id: 'a-1' }, { id: 'a-7' }])
  await page.perform('pickDay', { value: '1' })
  expect(model().items).toMatchObject([{ id: 'a-1' }])
  await page.perform('pickDay', { value: '7' })
  expect(model().items).toMatchObject([{ id: 'a-7' }])
  await page.perform('toggleTerms')
  expect(model().choosingTerm).toBe(true)
  await page.perform('pickTerm', { value: 'b' })
  expect(model().choosingTerm).toBe(false)
  expect(model().items).toMatchObject([{ id: 'b-7' }])
  await page.perform('pickDay', { value: '0' })
  expect(model().items).toMatchObject([{ id: 'b-1' }, { id: 'b-7' }])
  expect(state.form).toMatchObject({ term: 'b', day: '0' })
  expect(requests.filter(({ url }) => url.pathname.endsWith('/schedule'))).toHaveLength(2)
  const template = wxml('schedule')
  expect(template).toMatch(/<view [^>]*data-action="pickTerm"/)
  expect(template).not.toContain('<picker')
  expect(template).toMatch(/<scroll-view [^>]*scroll-x/)
  expect(template).toMatch(/wx:for="{{model.items}}" wx:key="id"/)
  expect(template).not.toMatch(/radio-group|wx:key="enrollment.id"|time_zone/)
})

it.each(['schedule', 'catalog', 'feed', 'subject'] as const)(
  'gates %s content and actions on readiness without replaying a denied request',
  async (name) => {
    const { state, requests } = await mount(name, () => [403, { code: 'forbidden' }], {
      code: '1000000001',
    })
    expect(state).toMatchObject({ loadState: 'error', ready: false, error: expect.any(String) })
    expect(state.error).toBeTruthy()
    expect(requests.filter(({ url }) => !url.pathname.endsWith('/auth/session'))).toHaveLength(1)
    const template = wxml(name)
    const gate = name === 'catalog' || name === 'feed' ? 'ready || (error && recoverable)' :
      name === 'subject' ? 'ready && model.subject' : 'ready && !error'
    const content = template.split('status.wxml"/>')[1].split('<include')[0]
    expect(content.trim().startsWith('<block wx:if="{{' + gate + '}}">')).toBe(true)
    expect(template).toMatch(/<\/block>\s*<include src="[^"]*feedback.wxml"/)
  },
)

const subjects = [
  { id: 'empty', review_count: 0, recommendation: 'unrated' },
  { id: 'low', review_count: 1, recommendation: 'unrated' },
  { id: 'high', review_count: 8, recommendation: 'recommended' },
].map((row) => ({ ...row, name: row.id, course_code: row.id }))
const summaries = subjects.map((row) => ({
  ...row,
  target_id: row.id,
  rated_count: row.review_count,
  assessment_methods: {},
  averages: { quality: 3.55, difficulty: 2.1, grading: 1, workload: 3, recommendation: 1.2 },
}))

it.each(['course', 'teacher'])('distinguishes empty, unrated and rated %s cards', async (tab) => {
  const { model, t } = await mount(
    'catalog',
    () => [
      200,
      {
        items: subjects,
        facets: { departments: [] },
      },
    ],
    { tab },
  )
  expect(model().items).toMatchObject([
    { count: t('browse.noReviews'), badge: '' },
    { count: t('academic.stats.reviews', { count: 1 }), badge: '' },
    { count: t('academic.stats.reviews', { count: 8 }), badge: 'browse.levelRecommended' },
  ])
})

it.each(['course', 'teacher'])(
  'titles %s details and hides bands until the server rates them',
  async (kind) => {
    let summary = summaries[1]
    const { model, page, t } = await mount(
      'subject',
      ({ url }) => {
        if (url.pathname.includes('/catalog/'))
          return [
            200,
            {
              school: { slug: 'east' },
              [kind]: { id: 'target', short_code: '1000000001' },
              courses: [],
              teachers: [],
            },
          ]
        if (url.pathname.endsWith('/summaries'))
          return [200, { items: [{ ...summary, target_id: 'target' }] }]
        if (url.pathname.endsWith('/offerings') || url.pathname.endsWith('/enrollments'))
          return [200, []]
        return [200, { items: [] }]
      },
      { kind, code: '1000000001' },
    )
    expect(model().titleKey).toBe('academic.subject.' + kind + 'Title')
    expect(wxml('subject')).toContain('msg[model.titleKey]')
    expect(model().bars).toEqual([])
    expect(model().samples).toBe(t('academic.stats.reviews', { count: 1 }))
    expect(model().insufficient).toBe(true)
    summary = summaries[0]
    await page.perform('load')
    expect(model()).toMatchObject({ samples: t('browse.noReviews'), bars: [], insufficient: false })
    summary = summaries[2]
    await page.perform('load')
    expect(model().insufficient).toBe(false)
    expect(model().bars).toHaveLength(5)
    expect(model().bars).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ percent: 80, level: t('academic.ratings.quality.level4') }),
        expect.objectContaining({
          percent: 80,
          level: t('academic.ratings.recommendation.level4'),
        }),
      ]),
    )
  },
)

it('shows no subject tabs when the requested object is missing', async () => {
  const { state, model } = await mount('subject', () => [404, { code: 'not_found' }], {
    kind: 'teacher',
    code: '1000000001',
  })
  expect(state.ready).toBe(false)
  expect(model().subject).toBeFalsy()
  expect(wxml('subject')).toMatch(
    /wx:if="{{ready && model.subject}}"[\s\S]*data-action="section"/,
  )
})

it('compares only semantic levels and keeps search ahead of the results', async () => {
  const { page, model, t } = await mount('compare', ({ url }) => [
    200,
    { items: url.pathname.endsWith('/summaries') ? summaries.slice(1) : subjects },
  ])
  await page.perform('add', { id: 'empty' })
  await page.perform('add', { id: 'low' })
  expect(model().rows).toEqual([])
  expect(model().items).toMatchObject([
    { samples: t('browse.notEnoughData') },
    { samples: t('academic.stats.reviews', { count: 1 }) },
  ])
  await page.perform('add', { id: 'high' })
  expect(model().rows).toHaveLength(5)
  expect(model().rows).toEqual(
    expect.arrayContaining([
      expect.objectContaining({
        label: t('academic.dimensions.recommendation'),
        values: [
          { id: 'empty', level: '' },
          { id: 'low', level: '' },
          { id: 'high', level: t('academic.ratings.recommendation.level4') },
        ],
      }),
    ]),
  )
  expect(JSON.stringify(model())).not.toContain('averages')
  const template = wxml('compare')
  expect(template.indexOf('<t-search')).toBeLessThan(template.indexOf('compare.mobileEmpty'))
  expect(template).toContain('compare.mobileDescription')
  await page.perform('clear')
  expect(model().items).toEqual([])
})

it('restores the generic comment placeholder on cancellation, removal and reply', async () => {
  const { model, state, t, page, requests } = await mount(
    'post',
    ({ url, method }) => {
      if (method !== 'GET') return [200, { state: 'pending' }]
      if (url.pathname.endsWith('/meta')) return [200, { posts_enabled: true }]
      if (url.pathname.endsWith('/moderated-comments')) return [200, { items: [] }]
      if (url.pathname.endsWith('/comments'))
        return [200, { items: [{ id: 'c', mine: true, state: 'published', revision: 1, anonymous: true, anonymous_label: 'Anon 2' }] }]
      return [200, { state: 'published', school: 'east', body: 'test', images: [] }]
    },
    { code: '1000000001' },
  )
  expect(page.data.flags).toMatchObject({ anonymous: false })
  expect(page.data.form).toMatchObject({ reason: '', category: '', body: '', parent: '' })
  expect(model().replyPlaceholder).toBe('Comment')
  expect(wxml('post')).not.toContain("msg['academic.replies.placeholder']")
  expect(wxml('post')).toContain('placeholder="{{model.replyPlaceholder}}"')
  for (const action of ['target', 'removeComment', 'reply']) {
    await page.perform('target', { id: 'c', name: 'Anon 2' })
    expect(model().replyPlaceholder).toBe(t('academic.replies.placeholder', { name: 'Anon 2' }))
    expect(state.form).toMatchObject({ parent: 'c' })
    if (action === 'reply') {
      const field = { id: 'body', dataset: { field: 'body' }, offsetTop: 0, offsetLeft: 0 }
      page.change({ type: 'change', timeStamp: 0, target: field, currentTarget: field, detail: { value: 'Reply' } })
    }
    await page.perform(action, action === 'removeComment' ? { id: 'c', revision: '1' } : {})
    expect(model().replyPlaceholder).toBe('Comment')
    expect(state.form).toMatchObject({ parent: '' })
  }
  expect(requests.find((r) => r.method === 'POST')?.body).toMatchObject({ parent_id: 'c' })
})

const instant = '2026-12-26T23:45:12.123456Z'
const draft = {
  id: 'draft',
  target_kind: 'teacher',
  kind: 'mentor',
  school: 'west',
  target_id: 'prof',
  target_name: 'Professor',
  revision: 1,
  payload: { body: 'Text' },
  updated_at: instant,
}
it('keeps unavailable drafts readable and deletable with their original school', async () => {
  const { model, page, requests } = await mount(
    'drafts',
    () => [
      200,
      {
        items: [draft, { ...draft, id: 'old', target_name: '' }],
      },
    ],
    { section: 'drafts' },
  )
  expect(model().items).toMatchObject([
    { context: 'West / Professor' },
    { context: 'West / Unavailable', payload: { body: 'Text' } },
  ])
  await page.perform('remove', { id: 'old' })
  expect(requests.find((r) => r.method === 'DELETE')?.url.pathname).toBe(
    '/api/v1/me/review-drafts/old',
  )
})

it('uses the draft school and target throughout editing, never posting to the selected school', async () => {
  const { model, page, requests } = await mount(
    'editor',
    ({ url }) =>
      url.pathname.endsWith('/composer')
        ? [200, { target_id: 'prof', terms: [], teachers: [], term_teacher_ids: {} }]
        : [200, draft],
    { draft: 'draft', school: 'east', kind: 'course', id: 'wrong' },
  )
  expect(page.data.flags).toMatchObject({ signed: false })
  expect(page.data.form).toMatchObject({
    term: '',
    assessment: '',
    score: '',
    quality: '',
    body: '',
  })
  expect(model().context).toBe('West / Professor')
  const composer = requests[1].url
  expect(composer.pathname).toBe('/api/v1/schools/west/reviews/composer')
  expect(composer.searchParams.get('target_id')).toBe('prof')
  expect(composer.searchParams.get('target_kind')).toBe('teacher')
  await page.perform('publish')
  expect(requests.slice(2).map((r) => [r.method, r.url.pathname])).toEqual([
    ['PATCH', '/api/v1/me/review-drafts/draft'],
    ['POST', '/api/v1/me/review-drafts/draft/publish'],
  ])
  expect(JSON.stringify(requests[2].body)).not.toContain('target_name')
})

it.each(['hidden', 'mismatch', 'missing', 'lostOnSave'])(
  'blocks writes for a %s draft target',
  async (reason) => {
    const { page, model, requests } = await mount(
      'editor',
      ({ method, url }) => {
        if (url.pathname.endsWith('/composer'))
          return reason === 'missing'
            ? [404, { code: 'not_found' }]
            : [
                200,
                {
                  target_id: reason === 'mismatch' ? 'other' : 'prof',
                  terms: [],
                  teachers: [],
                  term_teacher_ids: {},
                },
              ]
        return [
          200,
          {
            ...draft,
            target_name: reason === 'hidden' || method === 'PATCH' ? '' : draft.target_name,
          },
        ]
      },
      { draft: 'draft' },
    )
    await page.perform('publish')
    await page.perform('save')
    expect(model()).toMatchObject({ context: 'West / Unavailable', unavailable: true })
    expect(requests.filter((r) => r.method !== 'GET').map((r) => r.method)).toEqual(
      reason === 'lostOnSave' ? ['PATCH'] : [],
    )
    if (reason === 'hidden') expect(requests).toHaveLength(1)
    expect(wxml('editor')).toContain('model.unavailable')
  },
)

it('formats recent visit instants and keeps the original timestamp', async () => {
  const { model } = await mount('recent', () => [200, [{ school: 'west', visited_at: instant }]])
  expect(model().items).toMatchObject([
    { visited_at: instant, visited: formatInstant(instant, 'zh-CN') },
  ])
  expect(wxml('recent')).not.toContain('{{item.visited_at}}')
})

it('keeps the schedule error visible when an enrollment write fails', async () => {
  const { state, page, requests } = await mount('schedule', ({ url, method }) => {
    if (method === 'POST') return [409, { code: 'conflict' }]
    if (url.pathname.endsWith('/terms')) return [200, [{ id: 'a', name: 'A' }]]
    if (url.pathname.endsWith('/next-class-day')) return [200, { state: 'empty', items: [] }]
    return [200, { items: [] }]
  })
  expect(state).toMatchObject({ ready: true, error: '' })
  await page.perform('enroll', { course: 'c' })
  expect(state.ready).toBe(true)
  expect(state.error).toBeTruthy()
  expect(requests.filter((r) => r.method === 'POST')).toHaveLength(1)
  const template = wxml('schedule')
  for (const key of ['schedule.noTimetable', 'schedule.empty', 'schedule.addTitle'])
    expect(template.indexOf(key)).toBeGreaterThan(template.indexOf('ready && !error'))
})

it('rejects stale draft links before save or publish is possible', async () => {
  const { page, state, requests } = await mount('editor', () => [404, { code: 'not_found' }], {
    draft: 'expired',
    school: 'east',
    kind: 'teacher',
    id: 'prof',
  })
  expect(state.ready).toBe(false)
  await page.perform('publish')
  await page.perform('save')
  expect(requests.map((r) => r.method)).toEqual(['GET'])
})

it('allows deleting an unavailable draft from its read-only editor', async () => {
  const { state, page, requests } = await mount(
    'editor',
    () => [200, { ...draft, target_name: '' }],
    { draft: draft.id },
  )
  expect(state.form).toMatchObject({ body: draft.payload.body })
  expect(state.model).toMatchObject({ unavailable: true })
  await page.perform('removeDraft')
  expect(requests.map((r) => r.method)).toEqual(['GET', 'DELETE'])
  expect(wx.navigateBack).toHaveBeenCalledOnce()
})

it('keeps counters and resource links inline and points to the complete group directory', () => {
  expect(wxml('catalog')).toMatch(/class="inline-meta [^"]*"[^>]*data-route="resources"/)
  expect(wxml('subject')).toMatch(/class="inline-meta [^"]*"[^>]*data-route="resources"/)
  expect(wxml('catalog')).toMatch(/class="inline-meta [^"]*"><sh-icon name="thumbsUp".*name="messageCircle"/)
  expect(wxml('feed')).toMatch(/data-route="groups".*groups.viewAll/)
})

it('keeps the public anonymous comment label when choosing a reply target', async () => {
  const { page, model, t } = await mount(
    'post',
    ({ url }) =>
      url.pathname.endsWith('/comments')
        ? [200, { items: [{ id: 'c', anonymous: true, anonymous_label: 'Anon 4', author: null }] }]
        : [200, { state: 'published', body: 'post', images: [] }],
    { code: '1000000001' },
  )
  expect(model().items).toMatchObject([{ id: 'c', displayName: 'Anon 4' }])
  await page.perform('target', { id: 'c', name: 'Anon 4' })
  expect(model().replyPlaceholder).toBe(t('academic.replies.placeholder', { name: 'Anon 4' }))
  expect(wxml('post')).toContain('data-name="{{item.displayName}}"')
})

it('preserves a cleared comparison when submitting a new course search', async () => {
  const { page, model, requests } = await mount(
    'compare',
    ({ url }) => [200, { items: url.pathname.endsWith('/summaries') ? summaries : subjects }],
    { id: 'high' },
  )
  expect(model().items).toMatchObject([{ id: 'high' }])
  await page.perform('clear')
  await page.perform('load')
  expect(model().items).toEqual([])
  expect(requests.filter((r) => r.url.searchParams.has('id'))).toHaveLength(1)
})

it('never forwards a different school returned by a draft update to publication', async () => {
  const { page, state, requests } = await mount(
    'editor',
    ({ method, url }) => {
      if (url.pathname.endsWith('/composer'))
        return [200, { target_id: 'prof', terms: [], teachers: [], term_teacher_ids: {} }]
      return [200, method === 'PATCH' ? { ...draft, school: 'east' } : draft]
    },
    { draft: 'draft' },
  )
  await page.perform('publish')
  expect(state.error).toBeTruthy()
  await page.perform('publish')
  expect(requests.map((r) => r.method)).toEqual(['GET', 'GET', 'PATCH'])
})

const reviewRoot = {
  id: 'root',
  state: 'published',
  kind: 'course',
  short_code: '1000000001',
  can_teacher_reply: false,
}
const reviewReplies = [
  { id: 'named', signed: true, author: { display_name: 'Lin' } },
  { id: 'anon', signed: false },
  { id: 'former', signed: true, author: null },
]

it('uses the visible review reply name and resets the placeholder on cancellation', async () => {
  const { model, page, state, t } = await mount(
    'review',
    ({ url }) => [200, url.pathname.endsWith('/replies') ? { items: reviewReplies } : reviewRoot],
    { code: reviewRoot.short_code },
  )
  expect(page.data.form).toMatchObject({
    body: '',
    parent: '',
    reason: '',
    content: '',
    category: 'wrong_info',
  })
  expect(page.data.flags).toMatchObject({ signed: false })
  expect(page.data.model).toMatchObject({
    items: [],
    discussion: false,
    replyPlaceholder: 'Comment',
  })
  expect(model().replyPlaceholder).toBe(t('community.replyPlaceholder'))
  expect(wxml('review')).not.toContain("msg['academic.replies.placeholder']")
  expect(wxml('review')).toContain('placeholder="{{model.replyPlaceholder}}"')
  expect(wxml('review')).toContain('data-name="{{item.displayName}}"')
  const targets = [
    { id: 'named', displayName: 'Lin' },
    { id: 'anon', displayName: t('academic.author.anonymous') },
    { id: 'former', displayName: t('academic.author.unavailable') },
  ]
  expect(model().items).toMatchObject(targets)
  for (const { id, displayName: name } of targets) {
    await page.perform('target', { id, name })
    expect(state.form).toMatchObject({ parent: id })
    expect(model().replyPlaceholder).toBe(t('academic.replies.placeholder', { name }))
    expect(model().replyPlaceholder).not.toContain('{name}')
    await page.perform('target')
    expect(state.form).toMatchObject({ parent: '' })
    expect(model().replyPlaceholder).toBe(t('community.replyPlaceholder'))
  }
})

it('clears the target after a successful review reply before reloading the discussion', async () => {
  let posted = false
  const { page, state, model, requests, t } = await mount(
    'review',
    ({ url, method }) => {
      if (method === 'POST') {
        posted = true
        return [200, {}]
      }
      if (posted) return [500, { code: 'internal' }]
      return [200, url.pathname.endsWith('/replies') ? { items: reviewReplies } : reviewRoot]
    },
    { code: reviewRoot.short_code },
  )
  await page.perform('target', { id: 'named', name: 'Lin' })
  const field = { id: 'body', dataset: { field: 'body' }, offsetTop: 0, offsetLeft: 0 }
  page.change({
    type: 'change',
    timeStamp: 0,
    target: field,
    currentTarget: field,
    detail: { value: 'Thanks' },
  })
  await page.perform('reply')
  expect(requests.find((r) => r.method === 'POST')?.body).toEqual({
    body: 'Thanks',
    parent_id: 'named',
    signed: false,
  })
  expect(state.error).toBeTruthy()
  expect(state.form).toMatchObject({ parent: '', body: '' })
  expect(model().replyPlaceholder).toBe(t('community.replyPlaceholder'))
})

it('drops a removed review reply when the discussion refreshes', async () => {
  let removed = false
  const { page, state, model, t } = await mount(
    'review',
    ({ url }) => [
      200,
      url.pathname.endsWith('/replies') ? { items: removed ? [] : reviewReplies } : reviewRoot,
    ],
    { code: reviewRoot.short_code },
  )
  await page.perform('target', { id: 'named', name: 'Lin' })
  expect(state.form).toMatchObject({ parent: 'named' })
  removed = true
  await page.perform('load')
  expect(model().items).toEqual([])
  expect(state.form).toMatchObject({ parent: '' })
  expect(model().replyPlaceholder).toBe(t('community.replyPlaceholder'))
})

it('preserves a target from another page when voting refreshes a review', async () => {
  const { page, state, model, t, requests } = await mount(
    'review',
    ({ url }) => {
      if (!url.pathname.endsWith('/replies')) return [200, reviewRoot]
      if (url.searchParams.has('cursor')) return [200, { items: reviewReplies }]
      return [
        200,
        {
          items: [],
          next_cursor: 'next',
          focused_chain: url.searchParams.has('focus_id') ? [reviewReplies[0]] : undefined,
        },
      ]
    },
    { code: reviewRoot.short_code },
  )
  await page.perform('more')
  await page.perform('target', { id: 'named', name: 'Lin' })
  await page.perform('vote', { vote: '1' })
  expect(requests.at(-1)?.url.searchParams.get('focus_id')).toBe('named')
  expect(state.form).toMatchObject({ parent: 'named' })
  expect(model().replyPlaceholder).toBe(t('academic.replies.placeholder', { name: 'Lin' }))
})

it('clears a deleted review target on a missing focus without replaying the read', async () => {
  const { page, state, model, t, requests } = await mount(
    'review',
    ({ url }) => {
      if (url.searchParams.has('focus_id')) return [404, { code: 'not_found' }]
      return [200, url.pathname.endsWith('/replies') ? { items: reviewReplies } : reviewRoot]
    },
    { code: reviewRoot.short_code },
  )
  await page.perform('target', { id: 'named', name: 'Lin' })
  await page.perform('load')
  expect(requests.filter(({ url }) => url.pathname.endsWith('/replies'))).toHaveLength(2)
  expect(state.form).toMatchObject({ parent: '' })
  expect(model().replyPlaceholder).toBe(t('community.replyPlaceholder'))
  expect(state.error).toBe(t('error.not_found'))
})

it('keeps the selected comparison when backgrounded, and submits search without refreshing summaries', async () => {
  const { page, model, requests } = await mount('compare', ({ url }) => [
    200, { items: url.pathname.endsWith('/summaries') ? summaries.slice(1) : subjects },
  ])
  await page.perform('add', { id: 'low' })
  const { clearViews, session } = await import('../../runtime/session')
  clearViews('background')
  session.foreground = true
  const before = requests.length
  await page.submitSearch({
    currentTarget: { dataset: { submit: 'search', field: 'q' } }, detail: { value: 'Algebra' },
  } as unknown as Parameters<typeof page.submitSearch>[0])
  expect(requests).toHaveLength(before + 1)
  expect(requests.at(-1)?.url.searchParams.get('q')).toBe('Algebra')
  await page.perform('load')
  expect(model().items).toMatchObject([{ id: 'low' }])
  page.onUnload()
})

it('E07-044 I02-002 refreshes a conflicted draft without deleting its newer revision', async () => {
  let changed = false
  const { page, requests, model } = await mount('drafts', ({ method }) => {
    if (method === 'DELETE') {
      changed = true
      return [409, { code: 'conflict' }]
    }
    return [200, { items: [{ ...draft, revision: changed ? 2 : 1 }] }]
  }, { section: 'drafts' })
  await page.perform('remove', { id: draft.id })
  const deletes = requests.filter((r) => r.method === 'DELETE')
  expect(deletes).toHaveLength(1)
  expect(model().items).toMatchObject([{ revision: 2 }])
  page.onUnload()
})
