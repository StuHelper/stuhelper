import { onBeforeUnmount, ref, watch } from 'vue'
import type { HttpClient } from '@stuhelper/client-core'
import { useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import type { Schema } from '../../shared/school'

export type Timetable = Schema['Timetable']
export type TermOffering = Schema['TermOffering']
export type CourseClass = Schema['CourseClass']
export type ClassSchedule = Schema['ClassSchedule']
export type UserEnrollment = Schema['UserEnrollment']
export type ScheduleItem = Schema['ScheduleItem']
export type ScheduleResponse = Schema['ScheduleResponse']
export type TeacherHomepagePublicResponse = Schema['TeacherHomepagePublicResponse']
export type TeacherHomepageProfileView = Schema['TeacherHomepageProfileView']
export type MyTeacherHomepageRequestItem = Schema['MyTeacherHomepageRequestItem']
export type HomepageFieldRule = Schema['HomepageFieldRule']

export interface ScheduleLesson {
  key: string
  enrollmentId: string
  courseId: string
  courseShortCode: string
  courseName: string
  className: string
  source: 'manual' | 'synced'
  weekday: number
  start: number
  end: number
  weeks: number[]
  location: string
}

export function flattenLessons(items: readonly ScheduleItem[]): ScheduleLesson[] {
  const out: ScheduleLesson[] = []
  for (const item of items) {
    for (const meeting of item.meetings) {
      if (
        !meeting.weekday ||
        !meeting.start_period ||
        !meeting.end_period ||
        !meeting.weeks.length
      ) {
        continue
      }
      out.push({
        key: `${item.enrollment.id}:${meeting.id}`,
        enrollmentId: item.enrollment.id,
        courseId: item.enrollment.course_id,
        courseShortCode: item.course_short_code,
        courseName: item.course_name,
        className: item.class_name,
        source: item.enrollment.source,
        weekday: meeting.weekday,
        start: meeting.start_period,
        end: meeting.end_period,
        weeks: meeting.weeks,
        location: meeting.location,
      })
    }
  }
  return out
}

// Periods are inclusive. Reuse a lane only after its last lesson ends,
// then give every lesson in the connected overlap group the same width.
export function layoutLessons(lessons: ScheduleLesson[], week: number) {
  const rows = lessons.filter((lesson) => lesson.weeks.includes(week))
    .sort((a, b) => a.weekday - b.weekday || a.start - b.start || a.end - b.end)
  let lanes: number[] = []
  let day = 0
  let end = 0
  const placed = rows.map((lesson) => {
    if (day !== lesson.weekday || lesson.start > end) {
      lanes = []
      day = lesson.weekday
      end = 0
    }
    let lane = lanes.findIndex((until) => until < lesson.start)
    if (lane < 0) lane = lanes.length
    lanes[lane] = lesson.end
    end = Math.max(end, lesson.end)
    return { lesson, lane, lanes }
  })
  return placed.map(({ lesson, lane, lanes }) => ({ ...lesson, lane, columns: lanes.length }))
}

export function maxScheduleWeek(lessons: readonly ScheduleLesson[]): number {
  let maxWeek = 16
  for (const lesson of lessons) {
    for (const w of lesson.weeks) {
      if (w > maxWeek) maxWeek = w
    }
  }
  return maxWeek
}

export function computeWeekDates(weekOneStart: string | undefined, week: number): string[] {
  if (!weekOneStart || !/^\d{4}-\d{2}-\d{2}$/.test(weekOneStart)) return []
  const base = Date.parse(`${weekOneStart}T00:00:00Z`)
  if (Number.isNaN(base)) return []
  const dates: string[] = []
  for (let day = 0; day < 7; day++) {
    const dt = new Date(base + ((week - 1) * 7 + day) * 86_400_000)
    dates.push(dt.toISOString().slice(0, 10))
  }
  return dates
}

export function currentTermWeek(
  weekOneStart: string | undefined,
  maxWeek: number,
  timezone = 'Asia/Shanghai',
  now = Date.now(),
): { week: number; today?: number } {
  if (!weekOneStart || !/^\d{4}-\d{2}-\d{2}$/.test(weekOneStart)) return { week: 1 }
  const start = Date.parse(`${weekOneStart}T00:00:00Z`)
  if (Number.isNaN(start)) return { week: 1 }
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: timezone, year: 'numeric', month: 'numeric', day: 'numeric',
  }).formatToParts(now)
  const part = (name: string) => Number(parts.find((p) => p.type === name)?.value)
  const todayUtc = Date.UTC(part('year'), part('month') - 1, part('day'))
  const diffDays = Math.floor((todayUtc - start) / 86_400_000)
  if (diffDays < 0) return { week: 1 }
  const week = Math.floor(diffDays / 7) + 1
  if (week > maxWeek) return { week: maxWeek }
  const weekday = (diffDays % 7) + 1
  return { week, today: weekday }
}

