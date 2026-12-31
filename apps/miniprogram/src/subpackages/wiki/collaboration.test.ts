import { png } from '../../../test/preview'
import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import { instantiateWiki } from '../../../../../packages/client-core/test/wiki-wasm'
import type { Binding, screen } from '../../runtime/page'

const code = '1234567890'
const school = 'east'
const id = (n: number) => '00000000-0000-0000-0000-' + String(n).padStart(12, '0')
const base = '/api/v1/schools/east/wiki'
const endpoint = '/pages/' + code
const text = { title: 'Guide', markdown: 'Text', slug: 'guide', summary: 'Edit' }
const page = { id: id(1), short_code: code, revision: 3 }
const draft = { ...text, short_code: code, id: id(2), page_id: page.id, base_revision_id: null, revision: 1 }
const mode = 'review_required'
const workspace = { items: [], edit_mode: mode }
const context = {
  page_id: page.id, page_revision: 3, protection: 'open', edit_mode: mode,
  can_edit: true, can_direct_publish: false, can_submit_review: true, markdown: '',
}
const revision = { id: id(3), title: 'Online', version_no: 4, summary: 'Back', origin: 'review' }
const item = { short_code: code, submission_id: id(4), decision_action: '' }
const proposal = { id: id(4), short_code: code, ticket_no: 'Q123', state: 'waiting', ...text }
const asset = id(7)
const document = {
  nodes: [
    { type: 'document', index: 0, parent_index: -1 },
    { type: 'heading', index: 1, parent_index: 0, anchor: 'part', level: 2 },
    { type: 'text', index: 2, parent_index: 1, text: 'Part' },
  ], toc: [{ anchor: 'part' }], images: [], resolved_links: [],
}
const imageDocument = {
  ...document,
  nodes: [...document.nodes, { type: 'image', index: 3, parent_index: 0, asset_id: asset }],
  images: [{ asset_id: asset, filename: 'pic.png', mime_type: 'image/png', size_bytes: png().byteLength }],
}
const sections = [{ id: id(5), names: { 'zh-CN': 'Main', 'en-US': 'EN' }, slug: 'a' }]
const campuses = [{ id: id(6), name: 'Campus', slug: 'campus' }]
const schools = [{ name: 'East', slug: school, campuses, status: 'active' }]
const routes = {
  wikiEditor: () => import('./wikiEditor'),
  wikiWorkspace: () => import('./wikiWorkspace'),
  wikiHistory: () => import('./wikiHistory'),
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

type Request = { path: string; method: string; body: Record<string, unknown>; query: URLSearchParams; key: string | null }
type Result = { status?: number; data: unknown; cache?: string }
function testCanvas() {
  const drawImage = vi.fn()
  const canvas = {
    width: 0, height: 0, getContext: () => ({ drawImage, clearRect: vi.fn() }),
    createImage: () => ({
      width: 800, height: 400, onload: () => {},
      set src(s: string) { if (s) queueMicrotask(() => this.onload()) },
    }),
  }
  const query = {
    select: () => query,
    fields: () => query,
    exec: (done: (data: unknown[]) => void) => done([{ node: canvas, width: 300 }]),
  }
  return { canvas, drawImage, createSelectorQuery: () => query }
}

async function mount(
  route: keyof typeof routes,
  params: Record<string, string>,
  respond: (req: Request) => Result | Promise<Result> | undefined,
  mode: 'guest' | 'disabled' | 'closing' | 'normal' | 'trusted' = 'normal',
) {
  const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
  const requests: Request[] = []
  const abort = vi.fn(), navigateTo = vi.fn(), reLaunch = vi.fn(), pageScrollTo = vi.fn()
  const showToast = vi.fn()
  const chooseMedia = vi.fn(async () => ({ tempFiles: [{ tempFilePath: 'wxfile://tmp/pic.png', size: png().byteLength }] }))
  const canvas = testCanvas()
  vi.stubGlobal('WXWebAssembly', { instantiate: instantiateWiki })
  vi.stubGlobal('Page', register)
  vi.stubGlobal('wx', {
    enableAlertBeforeUnload: vi.fn(), disableAlertBeforeUnload: vi.fn(),
    reLaunch, navigateTo, showToast, chooseMedia, pageScrollTo, setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(), getFileSystemManager: () => ({ readFileSync: () => png(800, 400) }),
    arrayBufferToBase64: () => 'AAAAAAA=', createSelectorQuery: canvas.createSelectorQuery,
    request(o: WechatRequestOptions) {
      const url = new URL(o.url)
      const req = {
        path: url.pathname.replace(base, ''), query: url.searchParams, method: o.method,
        body: o.data ? JSON.parse(new TextDecoder().decode(o.data)) : {},
        key: new Headers(o.header).get('Idempotency-Key'),
      }
      requests.push(req)
      const fallback = {
        '/api/v1/schools': schools,
        '/sections': { items: sections },
        '/tree': { sections, pages: [{ ...page, title: 'Parent' }] },
        '/me/workspace': workspace,
        '/preview': document,
        '/api/v1/auth/session': { id: 'member', grants: [], is_super_admin: false },
      }[req.path]
      void Promise.resolve(respond(req) ?? { data: fallback ?? { items: [] } }).then(({ status = 200, data, cache }) => {
        if (status === 0) return o.fail({ errMsg: 'offline' })
        const image = data instanceof ArrayBuffer
        o.success({
          statusCode: status,
          header: {
            'Content-Type': image ? 'image/png' : 'application/json',
            'Cache-Control': cache ?? 'no-store',
            ...(image ? { 'X-StuHelper-Delivery-Purpose': 'memory_only' } : {}),
          },
          data: image ? data : new TextEncoder().encode(JSON.stringify(data)).buffer,
        })
      })
      return { abort }
    },
  })
  await routes[route]()
  const { session, clearViews } = await import('../../runtime/session')
  if (mode !== 'guest') {
    session.access = 'test'
    session.principal = {
      id: 'member', display_name: 'Name', username: 'member', grants: mode === 'trusted' ? [{
        school, module: 'wiki', campus: 'campus', group_id: 'wiki.' + id(5), permission: 'wiki.edit.trusted',
      }] : [], permissions: [],
      closure_effective_at: mode === 'closing' ? '2099-01-01' : null,
      consent_required: false, is_super_admin: false,
    }
  }
  session.capabilities = mode === 'disabled' ? [] : ['wiki']
  session.school = 'west'
  const state: Record<string, unknown> = {}
  const binding: Binding & ReturnType<typeof screen> = Object.assign(register.mock.calls[0][0], {
    query: {}, busy: false,
    setData(patch: Record<string, unknown>, rendered?: () => void) {
      Object.assign(state, patch)
      rendered?.()
    },
  })
  binding.onLoad({ school, ...params })
  binding.onShow()
  await vi.waitFor(() => expect(mode === 'guest' ? reLaunch.mock.calls.length : state.active && !state.busy).toBeTruthy())
  return {
    binding, state, requests, navigateTo, reLaunch, clearViews, showToast, abort, chooseMedia, pageScrollTo, ...canvas,
    perform: binding.perform.bind(binding),
    fill: (data: Record<string, string>) => binding.context!.fill(data),
    byPath: (path: string) => requests.filter((r) => r.path === path),
  }
}

it('creates a located page, saves a revision, submits once, shows its proposal and withdraws', async () => {
  let current = draft
  let waiting = false
  let withdrawn = false
  const editor = await mount('wikiEditor', {}, ({ path }) => {
    if (path === '/pages') return { data: { page, draft } }
    if (path === endpoint + '/edit-context')
      return { data: { ...context, draft: !waiting && !withdrawn ? current : undefined,
        pending: waiting ? proposal : undefined, can_submit_review: !waiting } }
    if (path === '/me/drafts/' + draft.id) {
      current = { ...current, markdown: 'Next', revision: 2 }
      return { data: current }
    }
    if (path === endpoint + '/submissions') {
      waiting = true
      return { data: { state: 'waiting', submission_id: proposal.id } }
    }
    if (path === '/me/workspace' && (waiting || withdrawn)) return { data: { ...workspace, items: [item] } }
    if (path === '/me/submissions/' + proposal.id)
      return { data: withdrawn ? { ...proposal, state: 'failed', decision_action: 'withdrawn' } : proposal }
    if (path.endsWith('/withdraw')) {
      waiting = false
      withdrawn = true
      return { data: { id: proposal.id } }
    }
  })
  const { binding, fill, perform, byPath, state } = editor
  expect(state['model.editable']).toBe(true)
  fill({ ...text, section: id(5), campus: id(6), parent: page.id })
  await perform('save')
  expect(byPath('/pages')[0].body).toEqual({ ...text, section_id: id(5), campus_id: id(6), parent_id: page.id })
  fill({ markdown: 'Next' })
  await Promise.all([perform('submit'), perform('submit')])
  expect(byPath('/me/drafts/' + draft.id)[0].body).toEqual({ ...text, markdown: 'Next', expected_draft_revision: 1 })
  const writes = byPath(endpoint + '/submissions')
  expect(writes).toHaveLength(1)
  expect(writes[0].body).toEqual({
    base_revision_id: null, expected_page_revision: 3, request_review: true,
    draft_id: draft.id, expected_draft_revision: 2,
  })
  expect(state['model.proposal']).toMatchObject({ ticket_no: 'Q123', state: 'waiting', markdown: 'Text' })
  await perform('withdraw')
  await perform('withdraw')
  expect(state['model.proposal']).toMatchObject({ state: 'failed', decision_action: 'withdrawn' })
  expect(byPath('/me/submissions/' + proposal.id + '/withdraw')).toHaveLength(1)
  expect(new Set([byPath('/pages')[0].key, writes[0].key, byPath('/me/submissions/' + proposal.id + '/withdraw')[0].key]).size).toBe(3)
  binding.onUnload()
})

it.each(['wiki_base_changed', 'wiki_page_changed'])('retains text and rebases on %s before a direct publish', async (code409) => {
  let changed = false
  const { binding, perform, state, fill, byPath, navigateTo, reLaunch } = await mount('wikiEditor', { code }, ({ path }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, can_direct_publish: true,
      edit_mode: 'trusted_publish', revision: { ...revision, id: changed ? id(8) : revision.id },
      markdown: changed ? 'Fresh' : 'Online', page_revision: changed ? 4 : 3 } }
    if (path.endsWith('/submissions')) {
      if (changed) return { data: { state: 'published', revision_id: id(9) } }
      changed = true
      return { status: 409, data: { code: code409 } }
    }
  })
  fill(text)
  await perform('submit')
  expect(binding.context?.form.markdown).toBe('Text')
  expect(state['model.conflict']).toBe(true)
  const [change] = state['model.diff'] as { left: { text: string }[]; right: { text: string }[] }[]
  expect(change.left.map((p) => p.text).join('')).toBe('Fresh')
  expect(change.right.map((p) => p.text).join('')).toBe('Text')
  fill({ markdown: 'Merged' })
  await perform('submit')
  expect(byPath(endpoint + '/submissions')[1].body).toMatchObject({
    markdown: 'Merged', request_review: false, expected_page_revision: 4, base_revision_id: id(8),
  })
  expect(JSON.stringify([...navigateTo.mock.calls, ...reLaunch.mock.calls])).toContain('school=east')
  binding.onUnload()
})

