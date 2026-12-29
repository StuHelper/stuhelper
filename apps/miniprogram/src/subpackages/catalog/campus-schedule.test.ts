import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import portalMarkup from './portal.wxml?raw'
import type { Binding, screen } from '../../runtime/page'

const loaders = {
  portal: () => import('./portal'),
  campusDirectory: () => import('./campusDirectory'),
  discover: () => import('../../pages/discover'),
  schedule: () => import('./schedule'),
}
type Request = { url: URL; method: string; body: unknown }
const member = {
  id: 'member',
  display_name: 'Student',
  grants: [],
  permissions: [],
  closure_effective_at: null,
  consent_required: false,
}
const course = { id: 'c', name: 'Analysis', short_code: '1234567890', course_code: 'A' }
const meeting = {
  id: 'mt',
  start_period: 1,
  end_period: 2,
  weekday: 7,
  weeks: [1, 17],
  location: 'Lab',
}
const items = [
  {
    course_name: 'Analysis',
    course_short_code: course.short_code,
    enrollment: { id: 'manual', source: 'manual', course_id: 'c', teachers: [{ name: 'Teacher' }] },
    meetings: [meeting],
  },
  {
    course_name: 'Other',
    enrollment: { id: 'sync', source: 'synced', course_id: 'd', teachers: [] },
    meetings: [{ ...meeting, start_period: 2, id: 'overlap' }],
  },
  {
    course_name: 'Independent',
    enrollment: { id: 'tbd', source: 'synced', course_id: 'e', teachers: [] },
    meetings: [
      { ...meeting, weekday: 50, weeks: [9999999], end_period: 99999999, time_text: 'TBD' },
    ],
  },
]
const timetable = {
  week_one_start: '2099-01-05',
  timezone: 'Asia/Shanghai',
  term_id: 'a',
  periods: [
    { number: 1, start: '08:10', end: '08:55' },
    { number: 2, start: '09:00', end: '09:50' },
  ],
}
function reply({ url }: Request): unknown {
  const path = url.pathname
  if (path.endsWith('/terms'))
    return [
      { id: 'a', name: 'Spring' },
      { id: 'b', name: 'Fall' },
    ]
  if (path.endsWith('/next-class-day')) return { state: 'unavailable', items: [] }
  if (path.endsWith('/schedule')) return { items, timetable }
  if (path.endsWith('/courses'))
    return { items: [course], next_cursor: url.searchParams.has('cursor') ? '' : 'next' }
  if (path.endsWith('/schools/west'))
    return { slug: 'west', name: 'West', departments: [{ name: 'Math', id: 'math' }] }
  if (path.endsWith('/offerings'))
    return [
      {
        course_id: 'c',
        term_id: 'a',
        classes: [{ id: 'cls', name: 'Section A', teachers: [{ id: 't', name: 'Ada' }] }],
      },
      {
        course_id: 'c',
        term_id: 'b',
        classes: [{ id: 'wrong', name: 'Wrong term', teachers: [] }],
      },
    ]
  if (path.endsWith('/auth/session')) return member
  return {}
}
async function mount(
  name: keyof typeof loaders,
  {
    guest = false,
    section = '',
    caps = ['catalog'],
    hold = '',
    deny = '',
    offlineOnce = '',
    purpose = 'explicit_export',
    cache = 'no-store',
  } = {},
) {
  const calls: Request[] = []
  const holds: (() => void)[] = []
  const register = vi.fn<(page: ReturnType<typeof screen> & Binding) => void>()
  const fs = { writeFileSync: vi.fn(), unlink: vi.fn() }
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  vi.stubGlobal('wx', {
    showToast: vi.fn(),
    navigateTo: vi.fn(),
    reLaunch: vi.fn(),
    switchTab: vi.fn(),
    setStorageSync: vi.fn(),
    setClipboardData: vi.fn(),
    pageScrollTo: vi.fn(),
    env: { USER_DATA_PATH: '/tmp' },
    getFileSystemManager: () => fs,
    shareFileMessage: vi.fn(),
    request(o: WechatRequestOptions) {
      const req = {
        url: new URL(o.url),
        method: o.header['X-HTTP-Method-Override'] || o.method,
        body: o.data && JSON.parse(new TextDecoder().decode(o.data)),
      }
      calls.push(req)
      const path = req.url.pathname
      const refused = deny && path.endsWith(deny)
      if (offlineOnce && path.endsWith(offlineOnce)) {
        offlineOnce = ''
        queueMicrotask(() => o.fail({ errMsg: 'offline' }))
        return { abort: vi.fn() }
      }
      const calendar = path.endsWith('calendar.ics')
      const send = () =>
        o.success({
          statusCode: refused ? 403 : req.method === 'DELETE' ? 204 : 200,
          header: {
            'Content-Type': calendar ? 'text/calendar; charset=utf-8' : 'application/json',
            ...(calendar
              ? { 'Cache-Control': cache, 'X-StuHelper-Delivery-Purpose': purpose }
              : {}),
          },
          data: new TextEncoder().encode(
            calendar
              ? 'BEGIN:VCALENDAR'
              : JSON.stringify(refused ? { code: 'forbidden' } : reply(req)),
          ).buffer,
        })
      if (hold && path.endsWith(hold)) holds.push(send)
      else queueMicrotask(send)
      return { abort: vi.fn() }
    },
  })
  const { session, clearViews } = await import('../../runtime/session')
  Object.assign(session, {
    school: 'east',
    principal: guest ? undefined : member,
    capabilities: caps,
    schools: ['east', 'west'].map((slug) => ({ slug, name: slug, status: 'active' })),
  })
  await loaders[name]()
  const state: Record<string, unknown> = {}
  const page = Object.assign(register.mock.calls[0][0], {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, done?: () => void) {
      Object.assign(state, patch)
      done?.()
    },
  })
  page.onLoad({ school: 'west', section, url: 'https://invalid.example/' })
  page.onShow()
  await vi.waitFor(
    () => {
      expect(state.loadState).toMatch(/^(ready|error)$/)
      expect(state.busy).toBe(false)
    },
    { interval: 5 },
  )
  const model = () => state.model as Record<string, unknown>
  return { page, state, calls, model, fs, holds, clearViews }
}
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

