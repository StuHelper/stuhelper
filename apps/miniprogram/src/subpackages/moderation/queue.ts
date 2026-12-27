import {
  allowsModeration,
  queueGrant,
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
import { access, session, type Schema } from '../../runtime/session'
import { options, violations, type View } from '../../runtime/page'
import { context, needsCategory, validDecision } from './rules'

export function queue(v: View, quick = false) {
  const user = session.principal
  const source = quick ? context(v.query) : undefined
  const rights = source && access(user, source.module, source.target)
  const grants =
    user?.grants.filter(queueGrant) ?? []
  // A task-only deep link carries no direct moderation authority.
  const targetId = quick ? v.query.target_id : undefined
  const canDecide =
    rights?.decide ??
    (!!targetId &&
      /^[a-f0-9-]{36}$/.test(targetId) &&
      (!!user?.is_super_admin || grants.length > 0))
  const initial = grants.find((g) => g.school === '*' || g.school === v.school) ?? grants[0]
  const filter = {
    school:
      source?.target.school ?? (initial && initial.school !== '*' ? initial.school : v.school),
    campus:
      source?.target.campus ?? (!source && initial?.campus !== '*' ? initial?.campus : undefined),
    module: source?.module ?? (initial?.module === 'wiki' ? 'wiki' : undefined) as string | undefined,
    group_id: !source && initial?.module === 'wiki' && initial.group_id !== '*' ? initial.group_id : undefined,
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
  function reset() {
    task = spec = revealPath = undefined
    actions = []
    v.files.clear()
    v.fill({ category: '', decision: '', reason: '' })
    v.set({
      task: null,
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
    if (!source || (!rights?.direct && !rights?.reveal)) throw new HttpError(403, 'forbidden')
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
    if (data!.state !== 'waiting') throw new HttpError(409, 'conflict')
    const item = data!
    const kind = specs.find((s) => s.kind === item.content_kind && s.module === item.module)
    const allowed = (permission: string) => allowsModeration(user, permission, item, item.group_id)
    if (!kind || !allowed('moderation.decide') || (targetId && item.target_id !== targetId))
      throw new HttpError(403, 'forbidden')
    task = item
    spec = kind
    actions = kind.actions
    const positive = kind.quick_approve || (item.module === 'wiki' ? '' : 'approve')
    const negative = kind.quick_reject || kind.quick_hide
    const preview = item.preview
    if (
      preview.author_reveal_permission === item.module + '.author.read' &&
      allowed(preview.author_reveal_permission)
    )
      revealPath = preview.author_reveal_path
    v.set({
      task,
      details: moderationCase(item, 'quick', (key) => ui.msg[key], wikiSectionName(preview.section, ui.loadedLocale)),
      reveal: !!revealPath,
      actions: options('quick.', actions),
      first: index === 0,
      only: rows.length < 2 && !next,
      positive: actions.includes(positive) ? positive : '',
      negative: actions.includes(negative) ? negative : '',
    })
  }
  async function tasks() {
    reset()
    if (quick && !canDecide) throw new HttpError(403, 'forbidden')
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
    if (!quick && grants.some((g) => g.school === filter.school && g.module === 'wiki' && g.group_id !== '*'))
      await loadSections(filter.school)
    v.set({
      waiting: data!.waiting,
      boards: [
        { value: '', label: t('common.all') },
        ...Array.from(
          new Set(grants
            .filter((g) => g.school === filter.school && g.group_id.startsWith('wiki.'))
            .map((g) => g.group_id)),
          (value) => ({ value, label: boardName(filter.school, value) }),
        ),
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
  return {
    async load() {
      if (quick && !rights?.direct && !rights?.reveal && !canDecide)
        throw new HttpError(403, 'forbidden')
      v.fill({
        filterSchool: filter.school,
        filterCampus: filter.campus || '',
        module: filter.module || '',
        board: filter.group_id || '',
      })
      v.set({
        categories: violations(),
        direct: !!rights?.direct,
        attribution: !!rights?.reveal && !rights.direct,
        decide: canDecide,
        superuser: !!user?.is_super_admin,
      })
      if (rights?.direct || (rights?.reveal && !canDecide)) direct()
      else await tasks()
    },
    tasks,
    direct,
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
        group_id: v.form.filterSchool === filter.school && v.form.module === 'wiki' ? v.form.board || undefined : undefined,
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
      if (!revealPath || (!user?.is_super_admin && !v.form.reason?.trim()))
        throw new HttpError(422, 'invalid')
      const result = await http.revealAuthor(revealPath, v.form.reason || '')
      v.set({ author: result })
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
      if (!validDecision(user, actions, v.form, spec, source?.module))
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
      v.done()
      if (quick) v.back()
      else await tasks()
    },
  }
}
