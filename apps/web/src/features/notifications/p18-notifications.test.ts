// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import type { ClientExtension, ClientRoute } from '@stuhelper/client-core'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { deferred } from '../../../../../packages/test-utils/deferred'
import NotificationsView from './NotificationsView.vue'
import { targetRoute, type Notification } from './api'

const toast = vi.fn()
vi.mock('../../shared/ui/toast', () => ({ useToast: () => toast }))
vi.mock('../account/MeLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('../../shared/ui/ChipScroller.vue', () => ({ default: () => null }))

const now = '2026-01-01T00:00:00Z'
const teacher: Notification = {
  id: '01999999-9999-7000-8000-000000000001',
  title_key: 'teacher_homepage.request_approved',
  box: 'review',
  kind: 'business',
  source_module: 'catalog',
  actor_count: 0,
  reason_code: '',
  target_kind: 'teacher_homepage',
  target_id: '01999999-9999-7000-8000-000000000002',
  target_status: 'accessible',
  target_code: '1234567890',
  target_title: 'Teacher A',
  params: { school: 'east' },
  read_at: now,
  created_at: now,
  updated_at: now,
}
const content: Notification = {
  ...teacher,
  title_key: 'content.hidden',
  source_module: 'community',
  target_kind: 'community_post',
  target_status: 'owner_only',
  target_title: 'Post A',
  params: {},
}
const zh: Record<string, string> = {
  ...messages.initial['zh-CN'],
  'notifications.ownerOnlyStatus': 'Only you',
}
const page = defineComponent(() => () => null)
const teacherDetail: ClientRoute = {
  path: '/teachers/:code([1-9]\\d{9})',
  component: page,
  meta: { title: 'academic.teacher', kind: 'teacher', member: true, capability: 'catalog' },
}
const summary = (count: number) => ({
  count,
  by_box: { interaction: 0, review: count, verification: 0, system: 0 },
})

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  toast.mockClear()
  vi.unstubAllGlobals()
  history.replaceState({}, '', '/')
})

async function inbox(
  notice: Notification,
  {
    routes = [teacherDetail],
    enabled = ['catalog', 'community'],
    extensions = [],
    read,
    poll,
  }: {
    routes?: ClientRoute[]
    enabled?: string[]
    extensions?: ClientExtension[]
    read?: () => Promise<void>
    poll?: () => Promise<Response>
  } = {},
) {
  let rt!: ReturnType<typeof useRuntime>
  let items = [notice]
  let polls = 0
  const writes: string[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    const path = new URL(request.url).pathname
    if (request.method !== 'GET') writes.push(request.method + ' ' + path)
    if (path.endsWith('/auth/session')) return Response.json(rt.principal.value)
    if (path.endsWith('/system/capabilities')) return Response.json({ enabled })
    if (path.endsWith('/notifications')) return Response.json({ items, next_cursor: '' })
    if (path.endsWith('/unread-count')) {
      if (polls++ && poll) return poll()
      return Response.json(summary(notice.read_at ? 0 : 1))
    }
    if (path.endsWith('/read')) {
      await read?.()
      items = items.map((item) => ({ ...item, read_at: now }))
      return Response.json(summary(0))
    }
    if (request.method === 'DELETE') {
      items = []
      return Response.json(summary(0))
    }
    throw new Error(path)
  })
  const shell = defineComponent(() => {
    rt = useRuntime()
    rt.activeSchool.value = 'west'
    rt.principal.value = {
      id: 'member',
      username: 'member',
      display_name: 'Member',
      permissions: ['events.read'],
      grants: [],
      is_super_admin: false,
      consent_required: false,
      closure_effective_at: null,
    }
    return () => h(NotificationsView)
  })
  const app = createShell(
    shell,
    [
      { path: '/', component: page, meta: { title: 'notifications.title' } },
      ...routes,
      {
        path: '/:pathMatch(.*)*',
        component: page,
        meta: { title: 'notFound.title', section: 'missing' },
      },
    ],
    { 'zh-CN': zh },
    { extensions },
  )
  const host = document.createElement('div')
  stop = () => app.unmount()
  app.mount(host)
  await rt.router.isReady()
  const note = () => host.querySelector<HTMLElement>('.note')!
  await vi.waitFor(() => expect(note()).toBeTruthy())
  return { rt, host, note, writes, push: vi.spyOn(rt.router, 'push') }
}

