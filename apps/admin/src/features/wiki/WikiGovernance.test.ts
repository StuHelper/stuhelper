// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref, type Component } from 'vue'
import { afterEach, it, expect, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/admin'
import PatrolReview from './PatrolReview.vue'
import WikiStructure from './WikiStructure.vue'
import WikiPlacement from './WikiPlacement.vue'

vi.mock('ant-design-vue', async (original) => ({
  ...(await original<typeof import('ant-design-vue')>()),
  Modal: defineComponent({
    setup(_, { slots }) {
      return () => h('aside', slots.default?.())
    },
  }),
}))
let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  vi.unstubAllGlobals()
})
function mount(view: Component) {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(
      {
        id: 'actor',
        display_name: '',
        username: 'editor',
        is_super_admin: false,
        permissions: [],
        grants: [],
        closure_effective_at: null,
        consent_required: false,
      },
      rt.csrf(),
    )
    return () => h(view)
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'wiki.title' } }], messages, {})
  const host = document.createElement('div')
  app.mount(host)
  stop = () => app.unmount()
  return host
}
async function fill(host: HTMLElement, name: string, value: string) {
  const input = host.querySelector<HTMLInputElement>('[name="' + name + '"]')!
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}

it('prevents self-verification and requires a reason for an independent patrol', async () => {
  const item = ref({
    own_revision: true,
    id: 'page',
    section_id: 'board',
    campus: '',
    title: 'test',
    short_code: '1234567890',
    revision_id: 'current',
    page_revision: 5,
    published_at: '',
  })
  const requests: Request[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    requests.push(r)
    if (r.url.endsWith('/checks')) return Response.json({ revision: 6 })
    if (r.url.includes('/history')) return Response.json({ items: [{ id: 'current', version_no: 1 }] })
    return Response.json({ markdown: 'latest text' })
  })
  const host = mount(defineComponent(() => () => h(PatrolReview, { school: 'east', item: item.value })))
  await vi.waitFor(() => expect(host.querySelector('.text-diff')?.textContent).toContain('latest text'))
  const submit = host.querySelector<HTMLButtonElement>('[type=submit]')!
  expect(submit.disabled).toBe(true)
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  expect(requests.some((r) => r.method === 'POST')).toBe(false)
  item.value = { ...item.value, own_revision: false }
  await nextTick()
  expect(submit.disabled).toBe(true)
  await fill(host, 'reason', 'reviewed')
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(requests.at(-1)?.method).toBe('POST'))
  expect(requests.at(-1)?.headers.get('Idempotency-Key')).toBeTruthy()
  expect(await requests.at(-1)!.json()).toEqual({
    expected_page_revision: 5,
    revision_id: 'current',
    reason: 'reviewed',
  })
})

it.each(['archive', 'edit'])('retries a section %s with the refreshed revision in the same dialog', async (action) => {
  const patches: Request[] = []
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.method === 'PATCH') {
      patches.push(req)
      return Response.json({ code: 'conflict' }, { status: 409 })
    }
    if (req.url.endsWith('/schools')) return Response.json([])
    if (req.url.endsWith('/tree')) return Response.json({ pages: [] })
    return Response.json({
      items: [
        {
          slug: 'guides',
          id: 'board',
          names: { 'zh-CN': patches.length ? 'Updated guides' : 'Guides' },
          nav_group: patches.length ? 'new group' : 'old group',
          status: 'active',
          revision: patches.length ? 9 : 8,
          sort_order: 1,
          published_count: 2,
        },
      ],
    })
  })
  const host = mount(defineComponent(() => () => h(WikiStructure, { school: 'east' })))
  await vi.waitFor(() => expect(host.textContent).toContain('Guides'))
  const label = action === 'archive' ? '归档板块' : '编辑'
  Array.from(host.querySelectorAll('button')).find((button) => button.textContent?.replace(/\s/g, '') === label)!.click()
  await nextTick()
  if (action === 'edit') await fill(host, 'en-US', 'Local title')
  await fill(host, 'reason', 'manage board')
  host.querySelector('aside form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(host.textContent).toContain('Updated guides'))
  if (action === 'archive') expect(host.querySelector('[role=alert]')?.textContent).toContain('无法归档')
  expect(patches[0].url).toMatch(/\/sections\/board$/)
  expect(patches[0].headers.get('Idempotency-Key')).toBeTruthy()
  expect(await patches[0].json()).toMatchObject({ expected_section_revision: 8, reason: 'manage board' })
  host.querySelector('aside form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(patches).toHaveLength(2))
  expect(await patches[1].json()).toEqual({
    expected_section_revision: 9,
    reason: 'manage board',
    ...(action === 'archive'
      ? { status: 'archived' }
      : { names: { 'zh-CN': 'Updated guides', 'en-US': 'Local title' }, nav_group: 'new group', sort_order: 1 }),
  })
})

it.each(['move', 'remove'])('shows the correct conflict message for %s', async (action) => {
  const requests: string[] = []
  vi.stubGlobal('fetch', async (req: Request) => {
    const path = new URL(req.url).pathname
    requests.push(path)
    if (path.endsWith('/schools')) return Response.json([])
    if (path.endsWith('/tree')) return Response.json({ pages: [] })
    if (path.endsWith('/placement'))
      return Response.json({ id: 'page', revision: 3, state: 'published', section_id: 'board', sort_order: 1 })
    return Response.json({ code: 'conflict' }, { status: 409 })
  })
  const host = mount(defineComponent(() => () => h(WikiPlacement, { school: 'east', sections: [] })))
  await fill(host, 'short_code', '1234567890')
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(host.querySelector('[name=reason]')).toBeTruthy())
  await fill(host, 'reason', 'resolve duplicate')
  if (action === 'remove') {
    Array.from(host.querySelectorAll('button')).find((button) => button.textContent === '永久移除')!.click()
    await nextTick()
    host.querySelector<HTMLButtonElement>('aside button')!.click()
  } else host.querySelectorAll('form')[1].dispatchEvent(new Event('submit', { cancelable: true }))
  const key = action === 'remove' ? 'wiki.conflict' : 'wiki.movingConflict'
  await vi.waitFor(() => expect(host.querySelector('[role=alert]')?.textContent).toBe(messages['zh-CN'][key]))
  expect(requests.some((path) => path.endsWith('/' + action))).toBe(true)
  if (action === 'remove') expect(requests.filter((path) => path.endsWith('/placement'))).toHaveLength(2)
})
