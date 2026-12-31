// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/admin'
import { useQueueSummary, useModerationPages, directModeration, type Task } from '../moderation/api'
import { reviewModeration } from '../academic/reviewModeration'
import DecisionSummary from '../moderation/DecisionSummary.vue'
import ModerationBatch from '../moderation/ModerationBatch.vue'
import WikiTaskImage from '../moderation/WikiTaskImage.vue'

const id = '00000000-0000-4000-8000-000000000011'
const other = '00000000-0000-4000-8000-000000000012'
const submission: Task = {
  id, school: 'east', campus: '', group_id: 'wiki.' + other, module: 'wiki', content_kind: 'wiki_submit',
  ticket_no: 'W1', state: 'waiting', revision: 1, target_id: other, target_revision: 1,
  category: '', reason: '', decision_action: '', decision_reason: '', created_at: '', updated_at: '',
}
let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  localStorage.removeItem('locale')
  vi.unstubAllGlobals()
})

function mount(root: ReturnType<typeof defineComponent>) {
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'wiki.title' } }], messages, {})
  app.provide(directModeration, reviewModeration)
  const host = document.createElement('div')
  app.mount(host)
  stop = () => app.unmount()
  return host
}
it('labels an unpublished page in the receipt for a batch rejection of wiki_submit', async () => {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  vi.stubGlobal('matchMedia', () => ({
    matches: false, addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {},
  }))
  vi.stubGlobal('ResizeObserver', class {
    observe() {}
    unobserve() {}
    disconnect() {}
  })
  const send = vi.fn(async (req: Request) => {
    const { action } = await req.json()
    return Response.json([{ id, action, state: 'decided', target_state: 'new' }])
  })
  vi.stubGlobal('fetch', send)
  const chosen = ref([id])
  const host = mount(
    defineComponent(() => {
      const rt = useRuntime()
      rt.confirmSession({
        id: 'admin', username: 'admin', display_name: '', is_super_admin: true,
        permissions: [], grants: [], closure_effective_at: null, consent_required: false,
      }, rt.csrf())
      return () => h(ModerationBatch, {
        chosen: chosen.value,
        'onUpdate:chosen': (next: string[]) => { chosen.value = next },
        blocked: false,
        scope: { school: 'east', module: 'wiki' },
        tasks: [submission],
        kinds: [{
          kind: 'wiki_submit', module: 'wiki', actions: ['approve', 'reject'], batch_actions: ['reject'],
          quick_reject: 'reject', quick_approve: '', quick_hide: '', proposal_mode: 'replace',
        }],
      })
    }),
  )
  host.querySelector('.ant-select-selector')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
  const option = () => document.querySelector<HTMLElement>('.ant-select-item-option')
  await vi.waitFor(() => expect(option()?.textContent).toBe(messages['zh-CN']['page.moderation.actions.reject']))
  option()!.click()
  await nextTick()
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await nextTick()
  const apply = messages['zh-CN']['page.moderation.applyBatch']
  Array.from(host.querySelectorAll('button')).find((button) => button.textContent?.includes(apply))!.click()
  await vi.waitFor(() => expect(host.textContent).toContain('决定已保存'))
  expect(send).toHaveBeenCalledOnce()
  expect(host.textContent).toContain('未发布')
  expect(host.textContent).not.toContain('page.moderation.state.new')
})
it.each(['zh-CN', 'en-US'])('translates automatic Wiki decisions in %s task details', (locale) => {
  const actions = ['superseded', 'withdrawn', 'removed', 'account_closed']
  const host = mount(
    defineComponent(() => {
      useRuntime().locale.value = locale
      return () => h('div', actions.map((decision_action) => h(DecisionSummary, {
        key: decision_action,
        showDiff: false,
        task: {
          ...submission, decision_action, state: 'failed',
          preview: { title: '', body: '', short_code: '', state: 'new' },
        },
      })))
    }),
  )
  expect(host.textContent).not.toContain('page.moderation.actions.')
  for (const action of actions) {
    const label = messages[locale]['page.moderation.actions.' + action]
    expect(label).toBeTruthy()
    expect(host.textContent).toContain(label)
  }
})

it('partitions both list and summary requests and query keys by the selected board', async () => {
  const board = ref(id)
  const urls: URL[] = []
  vi.stubGlobal('fetch', async (req: Request) => {
    urls.push(new URL(req.url))
    return Response.json({ items: [], kinds: [], waiting: 0 })
  })
  let rt!: ReturnType<typeof useRuntime>
  mount(
    defineComponent(() => {
      rt = useRuntime()
      const scope = () => ({ school: 'east', module: 'wiki', group_id: 'wiki.' + board.value })
      useQueueSummary(scope)
      useModerationPages('queue', scope, () => ({
        module: 'wiki',
        state: 'waiting',
        q: '',
        category: '',
        content_kind: '',
      }))
      return () => h('div')
    }),
  )
  await vi.waitFor(() => expect(urls).toHaveLength(2))
  board.value = other
  await vi.waitFor(() => expect(urls).toHaveLength(4))
  for (const section of [id, other]) {
    const paths = urls
      .filter((u) => u.searchParams.get('group_id') === 'wiki.' + section)
      .map((u) => u.pathname.split('/').at(-1))
    expect(paths.sort()).toEqual(['summary', 'tasks'])
    expect(
      rt.client
        .getQueryCache()
        .getAll()
        .filter((q) => JSON.stringify(q.queryKey).includes('wiki.' + section)),
    ).toHaveLength(2)
  }
})
it('revokes a task image on switch and never requests a different task URL', async () => {
  const task = ref(id)
  const revoke = vi.fn()
  vi.stubGlobal(
    'URL',
    class extends URL {
      static createObjectURL = () => 'blob:task'
      static revokeObjectURL = revoke
    },
  )
  const send = vi.fn(async () => new Response('png', { headers: { 'Content-Type': 'image/png' } }))
  vi.stubGlobal('fetch', send)
  const host = mount(
    defineComponent(
      () => () =>
        h(WikiTaskImage, {
          school: 'east',
          task: task.value,
          name: 'img',
          url: '/api/v1/admin/schools/east/wiki/tasks/' + id + '/images/' + other,
        }),
    ),
  )
  await vi.waitFor(() => expect(host.querySelector('img')?.src).toBe('blob:task'))
  task.value = other
  await nextTick()
  expect(host.querySelector('img')).toBeNull()
  expect(send).toHaveBeenCalledOnce()
  expect(revoke).toHaveBeenCalledWith('blob:task')
})
