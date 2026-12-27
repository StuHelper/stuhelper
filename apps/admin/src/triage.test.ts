// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { RouterView } from 'vue-router'
import { expect, it, onTestFinished, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import { schoolScope, filterFields } from './shared/scope'
import { directModeration } from './features/moderation/api'
import { reviewModeration } from './features/academic/reviewModeration'
import TriageView from './features/moderation/TriageView.vue'

vi.mock('ant-design-vue', async (original) => ({
  ...await original<typeof import('ant-design-vue')>(),
  Drawer: defineComponent({
    props: { open: Boolean },
    setup: (props, { slots }) => () => props.open ? h('aside', slots.default?.()) : null,
  }),
}))

const delegated = 'wiki.12345678-1234-5678-90ab-123456789abc'
const otherBoard = 'wiki.12345678-1234-5678-90ab-123456789def'

function mountTriage() {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const permission = 'moderation.decide'
  const [location] = filterFields
  const user = {
    id: 'u', username: 'staff', display_name: 'Staff', is_super_admin: false,
    consent_required: false, closure_effective_at: null, permissions: [permission],
    grants: [
      { ...schoolScope('denied'), permission, group_id: 'one' },
      { ...schoolScope('east'), permission, [location]: 'north', module: 'sample' },
      { ...schoolScope('west'), permission, module: 'sample' },
      { ...schoolScope('south'), permission, [location]: 'main', module: 'wiki', group_id: delegated },
      { ...schoolScope(), permission, module: 'profiles' },
    ],
  }
  let rt!: ReturnType<typeof useRuntime>
  const requests: URL[] = []
  const server = { user, denyDetail: false, sessionGate: Promise.resolve() }
  const denied = () => Response.json({ code: 'forbidden' }, { status: 403 })
  const details = () => requests.filter((u) => /\/tasks\/[^/]+$/.test(u.pathname))
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    requests.push(url)
    if (url.pathname.endsWith('/auth/session')) {
      await server.sessionGate
      return Response.json(server.user)
    }
    if (url.pathname.endsWith('/moderation/sections')) return Response.json({
      items: [{ id: delegated.slice(5), names: { 'zh-CN': 'Guides' } }],
    })
    if (url.pathname.endsWith('/schools')) return Response.json([])
    if (url.pathname.endsWith('/summary')) return Response.json({ kinds: [{
      kind: 'review', actions: ['approve', 'reject'], quick_approve: 'approve', quick_reject: 'reject',
    }], modules: ['sample'] })
    if (url.pathname.endsWith('/tasks')) return Response.json({ items: [{
      id: url.searchParams.get('school') || url.searchParams.get('module'), ticket_no: 'T1', revision: 1, content_kind: 'review',
    }] })
    if (/\/tasks\/[^/]+$/.test(url.pathname)) {
      // Bound a regression so a retry loop fails this test without starving the runner.
      if (server.denyDetail) return details().length === 1 ? denied() : new Response(null, { status: 500 })
      const id = url.pathname.split('/').at(-1)
      return Response.json({
        id, ticket_no: id, revision: 1, content_kind: 'review', state: 'waiting', preview: {},
      }, { headers: { 'Cache-Control': 'no-store' } })
    }
    return denied()
  })
  const root = defineComponent(() => {
    rt = useRuntime()
    rt.confirmSession(user, rt.csrf())
    return () => h(RouterView)
  })
  const app = createShell(root, [
    { path: '/', component: TriageView, meta: { permission, title: 'page.moderation.triageTitle' } },
    { path: '/moderation/queue', component: TriageView, meta: { permission, title: 'page.moderation.queueTitle' } },
  ], admin, {})
  app.provide(directModeration, reviewModeration)
  const host = document.createElement('div')
  app.mount(host)
  onTestFinished(() => {
    app.unmount()
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    history.replaceState({}, '', '/')
    vi.unstubAllGlobals()
  })
  const shows = (value: string) =>
    vi.waitFor(() => expect(host.querySelector('article strong')?.textContent).toBe(value))
  return { host, rt, requests, server, details, shows, user, location }
}

it('clears both module and board when a Wiki board is outside the delegation', async () => {
  const { rt, requests, shows } = mountTriage()
  await shows('profiles')
  await rt.router.replace({ query: { school: 'south', module: 'wiki', group_id: otherBoard } })
  await shows('south')
  const queue = requests.filter((u) => u.searchParams.get('school') === 'south')
  for (const endpoint of ['/tasks', '/summary']) {
    expect(queue.some((u) => u.pathname.endsWith(endpoint))).toBe(true)
  }
  for (const { searchParams } of queue) {
    expect(searchParams.get('campus')).toBe('main')
    expect(searchParams.has('module')).toBe(false)
    expect(searchParams.has('group_id')).toBe(false)
  }
})

