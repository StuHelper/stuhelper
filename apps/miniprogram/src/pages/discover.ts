import { screen } from '../runtime/page'
import { api } from '../runtime/http'
import { enabled, has, slotEntries } from '../runtime/routes'
import { session, type Schema } from '../runtime/session'
import { t, ui } from '../runtime/i18n'

export function classDays(day: Schema['NextClassDay'], now = Date.now()) {
  if (day.state === 'unavailable' || !day.time_zone) return []
  const clock = new Intl.DateTimeFormat(ui.loadedLocale, {
    timeZone: day.time_zone,
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  })
  const rows = (items: Schema['NextLesson'][]) =>
    items.map((lesson) => ({
      ...lesson,
      clock: clock.format(Date.parse(lesson.starts_at)),
      end: clock.format(Date.parse(lesson.ends_at)),
      teachers: lesson.teachers.map((teacher) => teacher.name).join(' · '),
      finished: Date.parse(lesson.ends_at) <= now,
      ongoing: Date.parse(lesson.starts_at) <= now && Date.parse(lesson.ends_at) > now,
      key: lesson.course_id + lesson.starts_at + lesson.location,
    }))
  const days = [
    { label: t('home.today'), date: day.today_date, items: rows(day.today_items) },
    { label: t('home.tomorrow'), date: day.tomorrow_date, items: rows(day.tomorrow_items) },
  ]
  if (day.date && day.date !== day.today_date && day.date !== day.tomorrow_date)
    days.push({
      label: t('home.nextDay', { date: day.date }),
      date: day.date,
      items: rows(day.items),
    })
  return days
}

Page(
  screen('discover', (v) => {
    const { signal } = v
    const params = { path: { school: v.school } }
    async function schedule() {
      const { data } = await api().GET('/api/v1/me/next-class-day', {
        params: { query: { school: v.school } },
        signal,
      })
      const days = classDays(data!)
      const selected = days.findIndex((d) => d.date === data!.date)
      v.set({ days, day: Math.max(0, selected), state: data!.state })
    }
    async function recent() {
      const { data } = await api().GET('/api/v1/schools/{school}/courses', {
        params: { ...params, query: { limit: 3, sort: 'recent' } },
        signal,
      })
      v.set({
        courses: data!.items.map(({ id, name, course_code, short_code }) => ({
          id,
          name,
          course_code,
          short_code,
        })),
      })
    }
    async function square() {
      const { data } = await api().GET('/api/v1/schools/{school}/community/posts', {
        params: { ...params, query: { limit: 2 } },
        signal,
      })
      v.set({
        posts: data!.items
          .filter((p) => 'body' in p)
          .map(({ id, short_code, title, body, comment_count }) => ({
            id,
            short_code,
            title: title || body.slice(0, 120),
            comment_count,
          })),
      })
    }
    return {
      async load() {
        const links = [
          ...slotEntries('home.services'),
          ...(enabled('recent')
            ? [{ value: 'recent', name: t('search.recent'), icon: 'history' }]
            : []),
          ...(enabled('compare')
            ? [{ value: 'compare', name: t('mp.compare'), icon: 'chart-bar' }]
            : []),
          ...(enabled('groups')
            ? [{ value: 'groups', name: t('groups.title'), icon: 'usergroup' }]
            : []),
        ].slice(0, 4)
        v.set({ links })
        if (!session.principal || !v.school) return
        await Promise.all([
          enabled('schedule') && schedule(),
          has('catalog') && recent(),
          has('community') && square(),
        ])
      },
      day({ index }) {
        v.set({ day: Number(index) })
      },
    }
  }),
)
