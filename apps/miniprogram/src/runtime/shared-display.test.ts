import { expect, it } from 'vitest'
import { t } from './i18n'
import { avatarTone, dateGroup, formatBytes, relativeTime } from './shared-display'

it('matches mobile binary units and rounding across the display boundaries', () => {
  expect([0, 1023, 1024, 1536, 2 ** 20, 15 * 2 ** 20, 2 ** 30].map(formatBytes)).toEqual([
    '0 B', '1023 B', '1 KB', '1.5 KB', '1.0 MB', '15.0 MB', '1.00 GB',
  ])
})

it('groups a notification across Shanghai midnight without changing its elapsed minutes', () => {
  const now = Date.parse('2026-12-28T16:02:00Z')
  const before = '2026-12-28T15:59:00Z'
  expect(dateGroup(before, now)).toBe(t('common.yesterday'))
  expect(dateGroup('2026-12-28T16:00:00Z', now)).toBe(t('home.today'))
  expect(relativeTime(before, now)).toBe(t('common.minutesAgo', { count: 3 }))
  expect(relativeTime('2026-12-28T14:01:00Z', now)).toBe(t('common.hoursAgo', { count: 2 }))
  expect(relativeTime('2026-12-28T16:01:30Z', now)).toBe(t('common.justNow'))
})

it('hashes Unicode code points into the same six avatar tones as Flutter', () => {
  expect(avatarTone('')).toBe(1)
  expect(avatarTone('A')).toBe(6)
  expect(avatarTone('A🌊')).toBe(((65 * 31 + 0x1f30a) % 6) + 1)
  expect(new Set(Array.from('abcdef', avatarTone)).size).toBe(6)
})

it('uses a fixed set of gradient classes, stable heights and balanced columns across appends', async () => {
  const { fileBadge } = await import('./shared-display')
  const { columns, coverTone, coverHeight } = await import('./gradients')
  expect(['a.PDF', 'a.Ppt', 'a.7z', 'a.MD', 'a.xlsx', 'README'].map((n) => fileBadge(n).fileTone))
    .toEqual(['pdf', 'pptx', 'zip', 'docx', 'other', 'other'])
  const channels = ['course', 'campus', 'resource', 'market', 'team', 'review']
  expect(channels.map(coverTone)).toEqual(channels)
  expect(channels).toContain(coverTone('custom channel'))
  expect(new Set(Array.from('012345', coverHeight))).toEqual(new Set([168, 132, 106]))
  const items = [168, 106, 106, 132].map((height) => ({ height }))
  expect(columns(items)).toEqual([[0, 3], [1, 2]])
  expect(columns([...items, { height: 132 }])).toEqual([[0, 3], [1, 2, 4]])
})
