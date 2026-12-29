import { Buffer } from 'node:buffer'
import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { screen, Binding } from '../../runtime/page'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

const sha256 = 'a'.repeat(64)
const file = {
  id: 'f1',
  display_name: 'notes.txt',
  mime_type: 'text/plain',
  size_bytes: 5,
  sha256,
  media_asset_id: 'asset',
}
const row = {
  id: 'one',
  short_code: '1000000001',
  mine: true,
  school: 'west',
  state: 'published',
  revision: 7,
  course_id: 'math',
  course_name: 'Math',
  directory_id: 'leaf',
  teacher_id: 'teacher',
  term_id: 'term',
  version: {
    id: 'v1',
    version_no: 3,
    state: 'published',
    title: 'Notes',
    category_id: 'cat',
    attributes: { year: 2025 },
    tags: ['Test'],
    files: [file],
    access: 'restricted',
    origin_kind: 'unknown',
  },
}
const meta = {
  max_files: 2,
  max_bytes: 1024,
  upload_enabled: true,
  categories: [
    {
      id: 'cat',
      status: 'active',
      names: { 'zh-CN': 'Notes' },
      group_by_field: 'year',
      fields_schema: [
        { key: 'year', type: 'integer', filterable: true, names: { 'zh-CN': 'Year' } },
      ],
    },
  ],
}
const nodes = [
  { id: 'leaf', parent_id: 'root', names: { 'zh-CN': 'Lectures' }, status: 'active' },
  { id: 'root', names: { 'zh-CN': 'Module' }, status: 'active' },
  { id: 'invalid', parent_id: 'invalid', names: { 'zh-CN': 'Orphan' }, status: 'active' },
]
const methods = {
  browse: () => import('./resources'),
  detail: () => import('./resource'),
  edit: () => import('./upload'),
}
type Answer = { status?: number; body?: unknown; headers?: Record<string, string> }
async function mount(
  kind: keyof typeof methods,
  query: Record<string, string> = {},
  reply: (url: URL, o: WechatRequestOptions) => Answer | undefined = () => undefined,
  signedIn = true,
) {
  const requests: WechatRequestOptions[] = []
  const register = vi.fn<(page: ReturnType<typeof screen> & Binding) => void>()
  const writeFileSync = vi.fn(),
    unlink = vi.fn()
  const bridge = {
    env: { USER_DATA_PATH: 'cache' },
    navigateBack: vi.fn(),
    navigateTo: vi.fn(),
    reLaunch: vi.fn(),
    showToast: vi.fn(),
    showModal: vi.fn(),
    getFileSystemManager: () => ({ writeFileSync, unlink }),
    openDocument: vi.fn(),
    shareFileMessage: vi.fn(),
    downloadFile: vi.fn(),
    chooseMessageFile: async () => ({ tempFiles: [{ name: 'notes.txt', path: 'input', size: 5 }] }),
    request(o: WechatRequestOptions) {
      requests.push(o)
      const url = new URL(o.url)
      const p = url.pathname
      const {
        status = 200,
        body,
        headers,
      } = reply(url, o) ?? {
        body: p.endsWith('/meta')
          ? meta
          : p.endsWith('/courses')
            ? { items: [{ id: 'math', name: 'Math', teachers: [{ id: 'teacher', name: 'A' }] }] }
            : p.endsWith('/directories')
              ? nodes
              : p.endsWith('/terms')
                ? [{ id: 'term', name: 'Spring' }]
                : p.endsWith('/uploads')
                  ? { asset_id: 'new', sha256 }
                  : p.endsWith('/duplicates')
                    ? [{ ...row, short_code: '1000000002' }]
                    : p.endsWith('/resources')
                      ? { items: [row] }
                      : row,
      }
      queueMicrotask(() =>
        o.success({
          statusCode: status,
          header: { 'Content-Type': 'application/json', ...headers },
          data:
            body instanceof ArrayBuffer
              ? body
              : new TextEncoder().encode(JSON.stringify(body)).buffer,
        }),
      )
      return { abort: vi.fn() }
    },
  }
  vi.stubGlobal('wx', bridge)
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  await methods[kind]()
  const { session, clearViews } = await import('../../runtime/session')
  Object.assign(session, {
    school: 'east',
    capabilities: ['resources', 'catalog', 'favorites', 'legal'],
    principal: signedIn ? { id: 'user', grants: [], permissions: [] } : undefined,
  })
  const state: Record<string, unknown> = {}
  const page = Object.assign(register.mock.calls[0][0], {
    query: {},
    busy: false,
    setData(patch: Record<string, unknown>, done?: () => void) {
      Object.assign(state, patch)
      done?.()
    },
  })
  page.onLoad({ school: 'west', ...query })
  page.onShow()
  await vi.waitFor(() => expect(state).toMatchObject({ active: true, busy: false }))
  const model = () => page.model!
  return { page, requests, model, bridge, writeFileSync, unlink, clearViews, state }
}

