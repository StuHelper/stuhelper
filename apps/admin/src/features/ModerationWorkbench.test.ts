// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { t, conflict, button, field, testId, set, mount } from './adminTestHarness'
import type { components } from '@stuhelper/client-core'
import ReviewDecisionSummary from './academic/ReviewDecisionSummary.vue'
import DecisionHistory from './moderation/DecisionHistory.vue'
import AttachmentPreviewModal from '../shared/ui/AttachmentPreviewModal.vue'
import type { Task } from './moderation/api'
import ModerationView from './moderation/ModerationView.vue'
import ModerationBatch from './moderation/ModerationBatch.vue'
import { campusChoices } from '../shared/scope'
vi.mock('@stuhelper/vue-core/pdf', () => ({ renderPdf: async () => 2 }))

const task = {
  id: 'item',
  ticket_no: 'T-1',
  school: 'east',
  campus: 'north',
  group_id: '*',
  module: 'community',
  content_kind: 'community_post',
  category: '',
  reason: '',
  target_id: 'post',
  revision: 3,
  state: 'waiting',
  updated_at: '2026-01-01T00:00:00Z',
} as Task
const spec = {
  module: task.module,
  kind: task.content_kind,
  quick_approve: 'approve',
  quick_hide: '',
  quick_reject: 'reject',
  actions: ['approve', 'reject'],
  batch_actions: ['approve', 'reject'],
  proposal_mode: 'none' as const,
}
const queue = defineComponent(() => () => h(ModerationView, { mode: 'queue' }))
function moderationFixture() {
  const reads: URL[] = []
  let writes = 0
  return {
    reads,
    count: () => writes,
    respond(url: URL, req: Request) {
      if (req.method === 'POST') {
        writes++
        return conflict()
      }
      reads.push(url)
      if (url.pathname.endsWith('/schools'))
        return Response.json([{ slug: 'east', campuses: [{ slug: 'north', name: 'North' }] }])
      if (url.pathname.endsWith('/summary'))
        return Response.json({
          waiting: writes ? 0 : 1,
          by_category: {},
          kinds: [spec],
          modules: ['community'],
        })
      if (url.pathname.endsWith('/tasks')) return Response.json({ items: writes ? [] : [task] })
      return Response.json({
        ...task,
        ...(writes ? { state: 'decided', revision: 4, decision_action: 'approve' } : {}),
        preview: {
          title: 'A post',
          short_code: '0123',
          body: 'Text',
          attachments: [
            {
              filename: 'uuid',
              preview_url: '/api/v1/admin/files/image/preview',
              mime_type: 'image/png',
              size_bytes: 10,
            },
          ],
        },
      })
    },
  }
}

