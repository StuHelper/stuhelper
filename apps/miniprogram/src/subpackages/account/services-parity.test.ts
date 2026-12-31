import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { Binding, screen } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
import { notificationTarget } from './targets'
import { context, validDecision } from '../moderation/rules'

const id = '00000000-0000-4000-8000-000000000001'
const other = '00000000-0000-4000-8000-000000000002'
const member: Schema['Principal'] = {
  id,
  display_name: 'Member',
  username: 'member',
  permissions: [],
  grants: [],
  is_super_admin: false,
  consent_required: false,
  closure_effective_at: null,
}
const wiki = {
  category: 'suggestion',
  wikiSchool: 'west',
  wikiCode: '1023456789',
  wikiVersion: '42',
}
const summary = { count: 4, by_box: { interaction: 4, system: 0, verification: 0, review: 0 } }
const pref = { revision: 7, like_enabled: true, reply_enabled: false }
const ticket = {
  id,
  subject: 'Subject',
  category: 'bug',
  ticket_no: 'T-1',
  state: 'processing',
  updated_at: '2026-12-01T01:00:00Z',
  messages: [],
}
const favorite = {
  id,
  target_id: other,
  target_kind: 'course',
  target_code: '1023456789',
  title_snapshot: 'Intro',
  folder_id: 'a',
  school_slug: 'west',
  available: true,
}
const folders = [
  { id: 'a', name: '', is_default: true, revision: 2 },
  { id: 'b', name: 'Tasks', is_default: false, revision: 4 },
]
const flush = () => new Promise<void>((done) => setTimeout(done, 0))
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})
function respond(r: WechatRequestOptions, body: unknown, statusCode = 200) {
  r.success({
    statusCode,
    header: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
    data: new TextEncoder().encode(JSON.stringify(body)).buffer,
  })
}
function body(r: WechatRequestOptions) {
  return JSON.parse(new TextDecoder().decode(r.data))
}
const routes = {
  favorites: () => import('./favorites'),
  feedback: () => import('./feedback'),
  notifications: () => import('./notifications'),
  quick: () => import('../moderation/quick'),
}
async function mount(
  name: keyof typeof routes,
  query: Record<string, string> = {},
  user: Schema['Principal'] | null = member,
  caps = [name === 'quick' ? 'moderation' : name],
) {
  const register = vi.fn<(options: ReturnType<typeof screen> & Binding) => void>()
  const requests: WechatRequestOptions[] = []
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  vi.stubGlobal('wx', {
    request(r: WechatRequestOptions) {
      requests.push(r)
      return { abort: vi.fn() }
    },
    chooseMessageFile: vi.fn(async () => ({
      tempFiles: [{ name: 'demo.txt', path: 'local', size: 6 }],
    })),
    navigateTo: vi.fn(),
    navigateBack: vi.fn(),
    switchTab: vi.fn(),
    reLaunch: vi.fn(),
    showToast: vi.fn(),
    pageScrollTo: vi.fn(),
    removeStorageSync: vi.fn(),
    setStorageSync: vi.fn(),
  })
  await routes[name]()
  const { session } = await import('../../runtime/session')
  const { t } = await import('../../runtime/i18n')
  session.principal = user ?? undefined
  session.school = 'east'
  session.capabilities = caps
  const definition = register.mock.calls[0][0]
  const state: Record<string, unknown> = { ...definition.data }
  const page = Object.assign(definition, {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, done?: () => void) {
      Object.assign(state, patch)
      done?.()
    },
  })
  page.onLoad(query)
  page.onShow()
  const reads = (path: string) => requests.filter((r) => new URL(r.url).pathname.endsWith(path))
  const next = async (path: string, index = 0) => {
    await vi.waitFor(() => expect(reads(path).length, path).toBeGreaterThan(index), {
      interval: 4,
      timeout: 500,
    })
    return reads(path)[index]
  }
  await flush()
  return { page, next, reads, state, requests, t, session }
}