export function useSchoolTerms(school: () => string | undefined) {
  return useScopedQuery(
    'school-terms',
    async (api) => {
      const slug = school()
      if (!slug) return []
      return (
        (
          await api().GET('/api/v1/schools/{school}/terms', {
            params: { path: { school: slug } },
          })
        ).data ?? []
      )
    },
    school,
  )
}

export function useCourseOfferings(
  school: () => string | undefined,
  shortCode: () => string | undefined,
  termId: () => string | undefined = () => undefined,
) {
  return useScopedQuery(
    'course-offerings',
    async (api) => {
      const s = school()
      const c = shortCode()
      if (!s || !c) return []
      return (
        (
          await api().GET('/api/v1/schools/{school}/courses/{short_code}/offerings', {
            params: {
              path: { school: s, short_code: c },
              query: termId() ? { term_id: termId() } : {},
            },
          })
        ).data ?? []
      )
    },
    () => [school(), shortCode(), termId()],
  )
}

export function useMyEnrollments(
  school: () => string | undefined,
  termId: () => string | undefined = () => undefined,
) {
  return useScopedQuery(
    'my-enrollments',
    async (api) => {
      const s = school()
      if (!s) return []
      return (
        (
          await api().GET('/api/v1/me/enrollments', {
            params: { query: { school: s, term_id: termId() || undefined } },
          })
        ).data ?? []
      )
    },
    () => [school(), termId()],
  )
}

export function useMySchedule(
  school: () => string | undefined,
  termId: () => string | undefined,
) {
  return useScopedQuery(
    'my-schedule',
    async (api) => {
      const s = school()
      const tid = termId()
      if (!s || !tid) return null
      return (
        (
          await api().GET('/api/v1/me/schedule', {
            params: { query: { school: s, term_id: tid } },
          })
        ).data ?? null
      )
    },
    () => [school(), termId()],
  )
}

export function useEnrollmentMutations() {
  const { client } = useRuntime()
  const invalidate = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: ['my-enrollments'] }),
      client.invalidateQueries({ queryKey: ['my-schedule'] }),
      client.invalidateQueries({ queryKey: ['next-class-day'] }),
      client.invalidateQueries({ queryKey: ['review-composer'] }),
    ])

  const add = useScopedMutation<Schema['CreateManualEnrollmentBody'], UserEnrollment>(
    async (http, body, key) => {
      const { data } = await http.api().POST('/api/v1/me/enrollments', {
        params: { header: { 'Idempotency-Key': key } },
        body,
      })
      await invalidate()
      return data!
    },
  )

  const remove = useScopedMutation<string, void>(async (http, id) => {
    await http.api().DELETE('/api/v1/me/enrollments/{id}', {
      params: { path: { id } },
    })
    await invalidate()
  })

  return { add, remove }
}