it('opens the projected teacher code at its own school and translates the relative title once', async () => {
  const { note, rt, writes } = await inbox(teacher)
  expect(note().querySelector('.group-title')?.textContent?.trim()).toBe(
    zh['notifications.' + teacher.title_key],
  )
  expect(note().textContent).toContain(teacher.target_title)
  note().click()
  await vi.waitFor(() =>
    expect(rt.router.currentRoute.value.fullPath).toBe('/teachers/1234567890?school=east'),
  )
  expect(writes).toEqual([])
  expect(toast).not.toHaveBeenCalled()
})

it.each([
  ['', 'east'],
  [teacher.target_id!, 'east'],
  ['0123456789', 'east'],
  ['123456789', 'east'],
  ['12345678900', 'east'],
  ['123456789x', 'east'],
  [teacher.target_code, undefined],
  [teacher.target_code, '*'],
  [teacher.target_code, 'east&school=west'],
])('rejects an invalid teacher projection (%s, %s) without delegating it', (target_code, school) => {
  const notificationRoute = vi.fn(() => '/elsewhere')
  const item = { ...teacher, target_code, params: { school } }
  expect(targetRoute(item, [{ id: 'sample', notificationRoute }])).toBeNull()
  expect(notificationRoute).not.toHaveBeenCalled()
})

it.each([
  { name: 'missing', routes: [] },
  { name: 'disabled', enabled: [] },
  {
    name: 'a different page',
    routes: [{ ...teacherDetail, meta: { title: 'common.home', kind: 'course' } }],
  },
])('keeps an accessible teacher visible when the detail route is $name', async (options) => {
  const { note, push } = await inbox(teacher, options)
  expect(note().textContent).toContain(teacher.target_title)
  expect(note().querySelector('.tag')).toBeNull()
  note().click()
  expect(push).not.toHaveBeenCalled()
  expect(toast).not.toHaveBeenCalled()
})

it('keeps an unlinked notification readable and supports explicit read and delete', async () => {
  const { host, note, push, writes } = await inbox({
    ...content,
    target_kind: 'external_event',
    target_status: 'accessible',
    target_code: '',
    read_at: null,
  })
  expect(note().textContent).toContain(zh['notifications.content.hidden'])
  expect(note().textContent).toContain(content.target_title)
  expect(note().querySelector('.tag')).toBeNull()
  expect(writes).toEqual([])
  const action = (key: string) =>
    host.querySelector<HTMLButtonElement>(`[aria-label="${zh['notifications.' + key]}"]`)
  action('markRead')!.click()
  await vi.waitFor(() => expect(action('markRead')).toBeNull())
  note().click()
  expect(toast).not.toHaveBeenCalled()
  expect(push).not.toHaveBeenCalled()
  action('delete')!.click()
  await vi.waitFor(() => expect(note()).toBeNull())
  expect(writes).toEqual([
    'POST /api/v1/notifications/' + content.id + '/read',
    'DELETE /api/v1/notifications/' + content.id,
  ])
})

it('shows unavailable only for a lost target, hides the title and still acknowledges the row', async () => {
  const { note, push, writes } = await inbox({
    ...teacher,
    target_status: 'unavailable',
    target_code: '',
    params: {},
    read_at: null,
  })
  expect(note().querySelector('.tag')?.textContent).toBe(zh['notifications.unavailable'])
  expect(note().textContent).not.toContain(teacher.target_title)
  note().click()
  await vi.waitFor(() => expect(note().querySelector('.dot')).toBeNull())
  expect(writes).toEqual(['POST /api/v1/notifications/' + teacher.id + '/read'])
  expect(push).not.toHaveBeenCalled()
})

it.each([true, false])('shows owner management only when enabled (%s)', async (enabled) => {
  const { note, push } = await inbox(content, {
    routes: [
      { path: '/me/posts', component: page, meta: { title: 'me.title', capability: 'community' } },
    ],
    enabled: enabled ? ['community'] : [],
  })
  expect(note().querySelector('.tag')?.textContent).toBe(
    enabled ? zh['notifications.ownerOnly'] : zh['notifications.ownerOnlyStatus'],
  )
  note().click()
  if (enabled) expect(push).toHaveBeenCalledWith('/me/posts')
  else expect(push).not.toHaveBeenCalled()
  expect(toast).not.toHaveBeenCalled()
})

const event = { ...content, target_kind: 'external_event', target_status: 'accessible' as const }
const events: ClientExtension = {
  id: 'sample',
  notificationRoute: (item) => (item.target_kind === 'external_event' ? '/events' : null),
  routes: [
    {
      path: '/events',
      component: page,
      meta: { title: 'me.title', capability: 'events', permission: 'events.read' },
    },
  ],
}

