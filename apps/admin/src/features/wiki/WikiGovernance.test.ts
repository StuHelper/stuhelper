// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref, type Component } from 'vue'
import { afterEach, it, expect, vi } from 'vitest'
import { RouterView } from 'vue-router'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/admin'
import PatrolReview from './PatrolReview.vue'
import Manage from './Manage.vue'
import SectionsView from './SectionsView.vue'
import WikiSectionFilter from './WikiSectionFilter.vue'
import WikiStructure from './WikiStructure.vue'
import WikiPlacement from './WikiPlacement.vue'

vi.mock('ant-design-vue', async (original) => ({
  ...(await original<typeof import('ant-design-vue')>()),
  Select: defineComponent({
    props: ['options'],
    setup(props) {
      return () => h('select', props.options.map((item: { value: string }) => h('option', item.value)))
    },
  }),
  Modal: defineComponent({
    setup(_, { slots }) {
      return () => h('aside', slots.default?.())
    },
  }),
}))
let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  history.replaceState({}, '', '/')
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  vi.unstubAllGlobals()
})
let rt: ReturnType<typeof useRuntime>
function mount(view: Component, grants: NonNullable<typeof rt.principal.value>['grants'] = []) {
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
    rt = useRuntime()
    rt.confirmSession(
      {
        id: 'actor',
        display_name: '',
        username: 'editor',
        is_super_admin: false,
        permissions: [],
        grants,
        closure_effective_at: null,
        consent_required: false,
      },
      rt.csrf(),
    )
    // Match AdminShell's keyed router view, including the remount on school changes.
    return () => view === Manage || view === SectionsView ? h(RouterView, { key: rt.school.value }) : h(view)
  })
  const app = createShell(root, [{ path: '/', component: view, meta: { title: 'wiki.title' } }], messages, {})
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
  const keys = ['admin-wiki-page', 'admin-wiki-tree']
  for (const key of keys) rt.client.setQueryData([key], {})
  await fill(host, 'reason', 'reviewed')
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(requests.at(-1)?.method).toBe('POST'))
  for (const key of keys) expect(rt.client.getQueryState([key])?.isInvalidated).toBe(true)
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

const boards = ['north', 'south', '*'].map((campus, i) => ({
  school: 'east', campus, module: 'wiki', permission: 'moderation.decide',
  group_id: 'wiki.00000000-0000-4000-8000-00000000000' + i,
}))

it('limits section choices to grants covering the selected campus', async () => {
  vi.stubGlobal('fetch', async () => Response.json({ items: [] }))
  const campus = ref('south')
  const host = mount(defineComponent(() => () => h(WikiSectionFilter, { school: 'east', campus: campus.value })), boards)
  const choices = () => [...host.querySelectorAll('option')].map(o => o.textContent)
  expect(choices()).toEqual(['', boards[1].group_id, boards[2].group_id])
  campus.value = 'north'
  await nextTick()
  expect(choices()).toEqual(['', boards[0].group_id, boards[2].group_id])
})

it.each([
  ['moderation', Manage, ''],
  ['placement', SectionsView, '/placement'],
] as const)('drops the old school code before the %s lookup, preserving other route state', async (_, view, suffix) => {
  const paths: string[] = []
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} }))
  vi.stubGlobal('fetch', async (request: Request) => {
    const path = new URL(request.url).pathname
    paths.push(path)
    if (path.endsWith('/schools')) return Response.json([])
    if (path.endsWith('/tree')) return Response.json({ sections: [], pages: [] })
    if (path.endsWith('/sections')) return Response.json({ items: [] })
    return Response.json(null)
  })
  const host = mount(view)
  await rt.router.replace('/?school=east&code=1234567890&tab=pages#anchor')
  await vi.waitFor(() => expect(paths).toContain('/api/v1/admin/schools/east/wiki/pages/1234567890' + suffix))
  rt.school.value = 'west'
  await vi.waitFor(() => {
    expect(rt.router.currentRoute.value.query).toEqual({ school: 'west', tab: 'pages' })
    expect(host.querySelector<HTMLInputElement>('[name=short_code]')?.value).toBe('')
  })
  expect(rt.router.currentRoute.value.hash).toBe('#anchor')
  await rt.router.replace('/?school=west&code=2345678901')
  await vi.waitFor(() => expect(paths).toContain('/api/v1/admin/schools/west/wiki/pages/2345678901' + suffix))
  expect(paths.some(path => path.includes('/west/wiki/pages/1234567890'))).toBe(false)
})

async function mountManage(campus: string) {
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} }))
  const host = mount(Manage, [{ ...boards[0], campus, permission: 'wiki.moderate' }])
  await rt.router.replace('/?school=east')
  await vi.waitFor(() => expect(host.querySelector('[name=q]')).toBeTruthy())
  return host
}

const hit = { id: 'new', title: 'New article', short_code: '1234567890', section_id: boards[0].group_id.slice(5) }

