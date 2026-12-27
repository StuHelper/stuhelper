import { HttpError, isTerminalDenial } from '@stuhelper/client-core'
import { screen } from '../runtime/page'
import { api } from '../runtime/http'
import { enabled, has, slotEntries } from '../runtime/routes'
import { session, type Schema } from '../runtime/session'
import { t, ui } from '../runtime/i18n'
import { campusVisits } from './discover-visits'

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

function publicModel() {
  const links = [
    ...slotEntries('home.services'),
    ...(enabled('recent') ? [{ value: 'recent', name: t('search.recent'), icon: 'history' }] : []),
    ...(enabled('compare') ? [{ value: 'compare', name: t('mp.compare'), icon: 'chart-bar' }] : []),
    ...(enabled('wiki') ? [{ value: 'wiki', name: t('wiki.title'), icon: 'book-open' }] : []),
    ...(enabled('groups')
      ? [{ value: 'groups', name: t('groups.viewAll'), icon: 'usergroup' }]
      : []),
    ...(enabled('search') ? [{ value: 'search', name: t('browse.popular'), icon: 'search' }] : []),
    ...(enabled('favorites')
      ? [{ value: 'favorites', name: t('browse.favorites'), icon: 'star' }]
      : []),
    ...(has('community') ? [{ value: 'feed', name: t('community.title'), icon: 'chat' }] : []),
  ]
  return {
    links: links.slice(0, 4),
    additional: links.slice(4),
    portal: enabled('portal'),
    directory: enabled('campusDirectory'),
  }
}

// Clearing the view may abort the other sections before the 403 body is decoded.
// Keep the original error, including its denial token, for screen's generation check.
function priority(error: unknown) {
  if (isTerminalDenial(error) && error.status === 403) {
    const meta = error.meta
    return meta?.eligibilityMissing?.some((value) => value.trim()) ||
      meta?.readingSlug?.trim() ||
      meta?.entitlementFeature?.trim()
      ? 0
      : 1
  }
  if (error instanceof HttpError && error.status === 0 && error.code === 'network') return 3
  if (error instanceof Error && error.name === 'AbortError') return 4
  return 2
}

const initial = () => ({
  model: {
    links: [],
    additional: [],
    visits: [],
    days: [],
    day: 0,
    state: '',
    courses: [],
    posts: [],
  },
})

Page(
  screen(
    'discover',
    (v) => {
      const { signal } = v
      const params = { path: { school: v.school } }
      let dayData: Schema['NextClassDay'] | undefined
      let selectedDay = 0
      function project() {
        const hour = new Date().getHours()
        const greeting =
          hour < 6
            ? 'browse.lateNight'
            : hour < 12
              ? 'browse.goodMorning'
              : hour < 18
                ? 'browse.goodAfternoon'
                : 'browse.goodEvening'
        v.set({
          ...publicModel(),
          visits: campusVisits(v.school),
          greeting: t(greeting, {
            name: session.principal?.display_name || t('browse.studentFallback'),
          }),
          ...(dayData ? { days: classDays(dayData), day: selectedDay, state: dayData.state } : {}),
        })
      }
      async function schedule() {
        const { data } = await api().GET('/api/v1/me/next-class-day', {
          params: { query: { school: v.school } },
          signal,
        })
        const days = classDays(data!)
        const selected = days.findIndex((d) => d.date === data!.date)
        dayData = data
        selectedDay = Math.max(0, selected)
        v.set({ days, day: selectedDay, state: data!.state })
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
        project,
        async load() {
          dayData = undefined
          project()
          if (!session.principal || !v.school) return
          const sections = []
          if (enabled('schedule')) sections.push(schedule())
          if (has('catalog')) sections.push(recent())
          if (has('community')) sections.push(square())
          const results = await Promise.allSettled(sections)
          let failure: PromiseRejectedResult | undefined
          for (const result of results) {
            if (result.status !== 'rejected') continue
            const error: unknown = result.reason
            if (signal.aborted && error instanceof Error && error.name === 'AbortError') continue
            if (!failure || priority(error) < priority(failure.reason)) failure = result
          }
          if (failure) throw failure.reason
        },
        day({ index }) {
          if (!dayData || !/^[0-2]$/.test(index) || !classDays(dayData)[Number(index)]) return
          selectedDay = Number(index)
          v.set({ day: selectedDay })
        },
      }
    },
    { initial, publicModel },
  ),
)
