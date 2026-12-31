import { expect, it, vi } from 'vitest'
import { deferred } from '../../test-utils/deferred'
import { GuardChallengeCoordinator, HttpClient, type HttpClientOptions } from './http'
import { isAllowedPreviewPath } from './index'
import { createWechatTransport, type WechatRequestOptions } from './miniprogram'

const session = '/api/v1/auth/session'
const preview = '/api/v1/admin/reviews/files/abc/preview'
const reveal = '/api/v1/admin/reviews/abc/author-reveal'
const denied = () => Response.json({ code: 'unauthorized' }, { status: 401 })
function setup(options: Partial<HttpClientOptions>) {
  const onAuthError = vi.fn()
  const client = new HttpClient({
    baseUrl: 'https://example.test',
    scope: () => ({ principal: 'user', locale: 'ar-EG', school: 'east' }),
    authMode: 'bearer',
    getAccessToken: () => 'old',
    onAuthError,
    ...options,
  })
  return { client, onAuthError }
}

it('uses the same preview paths for shared callers and the HTTP client', async () => {
  const transport = vi.fn(async () => new Response('ok', { headers: { 'Content-Type': 'text/plain' } }))
  const { client } = setup({ transport })
  const signal = new AbortController().signal
  for (const path of [
    preview,
    '/api/v1/admin/profiles/a-b/pending-avatar',
    '/api/v1/admin/teacher-homepage/requests/a-b/photo',
    '/api/v1/schools/east/teachers/1234567890/homepage/photo',
    '/api/v1/schools/east/wiki/me/drafts/a/images/b',
    '/api/v1/admin/community/posts/a/images/b/preview',
  ]) {
    expect(isAllowedPreviewPath(path)).toBe(true)
    await expect(client.preview(path, signal)).resolves.toBeInstanceOf(Blob)
  }
  transport.mockClear()
  for (const path of [
    preview.replace('/preview', '/download'), preview + '?ticket=x', preview + '#fragment',
    '/api/v1/admin/profiles/a%2Fb/pending-avatar', '/api/v1/admin/profiles/../pending-avatar',
    'https://example.test' + preview,
  ]) {
    expect(isAllowedPreviewPath(path)).toBe(false)
    await expect(client.preview(path, signal)).rejects.toMatchObject({ status: 400 })
  }
  expect(transport).not.toHaveBeenCalled()
})

it('shares a single rotation across JSON, audited reveal and preview; retries the same body once', async () => {
  const value = deferred<string>()
  const refresh = vi.fn(() => value.promise)
  const bodies: string[] = []
  const transport = vi.fn(async (request: Request) => {
    expect(request.credentials).toBe('omit')
    expect(request.headers.get('Accept-Language')).toBe('ar-EG')
    expect(request.headers.has('X-CSRF-Token')).toBe(false)
    if (request.method === 'POST') bodies.push(await request.text())
    if (request.headers.get('Authorization') === 'Bearer old') return denied()
    expect(request.headers.get('Authorization')).toBe('Bearer fresh')
    return request.url.endsWith(preview)
      ? new Response('preview', { headers: { 'Content-Type': 'text/plain' } })
      : Response.json({ id: 'ok' })
  })
  const { client, onAuthError } = setup({ transport, refreshAccessToken: refresh })
  const calls = Promise.all([
    client.api().GET(session),
    client.preview(preview, new AbortController().signal),
    client.revealAuthor(reveal, 'audit'),
  ])
  await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1))
  value.resolve('fresh')
  const [json, file] = await calls
  expect(json.data?.id).toBe('ok')
  expect(await file.text()).toBe('preview')
  expect(bodies).toEqual(['{"reason":"audit"}', '{"reason":"audit"}'])
  expect(transport).toHaveBeenCalledTimes(6)
  expect(refresh).toHaveBeenCalledTimes(1)
  expect(onAuthError).not.toHaveBeenCalled()
})