it('rebases only after showing the diff and locks a remotely changed draft until explicit reload', async () => {
  const { binding, perform, state, fill, byPath } = await mount('wikiEditor', { code }, ({ path, method }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, draft, revision, markdown: 'Live' } }
    if (method === 'PUT') return { status: 409, data: { code: 'wiki_draft_changed' } }
  })
  expect(state['model.conflict']).toBe(true)
  fill({ markdown: 'Merge' })
  await perform('save')
  expect(byPath('/me/drafts/' + draft.id)[0].body).toMatchObject({ rebase_revision_id: revision.id, expected_draft_revision: 1 })
  expect(state['model.stale']).toBe(true)
  await perform('submit')
  await perform('remove')
  expect(byPath('/me/drafts/' + draft.id)).toHaveLength(1)
  expect(binding.context?.form.markdown).toBe('Merge')
  await perform('reload')
  expect(binding.context?.form.markdown).toBe('Text')
  binding.onUnload()
})

it('creates the draft on a published page and reuses an uncertain submission key', async () => {
  const current = { ...draft, base_revision_id: revision.id, markdown: 'Live' }
  let tries = 0
  const { binding, perform, fill, byPath } = await mount('wikiEditor', { code }, ({ path, method }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, revision, markdown: 'Live' } }
    if (path.endsWith('/drafts')) return { data: current }
    if (method === 'PUT') return { data: { ...current, ...text, revision: 2 } }
    if (path.endsWith('/submissions')) {
      tries++
      return { status: 0, data: {} }
    }
  })
  fill(text)
  await perform('save')
  await perform('submit')
  await perform('submit')
  expect(tries).toBe(2)
  expect(byPath(endpoint + '/drafts')).toHaveLength(1)
  const writes = byPath(endpoint + '/submissions')
  expect(writes[0].key).toBeTruthy()
  expect(writes[1].key).toBe(writes[0].key)
  expect(binding.context?.form.markdown).toBe('Text')
  binding.onUnload()
})

