import { expect, it } from 'vitest'
import { diffText } from './textDiff'
it('retains common tokens between two edits', () => {
  const parts = diffText('red and blue', 'green and white')
  expect(parts).toContainEqual({ kind: 'equal', text: ' and ' })
  expect(
    parts
      .filter((p) => p.kind !== 'added')
      .map((p) => p.text)
      .join(''),
  ).toBe('red and blue')
  expect(
    parts
      .filter((p) => p.kind !== 'removed')
      .map((p) => p.text)
      .join(''),
  ).toBe('green and white')
})
it('uses line comparison past 90000 token pairs and bounds large line diffs', () => {
  const shared = 'word '.repeat(151)
  expect(diffText(shared + 'a', shared + 'b')).toEqual([
    { kind: 'removed', text: shared + 'a' },
    { kind: 'added', text: shared + 'b' },
  ])
  const lines = 'line\n'.repeat(200)
  const parts = diffText(lines + 'a\nend', lines + 'b\nend')
  expect(parts[0]).toEqual({ kind: 'equal', text: lines })
  expect(parts.at(-1)).toEqual({ kind: 'equal', text: '\nend' })
})