it.each(['feedback', 'notifications', 'favorites'] as const)(
  'does not start %s for guests or missing capabilities',
  async (name) => {
    const guest = await mount(name, {}, null)
    expect(guest.requests).toHaveLength(0)
    guest.page.onUnload()
    vi.resetModules()
    const disabled = await mount(name, {}, member, [])
    expect(disabled.requests).toHaveLength(0)
    disabled.page.onUnload()
  },
)

it('loads all folders, applies the same filters to pagination and refreshes only the clicked item', async () => {
  const { page, next, state, reads } = await mount('favorites', {}, member, [
    'favorites',
    'catalog',
  ])
  respond(await next('/folders'), { items: folders })
  const initial = await next('/favorites/items')
  expect(new URL(initial.url).searchParams.has('folder_id')).toBe(false)
  respond(initial, { items: [favorite] })
  await flush()
  page.context!.fill({ kind: 'course', sort: 'name', q: ' Intro ' })
  const filtered = page.perform('list')
  const list = await next('/favorites/items', 1)
  expect(Object.fromEntries(new URL(list.url).searchParams)).toMatchObject({
    kind: 'course',
    q: 'Intro',
    sort: 'name',
  })
  respond(list, { items: [favorite], next_cursor: 'more' })
  await filtered
  page.context!.fill({ q: 'unapplied' })
  const more = page.perform('more')
  const later = await next('/favorites/items', 2)
  expect(Object.fromEntries(new URL(later.url).searchParams)).toMatchObject({
    q: 'Intro',
    cursor: 'more',
  })
  respond(later, { items: [{ ...favorite, id: other }] })
  await more
  expect(state.model).toMatchObject({ items: [{ id }, { id: other }] })
  const refresh = page.perform('refresh', { id })
  await page.perform('refresh', { id })
  respond(await next('/' + id + '/refresh'), favorite)
  respond(await next('/favorites/items', 3), { items: [favorite] })
  await refresh
  await page.perform('refresh', { id: other })
  expect(reads('/refresh')).toHaveLength(1)
  page.onUnload()
})

it('moves live targets by target identity, unavailable targets by item identity and clears selection', async () => {
  const { page, next, state, reads } = await mount('favorites')
  respond(await next('/folders'), { items: folders })
  respond(await next('/favorites/items'), { items: [favorite] })
  await flush()
  await page.perform('pick', { id })
  page.context!.fill({ destination: 'b' })
  const move = page.perform('move')
  const set = await next('/targets/set')
  expect(body(set)).toEqual({ target_kind: 'course', target_id: other, folder_id: 'b' })
  respond(set, favorite)
  respond(await next('/favorites/items', 1), {
    items: [{ ...favorite, available: false, target_kind: 'wiki', title_snapshot: 'Hidden' }],
  })
  await move
  expect(JSON.stringify(state.model)).not.toContain('Hidden')
  await page.perform('pick', { id })
  page.context!.fill({ destination: 'b' })
  const relocate = page.perform('move')
  const batch = await next('/batch-move')
  expect(body(batch)).toEqual({ item_ids: [id], folder_id: 'b' })
  respond(batch, { affected: 1 })
  respond(await next('/favorites/items', 2), { items: [] })
  await relocate
  await page.perform('discard')
  expect(reads('/batch-remove')).toHaveLength(0)
  page.onUnload()
})

it('isolates preference failures, reloads conflicting revisions and keeps box filters on writes', async () => {
  const { page, state, next } = await mount('notifications', {
    section: 'preferences',
    box: 'review',
    unread_only: 'true',
  })
  respond(await next('/preferences'), { code: 'internal' }, 500)
  respond(await next('/unread-count'), summary)
  const rows = await next('/notifications')
  expect(Object.fromEntries(new URL(rows.url).searchParams)).toMatchObject({
    box: 'review',
    unread_only: 'true',
  })
  respond(rows, { items: [] })
  await flush()
  expect(state).toMatchObject({ ready: true, model: { preferences: true, preferencesError: true } })
  const retry = page.perform('loadPreferences')
  respond(await next('/preferences', 1), pref)
  await retry
  page.context!.fill({}, { like_enabled: false })
  const saving = page.perform('save')
  const put = await next('/preferences', 2)
  expect(body(put)).toEqual({ expected_revision: 7, like_enabled: false, reply_enabled: false })
  respond(put, { code: 'conflict' }, 409)
  respond(await next('/preferences', 3), { ...pref, revision: 8 })
  await saving
  expect(state.model).toMatchObject({ conflict: true, box: 'review' })
  expect(state.flags).toMatchObject({ like_enabled: true, unread: true })
  page.onUnload()
})

