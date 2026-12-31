// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { t, button, field, testId, set, mount } from './adminTestHarness'
import { deferred } from '../../../../packages/test-utils/deferred'
import type { components } from '@stuhelper/client-core'
import CatalogEditForm from './academic/CatalogEditForm.vue'
import TimetableView from './academic/TimetableView.vue'
import TeacherHomepageView from './academic/TeacherHomepageView.vue'
import {
  assignments,
  formatScheduleText,
  isMonday,
  scheduleCorrection,
  scheduleInputs,
  scheduleRow,
} from './academic/timetable'

const structured = {
  id: 'period',
  revision: 1,
  weekday: 2,
  start_period: 3,
  end_period: 4,
  weeks: [1, 3, 5],
  time_text: '',
  location: 'Room A',
}
const courseClass = {
  id: 'class',
  name: 'Lab',
  class_code: 'A',
  revision: 2,
  schedules: [structured],
  teachers: [{ id: 'tea', name: 'Tutor', short_code: '100', role: 'assistant' as const }],
  external_ref: '',
  status: 'active' as const,
  term_course_id: 'off',
}

it('E04-010 G01-001 preserves structured-only and non-parseable rows on location-only edits', () => {
  for (const time_text of ['', 'Mon 1-2 (1-16)']) {
    const row = scheduleRow({ ...structured, time_text })
    row.location = 'Room B'
    expect(scheduleInputs([row, {}])).toEqual([
      {
        time_text,
        location: 'Room B',
        weekday: 2,
        start_period: 3,
        end_period: 4,
        weeks: [1, 3, 5],
      },
    ])
    expect(scheduleInputs([{ ...row, weeks: [] }])).toBeUndefined()
  }
  expect(scheduleInputs([{ id: 'old', time_text: '' }])).toBeUndefined()
  expect(scheduleInputs([{ time_text: 'Unstructured' }])).toEqual([
    { time_text: 'Unstructured', location: '' },
  ])
})
it('E04-011 G01-003 matches roles by teacher id, defaulting only new assignments', () => {
  expect(assignments(['new', 'tea'], { tea: 'assistant' })).toEqual([
    { teacher_id: 'new', role: 'instructor' },
    { teacher_id: 'tea', role: 'assistant' },
  ])
})
it('E04-023 G01-002 renders term prerequisites instead of disabled pending queries or an editable form', async () => {
  const { host } = await mount(TimetableView, () => Response.json([]))
  await vi.waitFor(() => expect(testId(host, 'no-term')).toBeTruthy())
  expect(host.querySelector('.ant-skeleton')).toBeNull()
  expect(testId(host, 'timetable-week-one')).toBeNull()
  expect(button(host, 'page.timetable.save')).toBeUndefined()
})
it('E04-044 rejects calendar overflow even if it normalizes to a Monday', () => {
  expect(isMonday('2026-02-30')).toBe(false)
  expect(isMonday('2026-03-02')).toBe(true)
})
it('E04-013 G01-008 ignores a late save from another term and renders time inputs in a scrollable table', async () => {
  const delayed = deferred<Response>()
  const timetable = (term_id: string) => ({
    term_id,
    revision: 1,
    week_one_start: term_id === 'a' ? '2026-03-02' : '2026-09-07',
    timezone: 'UTC',
    periods: [{ number: 1, start: '08:00', end: '08:45' }],
  })
  let body: unknown
  const { host, rt } = await mount(TimetableView, async ({ pathname }, req) => {
    if (pathname.endsWith('/terms'))
      return Response.json([
        { id: 'a', name: 'A' },
        { id: 'b', name: 'B' },
      ])
    if (pathname.endsWith('/timetable')) {
      if (req.method === 'PUT') {
        body = await req.json()
        return delayed.promise
      }
      return Response.json(timetable(pathname.split('/').at(-2)!))
    }
    return Response.json({ items: [] })
  })
  await vi.waitFor(() => expect(testId(host, 'timetable-week-one')?.value).toBe('2026-03-02'))
  expect(field(host, 'input[placeholder="08:00"]').closest('table')?.style.width).toContain('460')
  set(field(host, 'input[name=reason]'), 'A only')
  button(host, 'page.timetable.save').click()
  await vi.waitFor(() => expect(body).toMatchObject({ expected_revision: 1, reason: 'A only' }))
  set(field(host, 'select'), 'b')
  await vi.waitFor(() => expect(testId(host, 'timetable-week-one')?.value).toBe('2026-09-07'))
  delayed.resolve(Response.json({ ...timetable('a'), revision: 2 }))
  await vi.waitFor(() => expect(rt.client.isMutating()).toBe(0))
  expect(testId(host, 'timetable-week-one').value).toBe('2026-09-07')
  expect(field(host, 'input[name=reason]').value).toBe('')
  expect(host.textContent).not.toContain(t('page.timetable.saved'))
})