it('keeps personal cleanup available during account closure without loading edit context', async () => {
  const { binding, requests, perform, state } = await mount('wikiEditor', { code, proposal: proposal.id }, ({ path }) => {
    if (path === '/me/workspace') return { data: { ...workspace, items: [item, { short_code: code, draft_id: draft.id, draft_revision: 4 }] } }
    if (path.endsWith(proposal.id)) return { data: proposal }
    if (path.endsWith('/withdraw')) return { data: { id: proposal.id } }
    if (path.endsWith(draft.id)) return { status: 204, data: {} }
  }, 'closing')
  expect(state['model.editable']).toBe(false)
  await perform('submit')
  await perform('withdraw')
  await perform('remove')
  expect(requests.filter((r) => r.method !== 'GET').map((r) => [r.method, r.path])).toEqual([
    ['POST', '/me/submissions/' + proposal.id + '/withdraw'], ['DELETE', '/me/drafts/' + draft.id],
  ])
  expect(requests.find((r) => r.method === 'DELETE')?.body).toEqual({ expected_draft_revision: 4 })
  expect(requests.some((r) => r.path.endsWith('/edit-context'))).toBe(false)
  binding.onUnload()
})

it('reads more reports only at the requested school, and clears them on denial', async () => {
  const { binding, perform, state, clearViews, byPath } = await mount('wikiWorkspace', {}, ({ path, query }) => {
    if (path === '/me/workspace') return { data: { ...workspace, items: [item, { short_code: code, draft_id: draft.id, draft_revision: 4 }] } }
    if (path === '/me/reports') return { data: {
      items: [{ id: id(query.has('cursor') ? 2 : 1), title: 'Report', decision_action: 'hide' }],
      next_cursor: query.has('cursor') ? undefined : 'next+1',
    } }
  })
  expect(state['model.work']).toHaveLength(2)
  await perform('reports')
  await perform('more')
  expect(byPath('/me/reports')[1].query.get('cursor')).toBe('next+1')
  expect(state['model.items']).toHaveLength(2)
  clearViews('forbidden')
  expect(binding.context).toBeUndefined()
  expect(state.model).toEqual({})
  binding.onUnload()
})

