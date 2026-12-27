import {
  allowsModeration,
  queueGrant,
  wikiGroup,
  directActions,
  HttpError,
  moderate,
  moderationCase,
  type Module,
  type Action,
} from '@stuhelper/client-core'
import { api, http, mutation } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { access, session, type Schema } from '../../runtime/session'
import { options, violations, type View } from '../../runtime/page'
import { go } from '../../runtime/routes'
import { compareText, type DiffBlock } from '@stuhelper/client-core/text-diff'
import { context, needsCategory, validDecision, validReason } from './rules'

export function queue(v: View, quick = false) {
  const user = session.principal
  const { sessionEpoch, denialEpoch } = session
  const source = quick ? context(v.query) : undefined
  const rights = source && access(user, source.module, source.target)
  const grants = user?.grants.filter(queueGrant) ?? []
  // A task-only deep link carries no direct moderation authority.
  const targetId = quick ? v.query.target_id : undefined
  const canDecide =
    rights?.decide ??
    (!v.query.target &&
      v.query.module !== 'wiki' &&
      !!targetId &&
      /^[a-f0-9-]{36}$/.test(targetId) &&
      (!!user?.is_super_admin || grants.length > 0))
  const initial = grants.find((g) => g.school === '*' || g.school === v.school) ?? grants[0]
  const filter = {
    school:
      source?.target.school ?? (initial && initial.school !== '*' ? initial.school : v.school),
    campus:
      source?.target.campus ?? (!source && initial?.campus !== '*' ? initial?.campus : undefined),
    module:
      source?.module ?? ((initial?.module === 'wiki' ? 'wiki' : undefined) as string | undefined),
    group_id:
      source?.module === 'wiki'
        ? wikiGroup(source.target.section_id)
        : !source && initial?.module === 'wiki' && initial.group_id !== '*'
          ? initial.group_id
          : undefined,
  }
  // A link from the quick sheet supplies filters, never an authorization grant.
  if (!quick && v.query.scope === 'quick') {
    const { school, campus, module, group_id } = v.query
    if (module !== 'wiki' || (group_id && wikiGroup(group_id.slice(5)) === group_id))
      Object.assign(filter, {
        school,
        campus,
        module,
        group_id: module === 'wiki' ? group_id : undefined,
      })
  }
  let rows: Schema['Task'][] = []
  let specs: Schema['KindSpec'][] = []
  let index = 0,
    next: string | undefined
  let task: Schema['TaskDetail'] | undefined
  let spec: Schema['KindSpec'] | undefined
  let actions: string[] = []
  let revealPath: string | undefined
  let diff: DiffBlock[] = []
  let diffPage = 0
  const expanded = new Set<number>()
  const pageSize = 40
  const current = () =>
    !v.signal.aborted &&
    !!user &&
    session.foreground &&
    user.id === session.principal?.id &&
    !session.principal.consent_required &&
    sessionEpoch === session.sessionEpoch &&
    denialEpoch === session.denialEpoch &&
    session.capabilities.includes('moderation')
  function projectDiff() {
    const start = diffPage * pageSize
    v.set({
      changes: diff.slice(start, start + pageSize).map((block, i) => {
        const index = start + i
        if (block.kind === 'change') {
          const part = (item: { text: string; changed: boolean }, index: number) => ({
            ...item,
            index,
          })
          return {
            kind: block.kind,
            left: block.left.map(part),
            right: block.right.map(part),
            index,
          }
        }
        return {
          index,
          kind: block.kind,
          toggle: block.hidden ? t('wiki.unchanged', { count: block.hidden }) : '',
          text: block.hidden && !expanded.has(index) ? '' : block.text,
        }
      }),
      diffPage,
      diffPages: Math.ceil(diff.length / pageSize),
    })
  }
  function project() {
    v.set({
      categories: violations(),
      actions: options('quick.', actions),
      details: task ? moderationCase(task, 'quick', (key) => ui.msg[key]) : null,
    })
    if (diff.length) projectDiff()
  }
  function reset() {
    diff = []
    diffPage = 0
    expanded.clear()
    task = spec = revealPath = undefined
    actions = []
    v.files.clear()
    v.fill({ category: '', decision: '', reason: '' })
    v.set({
      task: null,
      changes: [],
      tickets: [],
      details: null,
      author: null,
      actions: [],
      reveal: false,
      preview: null,
      destructive: false,
      empty: false,
    })
  }
  function direct() {
    reset()
    if (!current() || !source || source.module === 'wiki' || (!rights?.direct && !rights?.reveal))
      throw new HttpError(403, 'forbidden')
    actions = rights.direct ? directActions(source.module, source.target) : []
    revealPath = rights.reveal
    v.set({ actions: options('quick.', actions), reveal: !!revealPath })
  }
  async function fetchPage(after_id?: string) {
    const { data } = await api().GET('/api/v1/admin/moderation/tasks', {
      signal: v.signal,
      params: {
        query: {
          school: filter.school || undefined,
          campus: filter.campus || undefined,
          module: filter.module || undefined,
          group_id: filter.group_id,
          state: 'waiting',
          target_id: targetId,
          after_id,
          q: v.form.keyword || undefined,
        },
      },
    })
    v.signal.throwIfAborted()
    if (!current()) throw new HttpError(403, 'forbidden')
    if (
      source &&
      data!.items.some(
        (row) =>
          row.school !== source.target.school ||
          (row.campus || '') !== (source.target.campus || '') ||
          row.module !== source.module ||
          row.target_id !== source.target.id ||
          (filter.group_id && row.group_id !== filter.group_id) ||
          !allowsModeration(session.principal, 'moderation.decide', row, row.group_id),
      )
    )
      throw new HttpError(403, 'forbidden')
    rows.push(...data!.items)
    next = data!.next_id
  }
  async function show(position: number) {
    reset()
    if (position >= rows.length && next) await fetchPage(next)
    if (!rows.length) {
      v.set({ empty: true })
      return
    }
    index = position >= rows.length ? 0 : Math.max(position, 0)
    const { data } = await api().GET('/api/v1/admin/moderation/tasks/{id}', {
      signal: v.signal,
      params: { path: { id: rows[index].id } },
    })
    v.signal.throwIfAborted()
    const row = rows[index]
    if (
      data!.state !== 'waiting' ||
      (quick && data!.id !== row.id) ||
      (data!.module === 'wiki' &&
        (data!.revision !== row.revision || data!.content_kind !== row.content_kind))
    )
      throw new HttpError(409, 'conflict')
    const item = data!
    const kind = specs.find((s) => s.kind === item.content_kind && s.module === item.module)
    const allowed = (permission: string) => allowsModeration(user, permission, item, item.group_id)
    if (
      !current() ||
      !kind ||
      !allowed('moderation.decide') ||
      (targetId && item.target_id !== targetId) ||
      (source &&
        (item.school !== source.target.school ||
          item.module !== source.module ||
          (item.campus || '') !== (source.target.campus || ''))) ||
      (filter.group_id && item.group_id !== filter.group_id)
    )
      throw new HttpError(403, 'forbidden')
    task = item
    spec = kind
    actions = kind.actions
    const positive = kind.quick_approve || (item.module === 'wiki' ? '' : 'approve')
    const negative = kind.quick_reject || kind.quick_hide
    const preview = item.preview
    if (item.module === 'wiki' && item.content_kind === 'wiki_submit') {
      diff = compareText({
        before: preview.original_body ?? '',
        after: preview.proposed_body ?? '',
      })
      projectDiff()
    }
    const paths =
      item.module === 'community'
        ? ['community/posts', 'community/comments']
        : item.module === 'reviews'
          ? ['reviews']
          : []
    if (
      paths.some(
        (path) =>
          preview.author_reveal_path ===
          '/api/v1/admin/' + path + '/' + item.target_id + '/author-reveal',
      ) &&
      preview.author_reveal_permission === item.module + '.author.read' &&
      allowed(preview.author_reveal_permission)
    )
      revealPath = preview.author_reveal_path
    v.set({
      task: {
        ...task,
        preview: diff.length ? { ...preview, original_body: '', proposed_body: '' } : preview,
      },
      tickets: quick ? rows.map(({ id, ticket_no }) => ({ id, ticket_no })) : [],
      details: moderationCase(item, 'quick', (key) => ui.msg[key]),
      reveal: !!revealPath,
      actions: options('quick.', actions),
      first: index === 0,
      last: index + 1 === rows.length && !next,
      positive: actions.includes(positive) ? positive : '',
      negative: actions.includes(negative) ? negative : '',
    })
  }
  async function tasks() {
    reset()
    if (!current() || (quick && !canDecide)) throw new HttpError(403, 'forbidden')
    rows = []
    next = undefined
    if (
      !user?.is_super_admin &&
      !grants.some(
        (g) =>
          (g.school === '*' || g.school === filter.school) &&
          (!filter.campus || g.campus === '*' || g.campus === filter.campus) &&
          (!filter.group_id || g.group_id === '*' || g.group_id === filter.group_id) &&
          (!filter.module || g.module === '*' || g.module === filter.module),
      )
    )
      throw new HttpError(403, 'forbidden')
    const { data } = await api().GET('/api/v1/admin/moderation/summary', {
      signal: v.signal,
      params: {
        query: {
          school: filter.school || undefined,
          campus: filter.campus || undefined,
          module: filter.module || undefined,
          group_id: filter.group_id,
        },
      },
    })
    v.signal.throwIfAborted()
    specs = data!.kinds
    v.set({
      waiting: data!.waiting,
      boards: [
        { value: '', label: t('common.all') },
        ...Array.from(
          new Set(
            grants
              .filter((g) => g.school === filter.school && g.group_id.startsWith('wiki.'))
              .map((g) => g.group_id),
          ),
          (value) => ({ value, label: value.slice(5) }),
        ),
      ],
      scope: [
        filter.school || t('common.all'),
        filter.campus,
        filter.module && t('quick.modules.' + filter.module),
        filter.group_id,
      ]
        .filter(Boolean)
        .join(' · '),
      modules: [
        { value: '', label: t('common.all') },
        ...data!.modules.map((value) => ({ label: t('quick.modules.' + value), value })),
      ],
    })
    await fetchPage()
    await show(0)
  }
  v.signal.addEventListener(
    'abort',
    () => {
      rows = []
      specs = []
      actions = []
      diff = []
      expanded.clear()
      task = spec = revealPath = undefined
    },
    { once: true },
  )
  return {
    async load() {
      const directAllowed = source?.module !== 'wiki' && !!rights?.direct
      if (!current() || (quick && !directAllowed && !rights?.reveal && !canDecide))
        throw new HttpError(403, 'forbidden')
      v.fill({
        filterSchool: filter.school,
        filterCampus: filter.campus || '',
        module: filter.module || '',
        board: filter.group_id || '',
      })
      v.set({
        categories: violations(),
        direct: directAllowed,
        attribution: !!rights?.reveal && !rights.direct,
        decide: canDecide,
        superuser: !!user?.is_super_admin,
      })
      if (directAllowed || (rights?.reveal && !canDecide)) direct()
      else await tasks()
    },
    tasks,
    direct,
    project,
    triage() {
      if (!source || !canDecide || !current()) return
      go('triage', {
        scope: 'quick',
        school: filter.school,
        module: source.module,
        ...(filter.campus ? { campus: filter.campus } : {}),
        ...(filter.group_id ? { group_id: filter.group_id } : {}),
      })
    },
    async pick({ id }: Record<string, string>) {
      const position = rows.findIndex((row) => row.id === id)
      if (quick && canDecide && task && position >= 0) await show(position)
    },
    expand({ index }: Record<string, string>) {
      const i = Number(index)
      if (diff[i]?.kind !== 'context') return
      if (expanded.has(i)) expanded.delete(i)
      else expanded.add(i)
      projectDiff()
    },
    changes({ page }: Record<string, string>) {
      const i = Number(page)
      if (!Number.isInteger(i) || i < 0 || i * pageSize >= diff.length) return
      diffPage = i
      projectDiff()
    },
    drawer() {
      v.set({ drawer: true })
    },
    dismiss() {
      v.set({ drawer: false })
    },
    async apply() {
      Object.assign(filter, {
        school: v.form.filterSchool,
        campus: v.form.filterCampus,
        module: v.form.module,
        group_id:
          v.form.filterSchool === filter.school && v.form.module === 'wiki'
            ? v.form.board || undefined
            : undefined,
      })
      v.set({ drawer: false })
      await tasks()
    },
    previous: () => show(index - 1),
    skip: () => show(index + 1),
    select({ value }: Record<string, string>) {
      if (!actions.includes(value)) return
      v.fill({ decision: value, category: '' })
      v.set({ destructive: needsCategory(value, spec, source?.module) })
    },
    async preview({ index }: Record<string, string>) {
      const file = task?.preview.attachments?.[Number(index)]
      if (file?.preview_url) await v.preview(file.preview_url, file.mime_type, file.size_bytes)
    },
    async reveal() {
      if (!current() || !revealPath || !validReason(user, v.form.reason))
        throw new HttpError(422, 'invalid')
      const result = await http.revealAuthor(revealPath, v.form.reason || '')
      v.signal.throwIfAborted()
      if (current()) {
        revealPath = undefined
        v.set({
          reveal: false,
          author: { display_name: result.display_name, username: result.username },
        })
      }
    },
    async conflict() {
      if (quick && !task) {
        reset()
        v.back()
        return
      }
      await tasks()
    },
    async submit() {
      if (
        !current() ||
        (task && !allowsModeration(session.principal, 'moderation.decide', task, task.group_id)) ||
        (!task &&
          (!source ||
            source.module === 'wiki' ||
            !access(session.principal, source.module, source.target).direct)) ||
        !validDecision(user, actions, v.form, spec, source?.module)
      )
        throw new HttpError(422, 'invalid')
      const item = task ?? source!.target
      const action = v.form.decision as Action
      await moderate(
        http,
        (source?.module ?? task!.module) as Module,
        item,
        {
          id: item.id,
          revision: item.revision,
          task: !!task,
          action,
          reason: v.form.reason?.trim() || undefined,
          category: needsCategory(action, spec, source?.module) ? v.form.category : undefined,
        },
        mutation().header['Idempotency-Key'],
      )
      v.signal.throwIfAborted()
      v.done()
      if (quick) {
        reset()
        v.back()
      } else await tasks()
    },
  }
}
