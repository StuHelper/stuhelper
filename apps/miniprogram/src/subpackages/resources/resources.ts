import { formatBytes, resourceSummary } from '../../runtime/shared-display'
import { HttpError } from '@stuhelper/client-core'
import { screen, favorite } from '../../runtime/page'
import { api } from '../../runtime/http'
import { allowed } from '../../runtime/routes'
import type { Schema } from '../../runtime/session'
import { all, associations, categories, label, option, resourceOptions } from './taxonomy'
import { changeResource, overBatch, packageFiles, request, resourceState } from './owner'
import { t } from '../../runtime/i18n'

Page(
  screen(
    'resources',
    (v) => {
      let mine = v.query.mine === '1'
      let meta: Schema['Meta'] | undefined
      let ownerUpload = false
      let rows: Schema['Resource'][] = []
      let next: string | undefined
      let selecting = false
      let beforeFilters: Record<string, string> | undefined
      let loadedFilters = ''
      const assoc = associations(v)
      const f = v.form
      const current = () =>
        meta?.categories.find((c) => c.id === f.category && c.status === 'active')
      const fields = () => current()?.fields_schema?.filter((field) => field.filterable) ?? []
      const field = () => fields().find((field) => field.key === f.field)
      const selected = () =>
        rows.flatMap((r) =>
          !mine &&
          selecting &&
          r.school === v.school &&
          resourceState(r).canDownload &&
          !resourceState(r).locked
            ? r.version.files.filter((file) => v.flags[file.id])
            : [],
        )
      function selection() {
        const files = selected()
        v.set({ count: files.length, over: overBatch(files) })
      }
      function clearSelection() {
        for (const r of rows) for (const file of r.version.files) delete v.flags[file.id]
        v.fill()
        v.set({ count: 0, over: false })
      }
      function projectRows() {
        const key = mine ? undefined : current()?.group_by_field
        const groups = new Map<string, Schema['Resource'][]>()
        for (const r of rows) {
          const group = key ? String(r.version.attributes?.[key] ?? t('common.notProvided')) : ''
          if (!groups.has(group)) groups.set(group, [])
          groups.get(group)!.push(r)
        }
        const items = [...groups].flatMap(([name, items]) =>
          items.map((r, i) => ({
            ...r,
            ...resourceSummary(r),
            history: undefined,
            ...resourceState(r),
            group: i ? '' : name,
            version: {
              ...r.version,
              description: r.version.description?.slice(0, 200) ?? '',
              files: r.version.files.map(({ id, display_name, size_bytes }) => ({ id, display_name, size: formatBytes(size_bytes) })),
            },
          })),
        )
        v.set({
          items, more: !!next,
          filterCount: [f.category, f.course, f.directory, f.field && f.value].filter(Boolean).length,
        })
      }
      function projectOptions() {
        const active = field()
        assoc.project()
        v.set({
          mine,
          selecting,
          uploadEnabled: mine ? ownerUpload : !!meta?.upload_enabled,
          categories: [all(), ...categories(meta)],
          fields: [all(), ...fields().map((item) => option(item.key, label(item.names)))],
          activeField: active ? label(active.names) : '',
          choices:
            active?.type === 'choice'
              ? [all(), ...(active.choices ?? []).map((value) => option(value, value))]
              : [],
          sorts: [option('recent', t('resources.recent')), option('title', t('resources.name'))],
        })
      }
      function project() {
        projectOptions()
        projectRows()
      }
      function filters() {
        return {
          category_id: current()?.id,
          course_id: f.course || undefined,
          directory_id: (f.course && f.directory) || undefined,
          field: field() && f.value ? f.field : undefined,
          value: field() && f.value ? f.value : undefined,
          q: f.q?.trim() || undefined,
          sort: f.sort === 'title' ? ('title' as const) : ('recent' as const),
        }
      }
      async function list(more = false) {
        const query = filters()
        const signature = JSON.stringify(query)
        if (more && signature !== loadedFilters) more = false
        if (more && !next) return
        if (!more) {
          clearSelection()
          rows = []
          next = undefined
          project()
        }
        const cursor = more ? next : undefined
        const page = mine
          ? await api().GET('/api/v1/me/resources', {
              params: { query: { cursor } },
              signal: v.signal,
            })
          : await api().GET('/api/v1/schools/{school}/resources', {
              params: { path: { school: v.school }, query: { ...query, cursor } },
              signal: v.signal,
            })
        v.signal.throwIfAborted()
        if (!page.data || page.data.items.some((r) => (mine ? !r.mine : r.school !== v.school)))
          throw new HttpError(403, 'forbidden')
        const byId = new Map(rows.map((r) => [r.id, r]))
        for (const item of page.data.items) byId.set(item.id, item)
        rows = [...byId.values()]
        next = page.data.next_cursor
        loadedFilters = signature
        projectRows()
        selection()
      }
      async function load() {
        beforeFilters = undefined
        v.set({ filters: false })
        if (!mine) {
          clearSelection()
          rows = []
          next = undefined
          meta = undefined
          project()
          meta = await resourceOptions(v)
          if (f.course) await assoc.change(true)
        } else if (v.school) {
          const policy = await resourceOptions(v).catch(() => {
            v.signal.throwIfAborted()
            return undefined
          })
          ownerUpload = policy?.upload_enabled === true
        }
        await list()
      }
      function toggle(toMine: boolean) {
        clearSelection()
        mine = toMine
        v.query.mine = mine ? '1' : '0'
        rows = []
        next = undefined
        selecting = false
        v.fill({ appeal: '', reason: '' })
        project()
        return load()
      }
      const row = (id: string) => rows.find((r) => r.id === id)
      async function ownerAction(id: string, remove: boolean) {
        const r = row(id)
        if (mine && r && (await changeResource(v, r, remove))) await list()
      }
      v.fill({
        q: v.query.q || '',
        course: v.query.id || '',
        category: '',
        sort: 'recent',
        directory: v.query.directory || '',
        field: '',
        value: '',
        courseQuery: '',
      })
      return {
        load,
        project,
        async toggleFilters() {
          if (!beforeFilters) {
            beforeFilters = { ...f }
            return v.set({ filters: true })
          }
          const previous = beforeFilters
          beforeFilters = undefined
          const courseChanged = previous.course !== f.course
          v.fill(previous)
          v.set({ filters: false })
          if (courseChanged) await assoc.change(true)
          projectOptions()
        },
        more: () => beforeFilters ? undefined : list(true),
        filter: () => beforeFilters ? undefined : list(),
        applyFilters() {
          beforeFilters = undefined
          v.set({ filters: false })
          return list()
        },
        conflict: load,
        mine: () => toggle(true),
        all: () => toggle(false),
        moreCourses: assoc.more,
        search: assoc.search,
        async course() {
          await assoc.change()
          if (!beforeFilters) await list()
        },
        category() {
          v.fill({ field: '', value: '' })
          return beforeFilters ? projectOptions() : list()
        },
        field() {
          v.fill({ value: '' })
          return beforeFilters ? projectOptions() : list()
        },
        async clear() {
          v.fill({
            category: '',
            field: '',
            value: '',
            q: '',
            course: '',
            directory: '',
            courseQuery: '',
          })
          await assoc.change()
          return beforeFilters ? projectOptions() : list()
        },
        selection,
        batch() {
          selecting = !selecting
          clearSelection()
          v.set({ selecting })
        },
        async zip() {
          if (mine || !selecting || loadedFilters !== JSON.stringify(filters()))
            return v.done('error.invalid')
          await packageFiles(v, v.school, selected())
        },
        async save({ id }) {
          const r = row(id)
          if (!r || mine || !allowed('favorites', r.school)) return
          await favorite(v, 'resource', id)
        },
        withdraw: ({ id }) => ownerAction(id, false),
        remove: ({ id }) => ownerAction(id, true),
        reason({ id }) {
          v.fill({ appeal: id || '', reason: '' })
        },
        async appeal({ id }) {
          const target = row(id)
          if (!mine || !target || id !== f.appeal || !f.reason?.trim()) return
          await request(v, target, 'appeal', f.reason.trim())
          v.fill({ appeal: '' })
        },
      }
    },
    { incremental: true, diffItems: true },
  ),
)