it.each([736, 1152, 1632])(
  'G02-005 keeps an accessible ticket and open action at workspace width %i',
  async (width) => {
    const fixture = moderationFixture()
    const { host } = await mount(queue, fixture.respond, {
      width,
      path: '/?school=east&module=community',
    })
    await vi.waitFor(() => expect(button(host, 'page.common.open')).toBeTruthy())
    button(host, 'page.common.open').click()
    await vi.waitFor(() => expect(host.textContent).toContain('A post'))
    const list = testId(host, 'moderation-compact-list')
    if (width >= 960) {
      expect(list.textContent).toContain(task.ticket_no)
      expect(list.querySelector('table')).toBeNull()
      expect(list.querySelector('button[aria-current=true]')).toBeTruthy()
      expect(button(list, 'page.common.open')).toBeTruthy()
    } else {
      expect(list).toBeNull()
      expect(host.querySelector('aside')).toBeTruthy()
      expect(host.querySelector('.ant-table-cell-fix-right')).toBeTruthy()
    }
    expect(host.textContent).toContain(t('policies.image') + ' 1')
  },
)
it('G01-005 G02-002 supports all-school moderation and clearing a visible campus filter', async () => {
  const fixture = moderationFixture()
  const { host, rt } = await mount(queue, fixture.respond, { path: '/?module=community' })
  await vi.waitFor(() => expect(host.textContent).toContain('T-1'))
  expect(fixture.reads.filter((url) => url.searchParams.has('school'))).toHaveLength(0)
  await rt.router.push('/?school=east&campus=north&module=community')
  const select = () => field(host, 'select[aria-label="' + t('scope.campus') + '"]')
  await vi.waitFor(() => expect(select().value).toBe('north'))
  set(select(), '*')
  await vi.waitFor(() => expect(rt.router.currentRoute.value.query.campus).toBe('*'))
  await vi.waitFor(() =>
    expect(
      fixture.reads
        .filter((url) => url.pathname.endsWith('/tasks'))
        .at(-1)
        ?.searchParams.has('campus'),
    ).toBe(false),
  )
})
it('G02-003 surfaces decision conflicts cleanly and allows retrying', async () => {
  const fixture = moderationFixture()
  const { host } = await mount(queue, fixture.respond)
  await vi.waitFor(() => expect(button(host, 'page.common.open')).toBeTruthy())
  button(host, 'page.common.open').click()
  await vi.waitFor(() => expect(field(host, '#decisionpanel-field-1')).toBeTruthy())
  set(field(host, '#decisionpanel-field-1'), 'approve')
  await nextTick()
  field(host, 'aside form').dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(host.textContent).toContain(t('error.conflict')))
  expect(fixture.count()).toBe(1)
})
it('G02-004 resets rejection and reason on a new batch', async () => {
  const chosen = ref(['item'])
  const view = defineComponent(
    () => () =>
      h(ModerationBatch, {
        chosen: chosen.value,
        tasks: [task, { ...task, id: 'next' }],
        kinds: [spec],
        blocked: false,
        scope: { school: 'east' },
      }),
  )
  const { host } = await mount(view, () => Response.json({}))
  const action = () => field(host, 'select')
  const reason = () => field(host, 'input[name=reason]')
  set(action(), 'reject')
  set(reason(), 'first batch')
  await nextTick()
  expect(action().value).toBe('reject')
  chosen.value = []
  await nextTick()
  chosen.value = ['next']
  await nextTick()
  expect(reason().value).toBe('')
  expect(action().value).toBe('')
  expect(button(host, 'page.moderation.previewBatch').disabled).toBe(true)
})
it('requires a batch action and shows the effect on each report before submitting without a super-admin reason', async () => {
  const report = { ...task, content_kind: 'community_post_report' }
  const view = defineComponent(() => () => h(ModerationBatch, {
    chosen: [report.id],
    tasks: [report],
    kinds: [{ ...spec, kind: report.content_kind, quick_approve: 'reject', quick_reject: 'hide' }],
    blocked: false,
    scope: { school: 'east' },
  }))
  const writes: unknown[] = []
  const { host } = await mount(view, async (_, req) => {
    writes.push(await req.json())
    return Response.json([{ id: report.id, state: 'decided', target_state: 'hidden' }])
  })
  const preview = button(host, 'page.moderation.previewBatch')
  expect(preview.disabled).toBe(true)
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await nextTick()
  expect(button(host, 'page.moderation.applyBatch')).toBeUndefined()
  for (const [action, label] of [['reject', '驳回举报并保留原帖'], ['approve', '确认违规并隐藏原帖']]) {
    expect(field(host, 'option[value="' + action + '"]').textContent).toBe(label)
    set(field(host, 'select'), action)
    await nextTick()
    expect(button(host, 'page.moderation.applyBatch')).toBeUndefined()
    preview.click()
    await vi.waitFor(() => expect(host.querySelector('.ant-list-item')?.textContent).toContain(label))
  }
  expect(writes).toHaveLength(0)
  button(host, 'page.moderation.applyBatch').click()
  await vi.waitFor(() => expect(writes).toEqual([
    { action: 'approve', items: [{ id: report.id, expected_revision: report.revision }] },
  ]))
})
it('E04-034 uses one matching grant for school, module and group', () => {
  const g = {
    school: 'east',
    campus: 'main',
    module: 'resources',
    permission: 'resources.moderate',
    group_id: '*',
  }
  expect(
    campusChoices(
      [
        g,
        { ...g, campus: 'west' },
        { ...g, campus: 'north', module: 'reviews' },
        { ...g, campus: 'south', school: 'other' },
        { ...g, campus: 'east', group_id: 'one' },
      ],
      g.permission,
      g.school,
      g.module,
    ),
  ).toEqual(['main', 'west'])
})
it('keeps focus on an enabled button at both ends of a PDF preview', async () => {
  const view = defineComponent(
    () => () =>
      h(AttachmentPreviewModal, {
        url: '/api/v1/admin/groups/files/abc/preview',
        name: 'evidence.pdf',
      }),
  )
  const { host } = await mount(
    view,
    () => new Response('pdf', { headers: { 'Content-Type': 'application/pdf' } }),
  )
  await vi.waitFor(() => expect(host.textContent).toContain('1 / 2'))
  const next = button(host, 'page.common.nextPage')
  const previous = button(host, 'page.common.prevPage')
  next.focus()
  next.click()
  await vi.waitFor(() => expect(document.activeElement).toBe(previous))
  expect(host.textContent).toContain('2 / 2')
  expect(next.disabled).toBe(true)
  previous.click()
  await vi.waitFor(() => expect(document.activeElement).toBe(next))
  expect(previous.disabled).toBe(true)
})
it('G02-010/011 offers scoped selectors and posts selected ids at the original revision without opening history', async () => {
  const entry = {
    school: 'east',
    kind: 'course',
    state: 'published',
    id: 'review',
    revision: 4,
    target_name: 'Start',
    target_id: 'a',
    term_id: 'first',
    term_name: 'First',
    teacher_ids: [],
    teacher_names: [],
    target_short_code: '101',
  } as unknown as components['schemas']['Review']
  const view = defineComponent(() => () => h(ReviewDecisionSummary, { entry }))
  const reads: string[] = []
  let write: unknown
  const { host } = await mount(view, async ({ pathname }, req) => {
    if (req.method === 'POST') {
      write = await req.json()
      return Response.json({})
    }
    reads.push(pathname)
    if (pathname.endsWith('/terms')) return Response.json([{ id: 'second', name: 'Second' }])
    if (pathname.endsWith('/courses'))
      return Response.json({ items: [{ id: 'b', name: 'Other', short_code: '102' }] })
    return Response.json({ items: [{ id: 'teacher', name: 'Instructor', short_code: '103' }] })
  })
  button(host, 'page.moderation.changeOrigin.reassign').click()
  await vi.waitFor(() => expect(host.textContent).toContain('Instructor'))
  expect(reads.every((path) => path.includes('/schools/east/'))).toBe(true)
  const selects = host.querySelectorAll<HTMLInputElement>('form select')
  set(selects[0], 'b')
  set(selects[1], 'second')
  set(selects[2], 'teacher')
  await nextTick()
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() =>
    expect(write).toMatchObject({
      target_id: 'b',
      term_id: 'second',
      teacher_ids: ['teacher'],
      expected_revision: 4,
    }),
  )
  expect(reads.some((path) => path.endsWith('/history'))).toBe(false)
})
it('G02-011 loads decision history only on expansion', async () => {
  const view = defineComponent(() => () => h(DecisionHistory, { id: 'review', revision: 3 }))
  const calls: URL[] = []
  const { host } = await mount(view, (url) => {
    calls.push(url)
    return Response.json({ items: [] })
  })
  expect(calls).toHaveLength(0)
  field(host, '.ant-collapse-header').click()
  await vi.waitFor(() => expect(calls[0]?.pathname).toBe('/api/v1/admin/reviews/review/decisions'))
})
