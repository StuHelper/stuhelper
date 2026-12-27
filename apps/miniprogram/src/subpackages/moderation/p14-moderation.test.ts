import { readFileSync } from 'node:fs'
import { afterEach, expect, it, vi } from 'vitest'
import type { screen } from '../../runtime/page'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'

const spec = {
  kind: 'group_report',
  module: 'groups',
  actions: ['approve', 'reject', 'hide', 'remove'],
  quick_approve: 'reject',
  quick_reject: 'hide',
  quick_hide: 'hide',
}
const task = {
  id: 'task',
  target_id: 'target',
  state: 'waiting',
  revision: 1,
  school: 'east',
  campus: 'north',
  module: 'groups',
  content_kind: 'group_report',
  ticket_no: 'T-014',
  category: 'spam',
  reason: 'Repeated invitations',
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
}
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

it('shows authorized case facts and never copies an allegation into a decision', async () => {
  const writes: unknown[] = []
  vi.stubGlobal('wx', {
    showToast: vi.fn(),
    request(o: WechatRequestOptions) {
      const path = new URL(o.url).pathname
      if (o.method === 'POST') writes.push(JSON.parse(new TextDecoder().decode(o.data)))
      const data = path.endsWith('/summary')
        ? { waiting: 1, kinds: [spec], modules: ['groups'] }
        : path.endsWith('/tasks')
          ? { items: [task] }
          : task
      queueMicrotask(() =>
        o.success({
          statusCode: 200,
          header: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
          data: new TextEncoder().encode(JSON.stringify(data)).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })
  const { session } = await import('../../runtime/session')
  const { ui, t } = await import('../../runtime/i18n')
  ui.msg = {
    ...ui.msg,
    'quick.taskKind.group_report': 'Group report',
    'quick.fields.groups.kind': 'Group type',
    'quick.fields.groups.join_mode': 'Join mode',
    'quick.fields.groups.visibility': 'Visibility',
    'quick.fields.groups.tags': 'Tags',
  }
  session.principal = {
    id: 'one',
    display_name: 'Test',
    username: 'synthetic',
    permissions: [],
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
  }
  session.school = 'east'
  session.capabilities = ['moderation']
  session.access = 'test'
  const register = vi.fn()
  vi.stubGlobal('Page', register)
  await import('./triage')
  const state: Record<string, unknown> = {}
  const page = Object.assign(register.mock.calls[0][0] as ReturnType<typeof screen>, {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>) {
      Object.assign(state, patch)
    },
  })
  expect(page.data.form).toMatchObject({
    decision: '',
    category: '',
    reason: '',
    keyword: '',
    module: '',
    filterCampus: '',
    filterSchool: '',
  })
  expect(page.data.model).toMatchObject({ actions: [], modules: [], drawer: false, task: null })
  page.onLoad({ school: 'east' })
  page.onShow()
  try {
    await vi.waitFor(() => expect(state.model).toMatchObject({ task: { ticket_no: 'T-014' } }))
    expect(state.model).toMatchObject({
      positive: 'reject',
      negative: 'hide',
      task: { reason: task.reason, preview: { body: task.preview.body } },
      details: {
        module: t('quick.modules.groups'),
        taskKind: 'Group report',
        scope: 'east · north',
        targetCode: 'G014',
        originalCategory: t('violation.categories.spam.name'),
        fields: [
          { label: 'Group type', value: t('groups.kinds.study') },
          { label: 'Join mode', value: t('groups.joinModes.open') },
          { label: 'Visibility', value: t('groups.visibilities.school') },
          { label: 'Tags', value: 'open, study · {name}' },
        ],
      },
    })
    const form = state.form as Record<string, string>
    await page.perform('select', { value: 'hide' })
    expect(form.category).toBe('')
    expect(state.model).toMatchObject({ destructive: true })
    const target = { id: '', offsetTop: 0, offsetLeft: 0, dataset: { field: 'category' } }
    const categoryChanged = (value: string | null) =>
      page.change({ type: 'change', timeStamp: 0, target, currentTarget: target, detail: { value } })
    categoryChanged('fraud')
    expect(form.category).toBe('fraud')
    categoryChanged(null)
    expect(form.category).toBe('')
    categoryChanged('fraud')
    form.reason = '   '
    await page.perform('submit')
    expect(writes).toEqual([])
    await page.perform('select', { value: 'reject' })
    expect(form.category).toBe('')
    expect(state.model).toMatchObject({ destructive: false })
    await page.perform('select', { value: 'hide' })
    form.reason = 'Reviewed'
    await page.perform('submit')
    expect(writes).toEqual([])
    await page.perform('select', { value: 'reject' })
    await page.perform('submit')
    expect(writes).toEqual([{ action: 'reject', reason: 'Reviewed', expected_revision: 1 }])
  } finally {
    page.onUnload()
  }
})

it('stacks the category and its empty-selection hint above the destructive action options', () => {
  const template = readFileSync(new URL('decision.wxml', import.meta.url), 'utf8')
  const category = template.match(/<view class="stack" wx:if="{{model\.destructive}}">([\s\S]*?)<\/view>/)?.[1]
  expect(category).toContain(`<text class="title">{{msg['quick.category']}}</text>`)
  expect(category).toContain(
    `<text class="hint" wx:if="{{!form.category}}">{{msg['violation.required']}}</text>`,
  )
  expect(category).toMatch(/<t-radio-group [^>]*allow-uncheck[^>]*value="{{form\.category}}"/)
  expect(template).toMatch(
    /data-action="submit"[^>]*disabled="[^"]*model\.destructive && !form\.category/,
  )
})

it('keeps the reason and submit control inside the scroll area above a wrapping safe-area bar', () => {
  const source = (name: string) => readFileSync(new URL(name, import.meta.url), 'utf8')
  const template = source('decision.wxml')
  const css = source('decision.wxss')
  expect(template).toMatch(
    /<scroll-view[^>]*scroll-y[\s\S]*<t-textarea[^>]*cursor-spacing[\s\S]*data-action="submit"[\s\S]*<\/scroll-view>\s*<view class="actions"/,
  )
  expect(template).toContain('allow-uncheck')
  expect(template).toContain('quick.originalCategory')
  expect(template).toContain('quick.targetCode')
  expect(template).not.toContain('{{item.key}}')
  expect(css).not.toContain('position: fixed')
  expect(css).toMatch(/\.decision-scroll\s*\{[^}]*flex: 1[^}]*min-height: 0/)
  expect(css).toMatch(/\.actions\s*\{[^}]*flex: none[^}]*flex-wrap: wrap[^}]*safe-bottom/)
})