it.each([undefined, '*', delegated])('retains the Wiki queue for a single delegation with board %s', async (group_id) => {
  const { host, rt, requests, shows, server, user } = mountTriage()
  await shows('profiles')
  await rt.router.replace({ query: { school: 'south', module: 'wiki', group_id } })
  await shows('south')
  const tasks = requests.find((u) => u.pathname.endsWith('/tasks') && u.searchParams.get('school') === 'south')
  expect(tasks?.searchParams.get('module')).toBe('wiki')
  expect(tasks?.searchParams.get('group_id')).toBe(group_id === delegated ? delegated : null)
  if (group_id === delegated) expect(host.querySelector('header')?.textContent).toContain('Guides')
  server.user = { ...user, grants: user.grants.map((g) => g.school === 'south' ? { ...g, module: 'sample', group_id: '*' } : g) }
  await rt.refreshSession()
  await vi.waitFor(() => {
    expect(host.querySelector('article')).toBeNull()
    expect(host.querySelector('[role=alert]')?.textContent).toContain(admin['zh-CN']['error.forbidden'])
  })
})

it('limits the queue to authorized locations, refreshes summaries and recovers after denial', async () => {
  const { rt, requests, shows, location } = mountTriage()
  await shows('profiles')
  await rt.router.replace({ query: { school: 'denied' } })
  await shows('profiles')
  await rt.router.replace({ query: { school: 'east', [location]: 'south' } })
  await shows('east')
  const east = requests.filter((url) => url.searchParams.get('school') === 'east')
  expect(east.some((url) => url.pathname.endsWith('/summary'))).toBe(true)
  expect(east.every((url) => url.searchParams.get(location) === 'north')).toBe(true)
  expect(requests.some((url) => url.searchParams.get('school') === 'denied')).toBe(false)
  await rt.router.replace({ query: { school: 'west' } })
  await shows('west')
  const seq = rt.authSeq.value
  await expect(rt.http.api().GET('/api/v1/admin/audit-logs')).rejects.toMatchObject({ status: 403 })
  await vi.waitFor(() => expect(rt.authSeq.value).toBeGreaterThan(seq))
  await shows('west')
  expect(rt.denialEpoch.value).toBeGreaterThan(0)
})

it('leaves a denied task on its inline error until a manual retry', async () => {
  const { host, rt, server, details, shows, requests } = mountTriage()
  server.denyDetail = true
  const seq = rt.authSeq.value
  await vi.waitFor(() => {
    expect(rt.authSeq.value).toBeGreaterThan(seq)
    expect(requests.filter((u) => u.pathname.endsWith('/tasks')).length).toBe(2)
    expect(rt.client.isFetching()).toBe(0)
  })
  expect(details()).toHaveLength(1)
  const alert = host.querySelector('[role=alert]')!
  expect(alert.textContent).toContain(admin['zh-CN']['error.forbidden'])
  const retry = alert.querySelector('button')!
  expect(retry.textContent?.replace(/\s/g, '')).toBe(admin['zh-CN']['page.common.retry'])
  server.denyDetail = false
  retry.click()
  await shows('profiles')
  expect(details()).toHaveLength(2)
})

it('keeps the decision and recusal error after a scoped 403 with unchanged grants', async () => {
  const { host, rt, shows, requests, server } = mountTriage()
  await shows('profiles')
  host.querySelector<HTMLButtonElement>('footer .ant-btn-primary')!.click()
  await nextTick()
  const input = host.querySelector<HTMLInputElement>('aside [name=reason]')!
  input.value = 'Reviewed'
  input.dispatchEvent(new Event('input'))
  await nextTick()
  const seq = rt.authSeq.value
  let confirm!: () => void
  server.sessionGate = new Promise<void>((resolve) => { confirm = resolve })
  host.querySelector('aside form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(rt.denialEpoch.value).toBe(1))
  expect(host.querySelector('article')).toBeNull()
  expect(host.querySelector('aside [name=reason]')).toBe(input)
  expect(host.querySelector<HTMLButtonElement>('aside [type=submit]')?.disabled).toBe(true)
  confirm()
  await vi.waitFor(() => expect(rt.authSeq.value).toBeGreaterThan(seq))
  await shows('profiles')
  expect(requests.filter((u) => u.pathname.endsWith('/decisions'))).toHaveLength(1)
  expect(host.querySelector<HTMLInputElement>('aside [name=reason]')?.value).toBe('Reviewed')
  expect(host.querySelector('aside .ant-alert-error')?.textContent).toContain(admin['zh-CN']['error.forbidden'])
})

it.each(['school', 'module', 'permission', 'session'])('locks on lost %s and recovers on reauthentication', async (loss) => {
  const { host, rt, shows, user, server } = mountTriage()
  await shows('profiles')
  await rt.router.replace({ query: { school: 'west' } })
  await shows('west')
  if (loss === 'session') rt.clearSession(false)
  else {
    if (loss === 'permission') server.user = { ...user, permissions: [], grants: [] }
    else {
      const grants = user.grants.filter((g) => g.school !== 'west')
      if (loss === 'module') {
        grants.push({ ...schoolScope('west'), permission: 'moderation.decide', module: 'other' })
      }
      server.user = { ...user, grants }
    }
    await rt.refreshSession()
  }
  await vi.waitFor(() => {
    expect(host.querySelector('article')).toBeNull()
    expect(host.querySelector('[role=alert]')?.textContent).toContain(admin['zh-CN']['error.forbidden'])
  })
  server.user = user
  await rt.refreshSession()
  await shows('west')
})
