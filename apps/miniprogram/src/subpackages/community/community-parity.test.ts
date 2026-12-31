import { canvasBridge, png, previewResponse } from '../../../test/preview'
import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { Binding, screen } from '../../runtime/page'

const views = {
  groups: () => import('./groups'),
  group: () => import('./group'),
  feed: () => import('../../pages/feed'),
  post: () => import('./post'),
  publish: () => import('./publish'),
}
const code = '1234567890'
const user = {
  id: 'one',
  username: 'test',
  display_name: 'Student',
  grants: [],
  permissions: [],
  consent_required: false,
  is_super_admin: false,
  closure_effective_at: null,
}
const group = {
  id: 'g',
  school: 'west',
  short_code: code,
  kind: 'study',
  tags: ['Math'],
  my_role: 'owner',
  mine: true,
  revision: 5,
  state: 'published',
  name: 'Study',
  description: 'Class',
  member_limit: 100,
  member_count: 2,
  join_mode: 'approval',
  visibility: 'school',
}
const post = {
  id: 'p',
  school: 'west',
  short_code: code,
  channel: 'market',
  zone: 'square',
  tags: ['Blue'],
  images: [],
  title: 'Book',
  body: 'Contents',
  mine: true,
  state: 'published',
  revision: 4,
}
const meta = {
  posts_enabled: true,
  allow_anonymous: false,
  moderation_mode: 'pending',
  extension_channels: [],
}
const receipt = { id: 'p', short_code: code, state: 'pending', revision: 6 }
type Request = { path: string; query: URLSearchParams; method: string; body: unknown; key?: string }
type Result = [number, unknown]
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

