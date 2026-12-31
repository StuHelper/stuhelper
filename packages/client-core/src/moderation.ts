import type { components, paths } from './generated/openapi.gen'
import { VIOLATION_CATEGORIES } from './generated/moderation.gen'
import type { HttpClient } from './http'

type Schema = components['schemas']
type Decision = Schema['DecideInputBody']
export type ResourceModeration =
  paths['/api/v1/admin/resources/{id}/moderate']['post']['requestBody']['content']['application/json']
export type Action =
  | Decision['action']
  | Schema['CommunityModeration']['action']
  | Schema['AdminModerateBody']['action']
export type Target = {
  id: string
  school: string
  campus?: string
  state: string
  revision: number
  signed?: boolean
  anonymous?: boolean
  featured?: boolean
  kind?: string
  pinned?: boolean
  locked?: boolean
  post_id?: string
  section_id?: string
  section_name?: string
  short_code?: string
}
export type Module = 'reviews' | 'community' | 'resources' | 'groups' | 'wiki'

export function wikiGroup(section?: string) {
  return section && /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/.test(section)
    ? 'wiki.' + section : undefined
}
export function wikiSectionName(section: Schema['ModerationSection'] | undefined, locale: string) {
  return section && (section.names[locale] || section.names['zh-CN'] || section.slug)
}
export function queueGrant(g: Schema['Grant']) {
  return g.permission === 'moderation.decide' && (g.group_id === '*' ||
    (g.module === 'wiki' && g.school !== '*' && wikiGroup(g.group_id.slice(5)) === g.group_id))
}
type CaseSource = Pick<
  Schema['TaskDetail'],
  'module' | 'content_kind' | 'school' | 'campus' | 'group_id' | 'ticket_no' | 'category' | 'preview'
>
type ModerationPrefix = 'quick' | 'page.moderation'

const quickFieldLabels: Record<string, string> = {
  'community.tags': 'resources.tags',
  'community.location': 'community.location',
  'community.time_hint': 'community.time',
  'community.contact_hint': 'community.contact',
  'resources.course': 'academic.course',
  'resources.origin': 'resources.origin',
  'resources.source': 'resources.source',
  'resources.author': 'resources.author',
  'resources.license': 'resources.license',
  'resources.tags': 'resources.tags',
  'teacher_homepage.request_kind': 'teacherHomepage.requestKind',
  'teacher_homepage.reason': 'teacherHomepage.reason',
  'teacher_homepage.category': 'quick.originalCategory',
}

const fieldEnums: Record<string, { values: readonly string[]; quick?: string; shared?: string }> = {
  'groups.kind': {
    values: ['study', 'club', 'course', 'project', 'interest'],
    quick: 'groups.kinds',
  },
  'groups.join_mode': { values: ['open', 'approval', 'invite_only'], quick: 'groups.joinModes' },
  'groups.visibility': {
    values: ['school', 'members_only', 'campus'],
    quick: 'groups.visibilities',
  },
  'resources.origin': { values: ['original', 'known', 'unknown'], shared: 'resources' },
  'teacher_homepage.request_kind': {
    values: ['hide', 'correction', 'supplement'],
    quick: 'teacherHomepage.kinds',
  },
  'teacher_homepage.page_visibility': { values: ['visible', 'hidden', 'stopped'] },
}

// Only closed enum values may become translation keys. Never interpolate a tag,
// description, author or other free text into a dictionary lookup.
export function moderationCase(
  task: CaseSource,
  prefix: ModerationPrefix,
  translate: (key: string) => string | undefined,
  section?: string,
) {
  const quick = prefix === 'quick'
  const category = (code: string) => {
    if (!VIOLATION_CATEGORIES.some((known) => known === code)) return code
    return (
      translate(
        quick ? 'violation.categories.' + code + '.name' : 'page.moderation.categories.' + code,
      ) ?? code
    )
  }
  const fields = (task.preview.fields ?? []).map(({ key, value }) => {
    const field = task.module + '.' + key
    const labelKey =
      field === 'profiles.username'
        ? 'auth.username'
        : !quick && field === 'teacher_homepage.category'
          ? 'page.moderation.originalCategory'
          : (quick && quickFieldLabels[field]) || prefix + '.fields.' + field
    const label = translate(labelKey) ?? key
    const spec = fieldEnums[field]
    if (spec?.values.includes(value)) {
      const base = spec.shared ?? ((quick && spec.quick) || prefix + '.values.' + field)
      return { key, label, value: translate(base + '.' + value) ?? value }
    }
    return { key, label, value: field === 'teacher_homepage.category' ? category(value) : value }
  })
  return {
    module: translate(prefix + '.modules.' + task.module) ?? task.module,
    taskKind: translate(prefix + '.taskKind.' + task.content_kind) ?? task.content_kind,
    scope: [task.school, task.campus, task.module === 'wiki' && section]
      .filter(Boolean)
      .join(' · '),
    ticketNo: task.ticket_no,
    targetCode: task.preview.short_code,
    originalCategory: category(task.category),
    fields,
  }
}