it('does not navigate to an invalid projection, or borrow a disabled target after the read receipt', async () => {
  const target = {
    target_kind: 'community_comment',
    target_code: '1023456789',
    target_id: id,
    target_status: 'accessible' as const,
    params: { school: 'west' },
  }
  expect(notificationTarget(target)?.params).toMatchObject({ school: 'west', section: 'comments' })
  expect(notificationTarget({ ...target, target_code: '../unsafe' })).toBeUndefined()
  expect(notificationTarget({ ...target, params: { school: '../unsafe' } })).toBeUndefined()
  expect(
    notificationTarget({ ...target, target_kind: 'teacher_homepage', target_status: 'owner_only' }),
  ).toBeUndefined()
  const { page, next, session } = await mount('notifications', {}, member, [
    'notifications',
    'community',
  ])
  respond(await next('/preferences'), pref)
  respond(await next('/unread-count'), summary)
  respond(await next('/notifications'), { items: [{ ...target, id }] })
  await flush()
  const open = page.perform('open', { id })
  session.capabilities = ['notifications']
  respond(await next('/read'), summary)
  respond(await next('/unread-count', 1), summary)
  respond(await next('/notifications', 1), { items: [] })
  await open
  expect(wx.navigateTo).not.toHaveBeenCalled()
  page.onUnload()
})

it('prefills a validated correction and sends only unique selected attachment IDs once', async () => {
  const { page, state, next, reads, t } = await mount('feedback', { ...wiki, school: 'west' })
  expect(state.model).toMatchObject({ creating: true })
  expect(state.form).toMatchObject({
    category: 'suggestion',
    subject: t('wiki.feedbackSubject', { code: wiki.wikiCode }),
    body: t('wiki.feedbackBody', { school: 'west', code: wiki.wikiCode, version: '42' }),
  })
  for (let i = 0; i < 2; i++) {
    const upload = page.perform('attach')
    respond(await next('/media/uploads', i), { asset_id: other })
    await upload
  }
  expect(state.model).toMatchObject({ attachments: [{ id: other, name: 'demo.txt' }] })
  await page.perform('remove', { index: '-1' })
  const send = page.perform('send')
  await page.perform('send')
  const post = await next('/tickets')
  expect(body(post)).toMatchObject({ category: 'suggestion', media_asset_ids: [other] })
  respond(post, ticket)
  await send
  expect(reads('/tickets')).toHaveLength(1)
  expect(state.model).toMatchObject({ ticket, attachments: [], canReply: true })
  expect(state.form).toMatchObject({ body: '', subject: '' })
  expect(JSON.stringify(state.model)).not.toContain('demo.txt')
  page.onUnload()
})

it('rejects invalid feedback fields and clears a late upload after unload', async () => {
  const { page, next, requests, state } = await mount('feedback', { ...wiki, school: 'east' })
  respond(await next('/tickets'), { items: [] })
  await flush()
  expect(state.model).not.toMatchObject({ creating: true })
  await page.perform('create')
  page.context!.fill({ subject: 'x'.repeat(201), body: 'details' })
  await page.perform('send')
  expect(requests).toHaveLength(1)
  const pending = page.perform('attach')
  const request = await next('/media/uploads')
  page.onUnload()
  respond(request, { asset_id: other })
  await pending
  expect(state).toMatchObject({ form: {}, model: {} })
})

