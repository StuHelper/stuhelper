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
  vi.stubGlobal('fetch', async (request: Request) => {
    const path = new URL(request.url).pathname
    if (path === '/api/v1/admin/overview') {
      return Response.json({
        cards: [
          {
            key: 'moderation.profiles',
            count: 2,
            route_path: '/moderation/queue?module=profiles',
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
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