it('keeps the course tree scoped and sends a typed, clearable category filter', async () => {
  const { page, model, requests } = await mount('browse', { id: 'math' })
  expect(model().directories).toEqual([
    expect.objectContaining({ value: '' }),
    expect.objectContaining({ value: 'root' }),
    expect.objectContaining({ value: 'leaf', label: expect.stringContaining('Module') }),
  ])
  page.context!.fill({
    category: 'cat',
    field: 'year',
    value: '2025',
    directory: 'leaf',
    sort: 'title',
    q: 'notes',
  })
  await page.perform('filter')
  const url = new URL(requests.at(-1)!.url)
  expect(url.pathname).toBe('/api/v1/schools/west/resources')
  expect(Object.fromEntries(url.searchParams)).toMatchObject({
    course_id: 'math',
    directory_id: 'leaf',
    category_id: 'cat',
    sort: 'title',
    field: 'year',
    value: '2025',
    q: 'notes',
  })
  const reads = requests.length
  await page.perform('toggleFilters')
  page.context!.fill({ category: '' })
  await page.perform('category')
  await page.perform('toggleFilters')
  expect(requests).toHaveLength(reads)
  expect(page.context!.form).toMatchObject({ category: 'cat', field: 'year', value: '2025' })
  await page.perform('batch')
  page.context!.fill({}, { f1: true })
  await page.perform('selection')
  expect(model().count).toBe(1)
  await page.perform('clear')
  expect(model()).toMatchObject({ count: 0 })
  expect(new URL(requests.at(-1)!.url).searchParams.has('directory_id')).toBe(false)
  page.onUnload()
})

it('loads the owner list without public metadata, never serves an unpublished version and requires a member', async () => {
  const guest = await mount('browse', {}, undefined, false)
  expect(guest.requests).toHaveLength(0)
  guest.page.onUnload()
  vi.resetModules()
  const owner = await mount('browse', { mine: '1' }, () => ({
    body: { items: [{ ...row, version: { ...row.version, state: 'pending' } }] },
  }))
  expect(owner.requests.map((o) => new URL(o.url).pathname)).toEqual(['/api/v1/me/resources'])
  expect(owner.model().items).toMatchObject([
    { canEdit: false, withdrawLabel: 'resources.withdrawEdit' },
  ])
  owner.page.onUnload()
})