it('reads a historical revision through WASM, compares a different page of versions and expands context', async () => {
  const other = { ...revision, id: id(9), version_no: 2 }
  const prefix = 'same\n'.repeat(22)
  const { binding, perform, state, byPath, pageScrollTo } = await mount('wikiHistory', { code }, ({ path, query }) => {
    if (path.endsWith('/history')) return { data: query.has('cursor') ? { items: [other] } : { items: [revision], next_cursor: 'n' } }
    if (path.endsWith('/revisions/' + revision.id)) return { data: { ...revision, ...document } }
    if (path.endsWith('/diff')) return { data: {
      from: { ...other, markdown: prefix + 'Before' }, to: { ...revision, markdown: prefix + 'After' }, added_lines: 1, removed_lines: 1,
    } }
  })
  await perform('revision', { id: revision.id })
  expect(state['model.blocks']).toMatchObject([{ type: 'heading' }])
  await perform('jump', { anchor: 'part' })
  expect(pageScrollTo).toHaveBeenCalledWith(expect.objectContaining({ selector: '#heading-1' }))
  await perform('more')
  await perform('select', { field: 'from', id: other.id })
  await perform('select', { field: 'to', id: other.id })
  expect(byPath(endpoint + '/diff')).toHaveLength(0)
  await perform('select', { field: 'to', id: revision.id })
  expect(Object.fromEntries(byPath(endpoint + '/diff')[0].query)).toEqual({ from: other.id, to: revision.id })
  expect(state['model.blocks']).toEqual([])
  expect(state['model.diff']).toMatchObject([{ kind: 'context' }, { kind: 'context', hidden: 16 }, {}, { kind: 'change' }])
  await perform('expand', { index: '1' })
  expect(state['model.diff']).toMatchObject([{}, { text: 'same\n'.repeat(16) }, {}, {}])
  binding.onUnload()
})

