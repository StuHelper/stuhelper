import { allowsModeration, HttpError, wikiGroup } from '@stuhelper/client-core'
import { api } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import { screen, type Binding, type View } from '../../runtime/page'
import { go } from '../../runtime/routes'
import { session, type Schema } from '../../runtime/session'
import { privateApi, retryable, sectionLabel, workspace } from './common'
import { comparison } from '../../runtime/comparison'
import { requirePath, shortCode, uuid } from './identifiers'
import { markdown, markdownEvents, validMarkdown } from './markdown'
import { proposalPanel } from './proposal'
import { cancelLink } from './reader'

type Draft = Schema['WikiDraft']
type Context = Schema['WikiEditContext']
const empty = { title: '', slug: '', markdown: '', summary: '' }
const staleError = () => new HttpError(409, 'wiki_draft_changed')

function editor(v: View) {
  const { signal, school, form, flags } = v
  const create = retryable(signal), start = retryable(signal), submit = retryable(signal)
  const proposal = proposalPanel(v)
  const diff = comparison(v, t)
  const closing = () => !!session.principal?.closure_effective_at
  let code = v.query.code ?? ''
  const path = () => ({ school, short_code: code })
  let work: Schema['WikiWorkspace'] | undefined
  let sections: Schema['WikiSectionCount'][] = []
  let campuses: Schema['Campus'][] = []
  let parents: Schema['WikiEntry'][] = []
  let context: Context | undefined
  let draft: Draft | undefined
  let stale = false, conflict = false, blocked = false
  let lastDirect = false
  function knownDraft() {
    if (draft) return draft
    if (context) return
    const item = work?.items.find((i) => i.short_code === code && i.draft_id)
    if (item?.draft_id && uuid.test(item.draft_id) && item.draft_revision &&
      Number.isSafeInteger(item.draft_revision) && item.draft_revision > 0)
      return { id: item.draft_id, revision: item.draft_revision }
  }
  const mode = () => code ? context?.edit_mode : work?.edit_mode
  const editable = () => !closing() && (mode() === 'trusted_publish' || mode() === 'review_required') &&
    (code ? !!context?.can_edit : sections.length > 0)
  const writable = () => editable() && !stale && !blocked
  function direct() {
    if (code) return !!context?.can_direct_publish
    const group = wikiGroup(form.section)
    return mode() === 'trusted_publish' && !!group && allowsModeration(session.principal, 'wiki.edit.trusted', {
      school, module: 'wiki', campus: campuses.find((c) => c.id === form.campus)?.slug,
    }, group)
  }
  function updateDiff() {
    if (conflict && context && validMarkdown(form.markdown)) diff.render(context.markdown, form.markdown)
  }
  const snapshot = () => ({ ...fields(), section: form.section, campus: form.campus, parent: form.parent })
  let baseline: ReturnType<typeof snapshot>
  let dirty = false
  let hasMarkdown = false
  function alert(value: boolean) {
    if (value === dirty) return
    dirty = value
    if (dirty) wx.enableAlertBeforeUnload?.({ message: t('common.leaveUnsaved') })
    else wx.disableAlertBeforeUnload?.({})
  }
  function edited() {
    const current = snapshot()
    if (hasMarkdown !== !!current.markdown) {
      hasMarkdown = !!current.markdown
      v.set({ hasMarkdown })
    }
    alert(conflict || (Object.keys(current) as (keyof typeof current)[])
      .some((key) => current[key] !== baseline[key]))
  }
  function clean() {
    baseline = snapshot()
    edited()
  }
  const source = markdown(v, () => ({
    code, draft: draft?.id, revision: context?.revision?.id, editable: writable(),
  }), updateDiff, edited)
  signal.addEventListener('abort', () => {
    alert(false)
    work = context = draft = undefined
    parents = []
    sections = []
    campuses = []
  })

  let parentCount = 40
  function projectParents() {
    const search = form.parentQuery?.trim().toLowerCase() || ''
    const matches = parents.filter((p) => p.title.toLowerCase().includes(search) || p.short_code.includes(search))
    const parent = parents.find((p) => p.id === form.parent)
    v.set({
      parentName: parent?.title ?? '',
      parents: matches.slice(0, parentCount).map(({ id, title, short_code }) => ({ id, title, short_code })),
      parentMore: matches.length > parentCount,
    })
  }
  function project() {
    const allowed = direct()
    if (lastDirect !== allowed) {
      lastDirect = allowed
      v.fill({}, { review: false })
    }
    v.set({
      code, mode: mode() || 'read_only', protection: context?.protection || 'open',
      editable: editable(), direct: lastDirect, reviewAllowed: code ? !!context?.can_submit_review : true,
      draft: !!knownDraft(), stale, conflict, blocked,
      baseTitle: context?.revision?.title || '', baseSlug: context?.revision?.slug || '',
    })
    if (!code) {
      v.set({
        sections: sections.map((s) => ({ label: sectionLabel(s), value: s.id })),
        campuses: [{ label: t('wiki.schoolWide'), value: '' }, ...campuses.map((c) => ({ label: c.name, value: c.id }))],
      })
      projectParents()
    }
  }

  async function directory() {
    const [list, tree] = await Promise.all([
      api().GET('/api/v1/schools', { signal }),
      api().GET('/api/v1/schools/{school}/wiki/tree', { params: { path: { school } }, signal }),
    ])
    signal.throwIfAborted()
    campuses = list.data!.find((s) => s.slug === school)?.campuses ?? []
    sections = tree.data!.sections
    parents = tree.data!.pages
    v.fill({ section: sections[0]?.id ?? '' })
  }

  function checkDraft(value: Draft, pageId: string) {
    if (!uuid.test(value.id) || value.short_code !== code || value.page_id !== pageId ||
      !Number.isSafeInteger(value.revision) || value.revision < 1 ||
      (value.base_revision_id !== null && !uuid.test(value.base_revision_id)))
      throw new HttpError(400, 'invalid')
    return value
  }

  async function readContext() {
    const { data } = await privateApi().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/edit-context', {
      params: { path: path() }, signal,
    })
    signal.throwIfAborted()
    if (!data || !uuid.test(data.page_id) || !Number.isSafeInteger(data.page_revision) || data.page_revision < 1 ||
      (data.revision && !uuid.test(data.revision.id))) throw new HttpError(400, 'invalid')
    if (data.draft) checkDraft(data.draft, data.page_id)
    return data
  }

  async function load() {
    requirePath(school, code || undefined)
    if (v.query.proposal && (!code || !uuid.test(v.query.proposal))) throw new HttpError(400, 'invalid')
    source.reset()
    proposal.clear()
    diff.clear()
    work = context = draft = undefined
    stale = conflict = blocked = false
    v.fill({ ...empty, section: '', campus: '', parent: '', parentQuery: '' }, { review: false })
    v.set({ editable: false, draft: false, stale: false, conflict: false, choosingParent: false })
    work = await workspace(v)
    if (!code && !closing() && work.edit_mode !== 'read_only') await directory()
    // Removed pages and a closing account can still have personal work to clean up.
    const mine = work.items.filter((i) => i.short_code === code && i.submission_id)
    let failure: unknown
    if (code && !closing()) {
      try {
        context = await readContext()
        draft = context.draft
        if (editable()) {
          const current = draft || context.revision
          v.fill({
            title: current?.title ?? '', slug: current?.slug ?? '',
            markdown: draft ? draft.markdown ?? '' : context.markdown,
            summary: draft?.summary ?? '',
          })
          conflict = !!draft && draft.base_revision_id !== (context.revision?.id ?? null)
          updateDiff()
        }
      } catch (error) {
        signal.throwIfAborted()
        failure = error
      }
    }
    project()
    clean()
    source.saved()
    const selected = mine.find((i) => i.submission_id === v.query.proposal)?.submission_id
    await proposal.load(code, selected || context?.pending?.id || mine[0]?.submission_id)
    if (failure) throw failure
  }

  function fields() {
    const { title, slug, markdown, summary } = form
    return { title, slug, markdown, summary }
  }
  function validate(sending: boolean) {
    const { title, slug, markdown, summary } = fields()
    if (!validMarkdown(markdown) || title.length > 200 || summary.length > 300 ||
      (title + slug + summary).includes('\0') || (slug && !/^[a-z0-9][a-z0-9-]{0,95}$/.test(slug)) ||
      (sending && (!title.trim() || !markdown.trim() || !summary.trim())))
      throw new HttpError(400, 'invalid')
    if (!code && (!sections.some((s) => s.id === form.section) ||
      (form.campus && !campuses.some((c) => c.id === form.campus)) ||
      (form.parent && !parents.some((p) => p.id === form.parent))))
      throw new HttpError(400, 'invalid')
  }

  // Refresh rights and the base without replacing local text or adopting another writer's draft.
  async function refresh(forceMerge: boolean) {
    const previous = context
    blocked = true
    project()
    const latest = await readContext()
    context = latest
    if (!editable()) {
      source.saved()
      stale = blocked = false
      draft = undefined
      v.fill(empty)
      diff.clear()
      conflict = false
      clean()
      project()
      return
    }
    if (draft?.id !== latest.draft?.id || draft?.revision !== latest.draft?.revision) throw staleError()
    conflict = forceMerge || conflict || (!!previous && (previous.page_revision !== latest.page_revision ||
      previous.revision?.id !== latest.revision?.id))
    blocked = false
    edited()
    project()
    updateDiff()
    if (forceMerge) v.set({ conflict }, () => v.scroll.revealAnchor('wiki-merge', -96))
    source.schedule()
  }

  async function persist() {
    validate(false)
    const text = fields()
    if (!code) {
      const body = { ...text, section_id: form.section, campus_id: form.campus || undefined, parent_id: form.parent || undefined }
      const { data } = await create(body, (params) => privateApi().POST('/api/v1/schools/{school}/wiki/pages', {
        params: { path: { school }, ...params }, body, signal,
      }))
      signal.throwIfAborted()
      if (!data || !shortCode.test(data.page.short_code) || !uuid.test(data.page.id)) throw new HttpError(400, 'invalid')
      code = v.query.code = data.page.short_code
      draft = checkDraft(data.draft, data.page.id)
      if (draft.revision !== 1) throw staleError()
      await refresh(false)
      return
    }
    if (!draft) {
      const { data } = await start(code, (params) => privateApi().POST('/api/v1/schools/{school}/wiki/pages/{short_code}/drafts', {
        params: { path: path(), ...params }, signal,
      }))
      signal.throwIfAborted()
      const created = checkDraft(data!, context!.page_id)
      if (created.revision !== 1) throw staleError()
      draft = created
      project()
      if (created.base_revision_id !== (context!.revision?.id ?? null)) throw new HttpError(409, 'wiki_base_changed')
    }
    const current = draft
    const rebase = conflict ? context!.revision?.id : undefined
    if (!rebase && (Object.keys(text) as (keyof typeof text)[])
      .every((key) => (current[key] ?? '') === text[key])) return
    const { data } = await privateApi().PUT('/api/v1/schools/{school}/wiki/me/drafts/{id}', {
      params: { path: { school, id: current.id } }, signal,
      body: { ...text, expected_draft_revision: current.revision, rebase_revision_id: rebase },
    })
    signal.throwIfAborted()
    if (!data || data.id !== current.id || data.revision <= current.revision) throw staleError()
    draft = checkDraft(data, context!.page_id)
  }

  function saved() {
    // The PUT has already consumed the rebase. A lost response from the next
    // POST must replay with this draft revision, even after LF normalization.
    conflict = false
    diff.clear()
    if (draft && writable()) v.fill({ markdown: draft.markdown ?? '' })
    project()
    clean()
    source.saved()
  }
  async function save() {
    await persist()
    saved()
    v.done('wiki.saved')
  }
  async function send() {
    validate(true)
    const request_review = !direct() || !!flags.review
    if (context && request_review && !context.can_submit_review) return
    if (!code || draft) {
      await persist()
      saved()
      if (request_review && direct()) v.fill({}, { review: true })
    }
    if (request_review && context && !context.can_submit_review) {
      project()
      throw new HttpError(409, 'conflict')
    }
    if (!writable() || !context || !(request_review ? context.can_submit_review : context.can_direct_publish))
      throw new HttpError(409, 'wiki_page_changed')
    const body = {
      request_review, base_revision_id: context.revision?.id ?? null,
      expected_page_revision: context.page_revision,
      ...(draft ? { draft_id: draft.id, expected_draft_revision: draft.revision } : fields()),
    }
    source.reset()
    const { data } = await submit({ code, body }, (params) =>
      privateApi().POST('/api/v1/schools/{school}/wiki/pages/{short_code}/submissions', {
        params: { path: path(), ...params }, body, signal,
      }))
    signal.throwIfAborted()
    draft = undefined
    diff.clear()
    v.fill(empty)
    clean()
    v.saved()
    blocked = true
    project()
    if (data?.state === 'published') return go('wikiPage', { school, code })
    if (data?.state !== 'waiting' || !uuid.test(data.submission_id ?? '')) throw new HttpError(400, 'invalid')
    v.query.proposal = data.submission_id!
    v.done('academic.editor.pending')
    await load()
  }

  async function run(action: () => Promise<void>) {
    if (!writable()) return
    try {
      await action()
    } catch (error) {
      signal.throwIfAborted()
      if (error instanceof HttpError && ['wiki_base_changed', 'wiki_page_changed'].includes(error.code)) {
        try {
          return await refresh(true)
        } catch (reloadError) {
          error = reloadError
        }
      }
      if (error instanceof HttpError && error.code === 'wiki_draft_changed') {
        stale = true
        source.reset()
        project()
      } else if (writable()) source.schedule()
      throw error
    }
  }

  return {
    ...source.actions,
    ...diff.actions,
    project() {
      project()
      diff.project()
      proposal.project()
    },
    load,
    reload: load,
    restored() {
      if (!editable()) return v.fill(empty)
      edited()
      project()
      updateDiff()
      if (writable()) source.schedule()
    },
    edited,
    location() {
      edited()
      project()
    },
    chooseParent() { v.set({ choosingParent: true }); projectParents() },
    filterParent() {
      parentCount = 40
      projectParents()
    },
    parentMore() {
      parentCount += 40
      projectParents()
    },
    setParent({ id }: Record<string, string>) {
      if (id && !parents.some((p) => p.id === id)) return
      v.fill({ parent: id || '', parentQuery: '' })
      edited()
      projectParents()
      v.set({ choosingParent: false })
    },
    closeParent() { v.set({ choosingParent: false }) },
    save: () => run(save),
    submit: () => run(send),
    async remove() {
      const target = knownDraft()
      if (stale || !target) return
      try {
        await privateApi().DELETE('/api/v1/schools/{school}/wiki/me/drafts/{id}', {
          params: { path: { school, id: target.id } }, signal,
          body: { expected_draft_revision: target.revision },
        })
      } catch (error) {
        signal.throwIfAborted()
        if (error instanceof HttpError && error.code === 'wiki_draft_changed') {
          stale = true
          source.reset()
          project()
        }
        throw error
      }
      signal.throwIfAborted()
      work = draft = undefined
      conflict = false
      alert(false)
      v.saved()
      blocked = true
      v.fill(empty)
      source.reset()
      diff.clear()
      project()
      if (context?.revision) go('wikiPage', { code, school })
      else go('wiki', { school })
    },
    retryProposalImage: proposal.retryImage,
    async withdraw() {
      const id = await proposal.withdraw()
      if (!id) return
      await proposal.load(code, id)
      if (!closing() && context) {
        try {
          await refresh(false)
        } catch (error) {
          if (error instanceof HttpError && error.code === 'wiki_draft_changed') {
            stale = true
            project()
          }
          throw error
        }
      }
    },
  }
}

const definition = screen('wikiEditor', editor, { incremental: true, keepDraft: true })
Page({
  ...definition,
  change(this: Binding, event: Parameters<typeof definition.change>[0]) {
    if (this.busy) return
    definition.change.call(this, event)
    if (!event.currentTarget.dataset.action) this.handlers?.edited({})
  },
  ...markdownEvents,
  cancelLink,
})