it('checks duplicates using the returned digest, saves typed fields and only retries the uncertain submit', async () => {
  let submits = 0
  const { page, requests, model, bridge } = await mount(
    'edit',
    { id: 'math', directory: 'leaf' },
    (url, o) => {
      if (url.pathname.endsWith('/submit')) return { status: ++submits === 1 ? 503 : 200, body: {} }
      if (url.pathname.endsWith('/resources') && o.method === 'POST')
        return { body: { id: 'new', revision: 2, short_code: '1000000003', state: 'draft' } }
    },
  )
  page.context!.fill({
    category: 'cat',
    origin: 'unknown',
    title: 'Notes',
    teacher: 'teacher',
    term: 'term',
    tags: 'Alpha, alpha, Beta',
    attr_year: '2025',
  })
  await page.perform('choose')
  expect(requests.at(-1)!.url).toContain('/schools/west/resources/duplicates?')
  expect(new URL(requests.at(-1)!.url).searchParams.get('sha256')).toBe(sha256)
  expect(model().duplicates).toEqual(['1000000002'])
  await Promise.all([page.perform('submit'), page.perform('submit')])
  expect(model().uncertain).toBe(true)
  await page.perform('retryWrite')
  const saves = requests.filter((o) => o.method === 'POST' && o.url.endsWith('/resources'))
  expect(saves).toHaveLength(1)
  expect(JSON.parse(new TextDecoder().decode(saves[0].data))).toMatchObject({
    directory_id: 'leaf',
    teacher_id: 'teacher',
    term_id: 'term',
    attributes: { year: 2025 },
    tags: ['Alpha', 'Beta'],
    media_asset_ids: ['new'],
  })
  const posts = requests.filter((o) => o.url.endsWith('/submit'))
  expect(posts).toHaveLength(2)
  expect(posts[0].header['idempotency-key']).toBe(posts[1].header['idempotency-key'])
  expect(bridge.navigateBack).toHaveBeenCalledOnce()
  page.onUnload()
})

it('preserves associations and attachment order on draft save and blocks malformed inputs or missing capability', async () => {
  const { page, requests } = await mount('edit', { code: row.short_code })
  page.context!.fill({ attr_year: '1.25' })
  await page.perform('draft')
  expect(requests.some((o) => o.method === 'PUT')).toBe(false)
  page.context!.fill({ attr_year: '2026', course: 'tampered', directory: 'tampered' })
  await page.perform('draft')
  const writes = requests.filter((o) => o.method === 'PUT')
  expect(writes).toHaveLength(1)
  expect(JSON.parse(new TextDecoder().decode(writes[0].data))).toMatchObject({
    course_id: 'math',
    directory_id: 'leaf',
    access: 'restricted',
    expected_revision: 7,
    attributes: { year: 2026 },
    media_asset_ids: ['asset'],
  })
  expect(requests.some((o) => o.url.endsWith('/submit'))).toBe(false)
  page.onUnload()
  vi.resetModules()
  const off = await mount('edit', {}, (url) =>
    url.pathname.endsWith('/meta') ? { body: { ...meta, upload_enabled: false } } : undefined,
  )
  await off.page.perform('choose')
  expect(off.requests.some((o) => new URL(o.url).pathname.endsWith('/uploads'))).toBe(false)
  off.page.onUnload()
})

const binary = (purpose: string) => ({
  body: new TextEncoder().encode('hello').buffer,
  headers: {
    'Content-Type': 'text/plain',
    'Cache-Control': 'no-store',
    'X-StuHelper-Delivery-Purpose': purpose,
  },
})
it('renders text in memory, rejects downgraded exports and clears bytes on background', async () => {
  const { page, model, bridge, writeFileSync, clearViews } = await mount(
    'detail',
    { code: row.short_code },
    (url) => {
      if (url.pathname.endsWith('/download-ticket'))
        return {
          body: { download_path: '/api/v1/resources/1000000001/files/f1/download?ticket=t' },
        }
      if (/\/(preview|download)$/.test(url.pathname)) return binary('memory_only')
    },
  )
  await page.perform('preview', { id: 'f1' })
  expect(model().preview).toMatchObject({ text: 'hello' })
  await page.perform('download', { id: 'f1' })
  expect(bridge.downloadFile).not.toHaveBeenCalled()
  expect(bridge.openDocument).not.toHaveBeenCalled()
  expect(writeFileSync).not.toHaveBeenCalled()
  clearViews('background')
  expect(page.model?.preview ?? null).toBeNull()
  page.onUnload()
})