it('inserts markup and a scoped wiki link at the cursor, uploads a staged image and previews with WASM', async () => {
  const { binding, perform, state, fill, byPath, drawImage } = await mount('wikiEditor', {}, ({ path }) => {
    if (path === '/search') return { data: { items: [{ title: 'Other [page]', short_code: code }] } }
    if (path === '/api/v1/media/uploads') return { data: { asset_id: asset } }
    if (path === '/preview') return { data: imageDocument }
  })
  fill({ ...text, markdown: 'Hi' })
  await perform('cursor', { cursor: '1' })
  await perform('insert', { key: 'bold' })
  expect(binding.context?.form.markdown).toBe('H****i')
  await perform('input', { value: 'Hi [[ne', cursor: '7' })
  await vi.waitFor(() => expect(state['model.suggestions']).toHaveLength(1))
  await perform('complete', { code })
  expect(binding.context?.form.markdown).toBe('Hi [Other \\[page\\]](wiki://' + code + ')')
  await perform('upload')
  expect(byPath('/api/v1/media/uploads')[0].body).toMatchObject({ purpose: 'wiki_image', filename: 'pic.png', declared_size: png().byteLength })
  expect(binding.context?.form.markdown).toContain('![pic.png](wiki-asset://' + asset + ')')
  await perform('preview')
  expect(state['model.blocks']).toMatchObject([{ type: 'heading' }, { type: 'image' }])
  await vi.waitFor(() => expect(drawImage).toHaveBeenCalled())
  expect(JSON.stringify(binding.model)).not.toContain('wxfile:')
  binding.onUnload()
})

it('loads only bound draft and proposal images into memory and clears them on background', async () => {
  const { binding, perform, clearViews, drawImage, byPath, state } = await mount('wikiEditor', { code }, ({ path }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, draft, pending: proposal } }
    if (path === '/me/submissions/' + proposal.id) return { data: { ...proposal, image_ids: [asset] } }
    if (path.endsWith('/images/' + asset)) return { data: png(800, 400) }
    if (path === '/preview') return { data: imageDocument }
  })
  await perform('preview')
  await vi.waitFor(() => expect(drawImage).toHaveBeenCalledTimes(2))
  expect(byPath('/me/drafts/' + draft.id + '/images/' + asset)).toHaveLength(1)
  expect(byPath('/me/submissions/' + proposal.id + '/images/' + asset)).toHaveLength(1)
  expect(JSON.stringify(binding.model)).not.toContain('data:image')
  clearViews('background')
  expect(state.model).toEqual({})
  expect(binding.context).toBeUndefined()
  binding.onUnload()
})

it('blocks writes when read-only or invalid and ignores a preview that resolves after leave', async () => {
  let resolve!: (data: Result) => void
  const pending = new Promise<Result>((r) => { resolve = r })
  const { binding, perform, fill, requests, clearViews, state } = await mount('wikiEditor', { code }, ({ path }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, revision, markdown: 'Live' } }
    if (path === '/preview') return pending
  })
  fill({ ...text, slug: 'bad slug' })
  await perform('submit')
  fill({ ...text, markdown: '📖'.repeat(66000) })
  await perform('save')
  expect(requests.every((r) => r.method === 'GET')).toBe(true)
  fill(text)
  const run = perform('preview')
  await vi.waitFor(() => expect(requests.some((r) => r.path === '/preview')).toBe(true))
  clearViews('session')
  resolve({ data: document })
  await run
  expect(state.model).toEqual({})
  expect(state.form).toEqual({})
  binding.onUnload()
})

it('refuses to edit a protected page, and never crosses the URI school or trusts proposal ids', async () => {
  const { binding, state, requests, perform } = await mount('wikiEditor', { code, proposal: id(99) }, ({ path }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, can_edit: false, protection: 'reviewers' } }
  })
  expect(state['model.editable']).toBe(false)
  await perform('save')
  await perform('submit')
  expect(requests.some((r) => r.method !== 'GET' || r.path.includes(id(99)) || r.path.includes('/west/'))).toBe(false)
  binding.onUnload()
})

it.each(['guest', 'disabled'] as const)('rejects a %s entry before any request', async (mode) => {
  const { binding, requests } = await mount('wikiWorkspace', {}, () => undefined, mode)
  expect(requests).toEqual([])
  binding.onUnload()
})

it.each(['wikiEditor', 'wikiHistory'] as const)('rejects malformed %s route identifiers', async (route) => {
  const { binding, state, requests } = await mount(route, { code: '../wrong' }, () => undefined)
  expect(state.error).toBeTruthy()
  expect(requests).toEqual([])
  binding.onUnload()
})

