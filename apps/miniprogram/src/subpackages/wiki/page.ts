import { HttpError } from '@stuhelper/client-core'
import { api, mutation } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import { screen, pagination, violations, type Binding } from '../../runtime/page'
import { has } from '../../runtime/routes'
import { session, type Schema } from '../../runtime/session'
import { dateLabel, privateApi, retryable, sectionLabel, versionRow } from './common'
import { requirePath } from './identifiers'
import { cancelLink, reader } from './reader'

Page({
  ...screen('wikiPage', (v) => {
    const path = { school: v.school, short_code: v.query.code }
    const { signal } = v
    const body = reader(v, (id) => v.scroll.revealAnchor(id, -96), true)
    const sendReport = retryable(signal)
    let page: Schema['WikiPage'] | undefined
    let favorite = false
    let history: Schema['WikiVersion'][] = []
    let cursor: string | undefined
    signal.addEventListener('abort', () => {
      page = undefined
      history = []
    })
    const backlinks = pagination(v, async (cursor) => {
      const current = page
      const { data } = await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/backlinks', {
        params: { path, query: { cursor } }, signal,
      })
      if (page !== current) throw new DOMException('Expired', 'AbortError')
      return data!
    })
    function project() {
      if (!page) return
      const school = session.schools.find((s) => s.slug === path.school)
      const campus = school?.campuses.find((c) => c.slug === page!.campus)
      v.set({
        section: sectionLabel(page.section), date: dateLabel(page.revision.published_at),
        campus: campus?.name || page.campus || t('wiki.schoolWide'),
        version: t('wiki.version', { version: page.revision.version_no }),
        categories: violations(),
        history: history.length ? history.map(versionRow) : null,
      })
    }
    async function versions(more: boolean) {
      if (more && !cursor) return
      const { data } = await privateApi().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/history', {
        params: { path, query: { cursor: more ? cursor : undefined } }, signal,
      })
      signal.throwIfAborted()
      history = [...(more ? history : []), ...data!.items]
      cursor = data!.next_cursor
      v.set({ history: history.map(versionRow), historyMore: !!cursor })
    }

    async function extras(result: Schema['WikiPage']) {
      v.set({ extrasError: false })
      const outcomes = await Promise.allSettled([
        backlinks().then(() => {
          if (result === page) v.set({ backlinksReady: true })
        }),
        has('favorites') && api().GET('/api/v1/favorites/items', {
          params: { query: { kind: 'wiki', target_ids: result.id } }, signal,
        }).then(({ data }) => {
          if (result !== page) return
          favorite = data!.items.some((i) => i.target_id === result.id && i.target_kind === 'wiki')
          v.set({ favorite, favoriteReady: true })
        }),
      ])
      if (!signal.aborted && result === page)
        v.set({ extrasError: outcomes.some((outcome) => outcome.status === 'rejected') })
    }

    return {
      extras: () => page && extras(page),
      ...body.actions,
      project,
      async load() {
        page = undefined
        history = []
        body.clear()
        v.fill({ category: '', reason: '' })
        v.set({ title: '', items: [], more: false, history: null, flag: false, favoriteReady: false, backlinksReady: false })
        requirePath(path.school, path.short_code || '')
        const result = (await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}', {
          params: { path }, signal,
        })).data!
        signal.throwIfAborted()
        if (result.school !== path.school || result.short_code !== path.short_code)
          throw new HttpError(400, 'invalid')
        const { short_code: code, school, revision, id, campus } = result
        await body.render(result, v.query.anchor, signal, () => {
          page = result
          project()
          v.set({
            title: revision.title, summary: revision.summary,
            protection: result.protection, code, breadcrumbs: result.breadcrumbs,
            target: { id, school, campus, section_id: result.section.id, state: 'published', revision: revision.version_no },
            feedback: { category: 'suggestion', wikiSchool: school, wikiCode: code, wikiVersion: String(revision.version_no) },
          })
        })
        signal.throwIfAborted()
        void extras(result)
      },
      more: () => backlinks(true),
      async favorite() {
        if (!page || session.principal?.closure_effective_at || !has('favorites')) return
        const body = { target_kind: 'wiki' as const, target_id: page.id }
        const options = { params: mutation(), body, signal }
        if (favorite) await api().POST('/api/v1/favorites/targets/remove', options)
        else await api().POST('/api/v1/favorites/targets/set', options)
        favorite = !favorite
        v.set({ favorite })
      },
      history: () => versions(false),
      older: () => versions(true),
      hideHistory() {
        history = []
        v.set({ history: null })
      },
      flag() { v.set({ flag: true }) },
      cancelFlag() {
        v.fill({ category: '', reason: '' })
        v.set({ flag: false })
      },
      async report() {
        if (!page || session.principal?.closure_effective_at) return
        const reason = v.form.reason?.trim()
        const category = v.form.category
        if (!reason || reason.length > 500 || !violations().some((c) => c.value === category))
          return v.done('error.invalid')
        const body = { category, reason, revision_id: page.revision.id }
        await sendReport(body, (params) => privateApi().POST('/api/v1/schools/{school}/wiki/pages/{short_code}/reports', {
          params: { path, ...params }, body, signal,
        }))
        v.fill({ category: '', reason: '' })
        v.set({ flag: false })
        v.done('academic.review.reportSent')
      },
    }
  }, { incremental: true }),
  cancelLink,
  cancelReport(this: Binding) {
    void this.perform('cancelFlag')
  },
})