it('blocks locked previews before opening bytes, and ignores a late picker result after leaving', async () => {
  const detail = await mount('detail', { code: row.short_code }, () => ({
    body: { ...row, entitlement: { unlocked: false, covered_by_plan: false } },
  }))
  await detail.page.perform('preview', { id: 'f1' })
  expect(detail.requests).toHaveLength(1)
  expect(detail.model().locked).toBe(true)
  detail.page.onUnload()
  vi.resetModules()
  const { page, requests } = await mount('edit', { id: 'math' })
  const pending = page.perform('choose')
  page.onUnload()
  await pending
  expect(requests.some((o) => new URL(o.url).pathname.endsWith('/uploads'))).toBe(false)
})

function previewCanvas() {
  const png = Uint8Array.from(
    Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+rWkAAAAAASUVORK5CYII=',
      'base64',
    ),
  )
  const drawImage = vi.fn()
  const canvas = {
    width: 0,
    height: 0,
    getContext: () => ({ drawImage }),
    createImage: vi.fn(() => ({
      width: 1,
      height: 1,
      onload: () => {},
      onerror: () => {},
      set src(value: string) {
        if (value) queueMicrotask(() => this.onload())
      },
    })),
  }
  const bridgeOverrides = {
    arrayBufferToBase64: (data: ArrayBuffer) => Buffer.from(data).toString('base64'),
    createSelectorQuery: () => ({
      select() {
        return this
      },
      fields() {
        return this
      },
      exec(cb: (frames: unknown[]) => void) {
        cb([{ node: canvas, width: 320 }])
      },
    }),
  }
  return { png, canvas, drawImage, bridgeOverrides }
}

it('requests only one PDF page at a time and clears the memory canvas on revocation', async () => {
  const pages: string[] = []
  const pdf = { ...file, mime_type: 'application/pdf', size_bytes: 48 * 1024 ** 2 }
  const { page, writeFileSync, bridge, model, clearViews } = await mount(
    'detail', { code: row.short_code, school: 'west' }, (url) => {
      if (!url.pathname.endsWith('/preview'))
        return { body: { ...row, version: { ...row.version, files: [pdf] } } }
      expect(url.searchParams.get('school')).toBe('west')
      pages.push(url.searchParams.get('pdf_page')!)
      return {
        body: png.buffer,
        headers: {
          'X-StuHelper-Delivery-Purpose': 'memory_only',
          'Cache-Control': 'no-store',
          'Content-Type': 'image/png',
          'X-StuHelper-PDF-Pages': '12',
        },
      }
    },
  )
  const { png, canvas, drawImage, bridgeOverrides } = previewCanvas()
  Object.assign(wx, bridgeOverrides)
  await page.perform('preview', { id: file.id })
  expect(model().preview).toMatchObject({ page: 1, pages: 12, image: true })
  await page.perform('next')
  page.context!.fill({ pageNumber: '12' })
  await page.perform('jump')
  await page.perform('prev')
  expect(model().preview).toMatchObject({ page: 11, pages: 12 })
  page.context!.fill({ pageNumber: '13' })
  await page.perform('jump')
  expect(pages).toEqual(['1', '2', '12', '11'])
  expect(drawImage).toHaveBeenCalledTimes(4)
  expect(writeFileSync).not.toHaveBeenCalled()
  expect(bridge.openDocument).not.toHaveBeenCalled()
  expect(JSON.stringify(model())).not.toContain('base64')
  clearViews('background')
  expect(canvas.width).toBe(0)
  expect(page.model?.preview ?? null).toBeNull()
  page.onUnload()
})