it('exposes a guest portal without fetching school data and only copies known product URLs', async () => {
  const home = await mount('discover', { guest: true })
  expect(home.model().links).toEqual(expect.arrayContaining([expect.objectContaining({ value: 'campusDirectory' })]))
  expect(home.calls).toHaveLength(0)
  home.page.onUnload()
  const { page, model, calls } = await mount('portal', { guest: true })
  expect(model()).toMatchObject({ developer: false })
  for (const [value, host] of [
    ['api', 'newapi.stuhelper.com'],
    ['store', 'store.stuhelper.org'],
  ]) {
    await page.perform('selectProduct', { value })
    expect(model().points).toHaveLength(6)
    await page.perform('copySite', { url: 'https://invalid.example/' })
    expect(wx.setClipboardData).toHaveBeenLastCalledWith({ data: 'https://' + host })
  }
  await page.perform('selectProduct', { value: 'platform' })
  await page.perform('copySite')
  expect(wx.setClipboardData).toHaveBeenCalledTimes(2)
  expect(model().points).toHaveLength(4)
  expect(calls).toHaveLength(0)
})

it('uses the directory URI, filters and pages within the selected department only', async () => {
  const { page, model, calls, state } = await mount('campusDirectory')
  expect(state.error).toBe('')
  expect(model().departments).toMatchObject([{ id: 'math' }])
  await page.perform('pickDepartment', { value: 'math' })
  page.context!.fill({ q: '  Algebra ' })
  await page.perform('search')
  await page.perform('more')
  const last = calls.at(-1)!.url
  expect(last.pathname).toBe('/api/v1/schools/west/courses')
  expect(Object.fromEntries(last.searchParams)).toMatchObject({
    department_id: 'math',
    q: 'Algebra',
    cursor: 'next',
  })
  const before = calls.length
  await page.perform('pickDepartment', { value: 'unknown' })
  expect(calls).toHaveLength(before)
  expect(calls.every(({ url }) => url.pathname.startsWith('/api/v1/schools/west'))).toBe(true)
})

