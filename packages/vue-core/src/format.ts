import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

function instant(value: Date | number | string) {
  if (typeof value === 'string' && !/(?:Z|[+-]\d\d:\d\d)$/.test(value))
    throw new RangeError('An instant requires an explicit UTC offset')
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
export function createFormatters(locale: string, timeZone = 'Asia/Shanghai') {
  // Validate the selected time zone before rendering any temporal field.
  new Intl.DateTimeFormat(locale, { timeZone }).format(0)
  return {
    number(value: number | bigint | string, options: Intl.NumberFormatOptions = {}) {
      if (typeof value === 'string' && !/^-?\d+(?:\.\d+)?$/.test(value))
        throw new RangeError('Expected a decimal value')
      return (
        new Intl.NumberFormat(locale, options).format as (value: number | bigint | string) => string
      )(value)
    },
    bytes(value: number) {
      const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB', 'EiB']
      let i = 0
      while (value >= 1024 && i < units.length - 1) {
        value /= 1024
        i++
      }
      return (
        new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(value) + ' ' + units[i]
      )
    },
    percent: (value: number, options: Intl.NumberFormatOptions = {}) =>
      new Intl.NumberFormat(locale, { ...options, style: 'percent' }).format(value),
    currency(
      value: string | number | bigint,
      currency: string,
      options: Intl.NumberFormatOptions = {},
    ) {
      if (typeof value === 'string' && !/^-?\d+(?:\.\d+)?$/.test(value))
        throw new RangeError('Currency requires a canonical decimal value')
      if (typeof value === 'number' && !Number.isFinite(value))
        throw new RangeError('Invalid currency amount')
      // ECMA-402 preserves the exact mathematical value of decimal strings.
      const format = new Intl.NumberFormat(locale, { ...options, style: 'currency', currency })
        .format as (amount: string | number | bigint) => string
      return format(value)
    },
    date: (value: Date | number | string, options: Intl.DateTimeFormatOptions = {}) =>
      new Intl.DateTimeFormat(locale, {
        ...(Object.keys(options).length ? {} : { dateStyle: 'medium' as const }),
        calendar: 'gregory',
        ...options,
        timeZone,
      }).format(instant(value)),
    dateTime: (value: Date | number | string, options: Intl.DateTimeFormatOptions = {}) =>
      new Intl.DateTimeFormat(locale, {
        ...(Object.keys(options).length
          ? {}
          : { dateStyle: 'medium' as const, timeStyle: 'short' as const }),
        calendar: 'gregory',
        ...options,
        timeZone,
      }).format(instant(value)),
    dateRange: (start: Date | number | string, end: Date | number | string) =>
      new Intl.DateTimeFormat(locale, {
        dateStyle: 'medium',
        calendar: 'gregory',
        timeZone,
      }).formatRange(instant(start), instant(end)),
    calendarDate(value: string) {
      const date = parseCalendarDate(value)
      if (!date) throw new RangeError('Invalid calendar date')
      return new Intl.DateTimeFormat(locale, {
        dateStyle: 'medium',
        calendar: 'gregory',
        timeZone: 'UTC',
      }).format(date)
    },
    relative: (value: number, unit: Intl.RelativeTimeFormatUnit) =>
      new Intl.RelativeTimeFormat(locale, { numeric: 'auto' }).format(value, unit),
    /** Elapsed time up to `reference` in the largest whole unit, clamping future clock skew to now. */
    ago(value?: Date | number | string, reference = Date.now()) {
      if (value === undefined || value === '') return ''
      let ms: number
      try {
        ms = instant(value).getTime()
      } catch {
        return ''
      }
      const seconds = Math.min(0, Math.round((ms - reference) / 1000))
      const units: [Intl.RelativeTimeFormatUnit, number][] = [
        ['year', 31_536_000],
        ['month', 2_592_000],
        ['day', 86_400],
        ['hour', 3600],
        ['minute', 60],
      ]
      const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
      for (const [unit, size] of units) {
        if (Math.abs(seconds) >= size) return rtf.format(Math.trunc(seconds / size), unit)
      }
      return rtf.format(0, 'minute')
    },
    list: (values: readonly string[]) =>
      new Intl.ListFormat(locale, { style: 'long', type: 'conjunction' }).format(values),
    compare: new Intl.Collator(locale, { numeric: true, sensitivity: 'base' }).compare,
  }
}

/** Keep a left-to-right value such as a masked number in order inside right-to-left text. */
export function isolate(value: string) {
  return `\u2066${value}\u2069`
}

export function useFormat() {
  const { locale } = useI18n()
  return computed(() => createFormatters(locale.value))
}