it('binds quick Wiki moderation to the board and selected task revision before a decision', async () => {
  const board = 'wiki.' + other
  const target = {
    school: 'west',
    campus: 'north',
    id,
    section_id: other,
    revision: 4,
    state: 'published',
  }
  const query = { school: 'west', module: 'wiki', target_id: id, target: JSON.stringify(target) }
  expect(context(query)).toMatchObject({ module: 'wiki', target })
  expect(
    context({ ...query, target: JSON.stringify({ ...target, section_id: 'oops' }) }),
  ).toBeUndefined()
  const user = {
    ...member,
    grants: [
      {
        permission: 'moderation.decide',
        school: 'west',
        campus: 'north',
        module: 'wiki',
        group_id: board,
      },
    ],
  }
  expect(validDecision(user, ['approve'], { decision: 'approve', reason: 'x'.repeat(501) })).toBe(
    false,
  )
  const { page, next, state } = await mount('quick', query, user)
  const task = {
    id: other,
    module: 'wiki',
    content_kind: 'wiki_submit',
    ticket_no: 'T1',
    school: 'west',
    campus: 'north',
    group_id: board,
    state: 'waiting',
    target_id: id,
    revision: 9,
    category: '',
  }
  const spec = {
    kind: task.content_kind,
    module: 'wiki',
    actions: ['approve'],
    quick_approve: 'approve',
  }
  const scope = { school: 'west', campus: 'north', module: 'wiki', group_id: board }
  const stats = await next('/summary')
  expect(Object.fromEntries(new URL(stats.url).searchParams)).toMatchObject(scope)
  respond(stats, { kinds: [spec], modules: ['wiki'] })
  const tasks = await next('/tasks')
  expect(Object.fromEntries(new URL(tasks.url).searchParams)).toMatchObject({
    ...scope,
    target_id: id,
  })
  respond(tasks, { items: [task] })
  respond(await next('/tasks/' + other), { ...task, revision: 10, preview: { body: 'stale task' } })
  await flush()
  expect(JSON.stringify(state.model)).not.toContain('stale task')
  expect(state.model).toMatchObject({ actions: [] })
  page.onUnload()
})

it('retries the same ticket submission with the same idempotency key and resets it after an edit', async () => {
  const { page, next } = await mount('feedback')
  respond(await next('/tickets'), { items: [] })
  await flush()
  await page.perform('create')
  page.context!.fill({ subject: 'Subject', body: 'Body' })
  const send = async (index: number) => {
    const action = page.perform('send')
    const post = await next('/tickets', index)
    respond(post, { code: 'internal' }, 500)
    await action
    const key = new Headers(post.header).get('idempotency-key')
    expect(key).toBeTruthy()
    return key
  }
  const initial = await send(1)
  expect(await send(2)).toBe(initial)
  page.context!.fill({ body: 'Changed' })
  expect(await send(3)).not.toBe(initial)
  page.onUnload()
})

it('prevents ticket ownership and school-specific grants from enabling the global attachment reader', async () => {
  const grant = {
    permission: 'feedback.read',
    school: 'east',
    campus: '*',
    module: '*',
    group_id: '*',
  }
  const { page, next, requests, state } = await mount(
    'feedback',
    { id },
    { ...member, grants: [grant] },
  )
  const message = {
    id,
    direction: 'inbound',
    created_at: ticket.updated_at,
    body: 'body',
    attachments: [{ id: other, filename: 'receipt.pdf', size_bytes: 1536, status: 'stored' }],
  }
  respond(await next('/tickets/' + id), { ...ticket, messages: [message] })
  await flush()
  expect(state.model).toMatchObject({
    canDownload: false, canReply: true,
    ticket: { messages: [{ attachments: [{ size: '1.5 KB' }] }] },
  })
  await page.perform('download', { attachment: other })
  expect(requests).toHaveLength(1)
  const upload = page.perform('attach')
  respond(await next('/media/uploads'), { asset_id: other })
  await upload
  page.context!.fill({ body: 'reply' })
  const send = page.perform('send')
  const request = await next('/messages')
  expect(body(request)).toEqual({ body: 'reply', media_asset_ids: [other] })
  respond(request, { code: 'conflict' }, 409)
  respond(await next('/tickets/' + id, 1), { ...ticket, state: 'resolved' })
  await send
  expect(state.model).toMatchObject({ canReply: false, unsent: true })
  expect(page.context?.form.body).toBe('reply')
  await page.perform('send')
  expect(requests).toHaveLength(4)
  expect(state.model).toMatchObject({ attachments: [{ id: other, name: 'demo.txt' }] })
  await page.perform('newTicket')
  expect(state.model).toMatchObject({ attachments: [{ id: other, name: 'demo.txt' }] })
  expect(page.context?.form).toMatchObject({ body: 'reply', subject: ticket.subject })
  page.onUnload()
})