it('opens an enabled extension only after its unread notice is acknowledged', async () => {
  const receipt = deferred<void>()
  const { note, push, writes } = await inbox(
    { ...event, read_at: null },
    { extensions: [events], enabled: ['events'], read: () => receipt.promise },
  )
  note().click()
  await vi.waitFor(() => expect(writes).toHaveLength(1))
  expect(push).not.toHaveBeenCalled()
  receipt.resolve()
  await vi.waitFor(() => expect(push).toHaveBeenCalledWith('/events'))
  expect(push).toHaveBeenCalledTimes(1)
})

it('acknowledges an unread notice without opening a disabled extension or showing an error', async () => {
  const { note, push, writes } = await inbox({ ...event, read_at: null }, { extensions: [events] })
  note().click()
  await vi.waitFor(() => expect(note().querySelector('.dot')).toBeNull())
  expect(writes).toEqual(['POST /api/v1/notifications/' + event.id + '/read'])
  expect(note().querySelector('.tag')).toBeNull()
  expect(push).not.toHaveBeenCalled()
  expect(toast).not.toHaveBeenCalled()
})

it('rechecks privileges at click time even before the DOM updates', async () => {
  const { rt, note, push } = await inbox(event, { extensions: [events], enabled: ['events'] })
  expect(note().matches('button:enabled')).toBe(true)
  rt.principal.value = { ...rt.principal.value!, permissions: [] }
  note().click()
  await nextTick()
  expect(push).not.toHaveBeenCalled()
  expect(toast).not.toHaveBeenCalled()
})

it('does not use a stale teacher projection if its visibility changes during the write', async () => {
  const receipt = deferred<void>()
  const item = { ...teacher, read_at: null }
  const { rt, note, writes, push } = await inbox(item, { read: () => receipt.promise })
  note().click()
  await vi.waitFor(() => expect(writes).toHaveLength(1))
  Object.assign(item, { target_status: 'unavailable', target_title: '', target_code: '', params: {} })
  await rt.client.refetchQueries({ queryKey: ['notifications-list'] })
  expect(note().textContent).not.toContain(teacher.target_title)
  receipt.resolve()
  await vi.waitFor(() => expect(note().querySelector('.dot')).toBeNull())
  expect(push).not.toHaveBeenCalled()
})

it('keeps the read receipt ahead of a stale poll and rechecks route access', async () => {
  const pending = deferred<Response>()
  const polling = deferred<void>()
  const receipt = deferred<void>()
  const { rt, note, writes, push } = await inbox(
    { ...teacher, read_at: null },
    {
      read: () => receipt.promise,
      poll: () => {
        polling.resolve()
        return pending.promise
      },
    },
  )
  const stale = rt.client.refetchQueries({ queryKey: ['notifications-unread'] })
  await polling.promise
  note().click()
  await vi.waitFor(() => expect(writes).toHaveLength(1))
  expect(push).not.toHaveBeenCalled()
  rt.client.setQueriesData({ queryKey: ['capabilities'] }, { enabled: [] })
  await nextTick()
  receipt.resolve()
  await vi.waitFor(() => expect(note().querySelector('.dot')).toBeNull())
  pending.resolve(Response.json(summary(1)))
  await stale
  const key = ['notifications-unread', rt.sessionEpoch.value, rt.scope(false), null]
  expect(rt.client.getQueryData(key)).toEqual(summary(0))
  expect(push).not.toHaveBeenCalled()
  expect(toast).not.toHaveBeenCalled()
})

it('does not let a late read receipt overwrite a newer denial of the unread summary', async () => {
  const receipt = deferred<void>()
  const poll = vi.fn(async () => Response.json({ code: 'forbidden' }, { status: 403 }))
  const { rt, note, push, writes } = await inbox(
    { ...teacher, read_at: null },
    { read: () => receipt.promise, poll },
  )
  note().click()
  await vi.waitFor(() => expect(writes).toHaveLength(1))
  const key = ['notifications-unread', rt.sessionEpoch.value, rt.scope(false), null]
  await rt.client.refetchQueries({ queryKey: key })
  await vi.waitFor(() => expect(rt.authSeq.value).toBe(1))
  expect(rt.client.getQueryData(key)).toBeUndefined()
  receipt.resolve()
  await vi.waitFor(() =>
    expect(rt.client.getMutationCache().getAll().some((m) => m.state.status === 'pending')).toBe(false),
  )
  expect(push).not.toHaveBeenCalled()
  expect(rt.client.getQueryData(key)).toBeUndefined()
  expect(rt.client.getQueryState(key)?.error).toMatchObject({ status: 403 })
  expect(poll).toHaveBeenCalledTimes(1)
})