it.each(['private', 'no-store-later', 'private, x=",no-store,"'])('requires genuine no-store for the personal workspace, rejecting %s', async (cache) => {
  const { binding, state } = await mount('wikiWorkspace', {}, () => ({ data: { ...workspace, items: [item] }, cache }))
  expect(state.error).toBeTruthy()
  expect(state['model.work']).toEqual([])
  binding.onUnload()
})

it('never sends an invalid image and cancels a pending upload without inserting a stale asset', async () => {
  let finish!: (x: Result) => void
  const uploading = new Promise<Result>((resolve) => { finish = resolve })
  const { binding, perform, chooseMedia, byPath, state } = await mount('wikiEditor', {}, ({ path }) => {
    if (path === '/api/v1/media/uploads') return uploading
  })
  chooseMedia.mockResolvedValueOnce({ tempFiles: [{ tempFilePath: 'wxfile://tmp/a.png', size: 20971521 }] })
  await perform('upload')
  chooseMedia.mockResolvedValueOnce({ tempFiles: [{ tempFilePath: 'wxfile://tmp/file.svg', size: 13 }] })
  await perform('upload')
  expect(byPath('/api/v1/media/uploads')).toHaveLength(0)
  const adding = perform('upload')
  await vi.waitFor(() => expect(byPath('/api/v1/media/uploads')).toHaveLength(1))
  binding.handlers?.cancelUpload({})
  finish({ data: { asset_id: asset } })
  await adding
  expect(state['model.uploading']).toBe(false)
  expect(binding.context?.form.markdown).toBe('')
  binding.onUnload()
})

it('requires a matching trusted section and campus and honors an explicit review request', async () => {
  const { binding, state, fill, byPath, perform } = await mount('wikiEditor', {}, ({ path }) => {
    if (path === '/me/workspace') return { data: { ...workspace, edit_mode: 'trusted_publish' } }
    if (path === '/pages') return { data: { page, draft } }
    if (path.endsWith('/edit-context')) return { data: {
      ...context, draft, edit_mode: 'trusted_publish', can_direct_publish: true,
    } }
    if (path.endsWith('/submissions')) return { status: 422, data: { code: 'invalid' } }
  }, 'trusted')
  expect(state['model.direct']).toBe(false)
  fill({ ...text, campus: id(6) })
  await perform('location')
  expect(state['model.direct']).toBe(true)
  binding.context!.fill({}, { review: true })
  await perform('submit')
  expect(byPath(endpoint + '/submissions')[0].body.request_review).toBe(true)
  binding.onUnload()
})

it('cancels an obsolete preview and discards late response bytes when the form changes', async () => {
  let deliver!: (x: Result) => void
  const response = new Promise<Result>((resolve) => { deliver = resolve })
  const { binding, byPath, state, abort } = await mount('wikiEditor', {}, ({ path }) => {
    if (path === '/preview') return response
  })
  await binding.perform('input', { value: 'First', cursor: '5' })
  await vi.waitFor(() => expect(byPath('/preview')).toHaveLength(1))
  await binding.perform('input', { value: 'Second', cursor: '6' })
  expect(abort).toHaveBeenCalled()
  deliver({ data: imageDocument })
  await Promise.resolve()
  expect(state['model.blocks']).toEqual([])
  expect(binding.context?.form.markdown).toBe('Second')
  binding.onUnload()
})

it('rejects a mismatched historical response and does not pass its body to the view', async () => {
  const { binding, state, perform } = await mount('wikiHistory', { code }, ({ path }) => {
    if (path.endsWith('/history')) return { data: { items: [revision] } }
    if (path.includes('/revisions/')) return { data: { ...document, ...revision, id: id(77), title: 'Other entry' } }
  })
  await perform('revision', { id: revision.id })
  expect(state.error).toBeTruthy()
  expect(state['model.blocks']).toEqual([])
  expect(JSON.stringify(binding.model)).not.toContain('Other entry')
  binding.onUnload()
})

it('never writes a draft as a side effect when submitting for review is unavailable', async () => {
  const { binding, perform, fill, requests } = await mount('wikiEditor', { code }, ({ path }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, draft, can_submit_review: false } }
  })
  fill({ markdown: 'Changed' })
  await perform('submit')
  expect(requests.filter((r) => r.method !== 'GET')).toEqual([])
  binding.onUnload()
})