it('validates the 100-item limit and excludes rows from a prior filter before batch changes', async () => {
  const { page, next, reads, state } = await mount('favorites')
  respond(await next('/folders'), { items: folders })
  const rows = Array.from({ length: 101 }, (_, i) => ({ ...favorite, id: 'item-' + i }))
  respond(await next('/favorites/items'), { items: rows })
  await flush()
  page.context!.fill({}, Object.fromEntries(rows.map((row) => [row.id, true])))
  await page.perform('check', { field: rows[100].id })
  expect(state.model).toMatchObject({ selected: 100 })
  expect(page.context!.flags[rows[100].id]).toBe(false)
  const action = page.perform('filter', { field: 'kind', value: 'wiki' })
  respond(await next('/favorites/items', 1), { items: [] })
  await action
  await page.perform('discard')
  expect(reads('/batch-remove')).toHaveLength(0)
  page.onUnload()
})

it('rejects a forged quick scope before querying any queue, even with an unrelated grant', async () => {
  const grants = [
    { permission: 'moderation.decide', school: 'east', campus: '*', module: '*', group_id: '*' },
  ]
  const { requests, page } = await mount(
    'quick',
    {
      module: 'wiki',
      target_id: id,
      school: 'east',
      target: JSON.stringify({
        id,
        school: 'west',
        state: 'published',
        section_id: other,
        revision: 1,
      }),
    },
    { ...member, grants },
  )
  expect(requests).toHaveLength(0)
  page.onUnload()
})

it('reconciles new unread notifications only while the inbox is visible', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  try {
    const { page, next, reads } = await mount('notifications')
    respond(await next('/preferences'), pref)
    respond(await next('/unread-count'), summary)
    respond(await next('/notifications'), { items: [] })
    await flush()
    await vi.advanceTimersByTimeAsync(60_000)
    respond(await next('/unread-count', 1), {
      count: 5,
      by_box: { ...summary.by_box, system: 1 },
      latest_updated_at: ticket.updated_at,
    })
    respond(await next('/notifications', 1), { items: [] })
    await flush()
    page.onHide()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(reads('/unread-count')).toHaveLength(2)
    page.onUnload()
  } finally {
    vi.useRealTimers()
  }
})