it.each(['', '1,2', '0', '10001', '1.2'])(
  'refuses an invalid PDF page count before decoding (%s)',
  async count => {
    const pdf = { ...file, mime_type: 'application/pdf' }
    const { page, writeFileSync } = await mount('detail', { code: row.short_code }, (url) =>
      url.pathname.endsWith('/preview')
        ? {
            body: png.buffer,
            headers: {
              'X-StuHelper-Delivery-Purpose': 'memory_only',
              'Cache-Control': 'no-store',
              'Content-Type': 'image/png',
              'X-StuHelper-PDF-Pages': count,
            },
          }
        : { body: { ...row, version: { ...row.version, files: [pdf] } } },
    )
    const { png, canvas, bridgeOverrides } = previewCanvas()
    Object.assign(wx, bridgeOverrides)
    await page.perform('preview', { id: file.id })
    expect(canvas.createImage).not.toHaveBeenCalled()
    expect(writeFileSync).not.toHaveBeenCalled()
    page.onUnload()
  },
)

it('preflights image dimensions and MIME before allocating a canvas, clears the frame on disposal', async () => {
  const { png, canvas, drawImage, bridgeOverrides } = previewCanvas()
  const imageFile = { ...file, mime_type: 'image/png', size_bytes: png.length }
  const { page, writeFileSync, bridge, model } = await mount(
    'detail',
    { code: row.short_code },
    (url) =>
      url.pathname.endsWith('/preview')
        ? {
            body: png.buffer,
            headers: {
              'X-StuHelper-Delivery-Purpose': 'memory_only',
              'Cache-Control': 'no-store',
              'Content-Type': 'image/png',
            },
          }
        : { body: { ...row, version: { ...row.version, files: [imageFile] } } },
  )
  // mount installs a fresh wx bridge.
  Object.assign(wx, bridgeOverrides)
  await page.perform('preview', { id: file.id })
  expect(drawImage).toHaveBeenCalledOnce()
  expect(JSON.stringify(model())).not.toContain('base64')
  expect(writeFileSync).not.toHaveBeenCalled()
  expect(bridge.downloadFile).not.toHaveBeenCalled()
  await page.perform('close')
  expect(canvas.width).toBe(0)
  new DataView(png.buffer).setUint32(16, 65000)
  await page.perform('preview', { id: file.id })
  expect(canvas.createImage).toHaveBeenCalledOnce()
  page.onUnload()
})

it('packages files selected across pages in the URI school and clears the export after sharing', async () => {
  const second = {
    ...row,
    id: 'another',
    short_code: '1000000003',
    version: { ...row.version, files: [{ ...file, id: 'f2' }] },
  }
  const { page, requests, bridge, writeFileSync, unlink } = await mount('browse', {}, (url) => {
    if (url.pathname.endsWith('/resources'))
      return {
        body: url.searchParams.has('cursor')
          ? { items: [second] }
          : { items: [row], next_cursor: 'next' },
      }
    if (url.pathname.endsWith('/packages'))
      return {
        body: {
          id: 'bundle',
          download_path: '/api/v1/schools/west/resources/packages/bundle/download?ticket=ok',
        },
      }
    if (url.pathname.endsWith('/download')) return binary('explicit_export')
  })
  await page.perform('batch')
  page.context!.fill({}, { f1: true })
  await page.perform('selection')
  await page.perform('more')
  page.context!.fill({}, { f2: true })
  await page.perform('selection')
  await page.perform('zip')
  const zip = requests.find((o) => o.url.endsWith('/west/resources/packages'))!
  expect(JSON.parse(new TextDecoder().decode(zip.data))).toEqual({ file_ids: ['f1', 'f2'] })
  expect(writeFileSync).toHaveBeenCalledOnce()
  const filePath = writeFileSync.mock.calls[0][0]
  expect(bridge.shareFileMessage).toHaveBeenCalledWith({ filePath, fileName: 'StuHelper.zip' })
  expect(unlink).toHaveBeenCalledWith({ filePath })
  page.onUnload()
})