async function mount(
  name: keyof typeof views,
  respond: (request: Request) => Result | Promise<Result>,
  query: Record<string, string> = { school: 'west', code },
  access: 'member' | 'guest' | 'disabled' = 'member',
) {
  const register = vi.fn<(page: ReturnType<typeof screen> & Binding) => void>()
  const requests: Request[] = []
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  const preview = canvasBridge()
  vi.stubGlobal('wx', {
    ...preview.bridge,
    redirectTo: vi.fn(),
    showToast: vi.fn(),
    navigateBack: vi.fn(),
    navigateTo: vi.fn(),
    switchTab: vi.fn(),
    reLaunch: vi.fn(),
    removeStorageSync: vi.fn(),
    pageScrollTo: vi.fn(),
    nextTick: (fn: () => void) => queueMicrotask(fn),
    enableAlertBeforeUnload: vi.fn(),
    disableAlertBeforeUnload: vi.fn(),
    request(o: WechatRequestOptions) {
      const url = new URL(o.url)
      const req = {
        path: url.pathname.replace('/api/v1', ''),
        query: url.searchParams,
        method: o.header['X-HTTP-Method-Override'] || o.method,
        body: o.data && JSON.parse(new TextDecoder().decode(o.data)),
        key: o.header['Idempotency-Key'] || o.header['idempotency-key'],
      }
      requests.push(req)
      void Promise.resolve(
        req.path === '/auth/session' ? ([200, user] as Result) : respond(req),
      ).then(([statusCode, data]) =>
        o.success(data instanceof ArrayBuffer ? previewResponse(data) : {
          statusCode,
          header: { 'Content-Type': 'application/json' },
          data: new TextEncoder().encode(JSON.stringify(data)).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })
  const { session, clearViews } = await import('../../runtime/session')
  Object.assign(session, {
    school: 'east',
    principal: access === 'guest' ? undefined : user,
    schools: [{ slug: 'west', campuses: [{ name: 'Main', id: 'campus-id', slug: 'main' }] }],
    capabilities:
      access === 'disabled' ? [] : ['community', 'groups', 'catalog', 'resources', 'favorites'],
  })
  await views[name]()
  const entry = register.mock.calls[0][0]
  const state: Record<string, unknown> = { ...entry.data }
  const page = Object.assign(entry, {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, done?: () => void) {
      Object.assign(state, patch)
      done?.()
    },
  })
  page.onLoad(query)
  page.onShow()
  if (access !== 'guest')
    await vi.waitFor(
      () => {
        expect(state.loadState).toMatch(/^(ready|error)$/)
        expect(state.busy).toBe(false)
      },
      { interval: 5 },
    )
  else await vi.waitFor(() => expect(wx.reLaunch).toHaveBeenCalled(), { interval: 5 })
  const fill = (fields: Record<string, string>) => Object.assign(state.form as object, fields)
  return {
    ...preview,
    page,
    state,
    requests,
    fill,
    clearViews,
    model: () => state.model as Record<string, unknown>,
  }
}

it.each(['guest', 'disabled'] as const)(
  'blocks a %s group link before reading membership',
  async (access) => {
    const { page, requests } = await mount('group', () => [200, group], { code }, access)
    await page.perform('update')
    expect(requests).toHaveLength(0)
  },
)

it('preserves owner fields and revision, rejects bad limits, serializes updates and archives separately', async () => {
  const { page, requests, fill, state } = await mount('group', ({ path, method }) => {
    if (method === 'PATCH') return [200, receipt]
    return [200, path.endsWith(code) ? group : { items: [] }]
  })
  await page.perform('edit')
  expect(state.form).toMatchObject({ name: 'Study', limit: '100', tags: 'Math' })
  fill({ name: 'Workshop', limit: '3000' })
  await page.perform('update')
  expect(requests.some((r) => r.method === 'PATCH')).toBe(false)
  fill({ limit: '220' })
  await Promise.all([page.perform('update'), page.perform('update')])
  await page.perform('edit')
  await page.perform('archive')
  expect(requests.filter((r) => r.method === 'PATCH').map((r) => [r.path, r.body])).toEqual([
    [
      '/groups/g',
      {
        expected_revision: 5,
        name: 'Workshop',
        description: 'Class',
        tags: ['Math'],
        kind: 'study',
        visibility: 'school',
        join_mode: 'approval',
        member_limit: 220,
      },
    ],
    ['/groups/g', { expected_revision: 5, archive: true }],
  ])
})

it('checks each member action and request against the active role and refreshed section', async () => {
  const { page, requests, fill, model } = await mount('group', ({ path }) => {
    if (path.endsWith(code)) return [200, { ...group, my_role: 'admin', mine: false }]
    if (path.endsWith('/members'))
      return [
        200,
        {
          items: [
            { user_id: 'admin', role: 'admin' },
            { user_id: 'peer', role: 'member' },
          ],
        },
      ]
    if (path.endsWith('/requests')) return [200, { items: [{ id: 'old', state: 'approved' }] }]
    return [200, { items: [] }]
  })
  expect(model().editable).toBe(false)
  fill({ section: 'members' })
  await page.perform('list')
  await page.perform('role', { op: 'remove', id: 'admin' })
  await page.perform('role', { op: 'set_admin', id: 'peer' })
  await page.perform('role', { op: 'remove', id: 'peer' })
  fill({ section: 'requests', requestState: 'approved' })
  await page.perform('list')
  await page.perform('decide', { id: 'old', decision: 'approve' })
  expect(requests.filter((r) => r.method !== 'GET').map((r) => r.path)).toEqual([
    '/groups/g/members/peer',
  ])
  expect(requests.find((r) => r.path.endsWith('/requests'))?.query.get('state')).toBe('approved')
})

it('reads school-visible announcements without granting write access or duplicating a pending join', async () => {
  const { page, model, requests } = await mount('group', ({ path }) => [
    200,
    path.endsWith(code)
      ? { ...group, my_role: '', mine: false, my_request_state: 'pending' }
      : { items: [{ id: 'news', title: 'Notice' }] },
  ])
  expect(model()).toMatchObject({ items: [{ title: 'Notice' }], pending: true })
  await page.perform('join')
  await page.perform('remove', { id: 'news' })
  expect(requests.every((r) => r.method === 'GET')).toBe(true)
})

it('discards an invite returned after the page leaves and clears prior codes on tab changes', async () => {
  let resolve!: (result: Result) => void
  let first = true
  const { page, model, fill, requests } = await mount('group', ({ path, method }) => {
    if (path.endsWith(code)) return [200, group]
    if (method === 'POST') {
      if (first) {
        first = false
        return [200, { code: 'once', id: 'i' }]
      }
      return new Promise<Result>((done) => {
        resolve = done
      })
    }
    return [200, { items: [] }]
  })
  fill({ section: 'invites' })
  await page.perform('list')
  await page.perform('issue')
  expect(model().code).toBe('once')
  fill({ section: 'members' })
  await page.perform('list')
  expect(model().code).toBeFalsy()
  fill({ section: 'invites' })
  await page.perform('list')
  const late = page.perform('issue')
  await vi.waitFor(() => expect(resolve).toBeTypeOf('function'))
  const count = requests.length
  page.onHide()
  resolve([200, { code: 'late' }])
  await late
  expect(requests).toHaveLength(count)
  expect(JSON.stringify(model())).not.toContain('late')
})

it('shows the persisted bookmark on load and fills it immediately after saving', async () => {
  let saved = false
  const { page, model, requests } = await mount('post', ({ path }) => {
    if (path.endsWith('/favorites/targets/set')) saved = true
    if (path.endsWith('/favorites/items'))
      return [200, { items: saved ? [{ target_kind: 'post', target_id: post.id }] : [] }]
    return [200, path.endsWith(code) ? post : path.endsWith('/meta') ? meta : { items: [] }]
  })
  expect(model().favorited).toBe(false)
  await page.perform('favorite')
  expect(model().favorited).toBe(true)
  await page.perform('load')
  expect(model().favorited).toBe(true)
  await page.perform('favorite')
  expect(requests.filter(({ method }) => method === 'POST')).toHaveLength(1)
  expect(wx.navigateTo).toHaveBeenCalledWith(expect.objectContaining({ url: expect.stringContaining('target_id=p') }))
  page.onUnload()
})

it('counts post title characters live using the same limit as submission', async () => {
  const { page, model, fill, requests } = await mount('publish', ({ method }) =>
    [200, method === 'GET' ? meta : receipt], { school: 'west' })
  const target = { id: '', dataset: { field: 'title' }, offsetTop: 0, offsetLeft: 0 }
  fill({ body: 'Text' })
  for (const size of [121, 120]) {
    page.change({ type: 'change', timeStamp: 0, target, currentTarget: target, detail: { value: '𠮷'.repeat(size) } })
    expect(model().titleLength).toBe(size)
    await page.perform('submit')
    expect(requests.filter(({ method }) => method === 'POST')).toHaveLength(size === 120 ? 1 : 0)
  }
  page.onUnload()
})

it('paginates only the viewer’s moderated comments, allows appeals, and refuses nested replies', async () => {
  const { page, model, fill, requests } = await mount('post', ({ path, method, query }) => {
    if (method !== 'GET') return [200, receipt]
    if (path.endsWith('/meta')) return [200, meta]
    if (path.endsWith('/moderated-comments'))
      return [
        200,
        {
          items: [
            { id: query.has('cursor') ? 'b' : 'a', body: 'Hidden', mine: true, state: 'hidden' },
          ],
          next_cursor: query.has('cursor') ? '' : 'next',
        },
      ]
    if (path.endsWith('/comments'))
      return [
        200,
        { items: [{ id: 'child', parent_id: 'parent', mine: false, state: 'published' }] },
      ]
    return [200, { ...post, mine: false }]
  })
  expect(model()).toMatchObject({ moderated: [{ id: 'a' }], moderatedMore: true })
  await page.perform('moreModerated')
  expect(model().moderated).toHaveLength(2)
  await page.perform('target', { id: 'child' })
  await page.perform('flag', { id: 'b' })
  fill({ reason: ' Review this ' })
  await page.perform('report')
  expect(requests.filter((r) => r.method !== 'GET')).toMatchObject([
    { path: '/community/comments/b/requests', body: { kind: 'appeal', reason: 'Review this' } },
  ])
  expect(requests.find((r) => r.path.endsWith('/meta'))?.path).toContain('/schools/west/')
  expect(model().items).toHaveLength(1)
})

it('retains safe public comments on a retryable history error but drops private data on denial', async () => {
  let status = 500
  const { page, model, state } = await mount('post', ({ path }) => {
    if (path.endsWith('/moderated-comments'))
      return [status, { code: status === 403 ? 'forbidden' : 'internal' }]
    if (path.endsWith('/comments')) return [200, { items: [{ id: 'public' }] }]
    return [200, path.endsWith('/meta') ? meta : post]
  })
  expect(model()).toMatchObject({ items: [{ id: 'public' }], historyError: true })
  status = 403
  await page.perform('retryModerated')
  expect(state.error).toBeTruthy()
  expect(model().items).toBeFalsy()
})

it('edits only the mutable fields, explicitly clears linked targets and removes an image', async () => {
  const { page, requests, fill } = await mount('publish', ({ path, method }) => {
    if (method !== 'GET') return [200, receipt]
    if (path.endsWith('/meta')) return [200, meta]
    return [
      200,
      {
        ...post,
        linked_kind: 'course',
        linked_id: 'c',
        linked_title: 'Course',
        images: [{ media_asset_id: 'asset', mime_type: 'image/png' }],
      },
    ]
  })
  await page.perform('removeImage', { index: '0' })
  fill({ linkedKind: '' })
  await page.perform('linkKind')
  await page.perform('submit')
  expect(requests.filter((r) => r.method === 'PATCH').map((r) => r.body)).toEqual([
    {
      expected_revision: 4,
      title: 'Book',
      body: 'Contents',
      tags: ['Blue'],
      anonymous: false,
      media_asset_ids: [],
      linked_kind: '',
    },
  ])
})

it('resolves a target in the URI school, publishes to the square and follows the pending receipt', async () => {
  const { page, requests, fill } = await mount(
    'publish',
    ({ path, method }) => {
      if (method === 'POST') return [200, receipt]
      return [200, path.endsWith('/meta') ? meta : { items: [{ id: 'c', name: 'Calculus' }] }]
    },
    { school: 'west', channel: 'market', campus: 'main' },
  )
  fill({ title: 'Book', body: 'More', tags: 'Blue, Red', linkedKind: 'course' })
  await page.perform('linkKind')
  fill({ targetQuery: 'Calc' })
  await page.perform('searchTargets')
  await page.perform('chooseTarget', { id: 'c' })
  await Promise.all([page.perform('submit'), page.perform('submit')])
  expect(requests.filter((r) => r.method === 'POST')).toMatchObject([
    {
      path: '/schools/west/community/posts',
      body: {
        zone: 'square',
        channel: 'market',
        linked_kind: 'course',
        linked_id: 'c',
        campus_id: 'campus-id',
        tags: ['Blue', 'Red'],
      },
    },
  ])
  expect(requests.at(-2)?.path).toBe('/schools/west/courses')
  expect(wx.switchTab).toHaveBeenCalled()
})

it.each([{ mine: false }, { locked: true }, { state: 'removed' }, { school: 'east' }])(
  'refuses an unauthorized edit %j',
  async (patch) => {
    const { page, requests } = await mount('publish', ({ path }) => [
      200,
      path.endsWith('/meta') ? meta : { ...post, ...patch },
    ])
    await page.perform('submit')
    expect(requests.every((r) => r.method === 'GET')).toBe(true)
  },
)

it('scopes campus and kind filters to the school directory and sends campus ids on creation', async () => {
  const { page, requests, fill } = await mount(
    'groups',
    ({ method }) => [200, method === 'POST' ? receipt : { items: [] }],
    { school: 'west' },
  )
  fill({ campus: 'main', filterKind: 'club', q: 'test' })
  await page.perform('browse')
  expect(Object.fromEntries(requests.at(-1)!.query)).toMatchObject({
    campus: 'main',
    kind: 'club',
    q: 'test',
  })
  await page.perform('create')
  fill({ name: 'Club', campusId: 'campus-id', tags: 'One, Two', limit: '500' })
  await page.perform('submit')
  expect(requests.find((r) => r.method === 'POST')?.body).toMatchObject({
    campus_id: 'campus-id',
    member_limit: 500,
    tags: ['One', 'Two'],
  })
})

it('rolls back feed filters when a challenge interrupts a target search and resumes paging', async () => {
  const { beginChallenge } = await import('../../runtime/tab-host')
  let finish: () => void
  const { page, state, requests, model, fill } = await mount(
    'feed',
    ({ path }) => {
      if (path.endsWith('/meta')) return [200, meta]
      if (path.endsWith('/courses')) {
        finish = beginChallenge()
        return [200, { items: [{ id: 'c', name: 'Late result' }] }]
      }
      return [200, { items: [], next_cursor: 'next' }]
    },
    { school: 'west', channel: 'market' },
  )
  const reads = () => requests.filter((r) => r.path.endsWith('/posts'))
  await page.perform('filters')
  await page.perform('campus', { value: 'main' })
  await page.perform('filter', { channel: 'course' })
  await page.perform('linkKind', { value: 'course' })
  fill({ targetQuery: 'Math' })
  expect(state.panel).toBe('options')
  expect(reads()).toHaveLength(1)
  await page.perform('searchTargets')
  expect(state.panel).toBe('challenge')
  expect(state.form).toMatchObject({ channel: 'market', campus: '', linkedKind: '', targetQuery: '' })
  expect(model()).toMatchObject({ filterCount: 0, targets: [], searched: false })
  finish!()
  expect(state.panel).toBe('none')
  await page.perform('filter', { channel: 'team' })
  expect(reads()).toHaveLength(2)
  expect(reads().at(-1)!.query.get('channel')).toBe('team')
  await page.perform('more')
  expect(reads()).toHaveLength(3)
  expect(Object.fromEntries(reads().at(-1)!.query)).toEqual({ channel: 'team', cursor: 'next' })
})

it('filters the feed using the linked target id, clears filters and forwards school-bound shortcuts', async () => {
  const { page, requests, model, fill } = await mount(
    'feed',
    ({ path, method }) => {
      if (path.endsWith('/meta')) return [200, meta]
      if (path.endsWith('/courses')) return [200, { items: [{ id: 'course', name: 'Test' }] }]
      if (method !== 'GET') return [200, receipt]
      return [200, { items: [{ ...post, liked: false, like_count: 0 }] }]
    },
    { school: 'west', section: 'posts', channel: 'market' },
  )
  const postReads = () => requests.filter((r) => r.method === 'GET' && r.path.endsWith('/posts'))
  await page.perform('filters')
  await page.perform('zone', { value: 'square' })
  await page.perform('filter', { channel: 'course' })
  await page.perform('campus', { value: 'main' })
  fill({ targetQuery: 'test' })
  await page.perform('linkKind', { value: 'course' })
  await page.perform('searchTargets')
  await page.perform('chooseTarget', { id: 'course' })
  expect(postReads()).toHaveLength(1)
  await page.perform('applyFilters')
  expect(requests.at(-1)!.query.get('target_ids')).toBe('p')
  expect(Object.fromEntries(postReads().at(-1)!.query)).toMatchObject({
    campus: 'main',
    zone: 'square',
    channel: 'course',
    linked_kind: 'course',
    linked_id: 'course',
  })
  fill({ q: 'stale' })
  const before = postReads().length
  await page.submitSearch({
    currentTarget: { dataset: { submit: 'filter', field: 'q' } },
    detail: { value: ' Book ' },
  } as unknown as Parameters<typeof page.submitSearch>[0])
  expect(postReads()).toHaveLength(before + 1)
  expect(Object.fromEntries(postReads().at(-1)!.query)).toMatchObject({
    q: 'Book', campus: 'main', zone: 'square', channel: 'course', linked_id: 'course',
  })
  await page.perform('like', { id: 'p' })
  expect(requests.some((r) => r.method === 'PUT' && r.path.endsWith('/like'))).toBe(true)
  await page.perform('clear')
  expect(model().items).toHaveLength(1)
  expect(postReads().at(-1)!.query.has('linked_id')).toBe(false)
})

it('allows an owner to remove a missing linked target instead of blocking the editor', async () => {
  const { page, requests, state } = await mount('publish', ({ path, method }) => {
    if (method === 'PATCH') return [200, receipt]
    if (path.endsWith('/courses')) return [404, { code: 'not_found' }]
    return [
      200,
      path.endsWith('/meta')
        ? meta
        : {
            ...post,
            linked_kind: 'course',
            linked_id: 'missing',
            unavailable_reason: 'linked_target_unavailable',
          },
    ]
  })
  expect(state.ready).toBe(true)
  await page.perform('linkKind', { value: '' })
  await page.perform('submit')
  expect(requests.find((r) => r.method === 'PATCH')?.body).toMatchObject({
    linked_kind: '',
    expected_revision: 4,
  })
})

it('keeps the original key on a failed announcement retry and clears the pinned field on success', async () => {
  let first = true
  const { page, state, fill, requests } = await mount('group', ({ path, method }) => {
    if (method === 'POST') {
      if (first) {
        first = false
        return [500, { code: 'internal' }]
      }
      return [200, { id: 'notice' }]
    }
    return [200, path.endsWith(code) ? group : { items: [] }]
  })
  fill({ title: 'Notice', body: 'Updated' })
  page.context!.fill({}, { pinned: true })
  await page.perform('announce')
  expect(state.error).toBeTruthy()
  await page.perform('announce')
  const sent = requests.filter((r) => r.method === 'POST')
  expect(sent).toHaveLength(2)
  expect(sent[0].key).toBeTruthy()
  expect(sent[0].key).toBe(sent[1].key)
  expect(sent[0].body).toMatchObject({ pinned: true })
  expect(state.flags).toMatchObject({ pinned: false })
})

it('uses the notification section, refuses anonymous comments when disabled and clears history on background', async () => {
  const { page, model, requests, clearViews, fill } = await mount(
    'post',
    ({ path }) => {
      if (path.endsWith('/comments')) return [200, { items: [] }]
      if (path.endsWith('/moderated-comments'))
        return [200, { items: [{ id: 'a', mine: true, state: 'removed', body: 'Private text' }] }]
      return [200, path.endsWith('/meta') ? meta : post]
    },
    { code, section: 'comments' },
  )
  expect(wx.pageScrollTo).toHaveBeenCalledWith(expect.objectContaining({ selector: '#comments' }))
  fill({ body: 'test' })
  page.context!.fill({}, { anonymous: true })
  await page.perform('reply')
  expect(requests.every((r) => r.method === 'GET')).toBe(true)
  expect(model().moderated).toHaveLength(1)
  clearViews('background')
  expect(JSON.stringify(model())).not.toContain('Private text')
})

it('cancels a single upload without losing the draft or accepting the late asset', async () => {
  let finish!: (result: Result) => void
  const { page, model, state, fill } = await mount(
    'publish',
    ({ path }) =>
      path.endsWith('/meta')
        ? [200, meta]
        : new Promise<Result>((resolve) => {
            finish = resolve
          }),
    { school: 'west' },
  )
  fill({ title: 'In progress' })
  page.context!.pick = async () => ({ name: 'image.png', size: 32, path: 'synthetic' })
  const transfer = page.perform('image')
  await vi.waitFor(() => expect(finish).toBeTypeOf('function'))
  expect(model().uploading).toBe(true)
  page.handlers?.cancelUpload({})
  finish([200, { asset_id: 'ignored' }])
  await transfer
  expect(model()).toMatchObject({ images: [], uploading: false })
  expect(state.form).toMatchObject({ title: 'In progress' })
})

it('restores the private extension target in the declared school and clears it when leaving its zone', async () => {
  const search = vi.fn(async () => [{ id: 'target', name: 'Class' }])
  const { registerMiniProgramExtensions } = await import('../../runtime/extensions')
  registerMiniProgramExtensions([
    { id: 'sample', communityTargets: { custom_item: { labelKey: 'community.link', search } } },
  ])
  const { page, fill, state } = await mount(
    'publish',
    () => [
      200,
      {
        ...meta,
        extension_channels: [
          {
            zone: 'mutual_aid',
            channel: 'custom',
            label_key: 'community.link',
            linked_kinds: ['custom_item'],
          },
        ],
      },
    ],
    { school: 'west', channel: 'custom', linked_kind: 'custom_item', linked_id: 'target' },
  )
  expect(search).toHaveBeenCalledWith('west', { id: 'target' }, expect.anything())
  expect(state.form).toMatchObject({ linkedId: 'target', targetName: 'Class', zone: 'mutual_aid' })
  fill({ zone: 'square' })
  await page.perform('zone')
  expect(state.form).toMatchObject({ linkedKind: '', linkedId: '', targetName: '' })
})

it('lets a reader see comments when policy loading fails and enables replies only after a retry', async () => {
  let failed = true
  const { page, model, state } = await mount('post', ({ path }) => {
    if (path.endsWith('/meta')) return failed ? [500, { code: 'internal' }] : [200, meta]
    if (path.endsWith('/comments'))
      return [200, { items: [{ id: 'root', state: 'published', body: 'Available' }] }]
    if (path.endsWith('/moderated-comments')) return [200, { items: [] }]
    return [200, post]
  })
  expect(state.ready).toBe(true)
  expect(model()).toMatchObject({
    items: [{ body: 'Available' }],
    canReply: false,
    metaError: true,
  })
  failed = false
  await page.perform('retryMeta')
  expect(model()).toMatchObject({ canReply: true, metaError: false })
})

it('never exposes manager tabs after a transfer, including a late mutation from the old tab', async () => {
  let owner = true
  const { page, model, fill, requests } = await mount('group', ({ path, method }) => {
    if (method === 'PATCH') {
      owner = false
      return [200, receipt]
    }
    if (path.endsWith(code))
      return [200, owner ? group : { ...group, my_role: 'member', mine: false }]
    return [200, { items: [{ user_id: 'future-owner', role: owner ? 'member' : 'owner' }] }]
  })
  fill({ section: 'members' })
  await page.perform('list')
  await page.perform('role', { id: 'future-owner', op: 'transfer_owner' })
  expect(model()).toMatchObject({
    owner: false,
    manage: false,
    editable: false,
    items: [{ actions: [] }],
  })
  fill({ section: 'invites' })
  await page.perform('list')
  await page.perform('issue')
  expect(requests.some((r) => r.path.endsWith('/invites'))).toBe(false)
})

it('isolates the cached posting policy from another school in routing, access and screen startup', async () => {
  const { session } = await import('../../runtime/session')
  session.postsEnabled = false
  const { requests, state } = await mount(
    'publish',
    ({ path }) => [200, path.endsWith('/meta') ? meta : post],
    { school: 'west', code },
  )
  expect(state.ready).toBe(true)
  expect(requests.map((r) => r.path)).toEqual([
    '/schools/west/community/meta',
    '/community/posts/' + code,
  ])
  expect(session.postsEnabled).toBe(false)
  const { allowed, enabled, go } = await import('../../runtime/routes')
  expect(enabled('publish')).toBe(false)
  expect(allowed('publish', 'east')).toBe(false)
  expect(allowed('publish', 'west')).toBe(true)
  go('publish', { school: 'west', code })
  expect(wx.navigateTo).toHaveBeenCalledWith({ url: expect.stringContaining('school=west') })
  session.capabilities = []
  expect(allowed('publish', 'west')).toBe(false)
})

it('refuses to post when the target school is disabled even if the active school allows posts', async () => {
  const { session } = await import('../../runtime/session')
  session.postsEnabled = true
  const { page, model, requests } = await mount(
    'publish',
    () => [200, { ...meta, posts_enabled: false }],
    { school: 'west' },
  )
  expect(model().disabled).toBe(true)
  await page.perform('submit')
  expect(requests.map((r) => r.path)).toEqual(['/schools/west/community/meta'])
  expect(session.postsEnabled).toBe(true)
})

it('projects an extension summary only for the post’s available, matching link', async () => {
  const caption = vi.fn(() => 'Room A · 08:00')
  const { registerMiniProgramExtensions, communityCard } = await import('../../runtime/extensions')
  registerMiniProgramExtensions([{
    id: 'sample', communityTargets: {
      custom_item: { labelKey: 'community.link', search: async () => [], caption },
    },
  }])
  const linked = {
    ...post,
    linked_kind: 'custom_item', linked_id: 'valid',
    linked_card: {
      id: 'valid', kind: 'custom_item', title: 'Lecture', available: true,
      meta: { extra: 'raw value' },
    },
  }
  const { model } = await mount('post', ({ path }) => {
    if (path.endsWith('/meta')) return [200, meta]
    if (path.endsWith('comments')) return [200, { items: [] }]
    return [200, linked]
  })
  expect(model().post).toMatchObject({ linked_card: { subtitle: 'Room A · 08:00' } })
  expect(JSON.stringify(model().post)).not.toContain('raw value')
  caption.mockClear()
  for (const overrides of [{ id: 'wrong' }, { available: false }, { kind: 'wrong_kind' }]) {
    expect(communityCard({
      ...linked, linked_card: { ...linked.linked_card, ...overrides },
    })).toEqual({ available: false })
  }
  expect(caption).not.toHaveBeenCalled()
})

it.each(['feed', 'post'] as const)('keeps %s photos off disk and continues past a failed image', async (name) => {
  const images = ['aa', 'bb'].map((media_asset_id) => ({ media_asset_id, mime_type: 'image/png', size_bytes: png().byteLength }))
  const { page, drawImage, canvas, bridge, requests, model } = await mount(name, ({ path }) => {
    if (path.endsWith('/meta')) return [200, meta]
    if (path.endsWith('/images/aa')) return [500, {}]
    if (path.endsWith('/images/bb')) return [200, png()]
    if (path.endsWith('/community/posts')) return [200, { items: [
      { ...post, images: [images[0]] },
      { ...post, id: 'p2', short_code: '1234567891', images: [images[1]] },
    ] }]
    if (path.endsWith('/' + code)) return [200, { ...post, images }]
    return [200, { items: [] }]
  })
  await vi.waitFor(() => expect(drawImage).toHaveBeenCalledOnce())
  expect(requests.filter((r) => r.path.includes('/images/'))).toHaveLength(2)
  expect(JSON.stringify(model())).not.toContain('base64')
  expect(bridge.downloadFile).not.toHaveBeenCalled()
  expect(bridge.previewImage).not.toHaveBeenCalled()
  expect(bridge.openDocument).not.toHaveBeenCalled()
  expect(canvas.width).toBe(1)
  page.onHide()
  expect(canvas.width).toBe(0)
  page.onUnload()
})

it('replaces the composer with a newly published post without resetting the tabs', async () => {
  const { page, fill } = await mount('publish', ({ method }) =>
    method === 'POST' ? [200, { ...receipt, state: 'published' }] : [200, meta],
    { school: 'west', channel: 'market' })
  fill({ title: 'Book', body: 'More' })
  await page.perform('submit')
  expect(wx.redirectTo).toHaveBeenCalledWith({ url: expect.stringContaining('/subpackages/community/post?school=west&code=' + code) })
  expect(wx.reLaunch).not.toHaveBeenCalled()
  page.onUnload()
})

it('bounds an owner-only lookup even if every page gives a new cursor', async () => {
  let count = 0
  const { page, requests } = await mount('post', () => [200, { items: [], next_cursor: String(++count) }],
    { school: 'west', code, mine: '1' })
  expect(requests.filter((r) => r.path === '/me/posts')).toHaveLength(1)
  page.onUnload()
})

it('E07-012 I02-006 keeps a post report bound to its endpoint after a like', async () => {
  const { page, requests, fill } = await mount('post', ({ path }) => {
    if (path.endsWith('/meta')) return [200, meta]
    if (path.endsWith('comments')) return [200, { items: [] }]
    return [200, { ...post, mine: false, liked: false, like_count: 0 }]
  })
  await page.perform('flag')
  fill({ reason: 'Example', category: 'other' })
  await page.perform('like')
  await page.perform('report')
  expect(requests.at(-1)?.path).toBe('/community/posts/' + code + '/requests')
  page.onUnload()
})
it('H-07 H-24 allows archived group owner to leave and forces invite_only on members_only groups', async () => {
  const { page: archived, model: archivedModel, requests: leaveReqs } = await mount('group', ({ method, path }) => {
    if (method === 'POST' && path.endsWith('/leave')) return [200, { state: 'archived' }]
    if (path.endsWith(code)) return [200, { ...group, state: 'archived', member_count: 5 }]
    return [200, { items: [] }]
  })
  expect(archivedModel().transferFirst).toBe(false)
  await archived.perform('leave')
  expect(leaveReqs.some((r) => r.path.endsWith('/leave'))).toBe(true)
  archived.onUnload()
  vi.resetModules()

  const { page, fill, requests } = await mount('group', ({ method, path }) => {
    if (method === 'PATCH') return [200, {}]
    if (path.endsWith(code)) return [200, { ...group, visibility: 'school', join_mode: 'approval' }]
    return [200, { items: [] }]
  })
  await page.perform('edit')
  fill({ visibility: 'members_only' })
  await page.perform('visibility')
  expect(page.context?.form.mode).toBe('invite_only')
  await page.perform('update')
  expect(requests.find((r) => r.method === 'PATCH')?.body).toMatchObject({
    visibility: 'members_only',
    join_mode: 'invite_only',
  })
  page.onUnload()
})
it('E07-014 E07-018 hides retry on failed group creation and keeps creation fields', async () => {
  const { page, model, fill, state } = await mount('groups', ({ method }) =>
    method === 'GET' ? [200, { items: [group], next_cursor: 'next' }] : [500, { code: 'internal' }])
  expect(model().more).toBe(true)
  await page.perform('create')
  fill({ name: 'Demo group', description: 'Local' })
  await page.perform('submit')
  expect(state.error).toBeTruthy()
  expect(state.canRetry).toBe(false)
  expect(model()).toMatchObject({ more: false, create: true })
  expect(page.context?.form.description).toBe('Local')
  page.onUnload()
})
it('E07-020 restores composer input on foreground but purges it on denial', async () => {
  const { page, fill, clearViews } = await mount('publish', () => [200, meta], { school: 'west' })
  const { session } = await import('../../runtime/session')
  fill({ title: 'Draft', body: 'Original text' })
  page.onHide()
  clearViews('background')
  expect(page.context).toBeUndefined()
  session.foreground = true
  page.onShow()
  await vi.waitFor(() => expect(page.context?.form.body).toBe('Original text'))
  clearViews('forbidden')
  expect(page.draft).toBeUndefined()
  expect(page.context).toBeUndefined()
  page.onUnload()
})
it('E06-001 I02-007 switches to groups after a metadata failure', async () => {
  const { page, state } = await mount('feed', ({ path }) =>
    path.endsWith('/meta') ? [500, { code: 'internal' }] : [200, { items: [group] }])
  expect(state.loadState).toBe('error')
  await page.perform('filter', { section: 'groups' })
  expect(state).toMatchObject({ ready: true, error: '', model: { items: [{ id: 'g' }] } })
  page.onUnload()
})
it('E07-015 can open an owner post on a valid page beyond ten', async () => {
  let count = 0
  const { page, model } = await mount('post', ({ path }) => {
    if (path === '/me/posts') return [200, ++count === 11 ? { items: [post] }
      : { items: [{ ...post, short_code: '2222222222' }], next_cursor: String(count) }]
    return [200, path.endsWith('/meta') ? meta : { items: [] }]
  }, { school: 'west', mine: '1', code })
  expect(model().post).toMatchObject({ short_code: code })
  page.onUnload()
})
it('E06-018 sends only changed rows and leaves the rest of the feed in the view', async () => {
  const items = Array.from({ length: 20 }, (_, i) => ({ ...post, id: String(i), like_count: 2, liked: false }))
  const { page } = await mount('feed', ({ path }) => [200, path.endsWith('/meta') ? meta : path.endsWith('/posts') ? { items } : { items: [] }])
  const render = vi.spyOn(page, 'setData')
  await page.perform('like', { id: '10' })
  const patches = render.mock.calls.map(([patch]) => patch)
  expect(patches.some((patch) => Object.hasOwn(patch, 'model.items[10]'))).toBe(true)
  expect(patches.some((patch) => 'model' in patch || 'model.items' in patch)).toBe(false)
  page.onUnload()
})
it('E12-016 filters own posts independently of linked targets and never shows another author', async () => {
  const { page, model, fill, requests } = await mount('feed', ({ path }) => {
    if (path.endsWith('/meta')) return [200, meta]
    return [200, { items: path === '/me/posts' ? [post, { ...post, id: 'other', mine: false }] : [] }]
  }, { school: 'west', mine: '1' })
  await page.perform('filters')
  await page.perform('zone', { value: 'square' })
  await page.perform('mineChannel', { value: 'market' })
  fill({ q: 'Book', targetQuery: 'separate' })
  await page.perform('applyFilters')
  const own = requests.filter((r) => r.path === '/me/posts')
  expect(own).toHaveLength(2)
  expect(Object.fromEntries(own[1].query)).toEqual({ q: 'Book', zone: 'square', channel: 'market' })
  expect(model().items).toMatchObject([{ id: 'p' }])
  page.onUnload()
})

it('E06-017 E06-025 releases an offscreen cover, reloads it on return and disconnects on hide', async () => {
  const item = { ...post, images: [{ media_asset_id: 'aa', mime_type: 'image/png', size_bytes: png().byteLength }] }
  const { page, canvas, drawImage } = await mount('feed', ({ path }) => {
    if (path.endsWith('/meta')) return [200, meta]
    if (path.endsWith('/images/aa')) return [200, png()]
    return [200, { items: path.endsWith('/posts') ? [item] : [] }]
  })
  await vi.waitFor(() => expect(drawImage).toHaveBeenCalled())
  let visibility: (entry: { dataset: { photoId: string }; intersectionRatio: number }) => void
  const observer = {
    relativeToViewport: () => observer,
    observe(_selector: string, callback: typeof visibility) { visibility = callback },
    disconnect: vi.fn(),
  }
  page.createIntersectionObserver = () => observer as unknown as WechatMiniprogram.IntersectionObserver
  await page.perform('load')
  await vi.waitFor(() => expect(visibility).toBeTypeOf('function'))
  drawImage.mockClear()
  const show = (intersectionRatio: number) => visibility({ dataset: { photoId: item.id }, intersectionRatio })
  show(1)
  await vi.waitFor(() => expect(drawImage).toHaveBeenCalledTimes(1))
  show(0)
  expect(canvas.width).toBe(0)
  show(1)
  await vi.waitFor(() => expect(drawImage).toHaveBeenCalledTimes(2))
  await page.perform('retryCover', { id: item.id })
  await vi.waitFor(() => expect(drawImage).toHaveBeenCalledTimes(3))
  page.onHide()
  expect(observer.disconnect).toHaveBeenCalled()
  expect(canvas.width).toBe(0)
  page.onUnload()
})
