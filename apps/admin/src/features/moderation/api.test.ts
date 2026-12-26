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

it('keeps the global profiles option and lets a scoped queue switch modules directly', async () => {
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
  const summaries: URLSearchParams[] = []
  let runtime!: ReturnType<typeof useRuntime>
  vi.stubGlobal('fetch', async (request: Request) => {
    const { pathname, searchParams } = new URL(request.url)
    if (pathname.endsWith('/summary')) {
      summaries.push(searchParams)
      const selected = searchParams.get('module')
      return Response.json({
        waiting: selected ? 2 : 4,
        kinds: [],
        modules: selected ? [selected] : ['profiles', 'sample'],
      })
    }
    return Response.json({ items: [] })
  })
  const page = defineComponent(() => {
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
  document.body.append(host)
  app.mount(host)
  try {
    const field = () => host.querySelector('#moderationview-field-module')
    await vi.waitFor(() => expect(field()).toBeTruthy())
    await runtime.router.push('/?school=east&campus=north&module=sample')
    await vi.waitFor(() => {
      expect(summaries.map((query) => Object.fromEntries(query))).toEqual(expect.arrayContaining([
        { school: 'east', campus: 'north', module: 'sample' },
        { school: 'east', campus: 'north' },
      ]))
      expect(field()).toBeTruthy()
    })
    const selector = field()!.closest('.ant-select-selector')!
    selector.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    const option = () => [...document.body.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((item) => item.textContent === admin['zh-CN']['page.moderation.modules.profiles'])
    await vi.waitFor(() => expect(option()).toBeTruthy())
    option()!.click()
    await vi.waitFor(() => expect(runtime.router.currentRoute.value.query).toMatchObject({
      school: 'east', campus: 'north', module: 'profiles',
    }))
    await vi.waitFor(() => expect(summaries.some((query) => query.get('module') === 'profiles')).toBe(true))
  } finally {
    app.unmount()
    host.remove()
    history.replaceState({}, '', '/')
    vi.unstubAllGlobals()
  }
})
