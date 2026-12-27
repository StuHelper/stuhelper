import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import { instantiateWiki } from '../../../../../packages/client-core/test/wiki-wasm'
import type { Binding, screen } from '../../runtime/page'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

const code = '1234567890'
const revision = '00000000-0000-0000-0000-000000000001'
const asset = '00000000-0000-0000-0000-000000000002'
const base = '/api/v1/schools/east/wiki/pages/' + code
const url = base + '/revisions/' + revision + '/images/' + asset
const document = {
  id: 'page',
  school: 'east',
  short_code: code,
  revision: { id: revision, title: 'Article', version_no: 2 },
  section: { names: { 'zh-CN': 'Guide' } },
  breadcrumbs: [],
  toc: [{ anchor: 'top', level: 2, text: 'Top' }],
  nodes: [
    { index: 0, parent_index: -1, type: 'document' },
    { index: 1, parent_index: 0, type: 'heading', anchor: 'top', level: 2 },
    { index: 2, parent_index: 1, type: 'text', text: 'Top' },
    { index: 3, parent_index: 0, type: 'image', asset_id: asset },
  ],
  images: [{ asset_id: asset, size_bytes: 5, mime_type: 'image/png', url }],
  resolved_links: [],
}

async function mount(load: () => Promise<unknown>, respond: (url: URL) => unknown) {
  const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
  const drawImage = vi.fn(),
    abort = vi.fn(),
    navigateTo = vi.fn(),
    pageScrollTo = vi.fn()
  const requests: WechatRequestOptions[] = []
  const downloads: WechatRequestOptions[] = []
  const canvas = {
    width: 0, height: 0, getContext: () => ({ drawImage }),
    createImage: () => ({
      width: 2400, height: 1200, onload: () => {},
      set src(s: string) { if (s) queueMicrotask(() => this.onload()) },
    }),
  }
  const query = {
    select: () => query,
    fields: () => query,
    exec: (done: (data: unknown[]) => void) => done([{ node: canvas, width: 360 }]),
  }
  vi.stubGlobal('WXWebAssembly', { instantiate: instantiateWiki })
  vi.stubGlobal('Page', register)
  vi.stubGlobal('wx', {
    reLaunch: vi.fn(),
    removeStorageSync: vi.fn(),
    navigateTo,
    pageScrollTo,
    showToast: vi.fn(),
    createSelectorQuery: () => query,
    arrayBufferToBase64: () => 'AAAAAAA=',
    request(o: WechatRequestOptions) {
      requests.push(o)
      const url = new URL(o.url)
      if (url.pathname.includes('/images/')) {
        downloads.push(o)
        return { abort }
      }
      const result = url.pathname.endsWith('/unread-count')
        ? { count: 0, by_box: { interaction: 0, review: 0, system: 0, verification: 0 } }
        : respond(url)
      queueMicrotask(() =>
        o.success({
          header: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
          statusCode: 200,
          data: new TextEncoder().encode(JSON.stringify(result)).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  })
  await load()
  const { session } = await import('../../runtime/session')
  session.principal = {
    id: 'member',
    display_name: 'member',
    username: 'member',
    grants: [],
    permissions: [],
    closure_effective_at: null,
    consent_required: false,
    is_super_admin: false,
  }
  session.access = 'access'
  session.capabilities = ['wiki', 'search', 'favorites', 'notifications']
  session.school = 'west'
  const state: Record<string, unknown> = {}
  const page: Binding & ReturnType<typeof screen> = Object.assign(register.mock.calls[0][0], {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, rendered?: () => void) {
      Object.assign(state, patch)
      rendered?.()
    },
  })
  page.onLoad({ school: 'east', code, anchor: 'top' })
  page.onShow()
  await vi.waitFor(() => expect(state).toMatchObject({ active: true, busy: false, error: '' }))
  function finish(statusCode: number, i = 0) {
    downloads[i].success({
      statusCode, header: {
        'Content-Type': 'image/png',
        'Cache-Control': 'no-store',
        'X-StuHelper-Delivery-Purpose': 'memory_only',
      }, data: new ArrayBuffer(5),
    })
  }
  return {
    page,
    state,
    session,
    downloads,
    finish,
    drawImage,
    canvas,
    abort,
    navigateTo,
    pageScrollTo,
    requests,
  }
}

function read(u: URL) {
  if (u.pathname === base) return document
  if (u.pathname.endsWith('/history'))
    return {
      items: [
        {
          version_no: 2,
          summary: 'Updated',
          added_lines: 2,
          removed_lines: 1,
          published_at: '2026-01-01',
          author: null,
        },
      ],
    }
  if (u.pathname.endsWith('/session')) return { id: 'member', grants: [], is_super_admin: false }
  return { items: [] }
}

it('windows by UTF-8 bytes and mounts images only in the selected heading window', async () => {
  const long = {
    ...document,
    nodes: [
      ...document.nodes.slice(0, 3),
      { index: 3, parent_index: 0, type: 'code_block', text: '🌍'.repeat(18000) },
      { index: 4, parent_index: 0, type: 'code_block', text: '🌍'.repeat(18000) },
      { index: 5, parent_index: 0, type: 'heading', anchor: 'later', level: 2 },
      { index: 6, parent_index: 5, type: 'text', text: 'Later' },
      { index: 7, parent_index: 0, type: 'image', asset_id: asset },
    ],
  }
  const { page, downloads, pageScrollTo, state, abort, finish, drawImage } = await mount(
    () => import('./page'), u => u.pathname === base ? long : read(u),
  )
  expect(state['model.windowCount']).toBe(2)
  expect(state['model.blocks']).toHaveLength(2)
  expect(downloads).toHaveLength(0)
  await page.perform('jump', { anchor: 'later' })
  expect(state['model.windowIndex']).toBe(1)
  await vi.waitFor(() => expect(downloads).toHaveLength(1))
  expect(pageScrollTo).toHaveBeenLastCalledWith(expect.objectContaining({ selector: '#heading-5' }))
  await page.perform('readWindow', { index: '0' })
  expect(abort).toHaveBeenCalled()
  finish(200)
  expect(drawImage).not.toHaveBeenCalled()
  expect(state['model.images']).toEqual({})
  expect(state['model.windowIndex']).toBe(0)
  page.onUnload()
})

it('loads scoped bytes, retries failure, scrolls by safe id and releases the canvas on unload', async () => {
  const { page, downloads, finish, state, drawImage, canvas, pageScrollTo } = await mount(
    () => import('./page'),
    read,
  )
  expect(downloads[0].url.endsWith(url)).toBe(true)
  expect(new Headers(downloads[0].header).get('Authorization')).toBe('Bearer access')
  expect(new Headers(downloads[0].header).get('Cache-Control')).toBe('no-store')
  expect(pageScrollTo).toHaveBeenCalledWith(expect.objectContaining({ selector: '#heading-1' }))
  finish(500)
  await vi.waitFor(() => expect(state['model.images']).toMatchObject({ [asset]: { failed: true } }))
  await page.perform('retryImage', { id: asset })
  await vi.waitFor(() => expect(downloads).toHaveLength(2))
  finish(200, 1)
  await vi.waitFor(() => expect(drawImage).toHaveBeenCalledOnce())
  expect(canvas.width).toBeLessThanOrEqual(1280)
  expect(JSON.stringify(state)).not.toContain('base64')
  page.onUnload()
  expect(canvas.width).toBe(0)
  expect(page.context).toBeUndefined()
})

it.each([401, 403, 'session', 'unload'] as const)(
  'clears the reader and discards late bytes on %s',
  async (cause) => {
    const { page, finish, abort, drawImage, state } = await mount(() => import('./page'), read)
    if (typeof cause === 'number') finish(cause)
    else {
      if (cause === 'session') (await import('../../runtime/session')).clearSession()
      else page.onUnload()
      expect(abort).toHaveBeenCalled()
      finish(200)
    }
    await vi.waitFor(() => expect(page.context).toBeUndefined())
    expect(drawImage).not.toHaveBeenCalled()
    expect(state.model).toEqual({})
    expect(page.context).toBeUndefined()
    page.onUnload()
  },
)

it('paginates with the submitted search and filter scope, sorts the cross-section tree', async () => {
  const { page, state, requests, navigateTo } = await mount(
    () => import('./wiki'),
    (u) => {
      if (u.pathname === '/api/v1/schools')
        return [{ slug: 'east', campuses: [{ slug: 'main', name: 'Main' }] }]
      if (u.pathname.endsWith('/tree'))
        return {
          pages: [
            { id: 'child', parent_id: 'root', sort_order: 1, title: 'Child', section_id: 'b' },
            { id: 'other', sort_order: 3, title: 'Other', section_id: 'a' },
            { id: 'root', sort_order: 2, title: 'Root', section_id: 'a' },
          ],
        }
      if (u.pathname.endsWith('/search'))
        return { items: [{ short_code: code }], next_cursor: 'signed+cursor' }
      return { items: [] }
    },
  )
  expect(state['model.rows']).toMatchObject([
    { title: 'Root' },
    { title: 'Child', depth: 1 },
    { title: 'Other' },
  ])
  page.context!.fill({ campus: 'main', section: 'a', q: 'term' })
  await page.perform('browse')
  page.context!.fill({ q: 'not yet submitted' })
  await page.perform('more')
  const params = new URL(requests.at(-1)!.url).searchParams
  expect(Object.fromEntries(params)).toMatchObject({
    q: 'term',
    campus: 'main',
    section_id: 'a',
    cursor: 'signed+cursor',
  })
  const { openTarget, meta, go } = await import('../../runtime/routes')
  expect(meta('wikiPage')).toMatchObject({ member: true, root: 'wiki', capability: 'wiki' })
  go('wiki')
  expect(navigateTo.mock.calls.at(-1)![0].url).toContain('/subpackages/wiki/wiki?')
  openTarget('wiki', code, 'east')
  expect(navigateTo.mock.calls.at(-1)![0].url).toContain(
    '/subpackages/wiki/page?kind=wiki&code=' + code + '&school=east',
  )
  page.onUnload()
})

it('opens global search hits and honors the capability guard', async () => {
  const { page, session, navigateTo } = await mount(
    () => import('../catalog/search'),
    () => ({ items: [] }),
  )
  await page.perform('visit', { kind: 'wiki', school: 'east', code })
  expect(navigateTo.mock.calls[0][0].url).toContain('/subpackages/wiki/page?')
  session.capabilities = []
  await page.perform('visit', { kind: 'wiki', school: 'east', code })
  expect(navigateTo).toHaveBeenCalledTimes(1)
  page.onUnload()
})

it.each(['wiki', 'wiki_page'])(
  'routes visible %s targets and drops hidden titles and codes before setData',
  async (kind) => {
    const favorite = kind === 'wiki'
    const { page, state, navigateTo } = await mount(
      () => (favorite ? import('../account/favorites') : import('../account/notifications')),
      () => ({
        items: [true, false].map((ok) => ({
          id: String(ok),
          target_kind: kind,
          target_code: ok ? code : '9999999999',
          ...(favorite
            ? { available: ok, title_snapshot: ok ? 'Article' : 'secret', school_slug: 'east' }
            : {
                read_at: '2026-01-01T00:00:00Z',
                target_status: ok ? 'accessible' : 'owner_only',
                target_title: ok ? 'Article' : 'secret',
                params: { school: 'east' },
              }),
        })),
      }),
    )
    const model = state.model as { items: { id: string; target_code: string }[] }
    expect(JSON.stringify(model.items)).not.toMatch(/secret|9999999999/)
    const { openTarget } = await import('../../runtime/routes')
    for (const item of model.items) {
      if (favorite) openTarget(kind, item.target_code, 'east')
      else await page.perform('open', { id: item.id })
    }
    expect(navigateTo).toHaveBeenCalledOnce()
    expect(navigateTo.mock.calls[0][0].url).toContain('/subpackages/wiki/page?')
    page.onUnload()
  },
)

it('loads history summaries and sends distinct favorite and report keys for the current revision', async () => {
  const { page, requests, state } = await mount(() => import('./page'), read)
  await page.perform('history')
  expect(state['model.history']).toMatchObject([
    { summary: 'Updated', detail: expect.stringContaining('+2 −1') },
  ])
  await page.perform('favorite')
  await page.perform('favorite')
  const { violations } = await import('../../runtime/page')
  const category = violations()[0].value
  page.context!.fill({ category, reason: ' fix ' })
  await page.perform('report')
  const writes = requests.filter((r) => r.method === 'POST')
  expect(writes.map((r) => new URL(r.url).pathname)).toEqual([
    '/api/v1/favorites/targets/set',
    '/api/v1/favorites/targets/remove',
    base + '/reports',
  ])
  expect(new Set(writes.map((r) => new Headers(r.header).get('Idempotency-Key'))).size).toBe(3)
  expect(JSON.parse(new TextDecoder().decode(writes[2].data))).toEqual({
    category,
    revision_id: revision,
    reason: 'fix',
  })
  page.onUnload()
})

it('offers only real heading links and copies them only after confirmation', async () => {
  const { page, state } = await mount(() => import('./page'), read)
  const copy = vi.fn()
  Object.assign(wx, { setClipboardData: copy })
  await page.perform('sectionLink', { anchor: 'not-an-anchor' })
  expect(state['model.externalLink']).toBe('')
  await page.perform('sectionLink', { anchor: 'top' })
  expect(state['model.externalLink']).toBe('wiki://' + code + '#top')
  expect(copy).not.toHaveBeenCalled()
  await page.perform('copy')
  expect(copy).toHaveBeenCalledWith({ data: 'wiki://' + code + '#top' })
  expect(state['model.externalLink']).toBe('')
  page.onUnload()
})