it('clears exactly once on failed refresh and never recursively refreshes token endpoints', async () => {
  const refresh = vi.fn(async () => null)
  const { client, onAuthError } = setup({
    transport: async () => denied(),
    refreshAccessToken: refresh,
  })
  client.cache.set('private', 'tag', 'body')
  const requests = Array.from({ length: 3 }, () => client.api().GET(session))
  const settled = await Promise.allSettled(requests)
  expect(settled.every((s) => s.status === 'rejected')).toBe(true)
  expect(refresh).toHaveBeenCalledTimes(1)
  expect(onAuthError).toHaveBeenCalledTimes(1)
  expect(onAuthError).toHaveBeenCalledWith(401)
  expect(client.cache.size).toBe(0)
  await expect(
    client.api().POST('/api/v1/auth/tokens/refresh', { body: { refresh_token: 'refresh' } }),
  ).rejects.toMatchObject({ status: 401 })
  expect(refresh).toHaveBeenCalledTimes(1)
})

it('does not let stale refresh completions replay requests or clear a new session', async () => {
  const value = deferred<string>()
  const refresh = vi.fn((signal: AbortSignal) => {
    signal.throwIfAborted()
    return value.promise
  })
  const transport = vi.fn(async () => denied())
  const { client, onAuthError } = setup({ transport, refreshAccessToken: refresh })
  const old = client.api().GET(session)
  await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1))
  client.clear()
  expect(refresh.mock.calls[0][0].aborted).toBe(true)
  client.cache.set('new', 'tag', 'new')
  value.resolve('stale')
  await expect(old).rejects.toMatchObject({ name: 'AbortError' })
  expect(transport).toHaveBeenCalledTimes(1)
  expect(onAuthError).not.toHaveBeenCalled()
  expect(client.cache.size).toBe(1)
})

it('retains ETags, rate limits and 401/403 handling on buffered WeChat responses', async () => {
  const statuses = [200, 304, 429, 401, 200, 403]
  const headers: Record<string, string>[] = []
  const transport = createWechatTransport({
    request(options) {
      headers.push(options.header)
      const statusCode = statuses.shift()!
      const data = new TextEncoder().encode('{"id":"abc"}').buffer
      queueMicrotask(() =>
        options.success({
          statusCode,
          data,
          header: { ETag: '"v1"', 'Retry-After': '60', 'Content-Type': 'application/json' },
        }),
      )
      return { abort() {} }
    },
  })
  const { client, onAuthError } = setup({ transport, refreshAccessToken: async () => 'new' })
  vi.stubGlobal('ReadableStream', undefined)
  try {
    expect((await client.api().GET(session)).data?.id).toBe('abc')
    expect((await client.api().GET(session)).data?.id).toBe('abc')
    expect(headers[1]['if-none-match']).toBe('"v1"')
    await expect(client.api().GET(session)).rejects.toMatchObject({ status: 429 })
    expect(client.rate.remaining()).toBeGreaterThan(0)
    await client.api().GET(session)
    expect(headers[4].authorization).toBe('Bearer new')
    await expect(client.api().GET(session)).rejects.toMatchObject({ status: 403 })
    expect(client.cache.size).toBe(0)
    expect(onAuthError).toHaveBeenCalledWith(403)
  } finally {
    vi.unstubAllGlobals()
  }
})