it('honors cancellation and explicit confirmation on the rendered draft delete button', async () => {
  const { readFileSync } = await import('node:fs')
  const { binding, byPath, state } = await mount('wikiEditor', { code }, ({ path, method }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, draft } }
    if (method === 'DELETE') return { status: 204, data: {} }
  })
  const markup = readFileSync(new URL('./wikiEditor.wxml', import.meta.url), 'utf8')
  const button = markup.match(/<t-button\b[^>]*data-action="remove"[^>]*>/)?.[0]
  expect(button).toContain('bind:tap="act"')
  const dataset = Object.fromEntries(Array.from(button!.matchAll(/data-(\w+)="([^"]+)"/g), (m) => [m[1], m[2]]))
  const tap = () => binding.act({ currentTarget: { dataset } } as Parameters<typeof binding.act>[0])
  tap()
  expect(state.confirm).toBeTruthy()
  binding.cancel()
  expect(byPath('/me/drafts/' + draft.id)).toEqual([])
  tap()
  binding.accept()
  await vi.waitFor(() => expect(byPath('/me/drafts/' + draft.id)).toHaveLength(1))
  expect(byPath('/me/drafts/' + draft.id)[0]).toMatchObject({ method: 'DELETE', body: { expected_draft_revision: 1 } })
  expect(state['model.draft']).toBe(false)
  binding.onUnload()
})

it('keeps article navigation scoped and requires confirmation before leaving an unsaved preview', async () => {
  const { binding, perform, fill, state } = await mount('wikiEditor', {}, ({ path }) => {
    if (path === '/preview') return { data: {
      ...document, resolved_links: [{ short_code: code, available: true, title: 'Linked' }],
      nodes: [...document.nodes, { type: 'paragraph', index: 3, parent_index: 0 },
        { type: 'wiki_link', index: 4, parent_index: 3, short_code: code }],
    } }
  })
  fill(text)
  await perform('preview')
  expect(state['model.blocks']).toMatchObject([{}, { runs: [{ text: 'Linked', leave: true }] }])
  binding.onUnload()
})

it('retries an uncertain submission after a rebase without rewriting the draft or changing its key', async () => {
  let revisionNumber = 1
  const { binding, fill, byPath, perform } = await mount('wikiEditor', { code }, ({ path, method }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, draft, revision, markdown: 'Latest' } }
    if (method === 'PUT') return { data: {
      ...draft, markdown: 'Merged', base_revision_id: revision.id, revision: ++revisionNumber,
    } }
    if (path.endsWith('/submissions')) return { status: 0, data: {} }
  })
  fill({ markdown: 'Merged' })
  await perform('submit')
  await perform('submit')
  expect(byPath('/me/drafts/' + draft.id)).toHaveLength(1)
  const sends = byPath(endpoint + '/submissions')
  expect(sends).toHaveLength(2)
  expect(sends[1].body).toEqual(sends[0].body)
  expect(sends[1].key).toBe(sends[0].key)
  binding.onUnload()
})

it('keeps stale draft text and requires a fresh read and confirmation after a delete conflict', async () => {
  let revision = 3
  const { binding, perform, byPath, state, fill } = await mount('wikiEditor', { code }, ({ path, method }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, draft: { ...draft, revision } } }
    if (method === 'DELETE') {
      if (revision === 3) {
        revision++
        return { status: 409, data: { code: 'wiki_draft_changed' } }
      }
      return { status: 204, data: {} }
    }
  })
  fill({ markdown: 'Local changes' })
  await perform('remove')
  expect(state['model.stale']).toBe(true)
  expect(binding.context?.form.markdown).toBe('Local changes')
  await perform('remove')
  const writes = () => byPath('/me/drafts/' + draft.id).map((r) => r.body)
  expect(writes()).toEqual([{ expected_draft_revision: 3 }])
  await perform('reload')
  await perform('remove')
  expect(writes()).toEqual([{ expected_draft_revision: 3 }, { expected_draft_revision: 4 }])
  binding.onUnload()
})

