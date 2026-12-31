import {
  allowsModeration,
  queueGrant,
  wikiGroup,
  directActions,
  HttpError,
  moderate,
  moderationCase,
  wikiSectionName,
  type Module,
  type Action,
} from '@stuhelper/client-core'
import { api, http, mutation } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { memoryPreview } from '../../runtime/image-canvas'
import { access, session, type Schema } from '../../runtime/session'
import { options, violations, type View } from '../../runtime/page'
import { go } from '../../runtime/routes'
import { comparison } from '../../runtime/comparison'
import { context, needsCategory, uuid, validDecision, validReason } from './rules'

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
    keyword: '',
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
  const sections = new Map<string, Map<string, Schema['ModerationSection']>>()
  async function loadSections(school: string) {
    if (!school || sections.has(school)) return
    const result = await api().GET('/api/v1/admin/schools/{school}/wiki/moderation/sections', {
      signal: v.signal, params: { path: { school } },
    }).catch(() => undefined)
    v.signal.throwIfAborted()
    if (result?.data) sections.set(school, new Map(result.data.items.map((item) => ['wiki.' + item.id, item])))
  }
  const boardName = (school: string, group: string) =>
    wikiSectionName(sections.get(school)?.get(group), ui.loadedLocale) || t('wiki.section')
  let rows: Schema['Task'][] = []
  let specs: Schema['KindSpec'][] = []
  let index = 0,
    next: string | undefined
  let task: Schema['TaskDetail'] | undefined
  let spec: Schema['KindSpec'] | undefined
  let actions: string[] = []
  let revealPath: string | undefined
  const attachment = memoryPreview(v, 'task-image')
  const diff = comparison(v, t)
  const current = () =>
    !v.signal.aborted &&
    !!user &&
    session.foreground &&
    user.id === session.principal?.id &&
    !session.principal.consent_required &&
    sessionEpoch === session.sessionEpoch &&
    denialEpoch === session.denialEpoch &&
    session.capabilities.includes('moderation')
  function details(item: Schema['TaskDetail']) {
    return moderationCase(item, 'quick', (key) => ui.msg[key], wikiSectionName(item.preview.section, ui.loadedLocale))
  }
  function project() {
    v.set({
      categories: violations(),
      actions: options('quick.', actions),
      details: task ? details(task) : null,
    })
    diff.project()
  }
  function reset() {
    diff.clear()
    task = spec = revealPath = undefined
    actions = []
    attachment.close()
    v.fill({ category: '', decision: '', reason: '' })
    v.set({
      task: null,
      targetSummary: '',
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
    v.set({
      actions: options('quick.', actions), reveal: !!revealPath,
      targetSummary: [t('quick.modules.' + source.module), source.target.school, source.target.id,
        source.target.state, '#' + source.target.revision].join(' · '),
    })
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
          q: filter.keyword || undefined,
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
    const comparing = item.module === 'wiki' && item.content_kind === 'wiki_submit'
    if (comparing) diff.render(preview.original_body ?? '', preview.proposed_body ?? '')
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
        preview: comparing ? { ...preview, original_body: '', proposed_body: '' } : preview,
      },
      tickets: quick ? rows.map(({ id, ticket_no }) => ({ id, ticket_no })) : [],
      details: details(item),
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
    const scopes = grants.filter((g) =>
      (!filter.school || g.school === '*' || g.school === filter.school) &&
      (g.module === 'wiki' || g.module === '*'))
    const boards = new Set(scopes.map((g) => g.group_id).filter((id) => id.startsWith('wiki.')))
    const allBoards = user?.is_super_admin || scopes.some((g) => g.group_id === '*')
    if (!quick && filter.school && (boards.size || (allBoards && data!.modules.includes('wiki')))) {
      await loadSections(filter.school)
      for (const id of sections.get(filter.school)?.keys() ?? []) boards.add(id)
    }
    v.set({
      waiting: data!.waiting,
      boards: [
        { value: '', label: t('common.all') },
        ...Array.from(boards, (value) => ({ value, label: boardName(filter.school, value) })),
      ],
      scope: [
        filter.school || t('common.all'),
        filter.campus,
        filter.module && t('quick.modules.' + filter.module),
        filter.group_id && boardName(filter.school, filter.group_id),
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
      if (!canDecide || !current()) return
      go('triage', {
        scope: 'quick',
        school: filter.school,
        module: source?.module ?? filter.module ?? '',
        ...(filter.campus ? { campus: filter.campus } : {}),
        ...(filter.group_id ? { group_id: filter.group_id } : {}),
      })
    },
    async pick({ id }: Record<string, string>) {
      const position = rows.findIndex((row) => row.id === id)
      if (quick && canDecide && task && position >= 0) await show(position)
    },
    ...diff.actions,
    diffPage(data: Record<string, string>) {
      v.set({ diffAnchor: '' }, () => {
        if (v.signal.aborted) return
        diff.actions.diffPage(data, false)
        v.set({ diffAnchor: 'wiki-diff' })
      })
    },
    drawer() {
      v.fill({ keyword: filter.keyword, filterSchool: filter.school, filterCampus: filter.campus || '',
        module: filter.module || '', board: filter.group_id || '' })
      v.set({ drawer: true })
    },
    dismiss() {
      v.fill({ keyword: filter.keyword, filterSchool: filter.school, filterCampus: filter.campus || '',
        module: filter.module || '', board: filter.group_id || '' })
      v.set({ drawer: false })
    },
    async apply() {
      Object.assign(filter, {
        school: v.form.filterSchool,
        keyword: v.form.keyword?.trim() || '',
        campus: v.form.filterCampus,
        module: v.form.module,
        group_id:
          v.form.filterSchool === filter.school && v.form.module === 'wiki'
            ? v.form.board || undefined
            : undefined,
      })
      v.fill({ board: filter.group_id || '' })
      v.set({ drawer: false })
      await tasks()
    },
    previous: () => show(index - 1),
    skip: () => show(index + 1),
    select({ value }: Record<string, string>) {
      if (!actions.includes(value)) return
      v.fill({ decision: value, category: '' })
      v.set({
        destructive: needsCategory(value, spec, source?.module),
        decisionConfirm: [t('quick.' + value), task?.ticket_no || source?.target.id].join(' · '),
      })
    },
    async preview({ index }: Record<string, string>) {
      const item = task
      const file = item?.preview.attachments?.[Number(index)]
      if (!item || !file?.preview_url || !current()) return
      if (item.module === 'wiki') {
        const { school, id } = item
        const asset = file.preview_url.split('/').pop() ?? ''
        if (!uuid.test(asset) || !uuid.test(id) || !/^[a-z0-9][a-z0-9-]{1,47}$/.test(school) ||
          file.preview_url !== '/api/v1/admin/schools/' + school + '/wiki/tasks/' + id + '/images/' + asset ||
          !['image/png', 'image/jpeg'].includes(file.mime_type)) throw new HttpError(400, 'invalid')
      }
      return attachment.open({ id: index, path: file.preview_url, size: file.size_bytes, mime: file.mime_type })
    },
    jumpPage: attachment.jump,
    previousPage: attachment.prev,
    nextPage: attachment.next,
    closePreview: attachment.close,
    async reveal() {
      if (!current() || !revealPath || !validReason(user, v.form.reason))
        throw new HttpError(422, 'invalid')
      const result = await http.revealAuthor(revealPath, v.form.reason || '', v.signal)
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
      const module = (source?.module ?? task!.module) as Module
      const input = {
        id: item.id,
        revision: item.revision,
        task: !!task,
        action,
        reason: v.form.reason?.trim() || undefined,
        category: needsCategory(action, spec, source?.module) ? v.form.category : undefined,
      }
      await moderate(http, module, item, input, mutation().header['Idempotency-Key'], v.signal)
      v.signal.throwIfAborted()
      v.done()
      if (quick) {
        reset()
        v.back()
      } else await tasks()
    },
  }
}
