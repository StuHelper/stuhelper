// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { effectScope, reactive, ref } from 'vue'
import { directoryLocation, purgeDirectoryFilters, useCleanPageFilters, useDirectorySession } from './directoryFilters'

const runtime = {
  principal: ref<{ id: string } | null>({ id: 'demo' }),
  sessionEpoch: ref(0),
  denialEpoch: ref(0),
}
const route = reactive({ path: '/courses', fullPath: '/courses', query: {}, hash: '' })
vi.mock('@stuhelper/vue-core', () => ({ useRuntime: () => runtime }))
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ replace: vi.fn() }) }))

let scope: ReturnType<typeof effectScope>
beforeEach(() => {
  runtime.principal.value = { id: 'demo' }
  history.replaceState({ directoryEntry: 'one' }, '')
  route.path = route.fullPath = '/courses'
  scope = effectScope()
  scope.run(useDirectorySession)
})
afterEach(() => {
  scope.stop()
  vi.restoreAllMocks()
  purgeDirectoryFilters()
})

it('isolates schools and history entries and erases both copies on a denial, account change or logout', () => {
  const school = ref('east')
  const page = scope.run(() => useCleanPageFilters('course', school))!
  const saved = () => Object.keys(sessionStorage).filter(k => k.startsWith('stuhelper.directory.'))
  page.replace({ q: 'alpha' })
  school.value = 'west'
  expect(page.values.value.q).toBe('')
  page.replace({ q: 'beta' })
  school.value = 'east'
  expect(page.values.value.q).toBe('alpha')
  history.replaceState({ directoryEntry: 'two' }, '')
  route.fullPath = '/courses?school=east'
  expect(page.values.value.q).toBe('')
  page.replace({ q: 'gamma' })
  expect(saved()).toHaveLength(3)
  runtime.denialEpoch.value++
  expect(saved()).toHaveLength(0)
  expect(page.values.value.q).toBe('')
  page.replace({ q: 'delta' })
  runtime.principal.value = { id: 'second' }
  expect(saved()).toHaveLength(0)
  expect(page.values.value.q).toBe('')
  page.replace({ q: 'epsilon' })
  runtime.principal.value = null
  runtime.sessionEpoch.value++
  expect(saved()).toHaveLength(0)
  expect(page.values.value.q).toBe('')
})

it('passes drilldown through an opaque entry and works when tab storage is unavailable', () => {
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('blocked') })
  const link = directoryLocation('/courses', { q: 'private-text', school: 'east' })
  expect(JSON.stringify(link)).not.toContain('private-text')
  if (typeof link === 'string' || !link.state) throw new Error('missing entry')
  history.replaceState(link.state, '')
  const page = scope.run(() => useCleanPageFilters('course', ref('east')))!
  expect(page.values.value.q).toBe('private-text')
  page.replace({ q: 'changed' })
  expect(page.values.value.q).toBe('changed')
  runtime.denialEpoch.value++
  expect(page.values.value.q).toBe('')
})

it('drops pending URL filters on logout or denial before the school resolves', () => {
  const school = ref<string | undefined>(undefined)
  route.query = { q: 'secret-pending' }
  route.fullPath = '/courses?q=secret-pending'
  const page = scope.run(() => useCleanPageFilters('course', school))!
  route.query = {}
  route.fullPath = '/courses'
  runtime.principal.value = null
  runtime.sessionEpoch.value++
  runtime.principal.value = { id: 'other-user' }
  school.value = 'east'
  expect(page.values.value.q).toBe('')
})
