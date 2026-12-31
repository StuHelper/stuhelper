import { parseCalendarDate } from '@stuhelper/client-core'
import type { Schema } from './api'

export const isMonday = (day: string) => parseCalendarDate(day)?.getUTCDay() === 1
export const maxPeriods = 30

type Assignment = Schema['ClassAssignmentInput']
export type ScheduleRow = Schema['ClassScheduleInput'] & {
  id?: string
  structured?: boolean
  weeks?: number[]
}
export type ParsedSchedule = {
  weekday: number
  start_period: number
  end_period: number
  weeks: number[]
}

// Mirrors backend catalog.ParseSchedule without bare Han characters in TS source.
const schedulePattern =
  /^\u5468([\u4e00\u4e8c\u4e09\u56db\u4e94\u516d\u65e5\u5929])\s*\u7b2c([0-9]+)(?:-([0-9]+))?\u8282\s*\u7b2c([0-9]+(?:-[0-9]+)?(?:,[0-9]+(?:-[0-9]+)?)*)\u5468(?:\(([\u5355\u53cc])\)|\uff08([\u5355\u53cc])\uff09)?$/
const dayChars = [
  '',
  '\u4e00',
  '\u4e8c',
  '\u4e09',
  '\u56db',
  '\u4e94',
  '\u516d',
  '\u65e5',
] as const
const dayMap: Record<string, number> = {
  '\u4e00': 1,
  '\u4e8c': 2,
  '\u4e09': 3,
  '\u56db': 4,
  '\u4e94': 5,
  '\u516d': 6,
  '\u65e5': 7,
  '\u5929': 7,
}

export function parseScheduleText(text: string): ParsedSchedule | undefined {
  const m = schedulePattern.exec(text.trim())
  if (!m) return undefined
  const weekday = dayMap[m[1]!]
  const start_period = Number(m[2])
  const end_period = m[3] ? Number(m[3]) : start_period
  if (
    !between(weekday, 1, 7) ||
    !between(start_period, 1, maxPeriods) ||
    !between(end_period, start_period, maxPeriods)
  )
    return undefined
  const parity = m[5] || m[6] || ''
  const weeks: number[] = []
  let prevEnd = 0
  for (const seg of m[4]!.split(',')) {
    const parts = seg.split('-')
    const startWeek = Number(parts[0])
    const endWeek = parts.length === 2 ? Number(parts[1]) : startWeek
    if (
      !between(startWeek, 1, 60) ||
      !between(endWeek, startWeek, 60) ||
      startWeek <= prevEnd
    )
      return undefined
    prevEnd = endWeek
    for (let w = startWeek; w <= endWeek; w++) {
      if ((parity === '\u5355' && w % 2 === 0) || (parity === '\u53cc' && w % 2 === 1)) continue
      weeks.push(w)
    }
  }
  if (!weeks.length) return undefined
  return { weekday, start_period, end_period, weeks }
}

export function formatScheduleText(
  weekday: number,
  start_period: number,
  end_period: number,
  weeks: number[],
): string {
  const day = dayChars[weekday]
  if (!day || !weeks.length) return ''
  const sorted = [...new Set(weeks)].sort((a, b) => a - b)
  const periodPart =
    start_period === end_period ? String(start_period) : `${start_period}-${end_period}`
  const allOdd = sorted.length > 1 && sorted.every((w) => w % 2 === 1)
  const allEven = sorted.length > 1 && sorted.every((w) => w % 2 === 0)
  const step = allOdd || allEven ? 2 : 1
  const ranges: string[] = []
  let i = 0
  while (i < sorted.length) {
    let end = i
    while (end + 1 < sorted.length && sorted[end + 1] === sorted[end]! + step) end++
    ranges.push(end === i ? String(sorted[i]) : `${sorted[i]}-${sorted[end]}`)
    i = end + 1
  }
  const suffix = allOdd ? '(\u5355)' : allEven ? '(\u53cc)' : ''
  return `\u5468${day} \u7b2c${periodPart}\u8282 \u7b2c${ranges.join(',')}\u5468${suffix}`
}

