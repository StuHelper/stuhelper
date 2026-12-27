import { formatDateOnly, formatInstant, formatIsoWeekday } from '@stuhelper/client-core'
import { slotEntries } from '../../runtime/routes'
import { screen } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import type { Schema } from '../../runtime/session'

const initial = () => ({
  form: { term: '', day: '0', q: '' },
  model: {
    next: null,
    terms: [],
    termName: '',
    choosingTerm: false,
    dayOptions: [],
    actions: [],
    items: [],
    results: [],
    hasTimetable: false,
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
  screen('schedule', (v) => {
    const { school, signal } = v
    let terms: Schema['Term'][] = []
    let choosingTerm = false
    let items: Schema['ScheduleItem'][] = []
    let timetable: Schema['Timetable'] | undefined

    function filterItems() {
      const day = Number(v.form.day)
      const list = day ? items.filter((i) => i.meetings.some((m) => m.weekday === day)) : items
      v.set({
        items: list.map((item) => ({ ...item, id: item.enrollment.id })),
        hasTimetable: !!timetable,
      })
    }

    async function loadSchedule() {
      const { data: next } = await api().GET('/api/v1/me/next-class-day', {
        params: { query: { school } },
        signal,
      })
      v.set({ next: nextDay(next!) })
      await loadTerm()
    }

    async function loadTerm() {
      const term_id = v.form.term
      if (term_id) {
        const { data } = await api().GET('/api/v1/me/schedule', {
          params: { query: { school, term_id } },
          signal,
        })
        items = data!.items
        timetable = data!.timetable
      } else {
        items = []
        timetable = undefined
      }
      filterItems()
    }

    return {
      async load() {
        const { data } = await api().GET('/api/v1/schools/{school}/terms', {
          params: { path: { school } },
          signal,
        })
        terms = data!
        const selected = v.form.term || v.query.term_id
        const term = terms.find((item) => item.id === selected) ?? terms[0]
        choosingTerm = false
        v.set({
          actions: slotEntries('schedule.actions'),
          terms: terms.map((item) => ({ value: item.id, label: item.name })),
          termName: term?.name ?? '',
          choosingTerm,
          dayOptions: Array.from({ length: 8 }, (_, day) => ({
            value: String(day),
            label: day ? formatIsoWeekday(day, ui.loadedLocale) : t('schedule.allDays'),
          })),
          results: [],
        })
        v.fill({ term: term?.id ?? '', q: '' })
        await loadSchedule()
      },
      async calendar() {
        if (!v.form.term || !timetable) return
        const { data } = await api().GET('/api/v1/me/schedule/terms/{term_id}/calendar.ics', {
          params: { path: { term_id: v.form.term } },
          parseAs: 'arrayBuffer',
          signal,
        })
        signal.throwIfAborted()
        await v.files.share('StuHelper.ics', data!)
      },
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
        v.fill({ term: term.id, q: '' })
        v.set({ items: [], results: [], hasTimetable: false })
        await loadTerm()
      },
      pickDay({ value }) {
        if (!/^[0-7]$/.test(value)) return
        v.fill({ day: value })
        filterItems()
      },
      async searchCourses() {
        if (!school || !v.form.term) return
        const { data } = await api().GET('/api/v1/schools/{school}/courses', {
          params: { path: { school }, query: { q: v.form.q.trim() || undefined, limit: 10 } },
          signal,
        })
        v.set({ results: data!.items })
      },
      async enroll({ course }) {
        if (!school || !v.form.term || !course) return
        await api().POST('/api/v1/me/enrollments', {
          params: mutation(),
          body: { school, term_id: v.form.term, course_id: course },
          signal,
        })
        v.done('academic.offerings.added')
        await loadSchedule()
      },
      async drop({ id }) {
        if (!id) return
        await api().DELETE('/api/v1/me/enrollments/{id}', { params: { path: { id } }, signal })
        v.done('academic.offerings.removed')
        await loadSchedule()
      },
    }
  }, { initial }),
)
