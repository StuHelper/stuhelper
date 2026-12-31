// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, onTestFinished, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import { directModeration, type Schema } from './api'
import DecisionPanel from './DecisionPanel.vue'

const taskKindKey = 'page.moderation.taskKind.group_report'
const spec: Schema['KindSpec'] = {
  kind: taskKindKey.slice('page.moderation.taskKind.'.length),
  module: 'groups',
  actions: ['approve', 'reject', 'hide', 'remove'],
  quick_approve: 'reject',
  quick_reject: 'hide',
  quick_hide: 'hide',
  proposal_mode: 'none',
  batch_actions: [],
}
const task = {
  id: 'task',
  target_id: 'target',
  group_id: '*',
  state: 'waiting',
  revision: 1,
  target_revision: 1,
  school: 'east',
  campus: 'north',
  module: 'groups',
  content_kind: spec.kind,
  ticket_no: 'T-014',
  category: 'spam',
  reason: 'Repeated invitations',
  decision_reason: '',
  decision_action: '',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
  preview: {
    title: 'Study circle',
    body: 'auth.username',
    short_code: 'G014',
    state: 'published',
    fields: [
      { key: 'kind', value: 'study' },
      { key: 'join_mode', value: 'open' },
      { key: 'visibility', value: 'school' },
      { key: 'tags', value: 'open, study · {name}' },
    ],
  },
} satisfies Schema['TaskDetail']
const messages = {
  ...admin['zh-CN'],
  'page.moderation.originalCategory': 'Original category',
  'page.moderation.targetCode': 'Target code',
  'page.moderation.scope': 'Scope',
  'page.moderation.ticketNo': 'Ticket',
  'page.moderation.values.groups.kind.study': 'Study group',
  'page.moderation.values.groups.join_mode.open': 'Open membership',
  'page.moderation.values.groups.visibility.school': 'Whole school',
}

async function mountPanel() {
  const submitted: Schema['DecideInputBody'][] = []
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  vi.stubGlobal('matchMedia', () => ({
    matches: false,
    addListener() {},
    removeListener() {},
    addEventListener() {},
    removeEventListener() {},
  }))
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.method === 'POST') submitted.push(await req.json())
    return Response.json(task, { headers: { 'Cache-Control': 'no-store' } })
  })
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(
      {
        id: 'one',
        display_name: 'Test',
        username: 'synthetic',
        permissions: ['moderation.decide'],
        consent_required: false,
        closure_effective_at: null,
        is_super_admin: false,
        grants: [
          {
            permission: 'moderation.decide',
            school: 'east',
            campus: 'north',
            module: 'groups',
            group_id: '*',
          },
        ],
      },
      rt.csrf(),
    )
    return () => h(DecisionPanel, { kinds: [spec], id: task.id, queue: true, blocked: false })
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { ...admin, 'zh-CN': messages },
    {},
  )
  app.provide(directModeration, {
    module: 'sample',
    permission: 'sample.moderate',
    revealPermission: 'sample.author.read',
    reveal: vi.fn(),
    summary: defineComponent(() => () => null),
    kinds: [],
    states: [],
    actions: vi.fn(),
    list: vi.fn(),
    detail: vi.fn(),
    history: vi.fn(),
    decide: vi.fn(),
  })
  const host = document.createElement('div')
  document.body.append(host)
  app.mount(host)
  onTestFinished(() => {
    app.unmount()
    host.remove()
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    vi.unstubAllGlobals()
  })
  await vi.waitFor(() => expect(host.querySelector('form')).toBeTruthy())
  const select = (id: string) =>
    host.querySelector('#decisionpanel-field-' + id)!.closest('.ant-select')!
  async function choose(id: string, label: string) {
    select(id)
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    const option = () =>
      [...document.body.querySelectorAll<HTMLElement>('.ant-select-item-option')].find(
        (o) => o.textContent === label,
      )
    await vi.waitFor(() => expect(option()).toBeTruthy())
    option()!.click()
    await nextTick()
  }
  return { host, select, choose, submitted }
}

it('shows localized case facts and verbatim evidence in the real decision panel', async () => {
  const { host } = await mountPanel()
  for (const text of [
    'T-014',
    'G014',
    'east · north',
    'Scope',
    'Target code',
    'Original category',
    admin['zh-CN']['page.moderation.categories.spam'],
    admin['zh-CN'][taskKindKey],
    admin['zh-CN']['page.moderation.modules.groups'],
    'Repeated invitations',
    task.preview.body,
    ...task.preview.fields.map((f) => admin['zh-CN']['page.moderation.fields.groups.' + f.key]),
    'Study group',
    'Open membership',
    'Whole school',
    'open, study · {name}',
  ])
    expect(host.textContent).toContain(text)
  expect(host.textContent).not.toContain('join_mode')
})

it.each(['untouched', 'cleared', 'selected'])(
  'submits only an explicit decision category (%s)',
  async (state) => {
    const { host, select, choose, submitted } = await mountPanel()
    const category = select('category')
    const selection = () => category.querySelector('.ant-select-selection-item')
    expect(selection()).toBeNull()
    expect(category.querySelector('.ant-select-selection-placeholder')?.textContent).toBeTruthy()
    await choose('1', '驳回举报并保留群组')
    expect(host.textContent).toContain(admin['zh-CN']['page.moderation.reportHint.reject'])
    if (state !== 'untouched') {
      await choose('category', admin['zh-CN']['page.moderation.categories.fraud'])
      expect(selection()?.textContent).toBe(admin['zh-CN']['page.moderation.categories.fraud'])
    }
    if (state === 'cleared') {
      category
        .querySelector('.ant-select-clear')!
        .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
      await nextTick()
      expect(selection()).toBeNull()
    }
    const input = host.querySelector<HTMLInputElement>('[name=reason]')!
    const submit = host.querySelector<HTMLButtonElement>('button[type=submit]')!
    input.value = '   '
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(submit.disabled).toBe(true)
    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await nextTick()
    expect(submitted).toEqual([])
    input.value = 'Reviewed'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(submit.disabled).toBe(false)
    submit.click()
    await vi.waitFor(() =>
      expect(submitted).toEqual([
        {
          action: 'reject',
          reason: 'Reviewed',
          expected_revision: 1,
          ...(state === 'selected' ? { category: 'fraud' } : {}),
        },
      ]),
    )
    await vi.waitFor(() => expect(selection()).toBeNull())
  },
)