it('keeps typed Markdown off the bridge and guards unsaved edits until save or undo', async () => {
  const { binding, perform } = await mount('wikiEditor', { code }, ({ path, method, body }) => {
    if (path.endsWith('/edit-context')) return { data: { ...context, draft } }
    if (method === 'PUT') return { data: { ...draft, ...body, revision: draft.revision + 1 } }
  })
  const write = vi.spyOn(binding, 'setData')
  const input = (value: string) => binding.handlers!.input({ value, cursor: String(value.length) })
  const text = 'a'.repeat(256 * 1024)
  input(text)
  binding.context!.fill({ summary: 'Changed' })
  expect(binding.context!.form.markdown).toBe(text)
  expect(write.mock.calls.every(([patch]) => !('form' in patch) && !('form.markdown' in patch))).toBe(true)
  expect(write).toHaveBeenCalledWith({ 'form.summary': 'Changed' })
  expect(wx.enableAlertBeforeUnload).toHaveBeenCalledOnce()
  binding.context!.fill({ summary: draft.summary })
  input(draft.markdown)
  expect(wx.disableAlertBeforeUnload).toHaveBeenCalledOnce()
  input('Updated')
  await perform('save')
  expect(wx.disableAlertBeforeUnload).toHaveBeenCalledTimes(2)
  binding.onUnload()
})

it('paginates both giant replacement lines and expanded context by serialized UTF-8 bytes', async () => {
  const { binding, state, perform } = await mount('wikiEditor', { code }, ({ path }) => {
    if (path.endsWith('/edit-context')) return { data: {
      ...context, draft: { ...draft, markdown: 'b'.repeat(200000) }, revision, markdown: 'a'.repeat(200000),
    } }
  })
  expect(wx.enableAlertBeforeUnload).toHaveBeenCalled()
  const pages = async () => {
    const count = Number(state['model.diffCount'])
    expect(count).toBeGreaterThan(1)
    const rows = []
    for (let i = 0; i < count; i++) {
      await perform('diffPage', { index: String(i) })
      const data = state['model.diff'] as { text?: string; left?: { text: string }[] }[]
      expect(new TextEncoder().encode(JSON.stringify(data)).length).toBeLessThanOrEqual(65536)
      rows.push(...data)
    }
    return rows
  }
  expect((await pages()).flatMap((row) => row.left?.map((p) => p.text) ?? []).join('')).toBe('a'.repeat(200000))
  const { comparison } = await import('../../runtime/comparison')
  const { t } = await import('../../runtime/i18n')
  const diff = comparison(binding.context!, t)
  const repeated = '📚\n'.repeat(48000)
  diff.render(repeated + 'x', repeated + 'y')
  diff.actions.expand({ index: '1' })
  const count = Number(state['model.diffCount'])
  expect(count).toBeGreaterThan(1)
  let result = ''
  for (let i = 0; i < count; i++) {
    diff.actions.diffPage({ index: String(i) })
    const rows = state['model.diff'] as { text?: string }[]
    expect(new TextEncoder().encode(JSON.stringify(rows)).length).toBeLessThanOrEqual(65536)
    result += rows.map((r) => r.text ?? '').join('')
  }
  expect(result).toBe(repeated)
  binding.onUnload()
})

it.each(['draft', 'revision', 'unsaved'])('resolves a newly referenced live image with %s context', async (scope) => {
  const { binding, requests, perform, fill, drawImage } = await mount('wikiEditor', { code }, ({ path }) => {
    if (path.endsWith('/edit-context')) return { data: {
      ...context, revision: scope !== 'unsaved' ? revision : undefined,
      draft: scope === 'draft' ? { ...draft, base_revision_id: revision.id } : undefined,
    } }
    if (path.endsWith('/images/' + asset)) return { data: png(800, 400) }
    if (path === '/preview') return { data: imageDocument }
  })
  fill({ markdown: '![photo](wiki-asset://' + asset + ')' })
  await perform('preview')
  if (scope !== 'unsaved') await vi.waitFor(() => expect(drawImage).toHaveBeenCalledOnce())
  expect(requests.filter((r) => r.path.includes('/images/')).map((r) => r.path)).toEqual(
    scope === 'unsaved' ? [] : [(scope === 'draft' ? '/me/drafts/' + draft.id : endpoint + '/revisions/' + revision.id) + '/images/' + asset],
  )
  binding.onUnload()
})

it('E07-020 restores an unsaved wiki edit only after checking editing rights again', async () => {
  const { binding, fill, perform, clearViews } = await mount('wikiEditor', {}, () => undefined)
  fill({ title: 'Unpublished', markdown: 'Original markdown' })
  await perform('edited')
  binding.onHide()
  clearViews('background')
  const { session } = await import('../../runtime/session')
  session.foreground = true
  binding.onShow()
  await vi.waitFor(() => expect(binding.context?.form.markdown).toBe('Original markdown'))
  expect(binding.context?.form.title).toBe('Unpublished')
  binding.onUnload()
  expect(binding.draft).toBeUndefined()
})