export async function downloadScheduleIcs(http: HttpClient, termId: string): Promise<void> {
  const controller = new AbortController()
  const blob = await http.downloadBlob(
    `/api/v1/me/schedule/terms/${encodeURIComponent(termId)}/calendar.ics`,
    controller.signal,
  )
  const url = URL.createObjectURL(blob)
  try {
    const a = document.createElement('a')
    a.href = url
    a.download = 'schedule.ics'
    document.body.appendChild(a)
    a.click()
    a.remove()
  } finally {
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
}

export function useTeacherHomepage(
  school: () => string | undefined,
  shortCode: () => string | undefined,
  revealContacts: () => boolean,
) {
  return useScopedQuery(
    'teacher-homepage',
    async (api) => {
      const s = school()
      const c = shortCode()
      if (!s || !c) return null
      return (
        (
          await api().GET('/api/v1/schools/{school}/teachers/{short_code}/homepage', {
            params: {
              path: { school: s, short_code: c },
              query: revealContacts() ? { reveal_contacts: true } : {},
            },
          })
        ).data ?? null
      )
    },
    () => [school(), shortCode(), revealContacts()],
  )
}

export function useMyTeacherHomepageRequests(
  school: () => string | undefined,
  shortCode: () => string | undefined,
) {
  return useScopedQuery(
    'my-teacher-homepage-requests',
    async (api) => {
      const s = school()
      const c = shortCode()
      if (!s || !c) return []
      return (
        (
          await api().GET('/api/v1/schools/{school}/teachers/{short_code}/homepage/requests', {
            params: { path: { school: s, short_code: c } },
          })
        ).data ?? []
      )
    },
    () => [school(), shortCode()],
  )
}

export function useTeacherHomepageMutations() {
  const { client } = useRuntime()

  const complain = useScopedMutation<
    { school: string; shortCode: string; category: string; reason: string },
    Schema['TeacherHomepageSubmissionReceipt']
  >(async (http, { school, shortCode, category, reason }, key) => {
    const { data } = await http
      .api()
      .POST('/api/v1/schools/{school}/teachers/{short_code}/homepage/complaints', {
        params: { path: { school, short_code: shortCode }, header: { 'Idempotency-Key': key } },
        body: { category, reason },
      })
    return data!
  })

  const submitRequest = useScopedMutation<
    {
      school: string
      shortCode: string
      body: {
        kind: 'hide' | 'correction' | 'supplement'
        rules?: HomepageFieldRule[]
        photo_asset_id?: string
        reason: string
        note?: string
      }
    },
    Schema['TeacherHomepageSubmissionReceipt']
  >(async (http, { school, shortCode, body }, key) => {
    const { data } = await http
      .api()
      .POST('/api/v1/schools/{school}/teachers/{short_code}/homepage/requests', {
        params: { path: { school, short_code: shortCode }, header: { 'Idempotency-Key': key } },
        body,
      })
    await client.invalidateQueries({ queryKey: ['my-teacher-homepage-requests'] })
    return data!
  })

  return { complain, submitRequest }
}

export function useAuthenticatedImage(url: () => string | undefined) {
  const { http, sessionEpoch } = useRuntime()
  const src = ref('')
  const failed = ref(false)
  let objectUrl = ''
  let controller: AbortController | undefined

  function revoke() {
    controller?.abort()
    controller = undefined
    if (objectUrl) {
      URL.revokeObjectURL(objectUrl)
      objectUrl = ''
    }
    src.value = ''
  }

  async function load(target: string | undefined) {
    revoke()
    failed.value = false
    if (!target) return
    if (!target.startsWith('/api/v1/')) {
      src.value = target
      return
    }
    const next = new AbortController()
    controller = next
    try {
      const blob = await http.preview(target, next.signal)
      if (next.signal.aborted) return
      objectUrl = URL.createObjectURL(blob)
      src.value = objectUrl
    } catch {
      if (!next.signal.aborted) failed.value = true
    }
  }

  watch(
    [url, sessionEpoch],
    ([nextUrl]) => {
      void load(nextUrl)
    },
    { immediate: true },
  )
  onBeforeUnmount(revoke)
  return { src, failed }
}