it('allows an audited Wiki proposal decision only for the selected board and drops the diff on success', async () => {
  const board = 'wiki.' + other
  const scope = { school: 'west', campus: 'north', module: 'wiki', group_id: board }
  const user = { ...member, grants: [{ permission: 'moderation.decide', ...scope }] }
  const { page, next, state, reads, session } = await mount(
    'quick',
    {
      module: 'wiki',
      school: 'west',
      target_id: id,
      target: JSON.stringify({
        school: 'west',
        campus: 'north',
        id,
        section_id: other,
        state: 'published',
        revision: 3,
      }),
    },
    user,
  )
  const item = {
    ...scope,
    id: other,
    content_kind: 'wiki_submit',
    ticket_no: 'T2',
    state: 'waiting',
    target_id: id,
    revision: 2,
    category: '',
  }
  respond(await next('/summary'), {
    kinds: [
      {
        module: 'wiki',
        kind: 'wiki_submit',
        actions: ['approve', 'reject'],
        quick_approve: 'approve',
      },
    ],
    modules: ['wiki'],
  })
  respond(await next('/tasks'), { items: [item] })
  respond(await next('/tasks/' + other), {
    ...item,
    preview: {
      title: 'Wiki title',
      original_body: 'Old article',
      proposed_body: 'New article',
    },
  })
  await flush()
  expect(state.model).toMatchObject({ direct: false, diff: [{ kind: 'change' }] })
  expect(JSON.stringify(state.model)).toContain('Old')
  expect(JSON.stringify(state.model)).toContain('New')
  await page.perform('select', { value: 'approve' })
  await page.perform('submit')
  expect(reads('/decisions')).toHaveLength(0)
  session.principal = { ...user }
  page.context!.fill({ reason: 'verified' })
  const approve = page.perform('submit')
  const post = await next('/decisions')
  expect(body(post)).toEqual({ action: 'approve', reason: 'verified', expected_revision: 2 })
  respond(post, { id: other })
  await approve
  expect(wx.navigateBack).toHaveBeenCalledOnce()
  expect(state.model).toMatchObject({ task: null, diff: [], author: null })
  page.onUnload()
})

it('opens the exact saved item without silently changing its folder and can return to all items', async () => {
  const { page, next, requests } = await mount('favorites', { kind: 'course', target_id: other })
  respond(await next('/folders'), { items: folders })
  const filtered = await next('/favorites/items')
  expect(Object.fromEntries(new URL(filtered.url).searchParams)).toMatchObject({
    kind: 'course',
    target_ids: other,
  })
  respond(filtered, { items: [{ ...favorite, folder_id: 'b' }] })
  await flush()
  const all = page.perform('filter', { field: 'kind', value: '' })
  const list = await next('/favorites/items', 1)
  expect(new URL(list.url).searchParams.has('target_ids')).toBe(false)
  respond(list, { items: [favorite] })
  await all
  expect(requests.every((request) => request.method === 'GET')).toBe(true)
  page.onUnload()
})

it.each(['private', 'memory_only', 'explicit_export'])('enforces no-store and export purpose before sharing feedback bytes (%s)', async (policy) => {
  const { page, next } = await mount('feedback', { id }, { ...member, is_super_admin: true })
  const share = vi.spyOn(page.context!.files, 'share').mockResolvedValue(true)
  const message = { id, created_at: ticket.updated_at, attachments: [{ id: other, filename: 'report.pdf', status: 'stored' }] }
  respond(await next('/tickets/' + id), { ...ticket, messages: [message] })
  await flush()
  const run = page.perform('download', { attachment: other })
  const request = await next('/attachments/' + other)
  expect(request.header['cache-control']).toBe('no-store')
  request.success({
    statusCode: 200, data: new Uint8Array([255, 0, 30]).buffer,
    header: {
      'Content-Type': 'application/pdf', 'Cache-Control': policy === 'private' ? 'private' : 'no-store',
      'X-StuHelper-Delivery-Purpose': policy === 'memory_only' ? policy : 'explicit_export',
    },
  })
  await run
  if (policy === 'explicit_export') expect(share).toHaveBeenCalledWith('report.pdf', expect.any(ArrayBuffer))
  else expect(share).not.toHaveBeenCalled()
  page.onUnload()
})

it('keeps the terminal 403 when loading notification preferences revokes the view', async () => {
  const { page, state, next, t } = await mount('notifications')
  respond(await next('/preferences'), pref)
  respond(await next('/unread-count'), summary)
  respond(await next('/notifications'), { items: [] })
  await flush()
  const result = page.handlers!.loadPreferences({})
  const refused = expect(result).rejects.toMatchObject({ status: 403 })
  respond(await next('/preferences', 1), { code: 'forbidden' }, 403)
  await refused
  expect(state.error).toBe(t('error.forbidden'))
  expect(page.context).toBeUndefined()
  respond(await next('/auth/session'), member)
  page.onUnload()
})

