// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import type { ClientRoute, RouteMeta } from '@stuhelper/client-core'
import admin from '@stuhelper/i18n/admin'
import AdminShell from './AdminShell.vue'

it('expands the active group, follows its tab and defaults only required school scopes', async () => {
  vi.stubGlobal('matchMedia', () => ({
    matches: false, addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {},
  }))
  const observers = new Map<Element, () => void>()
  vi.stubGlobal('ResizeObserver', class {
    constructor(private callback: () => void) {}
    observe(el: Element) { observers.set(el, this.callback) }
    unobserve(el: Element) { observers.delete(el) }
    disconnect() {}
  })
  vi.stubGlobal('fetch', async (request: Request) => {
    if (new URL(request.url).pathname === '/api/v1/admin/schools') {
      return Response.json([{ slug: 'east', name: 'East' }, { slug: 'west', name: 'West' }])
    }
    return Response.json({})
  })
  const component = defineComponent(() => () => h('div'))
  const routes: ClientRoute[] = [
    { path: '/', component, meta: { title: 'overview.title', group: 'overview', menu: true } },
    { path: '/teachers', component, meta: { title: 'page.teacherHomepage.title', group: 'academic', menu: true, requireSchool: true } },
    { path: '/matches', component, meta: { title: 'page.teacherHomepage.matchingTitle', group: 'academic', activeMenu: '/teachers', requireSchool: true } },
    { path: '/queue', component, meta: { title: 'page.moderation.queueTitle', group: 'moderation', menu: true, requireSchool: true, globalModule: 'profiles' } },
    { path: '/restricted', component, meta: { title: 'users.title' } },
  ]
  const menus = routes.filter(({ meta }) => meta.menu)
  let runtime!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    runtime = useRuntime()
    runtime.confirmSession({
      id: 'admin', username: 'admin', display_name: 'Admin', is_super_admin: true,
      consent_required: false, closure_effective_at: null, permissions: [], grants: [],
    }, runtime.csrf())
    const route = useRoute()
    return () => route.path === '/restricted'
      ? h(AdminShell, { ready: true, menus: menus.filter((item) => item.path === '/queue') })
      : h(AdminShell, { ready: true, menus, current: route.meta as RouteMeta })
  })
  const app = createShell(root, routes, admin, {})
  const host = document.createElement('div')
  document.body.append(host)
  app.mount(host)
  try {
    const { router } = runtime
    await router.isReady()
    expect(runtime.school.value).toBe('')
    await router.push('/matches?tab=pending#list')
    await vi.waitFor(() => expect(runtime.school.value).toBe('east'))
    expect(router.currentRoute.value.query.tab).toBe('pending')
    expect(router.currentRoute.value.hash).toBe('#list')
    await vi.waitFor(() =>
      expect(host.querySelector('nav .ant-menu-submenu-open .ant-menu-item-selected a')?.getAttribute('href'))
        .toContain('/teachers?school=east'),
    )
    expect(host.querySelector('.tabs .active a')?.getAttribute('href')).toContain('/teachers?school=east')

    await router.push('/queue?module=profiles')
    await nextTick()
    expect(runtime.school.value).toBe('')
    // G02-007. A rejected navigation must not close the active tab.
    const rejected = vi.fn(() => false)
    const removeGuard = router.beforeEach(rejected)
    host.querySelector<HTMLButtonElement>('.tabs .active button')!.click()
    await vi.waitFor(() => expect(rejected).toHaveBeenCalled())
    expect(host.querySelector('.tabs .active a')?.getAttribute('href')).toContain('/queue')
    expect(router.currentRoute.value.path).toBe('/queue')
    removeGuard()
    await router.push('/teachers?school=west')
    await nextTick()
    expect(runtime.school.value).toBe('west')
    const tabs = host.querySelector<HTMLElement>('.tabs')!
    const current = tabs.querySelector<HTMLElement>('.active')!
    const nav = host.querySelector<HTMLElement>('nav')!
    const selected = nav.querySelector<HTMLElement>('.ant-menu-item-selected')!
    tabs.getBoundingClientRect = () => new DOMRect(0, 0, 300, 40)
    current.getBoundingClientRect = () => new DOMRect(260, 0, 100, 40)
    nav.getBoundingClientRect = () => new DOMRect(0, 0, 256, 300)
    selected.getBoundingClientRect = () => new DOMRect(0, 290, 256, 40)
    observers.get(tabs)!()
    observers.get(nav)!()
    expect(tabs.scrollLeft).toBe(60)
    expect(nav.scrollTop).toBe(30)
    runtime.locale.value = 'en-US'
    await nextTick()
    expect(tabs.scrollLeft).toBe(120)
    expect(nav.scrollTop).toBe(60)
    await router.push('/restricted')
    expect(host.textContent).toContain(admin['en-US']['error.forbidden'])
    const back = host.querySelector<HTMLButtonElement>('.ant-layout-content button')!
    expect(back.textContent).toBe(admin['en-US']['shell.backToWorkspace'])
    back.click()
    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/queue'))
  } finally {
    app.unmount()
    host.remove()
    history.replaceState({}, '', '/')
    localStorage.clear()
    vi.unstubAllGlobals()
  }
})