it('shows school-wide search hits even if the directory fails or lacks the new article', async () => {
  const other = { ...hit, id: 'other', title: 'Other section', section_id: boards[1].group_id.slice(5) }
  vi.stubGlobal('fetch', async (req: Request) => req.url.includes('/search')
    ? Response.json({ items: [hit, other] })
    : Response.json({ code: 'internal' }, { status: 500 }))
  const host = await mountManage('*')
  await vi.waitFor(() => expect(host.querySelector('[role=alert]')).toBeTruthy())
  await fill(host, 'q', 'article')
  await vi.waitFor(() => expect(host.textContent).toContain(hit.title))
  expect(host.querySelector('[role=alert]')).toBeNull()
  expect(host.textContent).not.toContain(other.title)
  rt.client.setQueriesData({ queryKey: ['admin-wiki-tree'] }, { pages: [], sections: [] })
  await nextTick()
  expect(host.textContent).toContain(hit.title)
})

it('waits for campus authorization and retries a failed directory during search', async () => {
  let finish!: (response: Response) => void
  const pending = new Promise<Response>(resolve => { finish = resolve })
  const directory = vi.fn().mockReturnValueOnce(pending).mockImplementation(() =>
    Response.json({ pages: [{ ...hit, campus: 'north' }], sections: [] }))
  vi.stubGlobal('fetch', async (req: Request) => req.url.includes('/search')
    ? Response.json({ items: [hit] }) : directory())
  const host = await mountManage('north')
  await fill(host, 'q', 'article')
  await vi.waitFor(() => expect(rt.client.getQueryCache().find({
    queryKey: ['admin-wiki-search'], exact: false, predicate: q => q.state.status === 'success',
  })).toBeDefined())
  await nextTick()
  expect(host.querySelector('.ant-skeleton')).toBeTruthy()
  expect(host.textContent).not.toContain(hit.title)
  finish(Response.json({ code: 'internal' }, { status: 500 }))
  await vi.waitFor(() => expect(host.querySelector('[role=alert] button')).toBeTruthy())
  expect(host.textContent).not.toContain(hit.title)
  host.querySelector<HTMLButtonElement>('[role=alert] button')!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(hit.title))
  expect(directory).toHaveBeenCalledTimes(2)
})

it('limits governance by campus and section in both tree and search, retaining direct lookup', async () => {
  const pages = ['north', 'south'].map((campus, i) => ({
    campus, title: campus, short_code: '123456789' + i, id: String(i), section_id: boards[0].group_id.slice(5),
  }))
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.url.includes('/search')) return Response.json({ items: pages.map(p => ({ ...p, title: p.title + ' hit', campus: undefined })) })
    return Response.json({ pages, sections: [] })
  })
  const host = await mountManage('north')
  await vi.waitFor(() => expect(host.textContent).toContain('1234567890'))
  expect(host.textContent).not.toContain('1234567891')
  expect(host.querySelector('[name=short_code]')).toBeTruthy()
  await fill(host, 'q', 'campus')
  await vi.waitFor(() => expect(host.textContent).toContain('north hit'))
  expect(host.textContent).not.toContain('south hit')
})

it('E04-033 keeps pagination available when the first search page is entirely outside scope', async () => {
  const cursors: (string | null)[] = []
  vi.stubGlobal('fetch', async (req: Request) => {
    const url = new URL(req.url)
    if (!url.pathname.endsWith('/search')) return Response.json({ pages: [], sections: [] })
    const cursor = url.searchParams.get('cursor')
    cursors.push(cursor)
    return Response.json(cursor ? { items: [hit] } : {
      items: [{ ...hit, id: 'other', section_id: boards[1].group_id.slice(5) }], next_cursor: 'next',
    })
  })
  const host = await mountManage('*')
  await fill(host, 'q', 'article')
  const more = () => [...host.querySelectorAll('button')].find(b => b.textContent === messages['zh-CN']['page.common.loadMore'])
  await vi.waitFor(() => expect(more()).toBeTruthy())
  expect(host.textContent).not.toContain(hit.title)
  more()!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(hit.title))
  expect(cursors).toEqual([null, 'next'])
})

it('G02-006 uses moderation section labels for patrol when the reader tree is unavailable', async () => {
  const paths: string[] = []
  vi.stubGlobal('fetch', async (req: Request) => {
    const path = new URL(req.url).pathname
    paths.push(path)
    if (path.endsWith('/tree')) return Response.json({ code: 'internal' }, { status: 500 })
    if (path.endsWith('/schools')) return Response.json([])
    if (path.endsWith('/moderation/sections')) return Response.json({ items: [
      { id: hit.section_id, names: { 'zh-CN': 'Test section' }, slug: 'test' },
    ] })
    return Response.json({ items: [], sections: [] })
  })
  const host = await mountManage('*')
  host.querySelectorAll<HTMLElement>('[role=tab]')[1].click()
  await vi.waitFor(() => expect(paths).toContain('/api/v1/admin/schools/east/wiki/moderation/sections'))
  await vi.waitFor(() => expect([...host.querySelectorAll('option')].some(o => o.textContent === hit.section_id)).toBe(true))
})