it('refuses a favorites export with an explicit purpose but no no-store header', async () => {
  const { page, next, state } = await mount('favorites')
  respond(await next('/folders'), { items: folders })
  respond(await next('/favorites/items'), { items: [favorite] })
  await flush()
  const share = vi.spyOn(page.context!.files, 'share').mockResolvedValue(true)
  const result = page.perform('exportAll', { mode: 'file' })
  const r = await next('/favorites/export')
  r.success({
    statusCode: 200, header: { 'Content-Type': 'application/json', 'Cache-Control': 'private' },
    data: new TextEncoder().encode(JSON.stringify({ delivery_purpose: 'explicit_export', folders: [], items: [] })).buffer,
  })
  await result
  expect(state.error).toBeTruthy()
  expect(share).not.toHaveBeenCalled()
  page.onUnload()
})

it('E07-071 opens triage for task-only quick links without granting direct moderation', async () => {
  const { page, state, next } = await mount('quick', { target_id: id, school: 'east' },
    { ...member, is_super_admin: true })
  respond(await next('/summary'), { kinds: [], modules: ['community'] })
  respond(await next('/tasks'), { items: [] })
  await flush()
  expect(state.model).toMatchObject({ decide: true, direct: false })
  await page.perform('triage')
  expect(wx.navigateTo).toHaveBeenCalledWith({ url: expect.stringContaining('/triage?') })
  page.onUnload()
})

it('E07-036 keeps the loaded inbox depth after a read receipt', async () => {
  const { page, next, reads, state } = await mount('notifications')
  const row = { id, box: 'system', title_key: 'title', updated_at: ticket.updated_at }
  const first = { items: [row], next_cursor: 'next' }
  const second = { items: [{ ...row, id: other }] }
  respond(await next('/preferences'), pref)
  respond(await next('/unread-count'), summary)
  respond(await next('/notifications'), first)
  await flush()
  const more = page.perform('more')
  respond(await next('/notifications', 1), second)
  await more
  const read = page.perform('read', { id })
  respond(await next('/read'), {}, 204)
  respond(await next('/unread-count', 1), summary)
  await read
  expect(reads('/notifications')).toHaveLength(2)
  expect(state.model).toMatchObject({ items: [{ id, read_at: expect.any(String) }, { id: other }] })
  page.onUnload()
})
it('E07-037 reconciles both boxes if the second read-all fails', async () => {
  const { page, next, state } = await mount('notifications', { box: 'checks' })
  respond(await next('/preferences'), pref)
  respond(await next('/unread-count'), summary)
  respond(await next('/notifications'), { items: [] })
  respond(await next('/notifications', 1), { items: [] })
  await flush()
  const receipt = page.perform('all')
  respond(await next('/read-all'), {}, 204)
  respond(await next('/read-all', 1), { code: 'internal' }, 500)
  respond(await next('/unread-count', 1), { ...summary, by_box: { ...summary.by_box, verification: 1 } })
  respond(await next('/notifications', 2), { items: [] })
  respond(await next('/notifications', 3), { items: [{ id, box: 'verification', updated_at: ticket.updated_at }] })
  await receipt
  expect(state.error).toBeTruthy()
  expect(state.model).toMatchObject({ items: [{ id }], byBox: { checks: 1 } })
  page.onUnload()
})
it('E07-038 retries a failed poll even when the new count stays unchanged', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  const { page, next, state } = await mount('notifications')
  respond(await next('/preferences'), pref)
  respond(await next('/unread-count'), summary)
  respond(await next('/notifications'), { items: [] })
  await flush()
  const changed = { count: 5, by_box: { ...summary.by_box, system: 1 } }
  for (const round of [1, 2]) {
    await vi.advanceTimersByTimeAsync(60000)
    respond(await next('/unread-count', round), changed)
    respond(await next('/notifications', round), { items: [] }, round === 1 ? 500 : 200)
    await flush()
    expect(state.model).toMatchObject({ refreshFailed: round === 1 })
  }
  page.onUnload()
})
