// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import OverviewView from './OverviewView.vue'

it('renders capability health rows as enabled objects and links moderation cards to /moderation/queue', async () => {
  vi.stubGlobal('matchMedia', () => ({
    matches: false,
    media: '',
    onchange: null,
    addListener() {},
    removeListener() {},
    addEventListener() {},
    removeEventListener() {},
    dispatchEvent: () => false,
  }))
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  let runtime!: ReturnType<typeof useRuntime>
  const requests: URL[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    const path = new URL(request.url).pathname
    if (path === '/api/v1/admin/overview') {
      requests.push(new URL(request.url))
      return Response.json({
        cards: [
          { key: 'feedback.open', count: 2, route_path: '/feedback?state=open' },
          { key: 'open_platform.pending_apps', count: 1, route_path: '/open-platform?state=pending' },
          { key: 'open_platform.overdue_notices', count: 1, route_path: '/open-platform?tab=notices&overdue=true' },
          { key: 'moderation.wiki', count: 1, route_path: '/moderation/queue?module=wiki' },
          {
            key: 'moderation.profiles',
            count: 2,
            route_path: '/moderation/queue?module=profiles',
            danger: false,
          },
          {
            key: 'teacher_homepage.pending_matches',
            count: 3,
            route_path: '/teacher-homepage/matching?school=east&tab=matches#results',
            danger: false,
          },
        ],
        capabilities: ['overview', 'legal'],
      })
    }
    return Response.json({})
  })

  const root = defineComponent(() => {
    const rt = useRuntime()
    runtime = rt
    rt.confirmSession(
      {
        id: 'admin-1',
        username: 'admin',
        display_name: 'Admin',
        consent_required: false,
        closure_effective_at: null,
        is_super_admin: true,
        permissions: ['admin.overview.read'],
        grants: [],
      },
      rt.csrf(),
    )
    return () => h(OverviewView)
  })
  const app = createShell(
    root,
    [
      { path: '/', component: root, meta: { title: 'overview.title' } },
      { path: '/feedback', component: root, meta: { title: 'feedback.title' } },
      { path: '/open-platform', component: root, meta: { title: 'openPlatform.title' } },
      { path: '/teacher-homepage/matching', component: root, meta: { title: 'page.teacherHomepage.matchingTitle' } },
      { path: '/moderation/queue', component: defineComponent(() => () => h('div')), meta: { title: 'page.moderation.queueTitle' } },
    ],
    admin,
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('overview'))
    const codes = [...host.querySelectorAll('tbody code')].map((el) => el.textContent)
    expect(codes).toEqual(['overview', 'legal'])
    const tags = [...host.querySelectorAll('tbody .ant-tag')].map((el) => el.textContent?.trim())
    expect(tags).toEqual([admin['zh-CN']['overview.enabled'], admin['zh-CN']['overview.enabled']])
    const cardLink = host.querySelector<HTMLAnchorElement>('a[href*="/moderation/queue?module=profiles"]')
    expect(cardLink).toBeTruthy()
    expect(new URL(cardLink!.href).searchParams.has('school')).toBe(false)
    const links = [...host.querySelectorAll<HTMLAnchorElement>('a')].map(a => a.getAttribute('href'))
    expect(links).toEqual(expect.arrayContaining([
      '/feedback?state=open', '/open-platform?state=pending', '/open-platform?tab=notices&overdue=true',
      '/moderation/queue?module=wiki',
    ]))
    await runtime.router.push('/?school=west')
    await vi.waitFor(() => expect(requests.at(-1)?.searchParams.get('school')).toBe('west'))
    const target = (path: string) => new URL(host.querySelector<HTMLAnchorElement>('a[href*="' + path + '"]')!.href)
    await vi.waitFor(() => {
      expect(Object.fromEntries(target('/moderation/queue?module=profiles').searchParams)).toEqual({
        school: 'west', module: 'profiles',
      })
      const matching = target('/teacher-homepage/matching')
      expect(matching.searchParams.getAll('school')).toEqual(['west'])
      expect(matching.searchParams.get('tab')).toBe('matches')
      expect(matching.hash).toBe('#results')
    })
    const initial = requests.length
    host.querySelector<HTMLButtonElement>('header button')!.click()
    await vi.waitFor(() => expect(requests.length).toBe(initial + 1))
    expect(requests.at(-1)?.searchParams.get('school')).toBe('west')
  } finally {
    app.unmount()
    history.replaceState({}, '', '/')
    vi.unstubAllGlobals()
  }
})