it('E04-014/045 aborts an upload on teacher switch and ignores a late photo id', async () => {
  const delayed = deferred<Response>()
  const reads: string[] = []
  let signal: AbortSignal | undefined
  const { host } = await mount(TeacherHomepageView, ({ pathname }, req) => {
    reads.push(pathname)
    if (pathname.endsWith('/sites')) return Response.json({ items: [], available_adapters: [] })
    if (pathname.endsWith('/allowlist'))
      return Response.json({
        allowed_fields: [],
        allowed_domains: [],
        excluded_photo_sha256s: [],
        revision: 1,
      })
    if (pathname.endsWith('/teachers'))
      return Response.json({
        items: ['A', 'B'].map((id) => ({ id, name: 'Teacher ' + id, short_code: id })),
      })
    if (pathname.endsWith('/uploads')) {
      signal = req.signal
      return delayed.promise
    }
    const id = pathname.split('/').at(-2)
    return Response.json({
      teacher_id: id,
      teacher_name: id,
      controls: {
        rules: [],
        revision: 2,
        page_visibility: 'visible',
        override_photo_asset_id: 'old-' + id,
      },
    })
  })
  await vi.waitFor(() => expect(testId(host, 'allowlist-fields-customized')).toBeTruthy())
  expect(reads.some((p) => /teachers|matches|refresh-runs/.test(p))).toBe(false)
  host.querySelectorAll<HTMLElement>('[role=tab]')[2].click()
  const teacher = () => testId(host, 'controls-teacher-select')
  await vi.waitFor(() => expect(teacher().querySelectorAll('option')).toHaveLength(2))
  set(teacher(), 'A')
  await vi.waitFor(() => expect(host.textContent).toContain('old-A'))
  const file = testId(host, 'controls-override-photo-input')
  Object.defineProperty(file, 'files', {
    value: [new File(['photo'], 'test.png', { type: 'image/png' })],
  })
  file.dispatchEvent(new Event('change'))
  await vi.waitFor(() => expect(signal).toBeDefined())
  set(teacher(), 'B')
  await vi.waitFor(() => expect(host.textContent).toContain('old-B'))
  expect(signal?.aborted).toBe(true)
  delayed.resolve(Response.json({ asset_id: 'wrong-A' }))
  await new Promise((resolve) => setTimeout(resolve, 0))
  expect(host.textContent).not.toContain('wrong-A')
  expect(host.textContent).toContain('old-B')
})
it('G01-009 keeps course credit constraints and the hint in separate blocks associated with the same input', async () => {
  const structure = {
    slug: 'east',
    campuses: [],
    departments: [],
    categories: [],
    natures: [],
  } as unknown as components['schemas']['Structure']
  const view = defineComponent(
    () => () => h(CatalogEditForm, { kind: 'course', structure, campuses: [], campus: '' }),
  )
  const { host } = await mount(view, () => Response.json({ items: [] }))
  const credits = () => field(host, '#entry-credits')
  field(host, '.credits-field input[type=checkbox]').click()
  await nextTick()
  set(credits(), '-1')
  await nextTick()
  expect(credits().getAttribute('aria-invalid')).toBe('true')
  expect(credits().getAttribute('aria-describedby')).toContain('credits-hint')
  expect(host.querySelector('.credits-field > div #credits-hint')?.textContent).toBe(
    t('page.catalog.creditsHint'),
  )
  expect(host.querySelector('.credits-field .ant-form-item-extra')).toBeNull()
  set(credits(), '2.5')
  await nextTick()
  expect(credits().getAttribute('aria-invalid')).toBe('false')
})

async function mountClassEditor() {
  let cls = courseClass
  const writes: unknown[] = []
  const { host } = await mount(TimetableView, async ({ pathname }, req) => {
    if (pathname.endsWith('/terms')) return Response.json([{ id: 'spring', name: 'Spring' }])
    if (pathname.endsWith('/structure')) return Response.json({ campuses: [], departments: [] })
    if (pathname.endsWith('/timetable')) return Response.json({ revision: 0, periods: [] })
    if (pathname.endsWith('/offerings'))
      return Response.json({ items: [{ id: 'off', course_id: 'course', status: 'active', classes: [cls] }] })
    if (req.method === 'PUT') {
      writes.push([pathname.split('/').at(-1), await req.json()])
      cls = { ...cls, revision: cls.revision + 3, name: 'Lab ' + writes.length }
      return Response.json(cls)
    }
    return Response.json({ items: [] })
  })
  await vi.waitFor(() => expect(host.querySelectorAll('[role=tab]')).toHaveLength(2))
  host.querySelectorAll<HTMLElement>('[role=tab]')[1].click()
  await vi.waitFor(() => expect(host.textContent).toContain('Tutor'))
  async function open(kind: string) {
    const label = t('page.timetable.offerings.' + kind)
    const edit = [...host.querySelectorAll('button')].find((el) => el.textContent?.includes(label))
    edit!.click()
    await nextTick()
  }
  return { host, writes, open }
}

