import { it, expect, vi } from 'vitest'
import { formatMessage, languageName } from './index'
import names from './native-names.json'

it('uses native labels when DisplayNames is unavailable', () => {
  vi.stubGlobal('Intl', {})
  try {
    for (const [locale, name] of Object.entries(names)) expect(languageName(locale)).toBe(name)
  } finally {
    vi.unstubAllGlobals()
  }
})
it('only interpolates own literal fields and does not execute template expressions', () => {
  expect(formatMessage('{a.b} · {n} · {x} · {toString} · {n+1}', { 'a.b': '$&', n: 0 })).toBe(
    '$& · 0 · {x} · {toString} · {n+1}',
  )
})