it('requires confirmation for a withdrawal with a draft and submits the revision once', async () => {
  const { page, requests, bridge } = await mount('browse', { mine: '1' }, () => ({
    body: { items: [{ ...row, version: { ...row.version, state: 'draft' } }] },
  }))
  bridge.showModal
    .mockResolvedValueOnce({ confirm: false })
    .mockResolvedValueOnce({ confirm: true })
  await page.perform('withdraw', { id: row.id })
  expect(requests.filter((o) => o.method === 'POST')).toHaveLength(0)
  await page.perform('withdraw', { id: row.id })
  const { t } = await import('../../runtime/i18n')
  expect(bridge.showModal).toHaveBeenCalledWith(
    expect.objectContaining({
      title: t('resources.confirmWithdrawWithDraft'),
      content: t('resources.confirmWithdrawWithDraftDetail', { title: row.version.title }),
    }),
  )
  const writes = requests.filter((o) => o.method === 'POST')
  expect(writes).toHaveLength(1)
  expect(JSON.parse(new TextDecoder().decode(writes[0].data))).toEqual({
    expected_revision: row.revision,
  })
  page.onUnload()
})

it('retains upload order and requires renewed consent after a changed upload licence', async () => {
  let next = false
  const { page, requests, model, bridge } = await mount('edit', { id: 'math' }, (url, o) => {
    if (url.pathname.endsWith('/meta'))
      return {
        body: {
          ...meta,
          upload_license: {
            slug: 'upload-license',
            version: next ? 'v2' : 'v1',
            digest: next ? 'b'.repeat(64) : sha256,
          },
        },
      }
    if (o.method === 'POST' && url.pathname.endsWith('/resources')) {
      if (!next) {
        next = true
        return { status: 409, body: { code: 'conflict' } }
      }
      return { body: { id: 'id', short_code: row.short_code, state: 'draft', revision: 1 } }
    }
  })
  page.context!.fill({ title: 'Notes', category: 'cat' }, { accepted: true })
  await page.perform('choose')
  await page.perform('draft')
  expect(model()).toMatchObject({ license: { version: 'v2' }, files: ['notes.txt'] })
  expect(page.context!.flags.accepted).toBe(false)
  await page.perform('draft')
  expect(bridge.navigateBack).not.toHaveBeenCalled()
  page.context!.fill({}, { accepted: true })
  await page.perform('draft')
  expect(bridge.navigateBack).toHaveBeenCalledOnce()
  expect(requests.filter((o) => o.url.includes('/media/uploads'))).toHaveLength(1)
  const saves = requests.filter((o) => o.method === 'POST' && o.url.endsWith('/resources'))
  expect(JSON.parse(new TextDecoder().decode(saves[1].data))).toMatchObject({
    upload_license_version: 'v2',
    upload_license_digest: 'b'.repeat(64),
  })
  page.onUnload()
})

it('refreshes the revision after an edit conflict, keeps local fields and retries with a fresh key', async () => {
  let writes = 0
  const { page, requests } = await mount('edit', { code: row.short_code }, (url, o) => {
    if (url.pathname.endsWith('/me/resources')) return { body: { items: [{ ...row, revision: writes ? 9 : 7 }] } }
    if (o.method === 'PUT') return ++writes === 1 ? { status: 409, body: { code: 'conflict' } } : { body: { id: row.id, revision: 10 } }
  })
  page.context!.fill({ title: 'Edited locally' })
  await page.perform('draft')
  await page.perform('draft')
  const saves = requests.filter((o) => o.method === 'PUT')
  expect(saves.map((o) => JSON.parse(new TextDecoder().decode(o.data)))).toMatchObject([
    { expected_revision: 7, title: 'Edited locally' }, { expected_revision: 9, title: 'Edited locally' },
  ])
  expect(saves[0].header['idempotency-key']).not.toBe(saves[1].header['idempotency-key'])
  page.onUnload()
})

