import { expect, it, vi } from 'vitest'
import { deferred } from '../../test-utils/deferred'
import { GuardChallengeCoordinator, HttpClient, type HttpClientOptions } from './http'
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
      return new Response('BEGIN:VCALENDAR', { headers: { 'Content-Type': 'text/calendar', 'X-StuHelper-Delivery-Purpose': 'explicit_export' } })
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
    await expect(client.downloadBlob(path, new AbortController().signal)).rejects.toMatchObject({ status: 403 })
  }
})
