import { formatDateOnly, formatInstant, formatIsoWeekday, HttpError } from '@stuhelper/client-core'
import { slotEntries } from '../../runtime/routes'
import { screen } from '../../runtime/page'
import { api, http, mutation } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'
import { campusSchools, switchCampus } from './campusSchool'
import { structured, meetingTime, projectGrid, weekCalendar, weekData } from './scheduleWeek'

const initial = () => ({
  form: { term: '', day: '0', q: '' },
  model: {
    next: null,
    terms: [],
    termName: '',
    choosingTerm: false,
    dayOptions: [],
    schools: [],
    actions: [],
    items: [],
    results: [],
    classes: [],
    hasTimetable: false,
    adding: false,
    mode: 'grid',
    rows: [],
    columns: [],
    dropMessage: '',
    dropId: '',
    weeks: [],
    choice: '',
    picked: '',
  },
})

function nextDay(day: Schema['NextClassDay']) {
  const locale = ui.loadedLocale
  const time = (value: string) =>
    formatInstant(value, locale, day.time_zone, { timeStyle: 'short' })
  return {
    state: day.state,
    date: day.date ? formatDateOnly(day.date, locale) : '',
    items: day.items.map((lesson) => ({
      id: lesson.course_id + '/' + lesson.starts_at,
      code: lesson.course_short_code,
      name: lesson.course_name,
      location: lesson.location,
      start: time(lesson.starts_at),
      end: time(lesson.ends_at),
      periods: t('schedule.periodsRange', { start: lesson.start_period, end: lesson.end_period }),
    })),
  }
}

