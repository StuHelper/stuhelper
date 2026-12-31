import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { screen, Binding } from '../../runtime/page'
import type { Schema } from '../../runtime/session'

const pages = {
  catalog: () => import('../../pages/catalog'),
  search: () => import('./search'),
  compare: () => import('./compare'),
  subject: () => import('./subject'),
  editor: () => import('./editor'),
  votes: () => import('./votes'),
  review: () => import('./review'),
  homepage: () => import('./homepage'),
}
type PageName = keyof typeof pages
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
type Request = { url: URL; method: string; body?: unknown; key?: string }

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

// Exercise screen, the generated client, and its real denial/abort path at the WeChat bridge.
async function mount(
  name: PageName,
  respond: (request: Request) => [number, unknown],
  query: Record<string, string> = {},
  capabilities = ['catalog', 'reviews', 'search', 'resources'],
  guest = false,
) {
  const requests: Request[] = []
  const register = vi.fn<(page: ReturnType<typeof screen> & Binding) => void>()
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  const showModal = vi.fn(async () => ({ confirm: false }))
  vi.stubGlobal('wx', {
    showModal,
    showToast: vi.fn(),
    enableAlertBeforeUnload: vi.fn(),
    disableAlertBeforeUnload: vi.fn(),
    navigateBack: vi.fn(),
    pageScrollTo: vi.fn(),
    request(o: WechatRequestOptions) {
      const request = {
        url: new URL(o.url),
        key: Object.entries(o.header).find(([k]) => k.toLowerCase() === 'idempotency-key')?.[1],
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
    'academic.stats.reviews': '{count} reviews',
  }
  Object.assign(session, {
    school: 'east',
    principal: guest ? undefined : member,
    schools: [
      { slug: 'west', name: 'West', campuses: [{ slug: 'main', name: 'Main' }] },
      { slug: 'east', name: 'East' },
    ],
    capabilities,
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
  return {
    page,
    showModal,
    state,
    t,
    requests,
    settled,
    session,
    model: () => state.model as Record<string, unknown>,
  }
}

const averages = { quality: 4.2, grading: 2, difficulty: 3, workload: 5, recommendation: 1.65 }
const summary = {
  target_kind: 'teacher',
  target_id: 't',
  review_count: 10,
  rated_count: 9,
  averages,
  recommendation: 'recommended',
  assessment_methods: { closed_book: 4 },
  distribution: { recommendation: [1, 2, 0, 4, 2] },
  terms: [{ term_id: 'spring', term_name: 'Spring', review_count: 4, averages }],
}
const teacher = { id: 't', name: 'Lin', short_code: '1000000001', title: 'Professor' }
const detail = { teacher, school: { slug: 'west' }, courses: [{ id: 'c', name: 'Math' }] }
const profile = {
  degree: 'PhD',
  supervisors: ['doctoral'],
  sections: [{ title: 'Projects', html: '<p>Labs</p>' }],
  extra_fields: [{ label: 'Specialty', value: 'Computing' }],
  body_media: [],
}
const request = (url: URL): [number, unknown] => {
  if (url.pathname.includes('/catalog/')) return [200, detail]
  if (url.pathname.endsWith('/homepage')) return [200, { page_visibility: 'visible', profile }]
  if (url.pathname.endsWith('/composer'))
    return [
      200,
      {
        target_id: 't',
        term_teacher_ids: {},
        terms: [],
        teachers: [],
      },
    ]
  if (url.pathname.endsWith('/teachers')) return [200, { items: [teacher] }]
  if (url.pathname.endsWith('/courses'))
    return [200, { items: [{ id: 'c', name: 'Math', course_code: 'MTH' }] }]
  if (url.pathname.endsWith('/summaries')) return [200, { items: [summary] }]
  if (url.pathname.endsWith('/summary')) return [200, summary]
  if (url.pathname.endsWith('/recent-courses')) return [200, []]
  return [200, { items: [] }]
}
const target = { school: 'east', kind: 'teacher', code: teacher.short_code }
it('uses authorized school, per-term levels and separate teaching and mentoring feeds', async () => {
  const { page, model, requests, t } = await mount('subject', ({ url }) => request(url), target)
  expect(model().distribution).toHaveLength(5)
  expect(model().trends).toMatchObject([
    { name: 'Spring', level: t('academic.ratings.recommendation.level2') },
  ])
  expect(model().profileSections).toEqual([{ title: 'Projects', text: 'Labs' }])
  await page.perform('termStats', { value: 'spring' })
  expect(requests.at(-1)?.url.pathname).toMatch(/west\/reviews\/summary$/)
  expect(requests.at(-1)?.url.searchParams.get('term_id')).toBe('spring')
  await page.perform('section', { value: 'teaching' })
  expect(requests.some((row) => row.url.pathname.endsWith('/composer'))).toBe(false)
  await page.perform('filter', { field: 'course', value: 'c' })
  await page.perform('filter', { field: 'term', value: 'spring' })
  await page.perform('filter', { field: 'sort', value: 'replies' })
  const last = requests.at(-1)!.url
  expect(last.pathname).toMatch(/west\/reviews$/)
  expect(Object.fromEntries(last.searchParams)).toEqual({
    kind: 'course',
    target_kind: 'course',
    teacher_id: 't',
    target_id: 'c',
    term_id: 'spring',
    sort: 'replies',
  })
  await page.perform('section', { value: 'reviews' })
  expect(Object.fromEntries(requests.at(-1)!.url.searchParams)).toMatchObject({
    kind: 'mentor',
    target_kind: 'teacher',
    target_id: 't',
  })
  expect(requests.at(-1)!.url.searchParams.has('teacher_id')).toBe(false)
})
it('hides forbidden actions and does not read reviews with only catalog access', async () => {
  const { page, requests } = await mount('subject', ({ url }) => request(url), target, ['catalog'])
  await page.perform('section', { value: 'teaching' })
  await page.perform('section', { value: 'reviews' })
  await page.perform('save')
  expect(requests.some((r) => r.url.pathname.includes('/reviews') || r.method !== 'GET')).toBe(
    false,
  )
})
it('keeps teacher and course comparisons separate and applies the term to sample counts', async () => {
  const { page, model, requests, t } = await mount('compare', ({ url }) => request(url), {
    kind: 'teacher',
    id: 't',
    school: 'west',
  })
  expect(model().items).toMatchObject([{ name: 'Lin' }])
  expect(
    requests
      .find((r) => r.url.pathname.endsWith('/summaries'))
      ?.url.searchParams.get('target_kind'),
  ).toBe('teacher')
  await page.perform('range', { value: 'spring' })
  expect(model().items).toMatchObject([{ samples: t('academic.stats.reviews', { count: 4 }) }])
  expect(JSON.stringify(model())).not.toContain('1.65')
  expect(model().rows).toMatchObject([
    { percent: [40] },
    { percent: [80] },
    { percent: [60] },
    { percent: [100] },
    { percent: [40] },
  ])
  await page.perform('kind', { value: 'course' })
  await page.perform('add', { id: 'c' })
  expect(model().items).toMatchObject([{ name: 'Math' }])
  await page.perform('kind', { value: 'teacher' })
  expect(model().items).toMatchObject([{ name: 'Lin' }])
})
it('applies school, campus and type to search, keeps cursor bound to submitted query', async () => {
  const { page, requests } = await mount('search', ({ url }) =>
    url.pathname.endsWith('/search') ? [200, { items: [], next_cursor: 'next' }] : request(url),
  )
  await page.perform('popular', { value: 'teacher' })
  expect(
    requests
      .filter((r) => r.url.pathname.endsWith('/popular'))
      .at(-1)
      ?.url.searchParams.get('kind'),
  ).toBe('teacher')
  await page.perform('filter', { field: 'school', value: 'west' })
  await page.perform('filter', { field: 'campus', value: 'main' })
  await page.perform('filter', { field: 'kind', value: 'teacher' })
  page.context!.fill({ q: '  ' + '𠮷'.repeat(201) })
  await page.perform('load')
  page.context!.fill({ q: 'other' })
  await page.perform('more')
  expect(Object.fromEntries(requests.at(-1)!.url.searchParams)).toEqual({
    school: 'west',
    campus: 'main',
    kind: 'teacher',
    q: '𠮷'.repeat(128),
    cursor: 'next',
  })
  await page.perform('clear')
  expect(Object.fromEntries(requests.at(-1)!.url.searchParams)).toEqual({ q: 'other' })
})
it('keeps only the search inputs through a denied campus filter and retries the same request', async () => {
  const { page, state, requests, settled } = await mount('search', ({ url }) =>
    url.searchParams.has('campus') ? [403, { code: 'forbidden' }] : [200, { items: [{ kind: 'course', name: 'Previously visible' }] }],
    { q: 'Math', kind: 'course' },
  )
  await page.perform('filter', { field: 'school', value: 'west' })
  await page.perform('filter', { field: 'campus', value: 'main' })
  await settled()
  expect(state).toMatchObject({
    canRetry: true, form: { q: 'Math' },
    model: { items: null, filters: [{ active: 'course' }, { active: 'west' }, { active: 'main' }] },
  })
  page.retry()
  await settled()
  const searches = requests.filter(({ url }) => url.searchParams.has('campus'))
  expect(searches).toHaveLength(2)
  for (const { url } of searches)
    expect(Object.fromEntries(url.searchParams)).toEqual({ q: 'Math', kind: 'course', school: 'west', campus: 'main' })
  page.onUnload()
})
it('discards only uncommitted catalog filters on challenge and resumes paging and category changes', async () => {
  const { page, requests, state, model } = await mount('catalog', ({ url }) =>
    url.pathname.endsWith('/east')
      ? [200, { campuses: [], departments: [{ id: 'd', name: 'Dept' }], categories: [], natures: [] }]
      : [200, { items: [], facets: { departments: [] }, next_cursor: 'next' }],
  )
  const { beginChallenge } = await import('../../runtime/tab-host')
  await page.perform('filters')
  await page.perform('filter', { field: 'department_id', value: 'd' })
  await page.perform('applyFilters')
  await page.perform('filters')
  await page.perform('clearFilters')
  expect(state.panel).toBe('options')
  expect(model().filters).toMatchObject([{ field: 'department_id', active: '' }])
  const before = requests.length
  const finish = beginChallenge()
  expect(state.panel).toBe('challenge')
  expect(model()).toMatchObject({ filters: [], filterCount: 1 })
  finish()
  expect(state.panel).toBe('none')
  await page.perform('more')
  expect(requests).toHaveLength(before + 1)
  expect(Object.fromEntries(requests.at(-1)!.url.searchParams)).toMatchObject({
    cursor: 'next', department_id: 'd',
  })
  await page.perform('category', { value: 'teacher' })
  expect(requests.at(-1)!.url.pathname).toMatch(/teachers$/)
  expect(requests.at(-1)!.url.searchParams.has('department_id')).toBe(false)
  await page.perform('more')
  expect(requests.at(-1)!.url.searchParams.get('cursor')).toBe('next')
})

it('uses directory structure lazily and resets the cursor for taxonomy filters', async () => {
  const { page, requests } = await mount('catalog', ({ url }) =>
    url.pathname.endsWith('/east')
      ? [
          200,
          {
            campuses: [],
            departments: [{ id: 'd', name: 'Dept' }],
            categories: [{ id: 'cat', name: 'Category' }],
            natures: [],
          },
        ]
      : [200, { items: [], facets: { departments: [] }, next_cursor: 'next' }],
  )
  expect(requests.some((r) => r.url.pathname.endsWith('/east'))).toBe(false)
  await page.perform('filters')
  await page.perform('filter', { field: 'department_id', value: 'd' })
  await page.perform('filter', { field: 'category_id', value: 'cat' })
  expect(requests.at(-1)!.url.pathname).toMatch(/east$/)
  await page.perform('applyFilters')
  expect(Object.fromEntries(requests.at(-1)!.url.searchParams)).toMatchObject({
    department_id: 'd',
    category_id: 'cat',
  })
  expect(requests.at(-1)!.url.searchParams.has('cursor')).toBe(false)
})
it('uses the active category filters and sort for resource and review cards', async () => {
  const { page, model, requests, t } = await mount('catalog', ({ url }) => {
    if (url.pathname.endsWith('/meta')) return [200, { categories: [
      { id: 'notes', status: 'active', names: { 'zh-CN': 'Notes' } },
    ] }]
    if (url.pathname.endsWith('/resources')) return [200, { items: [{
      id: 'doc', course_name: 'Algebra', version: {
        title: 'Notes', files: [{ display_name: 'Notes.PDF', size_bytes: 15728640 }],
      },
    }] }]
    return [200, { items: [{
      id: 'review', body: 'Readable', signed: false, author: { display_name: 'Hidden' },
      ratings: { recommendation: 5, quality: 4, grading: 3, difficulty: 2, workload: 1 },
    }] }]
  }, { tab: 'resource' })
  expect(model().items).toMatchObject([{ ext: 'PDF', fileTone: 'pdf', size: '15.0 MB' }])
  await page.perform('filters')
  await page.perform('filter', { field: 'category_id', value: 'notes' })
  await page.perform('applyFilters')
  await page.perform('sort', { value: 'title' })
  expect(Object.fromEntries(requests.at(-1)!.url.searchParams)).toMatchObject({
    category_id: 'notes', sort: 'title',
  })
  await page.perform('category', { value: 'review' })
  await page.perform('filters')
  await page.perform('filter', { field: 'kind', value: 'mentor' })
  await page.perform('applyFilters')
  await page.perform('sort', { value: 'votes' })
  expect(Object.fromEntries(requests.at(-1)!.url.searchParams)).toMatchObject({
    kind: 'mentor', sort: 'votes',
  })
  expect(model().items).toMatchObject([{
    author: t('academic.author.anonymous'), recommendation: 5,
    dimensions: expect.arrayContaining([{ key: 'quality', level: 4 }]),
  }])
  expect(JSON.stringify(model().items)).not.toContain('Hidden')
  page.onUnload()
})

it('saves a reply draft under the real thread with no duplicate submission', async () => {
  const root = {
    id: 'r',
    state: 'published',
    school: 'west',
    kind: 'course',
    target_kind: 'course',
    target_id: 'c',
    short_code: '1000000001',
  }
  const { page, requests } = await mount(
    'review',
    ({ url }) => [200, url.pathname.endsWith('/replies') ? { items: [{ id: 'p' }] } : root],
    { code: root.short_code, school: 'east' },
  )
  await page.perform('target', { id: 'p' })
  page.context!.fill({ body: 'Text' })
  await Promise.all([page.perform('saveReply'), page.perform('saveReply')])
  expect(requests.filter((r) => r.method === 'POST').map((r) => r.body)).toEqual([
    {
      school: 'west',
      kind: 'reply',
      target_kind: 'course',
      target_id: 'c',
      root_id: 'r',
      parent_id: 'p',
      payload: { body: 'Text', signed: false },
    },
  ])
  expect(page.context!.form.body).toBe('')
})
it('displays a draft conflict and requires an explicit decision before writing a new revision', async () => {
  const draft = {
    id: 'a',
    school: 'west',
    target_kind: 'teacher',
    target_id: 't',
    target_name: 'Lin',
    kind: 'mentor',
    payload: { title: 'T', body: 'Initial' },
    revision: 1,
  }
  let version = 1
  const { page, model, requests } = await mount(
    'editor',
    ({ url, method }) => {
      if (url.pathname.endsWith('/composer')) return request(url)
      if (method === 'PATCH' && version === 1) {
        version = 2
        return [409, { code: 'conflict' }]
      }
      return [
        200,
        {
          ...draft,
          revision: version,
          payload: { title: 'T', body: version === 1 ? 'Initial' : 'Remote' },
        },
      ]
    },
    { draft: 'a' },
  )
  page.context!.fill({ body: 'Mine' })
  await page.perform('save')
  expect(model().conflict).toBe(true)
  await page.perform('latest')
  expect(model().latest).toMatchObject({ body: 'Remote' })
  await page.perform('keepMine')
  await page.perform('save')
  expect(requests.at(-1)!.body).toMatchObject({ expected_revision: 2, payload: { body: 'Mine' } })
})
it('does not trust an invisible vote or redraw a delayed withdrawal after leaving', async () => {
  const { page, requests, model } = await mount('votes', () => [
    200,
    { items: [{ review_id: 'r', short_code: '1000000001', vote: 1 }] },
  ])
  await page.perform('undo', { code: '1000000002' })
  expect(requests.filter((r) => r.method === 'PUT')).toHaveLength(0)
  const undo = page.perform('undo', { code: '1000000001' })
  page.onHide()
  await undo
  expect(model().items).toBeFalsy()
})
it('purges previously loaded private tickets if manager authorization is lost', async () => {
  let manage = true
  const { page, model, requests } = await mount(
    'homepage',
    ({ url }) =>
      url.pathname.endsWith('/requests')
        ? [200, [{ reason: 'private' }]]
        : [200, { can_manage: manage, page_visibility: 'visible', profile }],
    target,
  )
  expect(model().requests).toHaveLength(1)
  manage = false
  await page.perform('load')
  expect(JSON.stringify(model())).not.toContain('private')
  await page.perform('apply')
  expect(requests.every((r) => r.method === 'GET')).toBe(true)
})

it('uses the selected parent identity for official replies and refuses unsigned drafts', async () => {
  const root = {
    id: 'r',
    state: 'published',
    school: 'west',
    kind: 'course',
    target_kind: 'course',
    target_id: 'c',
    short_code: '1000000001',
    can_teacher_reply: false,
  }
  const { page, requests, model } = await mount(
    'review',
    ({ url }) => [
      200,
      url.pathname.endsWith('/replies')
        ? { items: [{ id: 'parent', can_teacher_reply: true }] }
        : root,
    ],
    { code: root.short_code },
  )
  await page.perform('target', { id: 'parent' })
  expect(model().official).toBe(true)
  page.context!.fill({ body: 'Reply text' })
  await page.perform('saveReply')
  expect(requests.some((r) => r.method === 'POST')).toBe(false)
  await page.perform('reply')
  expect(requests.find((r) => r.method === 'POST')?.body).toMatchObject({
    parent_id: 'parent',
    teacher_reply: true,
    signed: true,
  })
  expect(model().official).toBe(false)
})
it('toggles a published reply vote by its own short code', async () => {
  const reply = {
    id: 'reply',
    state: 'published',
    kind: 'reply',
    short_code: '1000000002',
    root_short_code: '1000000001',
    my_vote: 1,
  }
  const { page, requests } = await mount('review', () => [200, reply], { code: reply.short_code })
  await page.perform('vote', { vote: '1' })
  expect(requests.find((r) => r.method === 'PUT')?.url.pathname).toMatch(/1000000002\/vote$/)
  expect(requests.find((r) => r.method === 'PUT')?.body).toEqual({ vote: 0 })
})
it('retries an uncertain publication with the original key, without repeating a successful draft save', async () => {
  const draft = {
    id: 'a',
    school: 'west',
    target_kind: 'teacher',
    target_id: 't',
    target_name: 'Lin',
    kind: 'mentor',
    payload: { title: 'T', body: 'Saved' },
    revision: 1,
  }
  let calls = 0
  const { page, requests } = await mount(
    'editor',
    ({ url, method }) => {
      if (url.pathname.endsWith('/composer')) return request(url)
      if (url.pathname.endsWith('/publish'))
        return ++calls === 1 ? [500, { code: 'internal' }] : [200, {}]
      return [200, { ...draft, revision: method === 'PATCH' ? 2 : 1 }]
    },
    { draft: 'a' },
  )
  await page.perform('publish')
  await page.perform('publish')
  const writes = requests.filter((r) => r.method === 'POST')
  expect(writes).toHaveLength(2)
  expect(writes[0].key).toBeTruthy()
  expect(writes[0].key).toBe(writes[1].key)
  expect(writes.map((r) => r.body)).toEqual([{ expected_revision: 2 }, { expected_revision: 2 }])
  expect(requests.filter((r) => r.method === 'PATCH')).toHaveLength(1)
})
it('refuses invalid grade and rating values before a course write', async () => {
  const { page, requests } = await mount(
    'editor',
    () => [
      200,
      {
        target_id: 'c',
        teachers: [],
        terms: [{ id: 'spring', name: 'Spring' }],
        term_teacher_ids: { spring: [] },
      },
    ],
    { school: 'west', kind: 'course', id: 'c' },
  )
  page.context!.fill({
    title: 'T',
    body: 'B',
    term: 'spring',
    quality: '4',
    grading: '4',
    difficulty: '2',
    workload: '3',
    recommendation: '6',
  })
  await page.perform('publish')
  page.context!.fill({ recommendation: '5', scale: 'percent', score: '1e2' })
  await page.perform('publish')
  expect(requests.every((r) => r.method === 'GET')).toBe(true)
  page.context!.fill({ score: '85' })
  await page.perform('publish')
  expect(requests.at(-1)?.body).toMatchObject({
    grade: { scale: 'percent', value: 85 },
    term_id: 'spring',
    ratings: { recommendation: 5 },
  })
})
it('clears votes and stale scope after an authorization failure', async () => {
  const { page, requests, model } = await mount('votes', ({ method }) =>
    method === 'GET'
      ? [200, { items: [{ review_id: 'r', short_code: '1000000001', vote: 1 }] }]
      : [403, { code: 'forbidden' }],
  )
  expect(model().items).toHaveLength(1)
  await page.perform('undo', { code: '1000000001' })
  expect(page.context).toBeUndefined()
  expect(JSON.stringify(model())).not.toContain('1000000001')
  expect(requests.filter((r) => r.method === 'PUT')).toHaveLength(1)
})

it('uses the authorized class instructors and refuses replay after enrollment', async () => {
  let enrolled = false
  const { page, requests } = await mount(
    'subject',
    ({ url, method }) => {
      if (url.pathname.includes('/catalog/'))
        return [
          200,
          { course: { id: 'c', short_code: '1000000001' }, school: { slug: 'west' }, teachers: [] },
        ]
      if (url.pathname.endsWith('/offerings'))
        return [200, [{ term_id: 'spring', classes: [{ id: 'lab', teachers: [teacher] }, { id: 'other', teachers: [teacher] }] }]]
      if (url.pathname.endsWith('/enrollments')) {
        if (method === 'POST') {
          enrolled = true
          return [200, {}]
        }
        return [200, enrolled ? [{ course_id: 'c', term_id: 'spring', class_id: 'lab' }] : []]
      }
      return [200, { items: [] }]
    },
    { kind: 'course', school: 'east', code: '1000000001' },
  )
  await page.perform('enroll', { term: 'spring', cls: 'foreign' })
  await page.perform('enroll', { term: 'spring', cls: 'lab' })
  await page.perform('enroll', { term: 'spring', cls: 'lab' })
  expect(page.model?.offerings).toMatchObject([{ classes: [{ id: 'lab', enrolled: true }, { id: 'other', enrolled: false }] }])
  expect(
    requests
      .filter((r) => r.url.pathname.endsWith('/enrollments') && r.method === 'POST')
      .map((r) => r.body),
  ).toEqual([
    { school: 'west', course_id: 'c', term_id: 'spring', class_id: 'lab', teacher_ids: ['t'] },
  ])
})
it('can keep an ineligible course draft but cannot publish it', async () => {
  const { page, requests } = await mount(
    'editor',
    ({ method }) =>
      method === 'GET'
        ? [
            200,
            {
              target_id: 'c',
              eligible: false,
              terms: [{ id: 'spring', name: 'Spring' }],
              teachers: [],
              term_teacher_ids: { spring: [] },
            },
          ]
        : [
            200,
            {
              id: 'a',
              kind: 'course',
              school: 'west',
              target_kind: 'course',
              target_id: 'c',
              target_name: 'Math',
              payload: {},
              revision: 1,
            },
          ],
    { school: 'west', kind: 'course', id: 'c' },
  )
  page.context!.fill({
    title: 'T',
    body: 'B',
    term: 'spring',
    quality: '4',
    grading: '4',
    difficulty: '2',
    workload: '3',
    recommendation: '5',
  })
  await page.perform('publish')
  await page.perform('save')
  expect(requests.filter((r) => r.method === 'POST').map((r) => r.url.pathname)).toEqual([
    '/api/v1/me/review-drafts',
  ])
})
it('rejects a teacher directory mismatch and never refreshes into a disabled review route', async () => {
  const { page, requests } = await mount('subject', ({ url }) => request(url), target, ['catalog'])
  await page.perform('section', { value: 'links' })
  await page.perform('taughtCourses')
  expect(requests.at(-1)!.url.pathname).toMatch(/west\/courses$/)
  expect(requests.at(-1)!.url.searchParams.get('teacher_code')).toBe(teacher.short_code)
  expect(requests.every((r) => !r.url.pathname.includes('/reviews'))).toBe(true)
})

it('lists only the selected school recent courses for the review picker on demand', async () => {
  const { page, requests, model } = await mount(
    'editor',
    ({ url }) =>
      url.pathname.endsWith('/recent-courses')
        ? [
            200,
            [
              { school: 'west', name: 'Math', course_id: 'c' },
              { school: 'east', name: 'Other', course_id: 'd' },
            ],
          ]
        : request(url),
    { school: 'west', mode: 'pick' },
  )
  expect(requests.some((r) => r.url.pathname.endsWith('/recent-courses'))).toBe(false)
  await page.perform('recent')
  expect(requests.at(-1)?.url.searchParams.get('school')).toBe('west')
  expect(model().recent).toEqual([{ name: 'Math', id: 'c' }])
})
it('does not allow editing a hidden owned review via a direct editor link', async () => {
  const { page, requests, state } = await mount(
    'editor',
    () => [
      200,
      {
        id: 'a',
        kind: 'mentor',
        mine: true,
        state: 'hidden',
        target_kind: 'teacher',
        target_id: 't',
        body: 'Hidden',
        school: 'west',
        short_code: '1000000001',
      },
    ],
    { review: 'a' },
  )
  await page.perform('publish')
  expect(requests.every((r) => r.method === 'GET')).toBe(true)
  expect(state.ready).toBe(false)
})

it.each(['course', 'teacher'])(
  'records only the canonical %s after a successful detail load',
  async (kind) => {
    const code = '1234567890'
    const { page } = await mount(
      'subject',
      ({ url }) => {
        if (url.pathname.includes('/catalog/'))
          return [
            200,
            {
              school: { slug: 'west' },
              [kind]: { id: 'x', short_code: code, name: 'Canonical' },
              teachers: [],
              courses: [],
            },
          ]
        if (url.pathname.endsWith('/offerings') || url.pathname.endsWith('/enrollments'))
          return [200, []]
        return request(url)
      },
      { school: 'east', code: '1234567891', kind },
    )
    const { campusVisits } = await import('../../pages/discover-visits')
    expect(campusVisits('east')).toEqual([])
    expect(campusVisits('west')).toMatchObject([{ kind, code, title: 'Canonical' }])
    await page.perform('load')
    expect(campusVisits('west')).toHaveLength(1)
  },
)
it('does not record failed or abandoned subject loads', async () => {
  let failed = true
  const { page } = await mount(
    'subject',
    ({ url }) => (failed ? [404, { code: 'not_found' }] : request(url)),
    target,
  )
  const { campusVisits } = await import('../../pages/discover-visits')
  expect(campusVisits('west')).toEqual([])
  failed = false
  const loading = page.perform('load')
  page.onHide()
  await loading
  expect(campusVisits('west')).toEqual([])
})
it('does not read a guest directory or its filter structure', async () => {
  const { page, requests } = await mount(
    'catalog',
    ({ url }) => request(url),
    {},
    ['catalog'],
    true,
  )
  await page.perform('filters')
  expect(requests).toEqual([])
})
it('does not restore revealed contact details after a background transition', async () => {
  const { page, model } = await mount(
    'subject',
    ({ url }) => {
      if (url.pathname.endsWith('/homepage')) {
        const revealed = url.searchParams.get('reveal_contacts') === 'true'
        return [
          200,
          {
            profile: { ...profile, email: revealed ? 'late@example.invalid' : '***' },
            contacts_available: true,
            contacts_revealed: revealed,
            page_visibility: 'visible',
          },
        ]
      }
      return request(url)
    },
    target,
  )
  const { clearViews } = await import('../../runtime/session')
  const pending = page.perform('toggleContacts')
  clearViews('background')
  await pending
  expect(JSON.stringify(model())).not.toContain('late@example.invalid')
  expect(JSON.stringify(model())).not.toContain('Computing')
})
it('reprojects comparison bands when the locale changes without another read', async () => {
  const { page, model, requests } = await mount('compare', ({ url }) => request(url), {
    school: 'west',
    kind: 'teacher',
    id: 't',
  })
  const { ui } = await import('../../runtime/i18n')
  const before = requests.length
  ui.msg['academic.ratings.quality.level4'] = 'Translated quality'
  await page.perform('project')
  expect(JSON.stringify(model().rows)).toContain('Translated quality')
  expect(requests).toHaveLength(before)
})

it('projects only approved bands into the subject radar, including term and locale changes', async () => {
  const { page, model, requests } = await mount(
    'subject',
    ({ url }) =>
      url.pathname.endsWith('/summary')
        ? [200, { ...summary, recommendation: 'unrated' }]
        : request(url),
    target,
  )
  expect(model().radar).toEqual([{ id: 'subject', values: [4, 4, 3, 5, 2] }])
  expect(JSON.stringify(model())).not.toMatch(/averages|1\.65/)
  await page.perform('termStats', { value: 'spring' })
  expect(model().radar).toEqual([])
  expect(model().bars).toEqual([])
  await page.perform('termStats', { value: '' })
  const before = requests.length
  await page.perform('project')
  expect(requests).toHaveLength(before)
  expect(model().radar).toEqual([{ id: 'subject', values: [4, 4, 3, 5, 2] }])
  expect(JSON.stringify(model())).not.toMatch(/averages|1\.65/)
})

const options = ['a', 'b', 'c', 'd', 'e'].map((id, i) => ({
  ...teacher, id, name: id.toUpperCase(), short_code: String(1000000001 + i),
}))
function comparison({ url }: Request): [number, unknown] {
  if (!url.pathname.endsWith('/summaries')) return [200, { items: options }]
  return [
    200,
    {
      items: options.map(({ id }) => ({
        ...summary,
        target_id: id,
        target_kind: url.searchParams.get('target_kind'),
        recommendation: id === 'c' ? 'unrated' : 'recommended',
        terms: id === 'b' ? [] : [{
          ...summary.terms[0], averages: { ...averages, quality: 2.125 },
        }],
      })).reverse(),
    },
  ]
}
it('keeps radar and accessible table in sync for precise scores, sparse terms and missing verdicts', async () => {
  const { page, model, requests } = await mount('compare', comparison, { id: 'a' })
  await page.perform('add', { id: 'c' })
  await page.perform('add', { id: 'b' })
  expect(model().radar).toMatchObject([
    { name: 'A', values: [4, 4, 3, 5, 2] },
    { name: 'B', values: [4, 4, 3, 5, 2] },
  ])
  const before = requests.length
  await page.perform('mode', { value: 'scores' })
  expect(model().radar).toMatchObject([
    { name: 'A', values: [1.65, 4.2, 3, 5, 2] },
    { name: 'B', values: [1.65, 4.2, 3, 5, 2] },
  ])
  expect(model().rows).toMatchObject([
    { values: [{ level: '1.65' }, { level: '' }, { level: '1.65' }] },
    { values: [{ level: '4.20' }, { level: '' }, { level: '4.20' }] },
    { values: [{ level: '3.00' }, { level: '' }, { level: '3.00' }] },
    { values: [{ level: '5.00' }, { level: '' }, { level: '5.00' }] },
    { values: [{ level: '2.00' }, { level: '' }, { level: '2.00' }] },
  ])
  await page.perform('range', { value: 'spring' })
  expect(model().radar).toEqual([{ id: 'a', name: 'A', values: [1.65, 2.125, 3, 5, 2] }])
  expect(model().rows).toContainEqual(expect.objectContaining({
    values: [{ id: 'a', level: '2.13' }, { id: 'c', level: '' }, { id: 'b', level: '' }],
  }))
  await page.perform('mode', { value: 'levels' })
  expect(model().radar).toMatchObject([{ values: [2, 2, 3, 5, 2] }])
  expect(JSON.stringify(model())).not.toMatch(/averages|1\.65/)
  expect(requests).toHaveLength(before)
})

it('adds across page instances, caps each kind, consumes a seed once and clears on scope loss', async () => {
  const { page, model, settled, session, requests } = await mount('compare', comparison, { id: 'a' })
  const { clearViews } = await import('../../runtime/session')
  async function enter(query: Record<string, string> = {}) {
    page.onUnload()
    page.onLoad(query)
    page.onShow()
    await settled()
    expect(model().items).toBeDefined()
  }
  await enter({ id: 'b' })
  expect(model().items).toMatchObject([{ id: 'a' }, { id: 'b' }])
  expect(requests.filter((r) => r.url.pathname.endsWith('/summaries')).at(-1)?.url.searchParams.get('ids')).toBe('a,b')
  await page.perform('remove', { id: 'b' })
  page.onHide()
  page.onShow()
  await settled()
  expect(model().items).toMatchObject([{ id: 'a' }])
  await enter({ id: 'a', kind: 'teacher' })
  expect(model().items).toMatchObject([{ id: 'a' }])
  await enter({ school: 'west' })
  expect(model().items).toEqual([])
  await enter({ id: 'b' })
  for (const id of ['c', 'd']) await page.perform('add', { id })
  await enter({ id: 'e' })
  expect(model().items).toMatchObject([{ id: 'a' }, { id: 'b' }, { id: 'c' }, { id: 'd' }])
  await page.perform('clear')
  await enter({ kind: 'teacher' })
  expect(model().items).toMatchObject([{ id: 'a' }])
  page.onHide()
  session.principal = { ...member, id: 'another' }
  await enter({ kind: 'teacher' })
  expect(model().items).toEqual([])
  for (const reason of ['school', 'access', 'forbidden', 'session'] as const) {
    await enter({ id: 'a' })
    expect(model().items).toHaveLength(1)
    page.onHide()
    clearViews(reason)
    await enter()
    expect(model().items).toEqual([])
  }
})

const scores = { quality: 5, grading: 4, difficulty: 3, workload: 2, recommendation: 4 }
const courseForm = {
  title: 'Draft title', body: 'Only on this device', term: 'spring',
  ...Object.fromEntries(Object.entries(scores).map(([key, value]) => [key, String(value)])),
}
const composerData = {
  target_id: 'c', teachers: [], terms: [{ id: 'spring', name: 'Spring' }], term_teacher_ids: { spring: [] },
}
it.each(['save', 'publish', 'incomplete'])('E07-045 I02-003 E13-001 retry preserves all inputs after %s', async (action) => {
  const { page, requests, state, settled } = await mount('editor',
    ({ method }) => method === 'GET' ? [200, composerData] : [500, { code: 'internal' }],
    { school: 'west', kind: 'course', id: 'c' })
  const values = { ...courseForm, quality: action === 'incomplete' ? '' : '5' }
  page.context!.fill(values)
  await page.perform(action === 'save' ? 'save' : 'publish')
  expect(state.error).toBeTruthy()
  page.retry()
  await settled()
  expect(page.context!.form).toMatchObject(values)
  expect(requests.filter((r) => r.method === 'GET')).toHaveLength(1)
  if (action === 'save') {
    await page.perform('save')
    const writes = requests.filter((r) => r.method === 'POST')
    expect(writes).toHaveLength(2)
    expect(writes[0].key).toBeTruthy()
    expect(writes[0].key).toBe(writes[1].key)
  }
  page.onUnload()
})
it.each(['edit', 'save', 'republish'])('E07-048 I02-004 explicitly clears both fields on %s', async (mode) => {
  const row = { id: 'r', short_code: '1234567890', mine: true, kind: 'course', target_kind: 'course',
    school: 'west', target_id: 'c', state: mode === 'edit' ? 'published' : 'withdrawn',
    edit_until: '2099-01-01', can_republish: true, revision: 3, body: 'Existing', term_id: 'spring',
    ratings: scores, grade: { scale: 'percent', value: 91 }, assessment_method: 'mixed' }
  const { page, requests } = await mount('editor', () => [200, row], { review: 'r' })
  page.context!.fill({ scale: 'none', assessment: 'none' })
  await page.perform('publish', { mode })
  const write = requests.at(-1)!
  expect(write.method).toBe(mode === 'edit' ? 'PATCH' : 'POST')
  const body = write.body as { input?: unknown }
  const input = body.input ?? body
  expect(input).toMatchObject({ clear_grade: true, clear_assessment: true })
  expect(input).not.toHaveProperty('grade')
  expect(input).not.toHaveProperty('assessment_method')
  page.onUnload()
})
it.each(['saveReply', 'reply'])('E07-046 E07-047 keeps action text and reuses the %s key', async (action) => {
  const row = { id: 'r', short_code: '1234567890', mine: true, school: 'west', target_id: 'c',
    target_kind: 'course', kind: 'course', state: 'published', body: 'Original', revision: 1 }
  const { page, requests, model } = await mount('review', ({ url, method }) => {
    if (method === 'POST') return [500, { code: 'internal' }]
    return [200, url.pathname.endsWith('/replies') ? { items: [] } : row]
  }, { code: row.short_code })
  await page.perform('select', { value: 'request_edit' })
  const draft = { content: 'Local text', reason: 'Reason', body: 'Reply' }
  page.context!.fill(draft)
  await page.perform('vote', { vote: '1' })
  await page.perform('conflict')
  expect(page.context!.form).toMatchObject(draft)
  expect(model().selected).toBe('request_edit')
  await page.perform(action)
  await page.perform(action)
  const writes = requests.filter((r) => r.method === 'POST')
  expect(writes).toHaveLength(2)
  expect(writes[0].key).toBeTruthy()
  expect(writes[0].key).toBe(writes[1].key)
  page.onUnload()
})
it('E06-001 I02-007 restores ready after a failed first category and keeps the next page on retry', async () => {
  let failure = true
  const { page, state, requests, settled } = await mount('catalog', ({ url }) => {
    if (url.pathname.endsWith('/courses')) return [500, { code: 'internal' }]
    if (url.searchParams.has('cursor') && failure) return [500, { code: 'internal' }]
    return [200, { items: [{ id: 't', name: 'Teacher' }], facets: { departments: [] }, next_cursor: 'next' }]
  })
  expect(state.loadState).toBe('error')
  await page.perform('category', { value: 'teacher' })
  expect(state).toMatchObject({ ready: true, error: '', model: { items: [{ id: 't' }] } })
  await page.perform('more')
  expect(state.ready).toBe(true)
  failure = false
  page.retry()
  await settled()
  expect(requests.at(-1)?.url.searchParams.get('cursor')).toBe('next')
  page.onUnload()
})

it('B06-004 takes author action flags from the server, including expired withdrawals', async () => {
  const { reviewActions } = await import('./actions')
  const row = { mine: true, state: 'withdrawn', can_appeal: false, can_republish: false } as Schema['Review']
  expect(reviewActions(row)).toMatchObject({ edit: false, actions: ['delete'] })
  expect(reviewActions({ ...row, can_republish: true }).actions).toContain('republish')
  expect(reviewActions({ ...row, state: 'hidden' }).actions).not.toContain('appeal')
  expect(reviewActions({ ...row, state: 'hidden', can_appeal: true }).actions).toContain('appeal')
})
it('does not scan course reviews when opening or publishing a reply draft', async () => {
  const { page, requests } = await mount('editor', ({ method, body }) => {
    if (method === 'PATCH') return [200, { id: 'reply', kind: 'reply', target_kind: 'teacher', target_id: 'target',
      target_name: 'Tutor', school: 'west', revision: 2, parent_id: 'root', root_id: 'root', payload: { body: 'Reply', ...(body as object) } }]
    return [200, { id: 'reply', kind: 'reply', target_kind: 'teacher', target_id: 'target', target_name: 'Tutor',
      school: 'west', revision: 1, parent_id: 'root', root_id: 'root', payload: { body: 'Reply' } }]
  }, { draft: 'reply' })
  await page.perform('save')
  expect(requests.some((r) => r.url.pathname.endsWith('/reviews'))).toBe(false)
  page.onUnload()
})
it('E07-049 E13-005 clears explicit edit history and the unload warning when accepting the remote version', async () => {
  let remote = false
  const { page } = await mount('editor', ({ url, method }) => {
    if (url.pathname.endsWith('/composer')) return request(url)
    if (method === 'PATCH') { remote = true; return [409, { code: 'conflict' }] }
    return [200, { id: 'd', kind: 'mentor', school: 'west', target_id: 't', target_kind: 'teacher',
      target_name: 'Tutor', revision: remote ? 2 : 1, payload: { body: remote ? 'Latest' : 'Before' } }]
  }, { draft: 'd' })
  page.change({ currentTarget: { dataset: { field: 'body' } }, detail: { value: 'Mine' } } as unknown as Parameters<typeof page.change>[0])
  expect(wx.enableAlertBeforeUnload).toHaveBeenCalled()
  await page.perform('save')
  await page.perform('latest')
  await page.perform('useLatest')
  expect(page.context!.form.body).toBe('Latest')
  expect(page.draft).toBeUndefined()
  expect(wx.disableAlertBeforeUnload).toHaveBeenCalled()
  page.onUnload()
})
it('E07-051 clears verified enrollment and instructors on a different term', async () => {
  const { page, model } = await mount('editor', () => [200, { ...composerData,
    enrolled_term_id: 'spring', enrolled_teacher_ids: ['t'], teachers: [teacher], enrollment_status: 'enrolled',
    enrollment_verified: true, term_teacher_ids: { spring: ['t'] },
  }], { id: 'c', kind: 'course', school: 'west' })
  expect(model().enrollmentLocked).toBe(true)
  page.context!.fill({ term: 'fall' })
  await page.perform('term')
  expect(model()).toMatchObject({ enrollmentLocked: false, prefilled: false, teachers: [] })
  expect(page.context!.form.enrollment).toBe('unknown')
  expect(page.context!.flags.t).toBe(false)
  page.onUnload()
})
it('E06-011 E06-024 rebinds failed root actions and avoids retransmitting the dictionary', async () => {
  const { page, state, settled } = await mount('catalog', ({ url }) => url.searchParams.has('cursor')
    ? [500, { code: 'internal' }] : [200, { items: [], next_cursor: 'next' }])
  await page.perform('more')
  expect(state.error).toBeTruthy()
  page.onHide()
  const render = vi.spyOn(page, 'setData')
  page.onShow()
  await settled()
  expect(page.handlers?.more).toBeTypeOf('function')
  expect(render.mock.calls.some(([patch]) => Object.hasOwn(patch, 'msg'))).toBe(false)
  page.onUnload()
})
