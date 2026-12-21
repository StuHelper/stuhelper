import { expect, it } from 'vitest'
import { createFormatters, parseCalendarDate, isolate } from './format'

const fmt = createFormatters('en-US')
it('requires an explicit instant offset and renders in Shanghai', () => {
  expect(() => fmt.dateTime('2025-01-01T00:00:00')).toThrow(RangeError)
  expect(() => fmt.date(NaN)).toThrow(RangeError)
  expect(fmt.date('2024-12-31T16:00:00Z')).toBe('Jan 1, 2025')
  expect(fmt.dateTime('2025-01-01T00:00:00+08:00')).toBe(fmt.dateTime('2024-12-31T16:00:00Z'))
})
it('rejects rolled over and malformed calendar dates', () => {
  expect(parseCalendarDate('2024-02-29')?.toISOString()).toBe('2024-02-29T00:00:00.000Z')
  expect(parseCalendarDate('2023-02-29')).toBeUndefined()
  expect(parseCalendarDate('2024-2-9')).toBeUndefined()
})
it('retains decimal precision for currency and rejects ambiguous amounts', () => {
  expect(fmt.currency('9007199254740993.01', 'USD')).toBe('$9,007,199,254,740,993.01')
  expect(() => fmt.currency('1e3', 'USD')).toThrow(RangeError)
  expect(() => fmt.currency(Infinity, 'USD')).toThrow(RangeError)
})
it('clamps future skew and isolates LTR identifiers in RTL text', () => {
  expect(fmt.ago(60000, 0)).toBe(fmt.ago(0, 0))
  expect(fmt.ago(0, 7200000)).toBe('2 hours ago')
  expect(isolate('123-ABC')).toBe('\u2066123-ABC\u2069')
})
it('formats localized lists and binary units', () => {
  expect(fmt.list(['A', 'B', 'C'])).toBe('A, B, and C')
  expect(fmt.bytes(1536)).toBe('1.5 KiB')
  expect(fmt.bytes(1024 ** 2)).toBe('1 MiB')
})

it('formats byte counts with binary units and localized fractions', () => {
  const { bytes } = createFormatters('en-US')
  expect([0, 1023, 1024, 1048576, 2 ** 40].map(bytes)).toEqual([
    '0 B',
    '1,023 B',
    '1 KiB',
    '1 MiB',
    '1 TiB',
  ])
  expect(createFormatters('fr-FR').bytes(1536)).toBe('1,5 KiB')
})