Page(
  screen(
    'schedule',
    (v) => {
      const { school, signal } = v
      let terms: Schema['Term'][] = []
      let choosingTerm = false
      let next: Schema['NextClassDay'] | undefined
      let items: Schema['ScheduleItem'][] = []
      let timetable: Schema['Timetable'] | undefined
      let grid = weekData([])
      let week = 1
      let choosingWeek = false
      let mode = 'grid'
      let pendingDrop: Schema['ScheduleItem'] | undefined
      let results: Schema['CourseItem'][] = []
      let classes: Schema['CourseClass'][] = []
      let courseQuery = '', courseCursor: string | undefined
      let picked = ''
      let choice = ''
      let adding = false
      let loadedTerm = ''
      const activeTerm = () =>
        !signal.aborted &&
        session.foreground &&
        !!session.principal &&
        !!school &&
        !!loadedTerm &&
        loadedTerm === v.form.term

      function project() {
        const day = Number(v.form.day)
        const current = weekCalendar(timetable, next, grid.max)
        const rows = items.flatMap((item) => {
          if (mode === 'grid' && !grid.pending.has(item.enrollment.id)) return []
          const meetings = item.meetings.filter((m) => (!day || m.weekday === day) &&
            (mode === 'list' || (!structured(m) && (!m.weeks?.some((n) => n >= 1 && n <= 60) || m.weeks.includes(week)))))
          if (!meetings.length && (day || item.meetings.length)) return []
          return [{ ...item, meetings }]
        })
        const number = new Intl.NumberFormat(ui.loadedLocale)
        v.set({
          actions: slotEntries('schedule.actions'),
          schools: campusSchools(school),
          next: next ? nextDay(next) : null,
          weeks: choosingWeek
            ? Array.from({ length: grid.max }, (_, i) => ({
                value: String(i + 1),
                label: t('schedule.week', { week: number.format(i + 1) }),
              }))
            : [],
          dayOptions: Array.from({ length: 8 }, (_, day) => ({
            value: String(day),
            label: day ? formatIsoWeekday(day, ui.loadedLocale) : t('schedule.allDays'),
          })),
          mode,
          week,
          maxWeek: grid.max,
          currentWeek: current.week,
          weekLabel: t('schedule.week', { week: number.format(week) }),
          ...(mode === 'grid' && grid.slots.length
            ? projectGrid(grid, current, week, day)
            : { columns: [], rows: [], lessons: 0 }),
          hasItems: items.length > 0,
          hasTimetable: !!timetable,
          items: rows.map((item) => ({
            id: item.enrollment.id,
            source: item.enrollment.source,
            course_name: item.course_name,
            course_code: item.course_code,
            course_short_code: item.course_short_code,
            class_name: item.class_name,
            teachers: (item.enrollment.teachers ?? []).map((row) => row.name).join(' · '),
            meetings: item.meetings
              .filter((m) => !day || m.weekday === day)
              .map((m) => ({
                id: m.id,
                time: meetingTime(m),
                location: m.location,
              })),
          })),
          dropId: pendingDrop?.enrollment.id ?? '',
          dropMessage: pendingDrop
            ? t('schedule.dropConfirm', { name: pendingDrop.course_name })
            : '',
        })
      }

      function clearChoice() {
        picked = choice = ''
        classes = []
        v.set({ picked, choice, classes })
      }
      function closeAdd() {
        results = []
        adding = false
        clearChoice()
        v.fill({ q: '' })
        v.set({ results, adding })
      }
      async function loadNext() {
        try {
          const { data } = await api().GET('/api/v1/me/next-class-day', {
            params: { query: { school } },
            signal,
          })
          next = data
        } catch (error) {
          if (signal.aborted || !(error instanceof HttpError) || [401, 403].includes(error.status))
            throw error
          next = undefined
        }
      }
      async function loadTerm(resetWeek = true) {
        const term_id = v.form.term
        loadedTerm = ''
        pendingDrop = undefined
        choosingWeek = false
        if (term_id) {
          const { data } = await api().GET('/api/v1/me/schedule', {
            params: { query: { school, term_id } },
            signal,
          })
          signal.throwIfAborted()
          items = data!.items
          timetable = data!.timetable
        } else {
          items = []
          timetable = undefined
        }
        grid = weekData(items, timetable)
        const end = Date.parse(terms.find((row) => row.id === term_id)?.ends_on ?? '')
        const start = Date.parse(timetable?.week_one_start ?? '')
        if (Number.isFinite(end - start))
          grid.max = Math.max(grid.max, Math.min(60, 1 + Math.floor((end - start) / 604800000)))
        else grid.max = Math.max(grid.max, weekCalendar(timetable, next, 60).week)
        loadedTerm = term_id
        week = resetWeek ? weekCalendar(timetable, next, grid.max).week : Math.min(week, grid.max)
        project()
      }
      async function refresh() {
        loadedTerm = ''
        await loadNext()
        await loadTerm(false)
      }
      const canAdd = () => activeTerm() && !session.principal?.closure_effective_at
      async function searchCourses(more = false) {
        if (!canAdd() || !adding) return
        const query = v.form.q.trim()
        if (more && (!courseCursor || query !== courseQuery)) return
        clearChoice()
        const { data } = await api().GET('/api/v1/schools/{school}/courses', {
          params: { path: { school }, query: { q: query || undefined, cursor: more ? courseCursor : undefined, limit: 15 } },
          signal,
        })
        signal.throwIfAborted()
        courseQuery = query
        courseCursor = data!.next_cursor
        results = more ? [...results, ...data!.items] : data!.items
        v.set({ moreCourses: !!courseCursor, results: results.map(({ id, name, course_code }) => ({ id, name, course_code })) })
      }

      return {
        async load() {
          loadedTerm = ''
          closeAdd()
          const { data } = await api().GET('/api/v1/schools/{school}/terms', {
            params: { path: { school } },
            signal,
          })
          terms = data ?? []
          const selected = v.form.term || v.query.term_id
          await loadNext()
          const today = next?.today_date || new Date().toISOString().slice(0, 10)
          const active = terms.filter((row) => row.status === 'active')
          const term = terms.find((item) => item.id === selected) ??
            active.find((row) => row.starts_on <= today && today <= row.ends_on) ??
            active.filter((row) => row.starts_on <= today).sort((a, b) => b.starts_on.localeCompare(a.starts_on))[0] ??
            active.at(-1) ?? terms[0]
          choosingTerm = false
          v.set({
            terms: terms.map((item) => ({ value: item.id, label: item.name })),
            termName: term?.name ?? '',
            choosingTerm,
          })
          v.fill({ term: term?.id ?? '' })
          await loadTerm()
        },
        project,
        async retryNext() {
          await loadNext()
          project()
        },
        async calendar() {
          if (!activeTerm() || !timetable) return
          const exportSignal = AbortSignal.any([signal, http.binarySignal])
          const client = http.api(undefined, { requireNoStore: true })
          const { data, response } = await client.GET(
            '/api/v1/me/schedule/terms/{term_id}/calendar.ics',
            {
              params: { path: { term_id: loadedTerm } },
              headers: { 'Cache-Control': 'no-store' },
              parseAs: 'arrayBuffer',
              signal: exportSignal,
            },
          )
          try {
            exportSignal.throwIfAborted()
            if (
              !activeTerm() ||
              response.status !== 200 ||
              response.headers.get('X-StuHelper-Delivery-Purpose') !== 'explicit_export' ||
              response.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase() !==
                'text/calendar'
            )
              throw new HttpError(403, 'forbidden')
            if (!data?.byteLength) throw new HttpError(400, 'invalid')
            if (await v.files.share('StuHelper.ics', data)) v.done('schedule.exported')
          } finally {
            if (data) new Uint8Array(data).fill(0)
          }
        },
        pickSchool: ({ value }) => switchCampus('schedule', school, value),
        toggleTerms() {
          choosingTerm = !choosingTerm
          v.set({ choosingTerm })
        },
        async pickTerm({ value }) {
          const term = terms.find((item) => item.id === value)
          if (!term) return
          choosingTerm = false
          v.set({ choosingTerm, termName: term.name })
          if (term.id === v.form.term) return
          closeAdd()
          v.fill({ term: term.id })
          items = []
          timetable = undefined
          grid = weekData([])
          v.set({ items: [], rows: [], columns: [], hasItems: false, hasTimetable: false })
          await loadTerm()
        },
        pickDay({ value }) {
          if (!/^[0-7]$/.test(value)) return
          v.fill({ day: value })
          project()
        },
        toggleWeeks() {
          choosingWeek = !choosingWeek
          project()
        },
        pickWeek({ value }) {
          const index = Number(value)
          if (!choosingWeek || !Number.isInteger(index) || index < 1 || index > grid.max) return
          week = index
          choosingWeek = false
          project()
        },
        changeWeek({ value }) {
          choosingWeek = false
          if (value === 'current') week = weekCalendar(timetable, next, grid.max).week
          if (value === 'prev' && week > 1) week--
          if (value === 'next' && week < grid.max) week++
          project()
        },
        switchMode({ value }) {
          if (value !== 'list' && value !== 'grid') return
          mode = value
          project()
        },
        async openAdd() {
          if (!canAdd()) return
          adding = true
          v.set({ adding })
          await searchCourses()
        },
        cancelAdd: closeAdd,
        searchCourses: () => searchCourses(),
        moreCourses: () => searchCourses(true),
        changedQuery() {
          if (v.form.q.trim() === courseQuery) return
          results = []
          courseCursor = undefined
          clearChoice()
          v.set({ results: [], moreCourses: false })
        },
        async chooseCourse({ course }) {
          const row = results.find((c) => c.id === course)
          if (!canAdd() || !adding || v.form.q.trim() !== courseQuery || !row?.short_code) return
          clearChoice()
          const term_id = v.form.term
          const { data } = await api().GET(
            '/api/v1/schools/{school}/courses/{short_code}/offerings',
            {
              params: { path: { school, short_code: row.short_code }, query: { term_id } },
              signal,
            },
          )
          signal.throwIfAborted()
          classes = (data ?? [])
            .filter((o) => o.term_id === term_id && o.course_id === course)
            .flatMap((o) => o.classes)
          picked = course
          v.set({
            picked,
            classes: classes.map((c) => ({
              id: c.id,
              name: c.name,
              code: c.class_code,
              teachers: c.teachers.map((t) => t.name).join(' · '),
            })),
          })
        },
        chooseClass({ value }) {
          if (!picked || (value !== '' && !classes.some((c) => c.id === value))) return
          choice = value
          v.set({ choice })
        },
        async enroll({ course }) {
          if (
            !canAdd() ||
            !course ||
            !/^[\w-]{1,80}$/.test(course) ||
            (adding && (v.form.q.trim() !== courseQuery || !results.some((c) => c.id === course) || picked !== course))
          )
            return
          const cls = classes.find((c) => c.id === choice)
          if (choice && !cls) return
          await api().POST('/api/v1/me/enrollments', {
            params: mutation(),
            body: {
              school,
              term_id: v.form.term,
              course_id: course,
              class_id: cls?.id,
              teacher_ids: cls?.teachers.map((teacher) => teacher.id),
            },
            signal,
          })
          v.done('academic.offerings.added')
          closeAdd()
          await refresh()
        },
        requestDrop({ id }) {
          pendingDrop = items.find(
            (i) => i.enrollment.id === id && i.enrollment.source === 'manual',
          )
          v.set({
            dropId: pendingDrop?.enrollment.id ?? '',
            dropMessage: pendingDrop
              ? t('schedule.dropConfirm', { name: pendingDrop.course_name })
              : '',
          })
        },
        cancelDrop() {
          pendingDrop = undefined
          v.set({ dropId: '', dropMessage: '' })
        },
        async drop() {
          const id = pendingDrop?.enrollment.id
          if (
            !activeTerm() ||
            !id ||
            pendingDrop?.enrollment.source !== 'manual' ||
            !items.includes(pendingDrop)
          )
            return
          pendingDrop = undefined
          v.set({ dropId: '', dropMessage: '' })
          await api().DELETE('/api/v1/me/enrollments/{id}', { params: { path: { id } }, signal })
          v.done('academic.offerings.removed')
          await refresh()
        },
      }
    },
    { initial, incremental: true },
  ),
)
