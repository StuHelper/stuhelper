import type { components } from './generated/openapi.gen'

export function parseInstant(value: Date | number | string) {
  if (typeof value === 'string') {
    if (!/^T\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:\d{2})$/.test(value.slice(10)))
      throw new RangeError('An instant requires an explicit UTC offset')
    if (!parseCalendarDate(value.slice(0, 10))) throw new RangeError('Invalid instant date')
  }
  const date = value instanceof Date ? value : new Date(value)
  if (!Number.isFinite(date.getTime())) throw new RangeError('Invalid instant')
  return date
}

export function parseCalendarDate(value: string) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return undefined
  const date = new Date(`${value}T00:00:00Z`)
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value
    ? date
    : undefined
}

export function formatInstant(
  value: Date | number | string,
  locale: string,
  timeZone = 'Asia/Shanghai',
  options: Intl.DateTimeFormatOptions = {},
) {
  return new Intl.DateTimeFormat(locale, {
    ...(Object.keys(options).length
      ? {}
      : { dateStyle: 'medium' as const, timeStyle: 'short' as const }),
    calendar: 'gregory',
    ...options,
    timeZone,
  }).format(parseInstant(value))
}

export function formatDateOnly(ymd: string, locale: string) {
  const date = parseCalendarDate(ymd)
  if (!date) throw new RangeError('Invalid calendar date')
  return new Intl.DateTimeFormat(locale, {
    dateStyle: 'medium',
    calendar: 'gregory',
    timeZone: 'UTC',
  }).format(date)
}

/** The caller supplies its own label for the all-days filter (0). */
export function formatIsoWeekday(isoDay: number, locale: string) {
  if (!Number.isInteger(isoDay) || isoDay < 1 || isoDay > 7)
    throw new RangeError('Expected ISO weekday 1–7')
  // 2024-01-01 was a Monday. Use the same UTC calendar for every locale.
  return new Intl.DateTimeFormat(locale, { timeZone: 'UTC', weekday: 'short' })
    .format(Date.UTC(2024, 0, isoDay))
}

type Summary = components['schemas']['ReviewSummary']
const levels = {
  unrated: 0,
  not_recommended: 2,
  average: 3,
  recommended: 4,
  strongly_recommended: 5,
} as const satisfies Record<Summary['recommendation'], number>

export function recommendationLevel(verdict: Summary['recommendation']) {
  return levels[verdict]
}

export function ratingState(item: Pick<Summary, 'review_count' | 'recommendation'>) {
  if (!item.review_count) return 'empty'
  return item.recommendation === 'unrated' ? 'unrated' : 'rated'
}

/** Only the server verdict unlocks the four rounded dimension bands. */
export function ratingLevels(summary?: Pick<Summary, 'recommendation' | 'averages'> | null) {
  if (!summary || summary.recommendation === 'unrated') return
  const { quality, difficulty, workload, grading } = summary.averages
  return {
    recommendation: recommendationLevel(summary.recommendation),
    quality: Math.round(quality),
    difficulty: Math.round(difficulty),
    workload: Math.round(workload),
    grading: Math.round(grading),
  }
}