it('bridges 4 MiB ArrayBuffer chunks through POST + PATCH override and cancels RequestTask', async () => {
  const chunks: number[] = []
  const abort = vi.fn()
  let started = false
  const transport = createWechatTransport({
    request(options: WechatRequestOptions) {
      if (options.method === 'GET') {
        started = true
        return { abort }
      }
      expect(options.method).toBe('POST')
      expect(options.header['X-HTTP-Method-Override']).toBe('PATCH')
      const offset = Number(options.header['upload-offset'])
      chunks.push(options.data!.byteLength)
      const data = new TextEncoder().encode(
        JSON.stringify({ uploaded_bytes: offset + options.data!.byteLength }),
      ).buffer
      queueMicrotask(() =>
        options.success({ statusCode: 200, header: { 'Content-Type': 'application/json' }, data }),
      )
      return { abort }
    },
  })
  const { client } = setup({ transport })
  const controller = new AbortController()
  const block = 4 * 1024 * 1024
  const chunkReader = vi.fn((_offset: number, size: number) => new ArrayBuffer(size))
  await client.upload({
    file: { size: block + 7 },
    chunkReader,
    signal: controller.signal,
    id: 'item',
    offset: 0,
    progress: vi.fn(),
  })
  expect(chunks).toEqual([block, 7])
  expect(chunkReader.mock.calls).toEqual([
    [0, block],
    [block, 7],
  ])
  const request = client.api().GET(session, { signal: controller.signal })
  await vi.waitFor(() => expect(started).toBe(true))
  controller.abort()
  await expect(request).rejects.toMatchObject({ name: 'AbortError' })
  expect(abort).toHaveBeenCalledTimes(1)
})

it.each(['image/png', 'image/jpeg', 'image/webp', 'application/octet-stream'])(
  'preserves raw binary bytes for %s uploads in createWechatTransport',
  async (contentType) => {
    const raw = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0xff, 0x00, 0xfe])
    let received: Uint8Array | undefined
    const transport = createWechatTransport({
      request(options: WechatRequestOptions) {
        received = new Uint8Array(options.data!)
        queueMicrotask(() =>
          options.success({
            statusCode: 200,
            header: { 'Content-Type': 'application/json' },
            data: new TextEncoder().encode('{"ok":true}').buffer,
          }),
        )
        return { abort() {} }
      },
    })
    const res = await transport(
      new Request('https://example.test/api/v1/ext/upload', {
        method: 'POST',
        headers: { 'Content-Type': contentType },
        body: raw.buffer.slice(0),
      }),
    )
    expect(res.status).toBe(200)
    expect(Array.from(received ?? [])).toEqual(Array.from(raw))
  },
)

it('merges extraHeaders without overriding built-ins and refreshes them on challenge retry', async () => {
  let passToken = ''
  const seen: Array<{ path: string; pass: string | null; auth: string | null; lang: string | null; csrf: string | null }> = []
  const transport = vi.fn(async (request: Request) => {
    const url = new URL(request.url)
    seen.push({
      path: url.pathname,
      pass: request.headers.get('X-Ext-Pass'),
      auth: request.headers.get('Authorization'),
      lang: request.headers.get('Accept-Language'),
      csrf: request.headers.get('X-CSRF-Token'),
    })
    if (url.pathname === session && !request.headers.get('X-Ext-Pass')) {
      return new Response(null, { status: 403, headers: { 'X-Guard-Challenge': 'required' } })
    }
    if (url.pathname === preview) {
      return new Response('img', { headers: { 'Content-Type': 'text/plain' } })
    }
    if (url.pathname.endsWith('/calendar.ics')) {
      return new Response('BEGIN:VCALENDAR', { headers: { 'Content-Type': 'text/calendar', 'Cache-Control': 'no-store', 'X-StuHelper-Delivery-Purpose': 'explicit_export' } })
    }
    return Response.json({ id: 'ok' })
  })
  const { client } = setup({
    transport,
    getAccessToken: () => 'live-access',
    guard: new GuardChallengeCoordinator(async () => {
      passToken = 'pass-after-challenge'
      return 'retry'
    }),
    extraHeaders: () => ({
      ...(passToken ? { 'X-Ext-Pass': passToken } : {}),
      'X-Ext-Mode': 'header',
      Authorization: 'Bearer spoofed',
      'Accept-Language': 'fr-FR',
      'X-CSRF-Token': 'spoofed-csrf',
    }),
  })
  const res = await client.api().GET(session)
  expect(res.data?.id).toBe('ok')
  await client.preview(preview, new AbortController().signal)
  await client.downloadBlob('/api/v1/me/schedule/terms/01950000-0000-7000-8000-000000000001/calendar.ics', new AbortController().signal)
  expect(seen).toEqual([
    { path: session, pass: null, auth: 'Bearer live-access', lang: 'ar-EG', csrf: null },
    { path: session, pass: 'pass-after-challenge', auth: 'Bearer live-access', lang: 'ar-EG', csrf: null },
    { path: preview, pass: 'pass-after-challenge', auth: 'Bearer live-access', lang: 'ar-EG', csrf: null },
    {
      path: '/api/v1/me/schedule/terms/01950000-0000-7000-8000-000000000001/calendar.ics',
      pass: 'pass-after-challenge',
      auth: 'Bearer live-access',
      lang: 'ar-EG',
      csrf: null,
    },
  ])
})

