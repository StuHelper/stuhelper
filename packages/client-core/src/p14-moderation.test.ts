import { expect, it, vi } from 'vitest'
import { moderationCase, wikiSectionName } from './moderation'

const report = {
  module: 'groups',
  content_kind: 'group_report',
  school: 'east',
  campus: 'north',
  group_id: '*',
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

it.each(['quick', 'page.moderation'] as const)(
  'separates %s case facts from a decision',
  (prefix) => {
    const translate = vi.fn((key: string) => key)
    const details = moderationCase(report, prefix, translate)
    expect(details).toMatchObject({
      module: prefix + '.modules.groups',
      taskKind: prefix + '.taskKind.group_report',
      scope: 'east · north',
      ticketNo: 'T-014',
      targetCode: 'G014',
      originalCategory:
        prefix === 'quick' ? 'violation.categories.spam.name' : 'page.moderation.categories.spam',
      fields: [
        {
          label: prefix + '.fields.groups.kind',
          value:
            prefix === 'quick' ? 'groups.kinds.study' : 'page.moderation.values.groups.kind.study',
        },
        {
          label: prefix + '.fields.groups.join_mode',
          value:
            prefix === 'quick'
              ? 'groups.joinModes.open'
              : 'page.moderation.values.groups.join_mode.open',
        },
        {
          label: prefix + '.fields.groups.visibility',
          value:
            prefix === 'quick'
              ? 'groups.visibilities.school'
              : 'page.moderation.values.groups.visibility.school',
        },
        { label: prefix + '.fields.groups.tags', value: 'open, study · {name}' },
      ],
    })
    expect(details).not.toHaveProperty('category')
    expect(translate.mock.calls.flat()).not.toContain(report.reason)
    expect(JSON.stringify(translate.mock.calls)).not.toContain('{name}')
    expect(report.preview.fields[1].value).toBe('open')
  },
)

it('only translates exact enum members of the corresponding module and field', () => {
  const translate = vi.fn((key: string) => key)
  const show = (module: string, key: string, value: string) =>
    moderationCase(
      {
        ...report,
        module,
        preview: { ...report.preview, fields: [{ key, value }] },
      },
      'quick',
      translate,
    ).fields[0].value
  expect(show('groups', 'visibility', 'campus')).toBe('groups.visibilities.campus')
  expect(show('groups', 'join_mode', 'invite_only')).toBe('groups.joinModes.invite_only')
  expect(show('resources', 'origin', 'original')).toBe('resources.original')
  expect(show('teacher_homepage', 'request_kind', 'hide')).toBe('teacherHomepage.kinds.hide')
  for (const [module, field, value] of [
    ['groups', 'tags', 'open'],
    ['groups', 'kind', 'open'],
    ['groups', 'visibility', 'constructor'],
    ['groups', 'join_mode', 'open.shadow'],
    ['community', 'join_mode', 'open'],
    ['resources', 'author', 'original'],
    ['teacher_homepage', 'reason', 'hide'],
  ]) {
    translate.mockClear()
    expect(show(module, field, value)).toBe(value)
    expect(translate.mock.calls.some(([key]) => key.includes(value))).toBe(false)
  }
})

it('keeps the Wiki board in the case scope and uses each client’s task labels', () => {
  const group_id = 'wiki.00000000-1111-2222-3333-444444444444'
  const task = { ...report, module: 'wiki', content_kind: 'wiki_submit', group_id }
  expect(moderationCase(task, 'quick', (key) => key).scope).toBe('east · north')
  const section = { id: group_id.slice(5), names: { 'en-US': '', 'zh-CN': 'Library' }, slug: 'library' }
  const label = wikiSectionName(section, 'en-US')
  expect(wikiSectionName(undefined, 'zh-CN')).toBeUndefined()
  expect(wikiSectionName({ ...section, names: {} }, 'en-US')).toBe('library')
  expect(moderationCase(task, 'quick', (key) => key, label)).toMatchObject({
    scope: 'east · north · Library',
    taskKind: 'quick.taskKind.wiki_submit',
  })
  expect(moderationCase(task, 'page.moderation', (key) => key).taskKind).toBe(
    'page.moderation.taskKind.wiki_submit',
  )
})
