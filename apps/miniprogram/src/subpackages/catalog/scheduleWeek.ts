import { formatIsoWeekday, parseCalendarDate } from '@stuhelper/client-core'
import { t, ui } from '../../runtime/i18n'
import type { Schema } from '../../runtime/session'

type Meeting = Schema['ClassSchedule']
type Slot = Meeting & { weekday: number; start_period: number; end_period: number }
type Item = Schema['ScheduleItem']
const inRange = (n: number | undefined, max: number): n is number =>
  n !== undefined && Number.isInteger(n) && n > 0 && n <= max

// Match the catalog's accepted structured fields. Free-form meetings are
// kept in the pending list and never used to size a grid.
export function structured(m: Meeting): m is Slot {
  return (
    inRange(m.weekday, 7) &&
    inRange(m.start_period, 30) &&
    inRange(m.end_period, 30) &&
    m.start_period <= m.end_period &&
    Array.isArray(m.weeks) &&
    m.weeks.length > 0 &&
    m.weeks.length <= 60 &&
    m.weeks.every((n) => inRange(n, 60))
  )
}

export function meetingTime(m: Meeting) {
  if (m.time_text) return m.time_text
  if (!structured(m)) return ''
  return [
    formatIsoWeekday(m.weekday, ui.loadedLocale),
    t('schedule.periodsRange', { start: m.start_period, end: m.end_period }),
    t('schedule.weeksLabel', { weeks: m.weeks.join(', ') }),
  ].join(' · ')
}

const dayMs = 86_400_000
export function weekCalendar(
  table: Schema['Timetable'] | undefined,
  day: Schema['NextClassDay'] | undefined,
  max: number,
) {
  const start = parseCalendarDate(table?.week_one_start ?? '')
  if (!start || start.getUTCDay() !== 1) return { week: 1 }
  // Use the server's school date. If it isn't available, civil dates are
  // compared in UTC so a daylight saving transition never shifts the week.
  let today =
    day?.time_zone === table?.timezone ? parseCalendarDate(day?.today_date ?? '') : undefined
  if (!today && table?.timezone) {
    try {
      const fields = new Intl.DateTimeFormat('en-US', {
        timeZone: table.timezone,
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
      }).formatToParts(new Date())
      const part = (name: string) => fields.find((v) => v.type === name)?.value
      today = parseCalendarDate([part('year'), part('month'), part('day')].join('-'))
    } catch {
      // Keep the timetable usable on runtimes without this time zone.
    }
  }
  if (!today) return { start, week: 1 }
  const elapsed = (today.getTime() - start.getTime()) / dayMs
  const week = Math.floor(elapsed / 7) + 1
  return {
    start,
    week: Math.min(max, Math.max(1, week)),
    today: week < 1 || week > max ? undefined : (elapsed % 7) + 1,
  }
}

export function weekData(items: Item[], table?: Schema['Timetable']) {
  const periods = new Map(
    (table?.periods ?? []).filter((p) => inRange(p.number, 30)).map((p) => [p.number, p]),
  )
  const slots: { item: Item; meeting: Slot }[] = []
  const pending = new Set<string>()
  let last = Math.max(1, ...periods.keys())
  let max = 16
  let days = 5
  for (const item of items) {
    if (!item.meetings.length) pending.add(item.enrollment.id)
    for (const meeting of item.meetings) {
      if (!structured(meeting)) {
        pending.add(item.enrollment.id)
        continue
      }
      slots.push({ item, meeting })
      if (meeting.weekday > 5) days = 7
      max = Math.max(max, ...meeting.weeks)
      last = Math.max(last, meeting.end_period)
    }
  }
  return { periods, slots, pending, max, days, last }
}

export function projectGrid(
  data: ReturnType<typeof weekData>,
  calendar: ReturnType<typeof weekCalendar>,
  week: number,
  filter: number,
) {
  const locale = ui.loadedLocale
  const number = new Intl.NumberFormat(locale)
  const format = new Intl.DateTimeFormat(locale, {
    timeZone: 'UTC',
    month: 'numeric',
    day: 'numeric',
  })
  const days = filter ? [filter] : Array.from({ length: data.days }, (_, i) => i + 1)
  const columns = days.map((day) => ({
    day,
    label: formatIsoWeekday(day, locale),
    today: week === calendar.week && calendar.today === day,
    date: calendar.start
      ? format.format(calendar.start.getTime() + ((week - 1) * 7 + day - 1) * dayMs)
      : '',
  }))
  const rows = Array.from({ length: data.last }, (_, i) => ({
    period: i + 1,
    label: number.format(i + 1),
    start: data.periods.get(i + 1)?.start ?? '',
    cells: columns.map((col) => ({
      day: col.day,
      today: col.today,
      continued: false,
      entries: [] as {
        key: string
        name: string
        code: string
        location: string
        clock: string
        range: string
        label: string
        tone: number
      }[],
    })),
  }))
  let lessons = 0
  const colors = new Map(
    [...new Set(data.slots.map(({ item }) => item.enrollment.course_id))]
      .sort()
      .map((id, index) => [id, index % 4]),
  )
  for (const { item, meeting: m } of data.slots) {
    const column = days.indexOf(m.weekday)
    if (column < 0 || !m.weeks.includes(week)) continue
    const from = data.periods.get(m.start_period)?.start
    const until = data.periods.get(m.end_period)?.end
    const location = m.location || t('common.notProvided')
    const range = { start: number.format(m.start_period), end: number.format(m.end_period) }
    rows[m.start_period - 1].cells[column].entries.push({
      key: item.enrollment.id + ':' + m.id,
      name: item.course_name,
      code: item.course_short_code,
      tone: colors.get(item.enrollment.course_id) ?? 0,
      location,
      range: t('schedule.periodsRange', range),
      clock: from && until ? from + '–' + until : '',
      label: t('schedule.lessonLabel', {
        course: item.course_name,
        day: columns[column].label,
        ...range,
        location,
      }),
    })
    // Keep every overlapping course tappable, including identical starts.
    for (let i = m.start_period; i < m.end_period; i++) rows[i].cells[column].continued = true
    lessons++
  }
  return { rows, columns, lessons }
}
