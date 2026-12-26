import { slotEntries } from '../../runtime/routes'
import { screen } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import type { Schema } from '../../runtime/session'

Page(
  screen('schedule', (v) => {
    const school = v.school
    let termId = v.query.term_id || ''
    let items: Schema['ScheduleItem'][] = []
    let timetable: Schema['Timetable'] | undefined
    let dayFilter = '0'

    function filterItems() {
      const day = Number(dayFilter)
      const list = !day
        ? items
        : items.filter((item) => item.meetings.some((m) => m.weekday === day))
      v.set({ items: list, hasTimetable: !!timetable })
    }

    async function loadSchedule() {
      if (school) {
        const { data: next } = await api().GET('/api/v1/me/next-class-day', {
          params: { query: { school } },
          signal: v.signal,
        })
        v.set({ next })
      }
      if (!school || !termId) {
        items = []
        timetable = undefined
        filterItems()
        return
      }
      const { data } = await api().GET('/api/v1/me/schedule', {
        params: { query: { school, term_id: termId } },
      })
      items = data?.items ?? []
      timetable = data?.timetable
      filterItems()
    }

    return {
      async load() {
        const { data: terms } = await api().GET('/api/v1/schools/{school}/terms', {
          params: { path: { school } },
        })
        const termList = terms ?? []
        if (!termId && termList.length) termId = termList[0]!.id
        const dayOptions = [
          { value: '0', label: t('schedule.allDays') },
          ...[1, 2, 3, 4, 5, 6, 7].map((d) => ({ value: String(d), label: String(d) })),
        ]
        v.set({
          school,
          actions: slotEntries('schedule.actions'),
          terms: termList.map((item) => ({ value: item.id, label: item.name })),
          dayOptions,
          results: [],
        })
        v.fill({ term: termId, day: dayFilter, q: '' })
        await loadSchedule()
      },
      async calendar() {
        if (!termId || !timetable) return
        const { data } = await api().GET('/api/v1/me/schedule/terms/{term_id}/calendar.ics', {
          params: { path: { term_id: termId } },
          parseAs: 'arrayBuffer',
          signal: v.signal,
        })
        v.signal.throwIfAborted()
        await v.files.share('StuHelper.ics', data!)
      },
      async pickTerm() {
        termId = v.form.term || ''
        await loadSchedule()
      },
      pickDay() {
        dayFilter = v.form.day || '0'
        filterItems()
      },
      async searchCourses() {
        if (!school) return
        const { data } = await api().GET('/api/v1/schools/{school}/courses', {
          params: { path: { school }, query: { q: v.form.q?.trim() || undefined, limit: 10 } },
        })
        v.set({ results: data?.items ?? [] })
      },
      async enroll({ course }) {
        if (!school || !termId || !course) return
        await api().POST('/api/v1/me/enrollments', {
          params: mutation(),
          body: { school, term_id: termId, course_id: course },
        })
        v.done('academic.offerings.added')
        await loadSchedule()
      },
      async drop({ id }) {
        if (!id) return
        await api().DELETE('/api/v1/me/enrollments/{id}', {
          params: { path: { id } },
        })
        v.done('academic.offerings.removed')
        await loadSchedule()
      },
    }
  }),
)