it('blocks missing, ambiguous or memory-only export authorization', async () => {
  for (const purpose of [undefined, 'unknown', 'memory_only', 'public_cacheable', 'explicit_export, memory_only']) {
    const headers = new Headers({ 'Cache-Control': 'no-store' })
    if (purpose) headers.set('X-StuHelper-Delivery-Purpose', purpose)
    const { client } = setup({ transport: async () => new Response('private', { headers }) })
    const path = '/api/v1/me/schedule/terms/01950000-0000-7000-8000-000000000001/calendar.ics'
    await expect(client.downloadBlob(path, new AbortController().signal)).rejects.toMatchObject({ name: 'DeliveryError' })
  }
})

const sseHeaders = { 'Content-Type': 'text/event-stream; charset=utf-8', 'Cache-Control': 'private, no-store' }
function eventsFixture(authMode: HttpClientOptions['authMode'] = 'bearer') {
  const start = deferred<WechatRequestOptions>()
  let chunk!: (res: { data: ArrayBuffer }) => void
  let headers!: (res: { header: Record<string, string>; statusCode?: number }) => void
  const abort = vi.fn()
  const transport = createWechatTransport({
    request(options) {
      start.resolve(options)
      return {
        abort,
        onHeadersReceived(fn) { headers = fn },
        onChunkReceived(fn) { chunk = fn },
      }
    },
  })
  const { client } = setup({ transport, authMode })
  const bytes: number[] = []
  const pending = client.api(undefined, {
    requireNoStore: true,
    onEventChunk: (part) => bytes.push(...part),
  }).POST('/api/v1/auth/sessions/revoke-others', {
    headers: { Accept: 'text/event-stream' }, parseAs: 'arrayBuffer',
  })
  return {
    client, pending, abort, bytes, started: start.promise,
    send: (...data: number[]) => chunk({ data: new Uint8Array(data).buffer }),
    start: (statusCode?: number, header = sseHeaders) => headers({ header, statusCode }),
  }
}

it('delivers only authorized event bytes incrementally and drops late chunks on session change', async () => {
  const f = eventsFixture()
  const task = await f.started
  expect(task.enableChunked).toBe(true)
  f.start(200)
  f.send(226, 130)
  f.send(172)
  expect(f.bytes).toEqual([226, 130, 172])
  f.client.clear()
  f.send(65)
  await expect(f.pending).rejects.toMatchObject({ name: 'AbortError' })
  expect(f.abort).toHaveBeenCalledOnce()
  expect(f.bytes).toHaveLength(3)
})

it('streams on hosts with headers alone once the origin confirms a full success', async () => {
  const f = eventsFixture()
  const task = await f.started
  const header = { ...sseHeaders, 'X-StuHelper-Stream-Status': '200' }
  f.start(undefined, header)
  f.send(65)
  expect(f.bytes).toEqual([65])
  task.success({ statusCode: 200, header, data: new ArrayBuffer(0) })
  await f.pending
  expect(f.bytes).toEqual([65])
})

