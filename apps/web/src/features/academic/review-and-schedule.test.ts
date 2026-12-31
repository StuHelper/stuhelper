// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, effectScope, h, nextTick, ref } from 'vue'
import { RouterView } from 'vue-router'
import { createShell } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { deferred } from '../../../../../packages/test-utils/deferred'
import { answerConfirm, question } from '../../shared/ui/confirm'
import { hasLeaveWarning } from '../../shared/composables/leave'
import { createCompareStore } from '../compare/state'
import { useReviewAPI, type Review, type Schema } from './api'
import { currentTermWeek, layoutLessons, type ScheduleLesson } from './scheduleApi'
import { ratingLevel } from './ratings/levels'
import { useReviewActions, reviewCourseFields } from './reviewActions'
import { useReviewDraft } from './reviewDraft'

let stop: (() => void) | undefined
afterEach(() => {
  answerConfirm(false)
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  vi.useRealTimers()
  history.replaceState({}, '', '/')
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
})

async function setup<T>(make: () => T) {
  let value!: T
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const page = defineComponent(() => {
    value = make()
    return () => h('div')
  })
  const app = createShell(defineComponent(() => () => h(RouterView)),
    [{ path: '/', component: page, meta: { title: 'common.home' } }], messages, {})
  stop = () => app.unmount()
  app.mount(document.createElement('div'))
  await app.config.globalProperties.$router.isReady()
  await nextTick()
  return { value, router: app.config.globalProperties.$router }
}

it('F02-002 E01-036 E14-008 places inclusive conflicts in equal logical lanes and reuses adjacent lanes', () => {
  const lesson = (key: string, start: number, end: number, weekday = 1, weeks = [1]) =>
    ({ key, start, end, weekday, weeks }) as ScheduleLesson
  const rows = layoutLessons([
    lesson('first', 1, 2), lesson('same', 1, 2), lesson('partial', 2, 3),
    lesson('next', 3, 3), lesson('alone', 4, 5), lesson('other', 2, 3, 2), lesson('later', 1, 2, 1, [2]),
  ], 1)
  expect(rows.map(({ key, lane, columns }) => [key, lane, columns])).toEqual([
    ['first', 0, 3], ['same', 1, 3], ['partial', 2, 3], ['next', 0, 3],
    ['alone', 0, 1], ['other', 0, 1],
  ])
})

it('E01-035 computes the school day on both sides of midnight', () => {
  const now = Date.parse('2026-03-01T16:00:00Z')
  expect(currentTermWeek('2026-03-02', 16, 'Asia/Shanghai', now)).toEqual({ week: 1, today: 1 })
  expect(currentTermWeek('2026-03-02', 16, 'Asia/Shanghai', now - 1)).toEqual({ week: 1 })
})

it('E01-019 F03-001 bounds the list by kind and clears synchronously on either user or epoch changes', () => {
  const scope = effectScope()
  const user = ref<string | undefined>('member')
  const epoch = ref(1)
  const store = scope.run(() => createCompareStore(() => user.value, () => epoch.value))!
  const row = (id: string) => ({ id, name: id, school: 'east', short_code: id, kind: 'course' as const })
  for (const id of ['1', '2', '3', '4']) expect(store.toggle(row(id))).toBe(true)
  expect(store.canAdd('course')).toBe(false)
  expect(store.canAdd('teacher')).toBe(true)
  expect(store.toggle(row('5'))).toBe(false)
  store.toggle(row('4'))
  expect(store.canAdd('course')).toBe(true)
  epoch.value++
  expect(store.entries.value).toEqual([])
  store.toggle(row('6'))
  user.value = undefined
  expect(store.entries.value).toEqual([])
  expect(store.toggle(row('7'))).toBe(false)
  scope.stop()
})

it.each([
  ['unrated', 0, 0], ['unrated', 1, 0], ['recommended', 0, 0], ['recommended', 5, 4],
] as const)('F03-005 E01-021 honors %s with %i actual ratings', (recommendation, rated_count, expected) => {
  expect(ratingLevel({ recommendation, rated_count, review_count: 20 } as Schema['ReviewSummary'])).toBe(expected)
})

it('deletes a draft by id cleanly', async () => {
  const calls: Array<{ method: string; url: URL }> = []
  vi.stubGlobal('fetch', async (req: Request) => {
    calls.push({ method: req.method, url: new URL(req.url) })
    return new Response(null, { status: 204 })
  })
  const { value } = await setup(useReviewAPI)
  await value.removeDraft('one')
  expect(calls[0]?.method).toBe('DELETE')
  expect(calls[0]?.url.pathname).toBe('/api/v1/me/review-drafts/one')
  expect(calls[0]?.url.searchParams.has('expected_revision')).toBe(false)
})

