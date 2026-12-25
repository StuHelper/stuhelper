// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import UsersView from './UsersView.vue'

vi.mock('ant-design-vue', async (original) => {
  const ui = await original<typeof import('ant-design-vue')>()
  return {
    ...ui,
    Drawer: defineComponent({
      props: { open: Boolean, title: String },
      setup(props, { slots }) {
        return () => (props.open ? h('aside', { 'data-testid': 'user-drawer' }, slots.default?.()) : null)
      },
    }),
  }
})

it('renders user sessions using created_at and expires_at without throwing', async () => {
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
    if (path === '/api/v1/admin/users') {
      return Response.json({
        items: [
          {
            id: '01950000-0000-7000-8000-000000000010',
            username: 'member',
            display_name: 'Demo member',
            status: 'active',
            preferred_school: 'east',
            avatar_review_state: '',
            display_name_review_state: '',
            active_session_count: 1,
            role_codes: [],
            created_at: '2026-01-01T00:00:00Z',
            updated_at: '2026-01-01T00:00:00Z',
          },
        ],
      })
    }
    if (path === '/api/v1/admin/users/01950000-0000-7000-8000-000000000010') {
      return Response.json({
        id: '01950000-0000-7000-8000-000000000010',
        username: 'member',
        display_name: 'Demo member',
        status: 'active',
        preferred_school: 'east',
        preferred_locale: 'zh-CN',
        avatar_review_state: '',
        display_name_review_state: '',
        active_session_count: 1,
        role_codes: [],
        review_count: 2,
        resource_count: 1,
        post_count: 3,
        group_count: 1,
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      })
    }
    if (path === '/api/v1/admin/users/01950000-0000-7000-8000-000000000010/sessions') {
      return Response.json([
        {
          id: '01950000-0000-7000-8000-000000000099',
          auth_kind: 'cookie',
          client_kind: 'web',
          device_label: 'Chrome Linux',
          created_at: '2026-03-01T10:00:00Z',
          expires_at: '2026-03-08T10:00:00Z',
        },
      ])
    }
    return Response.json({})
  })

  const errors: unknown[] = []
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
        permissions: ['users.read', 'sessions.read', 'sessions.manage'],
        grants: [],
      },
      rt.csrf(),
    )
    return () => h(UsersView)
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'users.title' } }],
    admin,
    {},
  )
  app.config.errorHandler = (err) => errors.push(err)
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('@member'))
    const inspectBtn = [...host.querySelectorAll('button')].find((b) =>
      b.textContent?.includes(admin['zh-CN']['users.inspect']),
    )
    expect(inspectBtn).toBeTruthy()
    inspectBtn!.click()
    await vi.waitFor(() => {
      const drawer = host.querySelector('[data-testid="user-drawer"]')
      expect(drawer?.textContent).toContain('Chrome Linux')
      expect(drawer?.textContent).toContain('2026')
    })
    expect(errors).toEqual([])
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
