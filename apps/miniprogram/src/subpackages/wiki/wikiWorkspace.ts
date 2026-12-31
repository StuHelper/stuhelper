import { screen } from '../../runtime/page'
import { session, type Schema } from '../../runtime/session'
import { requirePath, shortCode, uuid } from './identifiers'
import { dateLabel, privateApi, workspace, workState } from './common'

Page(screen('wikiWorkspace', (v) => {
  const { school, signal } = v
  let reports = v.query.tab === 'reports'
  let rows: Schema['WikiReport'][] = []
  let cursor: string | undefined
  signal.addEventListener('abort', () => { rows = [] })

  async function list(more = false) {
    if (more && (!reports || !cursor)) return
    const { data } = await privateApi().GET('/api/v1/schools/{school}/wiki/me/reports', {
      params: { path: { school }, query: { cursor: more ? cursor : undefined } }, signal,
    })
    signal.throwIfAborted()
    rows = [...(more ? rows : []), ...data!.items]
    cursor = data!.next_cursor
    project()
  }
  function project() {
    if (!reports) return
    v.set({
      items: rows.map((row) => ({
        id: row.id, ticket: row.ticket_no, title: row.title, state: workState(row),
        code: row.title && shortCode.test(row.short_code ?? '') ? row.short_code : '',
        date: dateLabel(row.created_at), category: row.category,
      })),
      more: !!cursor,
    })
  }
  async function load() {
    requirePath(school)
    rows = []
    cursor = undefined
    v.set({ reports, items: [], work: [], more: false, create: false })
    if (reports) return list()
    const work = await workspace(v)
    v.set({
      mode: work.edit_mode,
      create: !session.principal?.closure_effective_at &&
        (work.edit_mode === 'review_required' || work.edit_mode === 'trusted_publish'),
      work: work.items.flatMap((row) => {
        const key = row.draft_id || row.submission_id || ''
        if (!shortCode.test(row.short_code) || !uuid.test(key)) return []
        return [{ key, title: row.title, date: dateLabel(row.updated_at), code: row.short_code, proposal: row.draft_id ? '' : key, state: workState(row) }]
      }),
    })
  }
  return {
    load,
    project,
    reports() {
      v.query.tab = 'reports'
      reports = true
      return load()
    },
    work() {
      v.query.tab = ''
      reports = false
      return load()
    },
    more: () => list(true),
  }
}, { incremental: true }))