it('compares shorthand periods and parenthesized weeks without treating notes as schedules', () => {
  const row = { weekday: 1, start_period: 1, end_period: 2, weeks: Array.from({ length: 16 }, (_, i) => i + 1) }
  for (const time_text of ['周一1-2节2-8周', '周一 1-2节（2-8周）', '周一第1-2节(2-8周)', '周一1-2节（第2-8周）']) {
    expect(scheduleCorrection({ ...row, time_text })).toBe('周一 第1-2节 第1-16周')
  }
  for (const time_text of ['周一1-2节（2-8周单）', '周一1-2节（2-8周）(单)']) {
    expect(scheduleInputs([{ ...row, time_text }])).toBeUndefined()
    expect(scheduleCorrection({ ...row, time_text, weeks: [3, 5, 7] })).toBeUndefined()
  }
  expect(scheduleInputs([{ ...row, time_text: '待教务处通知' }])).toHaveLength(1)
})

it('flags a conflicting week range and regenerates the text from the selected weeks', async () => {
  const { host, writes, open } = await mountClassEditor()
  await open('schedules')
  const text = field(host, 'aside input')
  const save = field(host, 'aside .ok')
  set(text, '周二第3-4节，1、3、5周')
  await nextTick()
  expect(save.disabled).toBe(false)
  set(text, '周二第3-4节，1-16周')
  await nextTick()
  expect(save.disabled).toBe(true)
  set(text, '周三3-4节（1-16周）')
  await nextTick()
  const suggested = formatScheduleText(2, 3, 4, [1, 3, 5])
  expect(host.querySelector('aside .ant-alert')?.textContent).toContain(suggested)
  button(host, 'page.timetable.offerings.useSchedule').click()
  await nextTick()
  expect(text.value).toBe(suggested)
  expect(save.disabled).toBe(false)
  save.click()
  await vi.waitFor(() => expect(writes).toEqual([
    ['schedules', { expected_revision: 2, schedules: [{
      weekday: 2, start_period: 3, end_period: 4, weeks: [1, 3, 5], time_text: suggested, location: 'Room A',
    }] }],
  ]))
})

it('E04-012 chains class revisions across teacher and structured schedule saves', async () => {
  const { host, writes, open } = await mountClassEditor()
  for (const kind of ['teachers', 'schedules', 'teachers']) {
    await open(kind)
    field(host, 'aside .ok').click()
    await vi.waitFor(() => expect(host.querySelector('aside')).toBeNull())
    expect(host.textContent).toContain('Lab ' + writes.length)
  }
  const teachers = [{ teacher_id: 'tea', role: 'assistant' }]
  expect(writes).toEqual([
    ['assignments', { expected_revision: 2, assignments: teachers }],
    ['schedules', { expected_revision: 5, schedules: [{
      weekday: 2, start_period: 3, end_period: 4, weeks: [1, 3, 5], time_text: '', location: 'Room A',
    }] }],
    ['assignments', { expected_revision: 8, assignments: teachers }],
  ])
})

it('E04-016/039 uses the same idempotency key only for the same timetable and clears saved state on edit', async () => {
  const keys: (string | null)[] = []
  const initial = {
    revision: 2,
    term_id: 'a',
    week_one_start: '2026-03-02',
    timezone: 'UTC',
    periods: [{ number: 1, start: '08:00', end: '08:45' }],
  }
  const { host } = await mount(TimetableView, ({ pathname }, request) => {
    if (pathname.endsWith('/terms')) return Response.json([{ id: 'a', name: 'Spring' }])
    if (pathname.endsWith('/timetable')) {
      if (request.method !== 'PUT') return Response.json(initial)
      keys.push(request.headers.get('Idempotency-Key'))
      if (keys.length < 3) return Response.json({ code: 'internal' }, { status: 503 })
      return Response.json({ ...initial, week_one_start: '2026-03-09', revision: 3 })
    }
    return Response.json({ items: [] })
  })
  await vi.waitFor(() => expect(testId(host, 'timetable-week-one')?.value).toBe('2026-03-02'))
  for (let i = 0; i < 3; i++) {
    if (i === 2) set(testId(host, 'timetable-week-one'), '2026-03-09')
    button(host, 'page.timetable.save').click()
    await vi.waitFor(() => expect(keys).toHaveLength(i + 1))
  }
  expect(keys[0]).toBeTruthy()
  expect(keys[1]).toBe(keys[0])
  expect(keys[2]).not.toBe(keys[1])
  await vi.waitFor(() => expect(host.textContent).toContain(t('page.timetable.saved')))
  set(testId(host, 'timetable-week-one'), '2026-03-16')
  await nextTick()
  expect(host.textContent).not.toContain(t('page.timetable.saved'))
})
