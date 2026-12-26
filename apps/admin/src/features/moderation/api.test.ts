// @vitest-environment jsdom
import { defineComponent, h, ref } from 'vue'
import { RouterView } from 'vue-router'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import { directModeration, useQueueSummary } from './api'
import ModerationView from './ModerationView.vue'

it('waits for the school before requesting the moderation summary', async () => {
  const school = ref('')
  const requests: URL[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    requests.push(new URL(request.url))
    return Response.json({ waiting: 3 })
  })
  const root = defineComponent(() => {
    const summary = useQueueSummary(() => ({ school: school.value }))
    return () => h('div', String(summary.data.value?.waiting ?? ''))
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    school.value = 'east'
    await vi.waitFor(() => expect(host.textContent).toBe('3'))
    expect(requests.map((url) => url.searchParams.get('school'))).toEqual(['east'])
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('exposes the global profiles module filter before a school is selected', async () => {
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
  vi.stubGlobal('fetch', async () => Response.json({ items: [] }))
  const page = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(
      {
        id: 'admin-1',
        username: 'admin',
        display_name: 'Admin',
        consent_required: false,
        closure_effective_at: null,
        is_super_admin: true,
        permissions: ['moderation.decide'],
        grants: [],
      },
      rt.csrf(),
    )
    return () => h(ModerationView, { mode: 'queue' })
  })
  const app = createShell(
    defineComponent(() => () => h(RouterView)),
    [{ path: '/:pathMatch(.*)*', component: page, meta: { title: 'page.moderation.queueTitle' } }],
    admin,
    {},
  )
  app.provide(directModeration, {
    module: 'sample',
    permission: 'sample.moderate',
    revealPermission: 'sample.author.read',
    reveal: () => undefined,
    summary: defineComponent(() => () => h('div')),
    kinds: [],
    states: [],
    actions: () => [],
    list: async () => ({ items: [] }),
    detail: async () => ({
      id: '',
      school: '',
      campus: '',
      short_code: '',
      revision: 1,
      title: '',
      body: '',
      kind: '',
      state: '',
      signed: false,
      featured: false,
    }),
    history: async () => ({ items: [] }),
    decide: async () => ({
      decision_id: 'decision',
      id: '',
      revision: 1,
      state: 'decided',
      target_id: '',
      target_revision: 1,
      target_state: 'published',
    }),
  })
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.querySelector('#moderationview-field-module')).toBeTruthy())
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
