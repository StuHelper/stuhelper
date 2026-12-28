import { it, expect, vi, afterEach } from 'vitest'
import { VIOLATION_CATEGORIES } from '@stuhelper/client-core'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { Schema } from '../../runtime/session'
import { validDecision, needsCategory } from './rules'

const id = '00000000-0000-4000-8000-000000000011'
const scope = { school: 'east', campus: 'north', module: 'groups', group_id: id }
function principal(group_id = '*'): Schema['Principal'] {
  return {
    id,
    display_name: 'test',
    username: 'test',
    permissions: [],
    is_super_admin: false,
    consent_required: false,
    closure_effective_at: null,
    grants: ['groups.moderate', 'moderation.decide', 'community.author.read'].map((permission) => ({
      ...scope,
      permission,
      group_id,
      module: '*',
    })),
  }
}
const spec: Schema['KindSpec'] = {
  actions: ['reject', 'hide', 'remove'],
  batch_actions: [],
  kind: 'community_post_report',
  module: 'community',
  proposal_mode: 'none',
  quick_approve: 'reject',
  quick_hide: 'hide',
  quick_reject: 'hide',
}
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})
it('separates the four grant dimensions and only matches scoped group moderation', async () => {
  const { access } = await import('../../runtime/session')
  const target = { ...scope, id, state: 'published', revision: 1, anonymous: true }
  const restricted = principal(id)
  expect(access(restricted, 'groups', target)).toMatchObject({ direct: true, decide: false })
  expect(access(restricted, 'groups', { ...target, id: 'other' }).direct).toBe(false)
  expect(access(restricted, 'community', target).reveal).toBeUndefined()
  expect(access(principal(), 'community', target).reveal).toContain('/author-reveal')
  expect(access(principal(), 'groups', { ...target, campus: 'south' }).decide).toBe(false)
  expect(access(principal(), 'groups', { ...target, school: 'west' }).direct).toBe(false)
  const reviewer = principal()
  reviewer.grants.forEach((g) => (g.module = 'reviews'))
  expect(access(reviewer, 'community', target).decide).toBe(false)
})
it('uses the kind quick action and requires real categories and nonblank reasons', () => {
  const user = principal()
  expect(VIOLATION_CATEGORIES).toHaveLength(24)
  const command = { reason: 'valid', decision: 'reject' }
  expect(validDecision(user, spec.actions, command, spec)).toBe(true)
  expect(validDecision(user, spec.actions, { ...command, reason: '  ' }, spec)).toBe(false)
  expect(
    validDecision(
      { ...user, is_super_admin: true },
      spec.actions,
      { ...command, reason: '' },
      spec,
    ),
  ).toBe(true)
  for (const decision of ['remove', 'hide']) {
    expect(
      validDecision(user, spec.actions, { ...command, decision, category: 'invalid' }, spec),
    ).toBe(false)
    expect(
      validDecision(user, spec.actions, { ...command, decision, category: 'spam' }, spec),
    ).toBe(true)
  }
  expect(needsCategory('approve', { ...spec, quick_approve: '' })).toBe(true)
  expect(needsCategory('reject', { ...spec, quick_approve: 'approve' })).toBe(true)
})

it('requires a category for hiding a Wiki page but not for dismissing a report or proposal', () => {
  const report = { ...spec, module: 'wiki', kind: 'wiki_report', quick_approve: '' }
  expect(needsCategory('reject', report)).toBe(false)
  expect(needsCategory('reject', { ...report, kind: 'wiki_submit' })).toBe(false)
  expect(needsCategory('hide', report)).toBe(true)
})

it('only exempts direct community actions from a violation category', () => {
  const form = { decision: 'hide', reason: 'audit' }
  expect(validDecision(principal(), ['hide'], form, undefined, 'community')).toBe(true)
  expect(validDecision(principal(), ['hide'], form, undefined, 'reviews')).toBe(false)
  expect(validDecision(principal(), ['hide'], form, spec, 'community')).toBe(false)
})