it('projects ISO weeks, conflicts, missing times and the weekday filter without fetching', async () => {
  const { model, page, calls } = await mount('schedule')
  const before = calls.length
  expect(model()).toMatchObject({
    week: 1,
    maxWeek: 17,
    mode: 'grid',
    lessons: 2,
    items: [{ id: 'tbd' }],
  })
  expect(JSON.stringify(model().rows)).toContain('08:10–09:50')
  expect(JSON.stringify(model().rows)).toContain('Other')
  expect(model().columns).toHaveLength(7)
  await page.perform('changeWeek', { value: 'next' })
  expect(model()).toMatchObject({ week: 2, lessons: 0 })
  await page.perform('toggleWeeks')
  expect(model().weeks).toHaveLength(17)
  await page.perform('pickWeek', { value: '17' })
  expect(model()).toMatchObject({ week: 17, lessons: 2 })
  await page.perform('pickWeek', { value: '999999' })
  expect(model().week).toBe(17)
  await page.perform('changeWeek', { value: 'current' })
  await page.perform('changeWeek', { value: 'prev' })
  expect(model().week).toBe(1)
  await page.perform('switchMode', { value: 'list' })
  expect(model().items).toHaveLength(3)
  await page.perform('pickDay', { value: '7' })
  expect(model().items).toHaveLength(2)
  const { setLocale } = await import('../../runtime/i18n')
  await setLocale('ar-EG')
  expect(model().dayOptions).not.toEqual([])
  expect(calls).toHaveLength(before)
})

it('chooses a term offering, sends its instructors once and refreshes both schedule views', async () => {
  const { page, calls, model, holds } = await mount('schedule', { hold: '/enrollments' })
  await page.perform('openAdd')
  await page.perform('chooseCourse', { course: 'c' })
  expect(model().classes).toMatchObject([{ id: 'cls' }])
  expect(calls.at(-1)!.url.searchParams.get('term_id')).toBe('a')
  await page.perform('chooseClass', { value: 'cls' })
  const pending = page.perform('enroll', { course: 'c' })
  await page.perform('enroll', { course: 'c' })
  await vi.waitFor(() => expect(holds).toHaveLength(1), { interval: 5 })
  expect(calls.filter((r) => r.method === 'POST').map((r) => r.body)).toEqual([
    { school: 'west', term_id: 'a', course_id: 'c', class_id: 'cls', teacher_ids: ['t'] },
  ])
  holds[0]()
  await pending
  expect(model().adding).toBe(false)
  for (const end of ['/schedule', '/next-class-day'])
    expect(calls.filter((r) => r.url.pathname.endsWith(end))).toHaveLength(2)
})

it('only drops a confirmed manual row, and hands off the selected calendar with cleanup', async () => {
  const { page, model, calls, fs, state } = await mount('schedule')
  for (const id of ['sync', 'unknown', 'manual']) {
    await page.perform('requestDrop', { id })
    await page.perform('cancelDrop')
    await page.perform('drop', { id })
  }
  expect(calls.some((r) => r.method === 'DELETE')).toBe(false)
  await page.perform('requestDrop', { id: 'manual' })
  expect(model().dropMessage).toContain('Analysis')
  await page.perform('drop')
  expect(calls.filter((r) => r.method === 'DELETE')).toHaveLength(1)
  await page.perform('calendar')
  expect(state.error).toBe('')
  expect(calls.at(-1)!.url.pathname).toBe('/api/v1/me/schedule/terms/a/calendar.ics')
  expect(wx.shareFileMessage).toHaveBeenCalledOnce()
  expect(fs.unlink).toHaveBeenCalledOnce()
})

it('keeps disabled and denied pages inert and clears late class choices in the background', async () => {
  const disabled = await mount('schedule', { caps: [] })
  expect(disabled.calls).toHaveLength(0)
  disabled.page.onUnload()
  vi.resetModules()
  const denied = await mount('schedule', { deny: '/me/schedule' })
  expect(denied.state.error).toBeTruthy()
  expect(denied.model().items).toBeUndefined()
  denied.page.onUnload()
  vi.resetModules()
  const { page, holds, clearViews, model } = await mount('schedule', { hold: '/offerings' })
  await page.perform('openAdd')
  const pending = page.perform('chooseCourse', { course: 'c' })
  await vi.waitFor(() => expect(holds).toHaveLength(1), { interval: 5 })
  clearViews('background')
  holds[0]()
  await pending
  expect(model()).toEqual({})
})

it('limits successful course and teacher visits to this visible school session', async () => {
  const { page, model, clearViews } = await mount('portal', { section: 'tools' })
  const { recordCampusVisit } = await import('../../pages/discover-visits')
  for (let n = 0; n < 7; n++) {
    recordCampusVisit({
      school: 'west',
      kind: 'teacher',
      code: String(1234567890 + n),
      title: 'Faculty ' + n,
    })
  }
  recordCampusVisit({ school: 'west', kind: 'teacher', code: '1234567892', title: 'Updated' })
  await page.perform('project')
  expect(model().visits).toHaveLength(6)
  expect((model().visits as { title: string }[])[0].title).toBe('Updated')
  clearViews('background')
  expect(model().visits).toBeUndefined()
})