it('E01-008 E01-009 preserves typing during enrollment prefill and cancels filter navigation', async () => {
  const result = deferred<Response>()
  vi.stubGlobal('fetch', () => result.promise)
  const { value, router } = await setup(() => useReviewDraft({
    schoolId: 'east', targetId: '1', kind: 'course', leaveQuery: ['term', 'tab', 'write'],
  }, vi.fn(), vi.fn()))
  value.body.value = 'local change'
  result.resolve(Response.json({ enrolled_term_id: 'spring', enrolled_teacher_ids: ['t'], enrollment_status: 'enrolled', terms: [], teachers: [] }))
  await vi.waitFor(() => expect(value.term.value).toBe('spring'))
  expect(value.body.value).toBe('local change')
  expect(hasLeaveWarning()).toBe(true)
  const pending = router.replace('/?term=winter')
  await vi.waitFor(() => expect(question.value).toBeTruthy())
  answerConfirm(false)
  await pending
  expect(router.currentRoute.value.fullPath).toBe('/')
  value.body.value = messages.initial['zh-CN']['academic.editor.courseTemplate']
  expect(hasLeaveWarning()).toBe(false)
})

it('F04-001 E01-010 keeps edits through repeated clicks and the edit deadline', async () => {
  const review = { body: 'old', id: 'id', revision: 5, state: 'published', edit_until: new Date(Date.now() + 500).toISOString() } as Review
  const { value } = await setup(() => useReviewActions({ review }, vi.fn(), vi.fn()))
  await value.openPanel('edit')
  value.proposed.value = 'typed'
  await value.openPanel('edit')
  expect(value.proposed.value).toBe('typed')
  expect(hasLeaveWarning()).toBe(true)
  await vi.waitFor(() => expect(value.panel.value).toBe('edit_request'), { timeout: 2500 })
  expect(value.proposed.value).toBe('typed')
  const change = value.openPanel('delete_request')
  answerConfirm(false)
  await change
  expect(value.panel.value).toBe('edit_request')
  expect(value.proposed.value).toBe('typed')
})

it.each(['edit', 'save_withdrawn', 'republish'])('E07-048 E10-012 clears fields explicitly during %s', async (action) => {
  const writes: Record<string, unknown>[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    writes.push(await r.json())
    return Response.json({ state: 'published', revision: 8 })
  })
  const review = {
    id: 'r', short_code: '1234567890', revision: 7, kind: 'course', title: 'Title', body: 'old',
    state: action === 'edit' ? 'published' : 'withdrawn', can_republish: true,
    edit_until: new Date(Date.now() + 300000).toISOString(), grade: { scale: 'percent', value: 80 },
    assessment_method: 'closed_book',
  } as Review
  const { value } = await setup(() => useReviewActions({ review }, vi.fn(), vi.fn()))
  await value.openPanel('edit')
  value.grade.value = undefined
  value.assessment.value = ''
  review.revision = 9
  value.submitTask(action === 'republish')
  await vi.waitFor(() => expect(writes).toHaveLength(1))
  expect(writes[0].expected_revision).toBe(7)
  const input = action === 'edit' ? writes[0] : writes[0].input
  expect(input).toMatchObject({ clear_grade: true, clear_assessment: true })
  expect(input).not.toHaveProperty('grade')
  expect(input).not.toHaveProperty('assessment_method')
  expect(reviewCourseFields({ scale: 'withdrawn' }, 'mixed')).toEqual({ grade: { scale: 'withdrawn' }, assessment_method: 'mixed' })
})

it('submits replies directly without multi-round teacher confirmation state machines', async () => {
  const submitted = vi.fn()
  const writes: Array<{ path: string; body: Record<string, unknown> }> = []
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.method === 'GET') return Response.json({ terms: [], teachers: [] })
    writes.push({ path: new URL(req.url).pathname, body: await req.json() })
    return Response.json({ id: 'new', state: 'published' })
  })
  const { value } = await setup(() => useReviewDraft({
    schoolId: 'east', targetId: 'course', kind: 'reply', parentId: 'root', rootCode: '1234567890',
  }, submitted, vi.fn()))
  value.body.value = '  Direct reply  '
  value.submit(false)
  await vi.waitFor(() => expect(submitted).toHaveBeenCalledTimes(1))
  expect(writes).toEqual([
    { path: '/api/v1/reviews/1234567890/replies', body: { parent_id: 'root', body: '  Direct reply  ', signed: false } },
  ])
  expect(question.value).toBeUndefined()
})

it('restores comparisons after session lookup, scopes each school and clears on account change', () => {
  sessionStorage.clear()
  const current = ref<string | undefined>('one')
  const school = ref('east')
  const makeStore = () => createCompareStore(() => current.value, () => 0, () => school.value)
  const first = effectScope()
  const list = first.run(makeStore)!
  const course = { id: 'c', name: 'Calculus', kind: 'course' as const, school: 'east', short_code: '123' }
  list.toggle(course)
  school.value = 'west'
  expect(list.entries.value).toEqual([])
  list.toggle({ ...course, id: 'd', school: 'west' })
  first.stop()
  current.value = undefined
  const second = effectScope()
  const restored = second.run(makeStore)!
  current.value = 'one'
  expect(restored.entries.value.map((row) => row.id)).toEqual(['d'])
  restored.clear('course')
  school.value = 'east'
  expect(restored.entries.value).toEqual([course])
  current.value = 'two'
  expect(restored.entries.value).toEqual([])
  expect(sessionStorage.length).toBe(0)
  second.stop()
})