function scheduleText({ weekday, start_period, end_period, weeks }: ParsedSchedule) {
  return formatScheduleText(weekday, start_period, end_period, weeks)
}

export function syncScheduleFromText(row: ScheduleRow) {
  const text = row.time_text?.trim() ?? ''
  if (!text) return
  const parsed = parseScheduleText(text)
  if (!parsed) return
  row.weekday = parsed.weekday
  row.start_period = parsed.start_period
  row.end_period = parsed.end_period
  row.weeks = parsed.weeks
  row.structured = true
}

export function syncScheduleFromStructured(row: ScheduleRow) {
  const hasAny =
    row.weekday != null ||
    row.start_period != null ||
    row.end_period != null ||
    !!row.weeks?.length
  row.structured = hasAny
  const text = row.time_text?.trim() ?? ''
  // Preserve custom non-parseable notes; only regenerate empty or canonical text.
  if (text && !parseScheduleText(text)) return
  if (completeSchedule(row)) {
    row.time_text = scheduleText(row)
  } else if (text) {
    row.time_text = ''
  }
}

export function scheduleRow(row: Schema['ClassSchedule']): ScheduleRow {
  const { id, weekday, start_period, end_period, weeks, time_text, location } = row
  return {
    id,
    weekday,
    start_period,
    end_period,
    weeks: [...weeks],
    time_text,
    location,
    structured: weekday != null || start_period != null || end_period != null || !!weeks.length,
  }
}

const between = (n: number | undefined, min: number, max: number): n is number =>
  n != null && Number.isInteger(n) && n >= min && n <= max

function completeSchedule(row: ScheduleRow): row is ScheduleRow & ParsedSchedule {
  return (
    between(row.weekday, 1, 7) &&
    between(row.start_period, 1, maxPeriods) &&
    between(row.end_period, row.start_period, maxPeriods) &&
    !!row.weeks?.length &&
    row.weeks.every((n) => between(n, 1, 60)) &&
    new Set(row.weeks).size === row.weeks.length
  )
}

export function scheduleCorrection(row: ScheduleRow) {
  if (!row.time_text || !completeSchedule(row)) return
  // Recognize shorthand for comparison only, without overwriting selected weeks while typing.
  const text = row.time_text
    .replace(/\s+/g, '')
    .replace(/[\uff0c\u3001]/g, ',')
    .replace(/[–—~]/g, '-')
    .replace(/^(\u5468.)(?=\d)/, '$1\u7b2c')
    .replace(/[(\uff08](\u7b2c?[\d,-]+\u5468[\u5355\u53cc]?)[)\uff09]/, '$1')
    .replace(/\u5468([\u5355\u53cc])$/, '\u5468($1)')
    .replace(/\u8282,?\u7b2c?/, '\u8282\u7b2c')
  const parsed = parseScheduleText(text)
  if (!parsed) return
  const suggested = scheduleText(row)
  if (suggested !== scheduleText(parsed)) return suggested
}

export function scheduleInputs(rows: ScheduleRow[]) {
  const result: Schema['ClassScheduleInput'][] = []
  for (const row of rows) {
    const { weekday, start_period, end_period, weeks } = row
    const time_text = row.time_text?.trim() ?? ''
    const location = row.location?.trim() ?? ''
    if (
      row.structured ||
      weekday != null ||
      start_period != null ||
      end_period != null ||
      weeks?.length
    ) {
      if (!completeSchedule(row) || scheduleCorrection(row)) return
      result.push({ weekday, start_period, end_period, weeks: [...row.weeks], time_text, location })
    } else if (time_text) result.push({ time_text, location })
    else if (location || row.id) return
  }
  return result
}

export function assignments(ids: string[], roles: Record<string, Assignment['role']>): Assignment[] {
  return ids.map((teacher_id) => ({ teacher_id, role: roles[teacher_id] ?? 'instructor' }))
}
