import { expect, it } from 'vitest'
import { packageTooLarge } from './api'

it('accepts both exact package limits and rejects either overrun', () => {
  const small = Array.from({ length: 50 }, () => ({ size_bytes: 1 }))
  expect(packageTooLarge(small)).toBe(false)
  expect(packageTooLarge([...small, { size_bytes: 1 }])).toBe(true)
  expect(packageTooLarge([{ size_bytes: 2 ** 30 }, { size_bytes: 2 ** 30 }])).toBe(false)
  expect(packageTooLarge([{ size_bytes: 2 ** 31 }, { size_bytes: 1 }])).toBe(true)
})