export function allowsModeration(
  user: Schema['Principal'] | undefined,
  permission: string,
  scope: { school: string; campus?: string; module: string; group_id?: string; section_id?: string },
  groupId = scope.group_id ?? (scope.module === 'wiki' ? wikiGroup(scope.section_id) : undefined) ?? '*',
) {
  return (
    !!user?.is_super_admin ||
    !!user?.grants.some(
      (g) =>
        g.permission === permission &&
        (g.school === '*' || g.school === scope.school) &&
        (g.campus === '*' || g.campus === (scope.campus || '*')) &&
        (g.module === '*' || g.module === scope.module) &&
        (g.group_id === '*' || g.group_id === groupId),
    )
  )
}
export function access(user: Schema['Principal'] | undefined, module: Module, target: Target) {
  const allows = (permission: string, groupId = '*') =>
    allowsModeration(
      user,
      permission,
      { school: target.school, campus: target.campus, module },
      groupId,
    )
  const board = module === 'wiki' ? wikiGroup(target.section_id) : '*'
  const anonymous =
    module === 'reviews' ? target.signed === false : module === 'community' && target.anonymous
  return {
    direct: !!board && allows(module + '.moderate', module === 'groups' ? target.id : board),
    decide: !!board && allows('moderation.decide', board),
    reveal:
      anonymous && allows(module + '.author.read')
        ? '/api/v1/admin/' +
          (module === 'reviews'
            ? 'reviews'
            : target.post_id
              ? 'community/comments'
              : 'community/posts') +
          '/' +
          target.id +
          '/author-reveal'
        : undefined,
  }
}

export function directActions(module: Module, item: Target): Action[] {
  if (module === 'wiki') return []
  if (item.state === 'withdrawn' || item.state === 'deleted' || item.state === 'archived') return []
  if (item.state === 'removed') return ['restore']
  if (item.state === 'hidden') return ['restore', 'remove']
  if (item.state === 'published') {
    const actions: Action[] = ['hide', 'remove']
    if (module === 'reviews' && item.kind !== 'reply')
      actions.push(item.featured ? 'unfeature' : 'feature')
    if (module === 'community' && !item.post_id)
      actions.push(item.pinned ? 'unpin' : 'pin', item.locked ? 'unlock' : 'lock')
    if (module === 'groups') actions.push('archive')
    return actions
  }
  if (module === 'reviews') return ['approve', 'reject', 'remove']
  if (module === 'groups') return ['approve', 'remove']
  return ['remove']
}

export type Command = {
  id: string
  revision: number
  action: Action
  category?: string
  reason?: string
  task: boolean
}
export async function moderate(
  http: HttpClient,
  module: Module,
  target: Target,
  input: Command,
  key: string,
  signal?: AbortSignal,
) {
  const api = http.api()
  const params = { path: { id: input.id }, header: { 'Idempotency-Key': key } }
  const common = { expected_revision: input.revision, reason: input.reason }
  const body = { ...common, category: input.category, action: input.action as Decision['action'] }
  if (input.task) await api.POST('/api/v1/admin/moderation/tasks/{id}/decisions', { params, body, signal })
  else if (module === 'wiki') throw new TypeError('Wiki governance requires a page revision')
  else if (module === 'community')
    await api.POST(
      target.post_id
        ? '/api/v1/admin/community/comments/{id}/moderate'
        : '/api/v1/admin/community/posts/{id}/moderate',
      {
        params,
        body: { ...common, action: input.action as Schema['CommunityModeration']['action'] },
        signal,
      },
    )
  else if (module === 'groups')
    await api.POST('/api/v1/admin/groups/{id}/moderate', {
      params,
      body: { ...body, action: input.action as Schema['AdminModerateBody']['action'] },
      signal,
    })
  else if (module === 'resources')
    await api.POST('/api/v1/admin/resources/{id}/moderate', {
      params,
      body: { ...body, action: input.action as ResourceModeration['action'] },
      signal,
    })
  else await api.POST('/api/v1/admin/reviews/{id}/moderate', { params, body, signal })
}
