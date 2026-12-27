import { HttpError } from '@stuhelper/client-core'
import { screen } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
import { privateApi, versionRow } from './common'
import { comparison } from './comparison'
import { requirePath, uuid } from './identifiers'
import { cancelLink, reader } from './reader'

Page({
  ...screen('wikiHistory', (v) => {
    const { school, signal } = v
    const path = { school, short_code: v.query.code }
    const body = reader(v)
    const comparisonView = comparison(v)
    let rows: Schema['WikiVersion'][] = []
    let next: string | undefined
    let from = '', to = ''
    let current: Schema['WikiVersion'] | undefined
    signal.addEventListener('abort', () => {
      rows = []
      current = undefined
    })
    function project() {
      const items = rows.map(versionRow)
      v.set({
        items, more: !!next,
        from: items.find((r) => r.id === from) ?? null,
        to: items.find((r) => r.id === to) ?? null,
        detail: current ? versionRow(current) : null,
      })
      comparisonView.project()
    }
    function reset() {
      current = undefined
      body.clear()
      comparisonView.clear()
      v.set({ detail: null, comparing: false, changes: '', before: '', after: '' })
    }
    async function list(more: boolean) {
      if (more && !next) return
      const { data } = await privateApi().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/history', {
        params: { path, query: { cursor: more ? next : undefined } }, signal,
      })
      signal.throwIfAborted()
      rows = [...(more ? rows : []), ...data!.items]
      next = data!.next_cursor
      project()
    }
    async function revision(id: string) {
      if (!uuid.test(id)) throw new HttpError(400, 'invalid')
      reset()
      const { data } = await privateApi().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/revisions/{revision_id}', {
        params: { path: { ...path, revision_id: id } }, signal,
      })
      signal.throwIfAborted()
      if (!data || data.id !== id) throw new HttpError(400, 'invalid')
      await body.render({ ...data, ...path, revision: data }, v.query.anchor, signal, () => {
        current = data
        v.set({ detail: versionRow(data) }, () => {
          if (current === data && !v.query.anchor) v.scroll.revealAnchor('wiki-version', -96)
        })
      })
    }
    async function compare() {
      reset()
      project()
      if (!from || !to || from === to) return
      const { data } = await privateApi().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/diff', {
        params: { path, query: { from, to } }, signal,
      })
      signal.throwIfAborted()
      if (!data || data.from.id !== from || data.to.id !== to)
        throw new HttpError(400, 'invalid')
      comparisonView.render(data.from.markdown, data.to.markdown)
      v.set({
        comparing: true, before: data.from.title, after: data.to.title,
        changes: data.added_lines != null && data.removed_lines != null
          ? '+' + data.added_lines + ' −' + data.removed_lines : '',
      }, () => v.scroll.revealAnchor('wiki-comparison', -96))
    }
    return {
      ...body.actions,
      ...comparisonView.actions,
      project,
      async load() {
        requirePath(school, path.short_code || '')
        if (v.query.revision && !uuid.test(v.query.revision)) throw new HttpError(400, 'invalid')
        reset()
        rows = []
        next = undefined
        from = to = ''
        v.set({ code: path.short_code, items: [], more: false, from: null, to: null })
        await list(false)
        if (v.query.revision) await revision(v.query.revision)
      },
      more: () => list(true),
      revision({ id }) {
        if (rows.some((r) => r.id === id)) return revision(id)
      },
      select({ field, id }) {
        if (!uuid.test(id) || !rows.some((r) => r.id === id)) return
        if (field === 'from') from = id
        else if (field === 'to') to = id
        else return
        return compare()
      },
      compare,
      close() {
        reset()
        from = to = ''
        project()
      },
    }
  }, { incremental: true }),
  cancelLink,
})
