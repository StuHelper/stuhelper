import { afterEach, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref, watch } from 'vue'
import { useDebouncedValue } from './index'

let scope: ReturnType<typeof effectScope>
function setup<T>(run: () => T) {
  vi.useFakeTimers()
  scope = effectScope()
  return scope.run(run)!
}
afterEach(() => {
  scope.stop()
  vi.useRealTimers()
})

it('clears immediately, including a pending edit, and supports a numeric delay', () => {
  const input = ref('initial')
  const value = setup(() => useDebouncedValue(() => input.value, 50))
  input.value = 'typed'
  vi.advanceTimersByTime(49)
  expect(value.value).toBe('initial')
  vi.advanceTimersByTime(1)
  expect(value.value).toBe('typed')
  input.value = 'stale'
  input.value = ''
  expect(value.value).toBe('')
  vi.runAllTimers()
  expect(value.value).toBe('')
})

it('uses the current input on a school switch without issuing a stale query', async () => {
  const school = ref('east')
  const input = ref('first')
  const requests: string[] = []
  const value = setup(() => {
    const q = useDebouncedValue(() => input.value, {
      resetOn: () => [school.value, '*'],
    })
    watch([school, q], ([s, text]) => requests.push(s + '/' + text))
    return q
  })
  input.value = 'next'
  expect(value.value).toBe('first')
  school.value = 'west'
  expect(value.value).toBe('next')
  await nextTick()
  vi.runAllTimers()
  await nextTick()
  expect(requests).toEqual(['west/next'])
})

it('does not restore a previous attribute when revisiting the same field', () => {
  const filters = ref({ field: 'color', value: 'red' })
  const value = setup(() =>
    useDebouncedValue(() => filters.value.value, {
      resetOn: () => filters.value.field,
      immediate: (next, prev) => next === prev.toUpperCase(),
    }),
  )
  filters.value.value = 'RED'
  expect(value.value).toBe('RED')
  filters.value.value = 'blue'
  expect(value.value).toBe('RED')
  filters.value = { field: 'size', value: '' }
  expect(value.value).toBe('')
  filters.value = { field: 'color', value: '' }
  vi.runAllTimers()
  expect(value.value).toBe('')
})

it('debounces URL edits with stable filter values and applies a full clear atomically', async () => {
  const filters = ref({ kind: 'course', q: 'first' })
  const requests: string[] = []
  const value = setup(() => {
    const q = useDebouncedValue(() => filters.value.q, {
      resetOn: () => [filters.value.kind],
    })
    watch(
      () => filters.value.kind + '/' + q.value,
      (key) => requests.push(key),
    )
    return q
  })
  filters.value = { kind: 'course', q: 'next' }
  await nextTick()
  expect(value.value).toBe('first')
  filters.value = { kind: '', q: '' }
  expect(value.value).toBe('')
  await nextTick()
  vi.runAllTimers()
  await nextTick()
  expect(requests).toEqual(['/'])
})
