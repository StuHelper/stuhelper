import { expect, it } from 'vitest'
import { createFormatters } from './format'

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
