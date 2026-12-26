// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import { schoolScope, filterFields } from './shared/scope'
import { directModeration } from './features/moderation/api'
import { reviewModeration } from './features/academic/reviewModeration'
import TriageView from './features/moderation/TriageView.vue'

vi.mock('./features/moderation/TriageCard.vue', () => ({
  default: defineComponent({ props: { id: String }, setup: (props) => () => h('article', props.id) }),
}))

it('limits the queue to authorized locations, refreshes summaries and recovers after denial', async () => {
  const permission = 'moderation.decide'
  const [location] = filterFields
  const user = {
    id: 'u', username: 'staff', display_name: 'Staff', is_super_admin: false,
    consent_required: false, closure_effective_at: null, permissions: [permission],
    grants: [
      { ...schoolScope('denied'), permission, group_id: 'one' },
      { ...schoolScope('east'), permission, [location]: 'north', module: 'sample' },
      { ...schoolScope('west'), permission, module: 'sample' },
      { ...schoolScope(), permission, module: 'profiles' },
    ],
  }
  let rt!: ReturnType<typeof useRuntime>
  const requests: URL[] = []
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    requests.push(url)
    if (url.pathname.endsWith('/auth/session')) return Response.json(user)
    if (url.pathname.endsWith('/schools')) return Response.json([])
    if (url.pathname.endsWith('/summary')) return Response.json({ kinds: [{ kind: 'item' }], modules: ['sample'] })
    if (url.pathname.endsWith('/tasks')) return Response.json({ items: [{
      id: url.searchParams.get('school') || url.searchParams.get('module'), ticket_no: 'T1', revision: 1, content_kind: 'item',
    }] })
    return Response.json({ code: 'forbidden' }, { status: 403 })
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
  try {
    const shows = (value: string) => vi.waitFor(() => expect(host.querySelector('article')?.textContent).toBe(value))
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
  } finally {
    app.unmount()
    history.replaceState({}, '', '/')
    vi.unstubAllGlobals()
  }
})