it.each([206, 307, 403])('ignores the stream marker on an actual %i response', async statusCode => {
  const f = eventsFixture()
  const task = await f.started
  const header = { ...sseHeaders, 'X-StuHelper-Stream-Status': '200' }
  f.start(statusCode, header)
  f.send(65)
  expect(f.bytes).toEqual([])
  task.success({ statusCode, header, data: new ArrayBuffer(0) })
  await expect(f.pending).rejects.toThrow()
  expect(f.bytes).toEqual([])
})

it.each(['cookie', 'bearer'] as const)('defers %s chunks until final status in hosts with no early status code', async authMode => {
  const f = eventsFixture(authMode)
  const task = await f.started
  f.start()
  f.send(65)
  expect(f.bytes).toEqual([])
  task.success({ statusCode: 200, header: sseHeaders, data: new ArrayBuffer(0) })
  await f.pending
  expect(f.bytes).toEqual([65])
  task.fail({ errMsg: 'late' })
  f.send(66)
  expect(f.bytes).toEqual([65])
})

it.each(['private', 'private, x=",no-store,"', 'no-store-later'])(
  'withholds chunks, evicts old validators and rejects a bad response policy %s',
  async (policy) => {
    const f = eventsFixture()
    const task = await f.started
    const header = { ...sseHeaders, 'Cache-Control': policy }
    f.start(200, header)
    f.send(42)
    task.success({ statusCode: 200, header, data: new ArrayBuffer(0) })
    await expect(f.pending).rejects.toThrow(new TypeError('Missing no-store response policy'))
    expect(f.bytes).toEqual([])
    const requests: Request[] = []
    const { client } = setup({ transport: async r => {
      requests.push(r)
      return Response.json({ id: 'one' }, { headers: { ETag: '"a"', 'Cache-Control': 'private' } })
    } })
    await client.api().GET(session)
    expect(client.cache.size).toBe(1)
    await expect(client.api(undefined, { requireNoStore: true }).GET(session)).rejects.toThrow()
    expect(requests.at(-1)?.headers.has('If-None-Match')).toBe(false)
    expect(client.cache.size).toBe(0)
  },
)

it.each([['Location', '/redirect'], ['Content-Range', 'bytes 0-2/3'], ['Content-Type', 'text/plain']] as const)(
  'refuses event streams with disallowed %s',
  async (name, value) => {
    const f = eventsFixture()
    const task = await f.started
    const header = { ...sseHeaders, [name]: value }
    f.start(200, header)
    f.send(42)
    task.success({ statusCode: 200, header, data: new ArrayBuffer(0) })
    await expect(f.pending).rejects.toMatchObject({ status: 403, code: 'forbidden' })
    expect(f.bytes).toEqual([])
  },
)

it.each([['memory_only',false],['public_cacheable',false],['explicit_export',true]] as const)(
  'only streams a user export with the explicit purpose (%s)',
  async (purpose, permitted) => {
    const header = { 'X-StuHelper-Delivery-Purpose': purpose, 'Cache-Control': 'no-store' }
    const written: number[] = []
    const transport = createWechatTransport({
      request(options) {
        expect(options.enableChunked).toBe(true)
        expect(options.redirect).toBe('manual')
        queueMicrotask(() => options.success({ statusCode:200, header, data:new ArrayBuffer(0) }))
        return {
          abort() {},
          onHeadersReceived(send) { send({ statusCode:200, header }) },
          onChunkReceived(send) { send({data: new Uint8Array([1,2]).buffer}) },
        }
      },
    })
    const { client } = setup({ transport })
    const pending = client.api(undefined, {
      requireNoStore: true,
      onExportChunk: part => written.push(...part),
    }).GET('/api/v1/resources/{short_code}/files/{file_id}/download', {
      params: { path: { short_code:'1234567890',file_id:'file' }, query: {ticket:'example'} },
      parseAs: 'arrayBuffer',
    })
    if (permitted) await pending
    else await expect(pending).rejects.toMatchObject({ name: 'DeliveryError' })
    expect(written).toEqual(permitted ? [1,2] : [])
  },
)