it('re-enters through the chosen active school and discards the previous term', async () => {
  const { page, calls } = await mount('schedule')
  expect(
    calls.filter((c) => c.url.pathname.endsWith('/me/schedule'))[0].url.searchParams.get('school'),
  ).toBe('west')
  await page.perform('pickSchool', { value: 'unknown' })
  expect(wx.reLaunch).not.toHaveBeenCalled()
  await page.perform('pickSchool', { value: 'east' })
  expect(wx.reLaunch).toHaveBeenCalledWith({ url: '/subpackages/catalog/schedule?school=east' })
})

it('keeps the school date across DST and clamps dates outside the academic term', async () => {
  const { weekCalendar } = await import('./scheduleWeek')
  const table = {
    ...timetable,
    revision: 1,
    school_id: 'west',
    timezone: 'America/New_York',
    week_one_start: '2026-03-02',
  }
  const next = {
    time_zone: table.timezone,
    state: 'empty' as const,
    reason: '',
    date: null,
    today_items: [],
    tomorrow_items: [],
    items: [],
  }
  const active = (today_date: string) => weekCalendar(table, { ...next, today_date }, 16)
  expect(active('2026-03-09')).toMatchObject({ week: 2, today: 1 })
  expect(active('2026-03-01').week).toBe(1)
  expect(active('2026-07-12').week).toBe(16)
  expect(active('2026-07-12').today).toBeUndefined()
  expect(weekCalendar({ ...table, week_one_start: '2026-02-31' }, next, 16)).toEqual({ week: 1 })
})

it('keeps quick links available without fetching the portal or department directory on launch', async () => {
  const caps = ['catalog', 'groups', 'search', 'favorites', 'wiki', 'reviews']
  const { calls, model, page } = await mount('discover', { caps })
  expect(calls.map((r) => r.url.pathname).sort()).toEqual([
    '/api/v1/me/next-class-day',
    '/api/v1/schools/west/courses',
  ])
  expect(model().links).toHaveLength(4)
  page.onUnload()
  const portal = await mount('portal', { caps, section: 'tools' })
  expect(portal.calls).toHaveLength(0)
  expect(portalMarkup).toMatch(/wx:for="{{model.tools}}".*data-route="{{item.value}}".*bindtap="link"/)
  expect(portalMarkup).toContain('wx:for="{{model.visits}}"')
  expect(portal.model().tools).toEqual(
    expect.arrayContaining([expect.objectContaining({ value: 'favorites' })]),
  )
})

it('retries a failed upcoming day separately and never exposes data before the term request succeeds', async () => {
  const { page, model, state, calls } = await mount('schedule', { offlineOnce: '/next-class-day' })
  expect(state.ready).toBe(true)
  expect(model().rows).toHaveLength(2)
  await page.perform('retryNext')
  expect(model().next).toMatchObject({ state: 'unavailable' })
  expect(calls.filter((r) => r.url.pathname.endsWith('/schedule'))).toHaveLength(1)
  page.onUnload()
  vi.resetModules()
  const failed = await mount('schedule', { offlineOnce: '/me/schedule' })
  expect(failed.state.ready).toBe(false)
  await failed.page.perform('openAdd')
  await failed.page.perform('enroll', { course: 'c' })
  expect(failed.calls.some((r) => r.method === 'POST' || r.url.pathname.endsWith('/courses'))).toBe(
    false,
  )
  await failed.page.perform('load')
  expect(failed.model().lessons).toBe(2)
})

it.each([
  { purpose: 'memory_only', cache: 'no-store' },
  { purpose: 'explicit_export', cache: 'private' },
])('never materializes an unapproved calendar ($purpose, $cache)', async (options) => {
  const { page, state, fs } = await mount('schedule', options)
  const read = vi.spyOn(Response.prototype, 'arrayBuffer')
  try {
    await page.perform('calendar')
    if (options.purpose === 'memory_only') {
      expect(read).toHaveBeenCalledOnce()
      const bytes = new Uint8Array(await read.mock.results[0].value)
      expect(bytes).toHaveLength('BEGIN:VCALENDAR'.length)
      expect(bytes.every((n) => n === 0)).toBe(true)
    }
  } finally {
    read.mockRestore()
  }
  expect(state.error).toBeTruthy()
  expect(fs.writeFileSync).not.toHaveBeenCalled()
  expect(wx.shareFileMessage).not.toHaveBeenCalled()
})