async function mount(triage = false, mime = 'application/pdf') {
  const unlink = vi.fn(),
    remove = vi.fn(),
    save = vi.fn()
  const file = {
    filename: 'test.pdf',
    mime_type: mime,
    size_bytes: 12,
    preview_url: '/api/v1/admin/resources/versions/' + id + '/files/' + id + '/preview',
  }
  const task = {
    id,
    target_id: id,
    revision: 1,
    school: 'east',
    campus: 'north',
    state: 'waiting',
    module: 'community',
    content_kind: spec.kind,
    preview: {
      body: 'sensitive',
      author_reveal_permission: 'community.author.read',
      author_reveal_path: '/api/v1/admin/community/posts/' + id + '/author-reveal',
      attachments: [file],
    },
  }
  let confirmed: Schema['Principal'] | undefined
  let denial = 0,
    details = 0
  const queries: string[] = []
  vi.stubGlobal('wx', {
    getFileSystemManager: () => ({ unlink }),
    removeStorageSync: remove,
    setStorageSync: save,
    reLaunch: vi.fn(),
    switchTab: vi.fn(),
    openDocument: vi.fn(() => page.onHide()),
    previewImage: vi.fn(() => page.onHide()),
    downloadFile(o: WechatMiniprogram.DownloadFileOption) {
      queueMicrotask(() =>
        o.success?.({
          tempFilePath: o.url.endsWith('/images/other') ? 'other' : 'temp',
          statusCode: 200,
        } as WechatMiniprogram.DownloadFileSuccessCallbackResult),
      )
      return { abort: vi.fn() }
    },
    request(o: WechatRequestOptions) {
      queries.push(o.url)
      const path = new URL(o.url).pathname
      const body = path.endsWith('/summary')
        ? { kinds: [spec], modules: ['community'] }
        : path.endsWith('/tasks')
          ? { items: [task, { ...task, id: 'second' }] }
          : path.endsWith('/author-reveal')
            ? { username: 'hidden' }
            : path.endsWith('/decisions')
              ? { code: 'conflict' }
              : { ...task, revision: ++details }
      const check = path.endsWith('/auth/session') && confirmed
      queueMicrotask(() =>
        o.success({
          statusCode: check ? 200 : denial || (path.endsWith('/decisions') ? 409 : 200),
          header: { 'Cache-Control': 'no-store', 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(JSON.stringify(check || body)).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })
  const { session, clearSession } = await import('../../runtime/session')
  const { screen } = await import('../../runtime/page')
  const { queue } = await import('./queue')
  const { http } = await import('../../runtime/http')
  session.principal = principal()
  session.school = 'east'
  session.capabilities = ['moderation']
  session.access = 'access'
  const state: Record<string, unknown> = {}
  const page = Object.assign(
    screen(triage ? 'triage' : 'quick', (v) => queue(v, !triage)),
    {
      query: {},
      busy: false,
      setData(data: Record<string, unknown>) {
        Object.assign(state, data)
      },
    },
  )
  page.onLoad({
    school: 'east',
    target_id: id,
    module: 'community',
    target: JSON.stringify({ ...scope, id, revision: 1, state: 'published', anonymous: true }),
  })
  page.onShow()
  await vi.waitFor(() => expect(JSON.stringify(state)).toContain('sensitive'))
  if (triage) await page.perform('skip')
  else
    expect(
      queries.some((url) => url.includes('target_id=' + id) && url.includes('state=waiting')),
    ).toBe(true)
  await page.perform('select', { value: 'reject' })
  Object.assign(state.form as object, { reason: 'audit' })
  await page.perform('reveal')
  expect(JSON.stringify(state)).toContain('hidden')
  await page.perform('preview', { index: '0' })
  return {
    page,
    state,
    session,
    http,
    clearSession,
    unlink,
    remove,
    save,
    deny: (status: number, user?: Schema['Principal']) => {
      denial = status
      confirmed = user
    },
    details: () => details,
  }
}
it.each([false, true])(
  'rechecks a business 403 with consent_required=%s',
  async (consent_required) => {
    const { page, state, session, http, unlink, remove, deny } = await mount()
    session.refresh = 'keep'
    http.cache.set('one', 'tag', 'data')
    deny(403, { ...principal(), display_name: 'checked', consent_required })
    await expect(http.api().GET('/api/v1/profile/me')).rejects.toMatchObject({ status: 403 })
    expect(http.cache.size).toBe(0)
    expect(state.model).toEqual({})
    expect(state.form).toEqual({})
    expect(unlink).toHaveBeenCalledOnce()
    expect(session.denialEpoch).toBe(1)
    await vi.waitFor(() => expect(session.principal?.display_name).toBe('checked'))
    expect(session.refresh).toBe('keep')
    expect(remove).not.toHaveBeenCalled()
    if (consent_required)
      expect(wx.reLaunch).toHaveBeenCalledWith({ url: expect.stringContaining('/pages/consent?') })
    else expect(wx.reLaunch).not.toHaveBeenCalled()
    page.onUnload()
  },
)
it('updates grants in both directions and leaves triage on revocation without signing out', async () => {
  const { page, state, session, http, remove, deny } = await mount(true)
  const { recheck } = await import('../../runtime/http')
  session.refresh = 'keep'
  for (const user of [
    { ...principal(), grants: [] },
    principal(),
    { ...principal(), is_super_admin: true },
  ]) {
    http.cache.set('one', 'tag', 'data')
    deny(0, user)
    await recheck()
    expect(session.principal).toEqual(user)
    expect(http.cache.size).toBe(0)
    expect(session.refresh).toBe('keep')
    expect(remove).not.toHaveBeenCalled()
    if (!user.grants.length) {
      expect(state.model).toEqual({})
      expect(wx.switchTab).toHaveBeenCalledWith({ url: '/pages/me' })
      page.onUnload()
    }
  }
})
it.each(['application/pdf', 'image/png'])('keeps the triage position across %s', async (mime) => {
  const { page, state, unlink, details } = await mount(true, mime)
  expect(mime === 'image/png' ? wx.previewImage : wx.openDocument).toHaveBeenCalledOnce()
  expect(unlink).not.toHaveBeenCalled()
  page.onShow()
  expect(unlink).toHaveBeenCalledWith({ filePath: 'temp' })
  expect(state.model).toMatchObject({ first: false, author: { username: 'hidden' } })
  expect(state.form).toMatchObject({ decision: 'reject', reason: 'audit' })
  expect(details()).toBe(2)
  page.onHide()
  expect(state.model).toEqual({})
  page.onUnload()
})
it('clears the viewer and moderation state when the app backgrounds', async () => {
  const app = vi.fn()
  vi.stubGlobal('App', app)
  const { page, state, unlink, session } = await mount(true)
  await import('../../app')
  const { PreviewFiles } = await import('../../runtime/files')
  await new PreviewFiles().open('/api/v1/community/posts/a/images/other', 'image/png', 1, {
    inline: true,
  })
  app.mock.calls[0][0].onHide()
  expect(unlink).toHaveBeenCalledWith({ filePath: 'temp' })
  expect(unlink).toHaveBeenCalledWith({ filePath: 'other' })
  expect(state.model).toEqual({})
  expect(state.form).toEqual({})
  expect(session.principal).toBeDefined()
  page.onUnload()
})
it.each(['hide', 'unload', 'switch', '401', '403'])(
  'drops author, form, files and late data on %s',
  async (event) => {
    const { page, state, session, http, clearSession, unlink, remove, save, deny } = await mount()
    if (event === 'hide') {
      page.onShow()
      page.onHide()
    } else if (event === 'unload') page.onUnload()
    else {
      http.cache.set('one', 'tag', 'data')
      if (event === 'switch') clearSession()
      else {
        deny(Number(event))
        await expect(http.api().GET('/api/v1/auth/session')).rejects.toBeDefined()
        expect(session.denialEpoch).toBe(1)
      }
      expect(http.cache.size).toBe(0)
      expect(remove).toHaveBeenCalledWith('refresh')
      expect(session.principal).toBeUndefined()
    }
    expect(state.model).toEqual({})
    expect(state.form).toEqual({})
    expect(unlink).toHaveBeenCalledWith({ filePath: 'temp' })
    expect(save).not.toHaveBeenCalled()
    page.onUnload()
  },
)
it('recovers a 409 with a fresh revision and discards the reveal', async () => {
  const { page, state, details, unlink } = await mount()
  await page.perform('submit')
  expect(details()).toBe(2)
  expect(unlink).toHaveBeenCalledOnce()
  expect(state.form).toMatchObject({ decision: '', category: '', reason: '' })
  expect(state.model).toMatchObject({ author: null })
  page.onUnload()
})

it('uses the Wiki task preview and retries the admin filter after a transient failure', async () => {
  const labelPath = '/api/v1/admin/schools/east/wiki/moderation/sections'
  const section = { id, names: { 'zh-CN': 'Guide' }, slug: 'guide' }
  const grant = { ...scope, module: 'wiki', group_id: 'wiki.' + id, permission: 'moderation.decide' }
  const kind = { ...spec, module: 'wiki', kind: 'wiki_report', quick_approve: '' }
  const imagePath = '/api/v1/admin/schools/east/wiki/tasks/' + id + '/images/' + id
  const file = { filename: 'test.png', mime_type: 'image/png', size_bytes: 5, preview_url: imagePath }
  const task = { ...grant, id, state: 'waiting', content_kind: kind.kind, preview: { section, attachments: [file] } }
  const paths: string[] = []
  const drawImage = vi.fn(), downloadFile = vi.fn()
  const canvas = {
    width: 0, height: 0, getContext: () => ({ drawImage }),
    createImage: () => ({
      width: 2400, height: 1200, onload: () => {},
      set src(data: string) { if (data) queueMicrotask(() => this.onload()) },
    }),
  }
  const query = {
    select: () => query, fields: () => query,
    exec: (done: (data: unknown[]) => void) => done([{ node: canvas, width: 360 }]),
  }
  let purpose = 'explicit_export'
  vi.stubGlobal('wx', {
    downloadFile, createSelectorQuery: () => query, arrayBufferToBase64: () => 'AAAAAAA=',
    request(o: WechatRequestOptions) {
      const path = new URL(o.url).pathname
      paths.push(path)
      const body = path.endsWith('/summary')
        ? { kinds: [kind], modules: ['wiki'], waiting: 1 }
        : path === labelPath
          ? { items: [section] }
          : path.endsWith('/tasks') ? { items: [task] } : task
      queueMicrotask(() => {
        if (path === imagePath) {
          expect(new Headers(o.header).get('Cache-Control')).toBe('no-store')
          return o.success({
            statusCode: 200, data: new ArrayBuffer(5),
            header: { 'Content-Type': 'image/png', 'Cache-Control': 'no-store', 'X-StuHelper-Delivery-Purpose': purpose },
          })
        }
        if (path === labelPath && paths.filter((p) => p === labelPath).length === 1)
          return o.fail({ errMsg: 'request:fail timeout' })
        o.success({
          statusCode: 200,
          header: { 'Cache-Control': 'no-store', 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(JSON.stringify(body)).buffer,
        })
      })
      return { abort: vi.fn() }
    },
  })
  const { session, clearViews } = await import('../../runtime/session')
  const { screen } = await import('../../runtime/page')
  const { queue } = await import('./queue')
  session.principal = { ...principal(), grants: [grant] }
  session.school = 'east'
  session.capabilities = ['moderation']
  session.access = 'access'
  const state: Record<string, unknown> = {}
  const page = Object.assign(screen('triage', (v) => queue(v)), {
    query: {}, busy: false,
    setData(data: Record<string, unknown>) { Object.assign(state, data) },
  })
  page.onLoad({ school: 'east' })
  page.onShow()
  await vi.waitFor(() => expect(state.model).toMatchObject({ details: { scope: 'east · north · Guide' } }))
  expect(paths.filter((path) => path.endsWith('/sections'))).toEqual([labelPath])
  await page.perform('tasks')
  expect(state.model).toMatchObject({ boards: [{ value: '' }, { value: grant.group_id, label: 'Guide' }] })
  await page.perform('tasks')
  expect(paths.filter((path) => path.endsWith('/sections'))).toEqual([labelPath, labelPath])
  await page.perform('preview', { index: '0' })
  expect(drawImage).not.toHaveBeenCalled()
  purpose = 'memory_only'
  await page.perform('preview', { index: '0' })
  expect(drawImage).toHaveBeenCalledOnce()
  expect(downloadFile).not.toHaveBeenCalled()
  expect(state.model).toMatchObject({ previewHeight: 180 })
  expect(JSON.stringify(state)).not.toContain('base64')
  expect(paths.every((p) => p.startsWith('/api/v1/admin/'))).toBe(true)
  await page.perform('tasks')
  expect(canvas.width).toBe(0)
  await page.perform('preview', { index: '0' })
  expect(drawImage).toHaveBeenCalledTimes(2)
  clearViews('forbidden')
  expect(canvas.width).toBe(0)
  expect(state.model).toEqual({})
  page.onUnload()
})

it('keeps a board-only triage grant but rejects a bare group id and other boards', async () => {
  const { session, access } = await import('../../runtime/session')
  const { allowed } = await import('../../runtime/routes')
  const user = principal()
  user.grants = [{ ...scope, module: 'wiki', group_id: 'wiki.' + id, permission: 'moderation.decide' }]
  const target = { school: scope.school, campus: scope.campus, id: 'page', section_id: id, state: 'published', revision: 1 }
  const previous = session.principal
  const capabilities = session.capabilities
  try {
    session.principal = user
    session.capabilities = ['moderation', 'wiki']
    expect(allowed('triage', 'east')).toBe(true)
    expect(allowed('triage', 'west')).toBe(false)
    expect(access(user, 'wiki', target).decide).toBe(true)
    expect(access(user, 'wiki', { ...target, section_id: id.slice(0, -1) + '5' }).decide).toBe(false)
    user.grants[0].group_id = id
    expect(allowed('triage', 'east')).toBe(false)
  } finally {
    session.capabilities = capabilities
    session.principal = previous
  }
})

it('initializes attribution with only author.read and no task list or decision actions', async () => {
  const request = vi.fn()
  vi.stubGlobal('wx', { request })
  const { session } = await import('../../runtime/session')
  const { screen } = await import('../../runtime/page')
  const { queue } = await import('./queue')
  const user = principal()
  user.grants = user.grants.filter((g) => g.permission === 'community.author.read')
  session.principal = user
  session.school = 'east'
  session.capabilities = ['moderation']
  const state: Record<string, unknown> = {}
  const page = Object.assign(
    screen('quick', (v) => queue(v, true)),
    {
      query: {},
      busy: false,
      setData(patch: Record<string, unknown>) {
        Object.assign(state, patch)
      },
    },
  )
  page.onLoad({
    school: 'east',
    target_id: id,
    module: 'community',
    target: JSON.stringify({ ...scope, id, revision: 1, state: 'published', anonymous: true }),
  })
  page.onShow()
  await vi.waitFor(() =>
    expect(state.model).toMatchObject({ reveal: true, actions: [], direct: false, decide: false }),
  )
  expect(request).not.toHaveBeenCalled()
  page.onUnload()
})