it.each([
  { route: 'legalReading', slug: 'upload-license' },
  { route: 'resource', code: '1000000002' },
])('keeps the upload draft when onHide precedes navigateTo success for $route', async (dataset) => {
  const { page, bridge, model, requests } = await mount('edit', { id: 'math' }, (url, o) => {
    if (o.method === 'POST' && url.pathname.endsWith('/resources'))
      return { body: { id: 'draft', revision: 1 } }
  })
  const context = page.context!
  const form = { title: 'My notes', description: 'In progress', category: 'cat', origin: 'unknown' }
  context.fill(form)
  await page.perform('choose')
  bridge.navigateTo.mockImplementationOnce(async () => {
    page.onHide()
  })
  await page.link({ currentTarget: { dataset } } as unknown as Parameters<typeof page.link>[0])
  expect(bridge.navigateTo).toHaveBeenCalledOnce()
  expect(context.signal.aborted).toBe(false)
  page.onShow()
  expect(page.reading).toBe(false)
  expect(page.context).toBe(context)
  expect(context.form).toMatchObject(form)
  expect(model().files).toEqual(['notes.txt'])
  await page.perform('draft')
  const save = requests.find((o) => o.method === 'POST' && o.url.endsWith('/resources'))!
  expect(JSON.parse(new TextDecoder().decode(save.data))).toMatchObject({
    title: form.title, description: form.description, media_asset_ids: ['new'],
  })
  expect(requests.filter((o) => o.url.includes('/media/uploads'))).toHaveLength(1)
  page.onUnload()
})

it('does not preserve an upload when the reading route is disabled', async () => {
  const { page, bridge } = await mount('edit', { id: 'math' })
  const context = page.context!
  const { session } = await import('../../runtime/session')
  session.capabilities = session.capabilities.filter((name) => name !== 'legal')
  await page.link({
    currentTarget: { dataset: { route: 'legalReading', slug: 'upload-license' } },
  } as unknown as Parameters<typeof page.link>[0])
  expect(bridge.navigateTo).not.toHaveBeenCalled()
  expect(page.reading).toBe(false)
  page.onHide()
  expect(context.signal.aborted).toBe(true)
  page.onUnload()
})

it('treats picker cancellation as a no-op, falls back on WASM failure and cleans a failed reading navigation', async () => {
  vi.stubGlobal('WXWebAssembly', { instantiate: async () => { throw new Error('unavailable') } })
  const { page, requests, bridge } = await mount('edit', { id: 'math' })
  const choose = vi.spyOn(bridge, 'chooseMessageFile')
  choose.mockRejectedValueOnce({ errMsg: 'chooseMessageFile:fail cancel' })
  await page.perform('choose')
  expect(bridge.showToast).not.toHaveBeenCalled()
  expect(page.context?.picking).toBe(false)
  expect(requests.some((o) => new URL(o.url).pathname.endsWith('/uploads'))).toBe(false)
  await page.perform('choose')
  const request = requests.find((o) => new URL(o.url).pathname.endsWith('/uploads'))!
  expect(JSON.parse(new TextDecoder().decode(request.data))).not.toHaveProperty('expected_sha256')
  bridge.navigateTo.mockRejectedValueOnce({ errMsg: 'navigateTo:fail' })
  const context = page.context!
  context.fill({ title: 'Private draft' })
  expect(page.model?.files).toEqual(['notes.txt'])
  await page.link({ currentTarget: { dataset: { route: 'legalReading', slug: 'license' } } } as unknown as Parameters<typeof page.link>[0])
  expect(bridge.navigateTo).toHaveBeenCalledOnce()
  expect(page.reading).toBe(false)
  expect(context.signal.aborted).toBe(false)
  page.onHide()
  expect(context.signal.aborted).toBe(true)
  expect(page.context).toBeUndefined()
  expect(page.model).toBeUndefined()
  page.onUnload()
})
