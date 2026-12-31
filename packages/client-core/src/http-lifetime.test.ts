import { QueryObserver } from '@tanstack/query-core'
import { expect, it, vi } from 'vitest'
import { deferred } from '../../test-utils/deferred'
import {
  createScopedQueryClient,
  DeliveryError,
  GuardChallengeCoordinator,
  HttpClient,
  type HttpClientOptions,
} from './index'
import { createWechatTransport, type WechatRequestOptions } from './miniprogram'

const schools = '/api/v1/schools'
const calendar = '/api/v1/me/schedule/terms/abc/calendar.ics'
const preview = '/api/v1/groups/images/abc'
const challenge = (mode = 'member') =>
  new Response(null, { status: 403, headers: { 'X-Guard-Challenge': 'mode=' + mode } })
function client(transport: HttpClientOptions['transport'], options: Partial<HttpClientOptions> = {}) {
  return new HttpClient({
    baseUrl: 'https://example.test',
    scope: () => ({ principal: 'member', school: 'east', locale: 'en-US' }),
    onAuthError: vi.fn(),
    transport,
    ...options,
  })
}

function wechat(options: Partial<HttpClientOptions> = {}) {
  let headers!: (response: { statusCode?: number; header: Record<string, string> }) => void
  const tasks: WechatRequestOptions[] = []
  const abort = vi.fn()
  const terminal = vi.fn()
  const http = client(createWechatTransport({
    request(task) {
      tasks.push(task)
      return { abort, onHeadersReceived(callback) { headers = callback } }
    },
  }), { onTerminalDenial: terminal, ...options })
  http.cache.set('existing', '"old"', 'private')
  return {
    http, tasks, terminal, abort,
    head(statusCode?: number, header = {}) { headers({ statusCode, header }) },
    finish(statusCode: number, body = '{}') {
      tasks.at(-1)!.success({
        statusCode,
        header: { 'Content-Type': 'application/json' },
        data: new TextEncoder().encode(body).buffer,
      })
    },
  }
}

it.each([401, 403])('purges once on early WeChat %i before reading a slow body', async status => {
  const wx = wechat()
  const request = wx.http.api().GET(schools)
  wx.head(status, { 'X-Eligibility-Missing': 'content_access' })
  expect(wx.http.cache.size).toBe(0)
  expect(wx.terminal).toHaveBeenCalledOnce()
  const denial = wx.terminal.mock.calls[0][0]
  wx.head(status)
  wx.finish(status, '{"code":"eligibility_required"}')
  const error = await request.catch(e => e)
  expect(error).toMatchObject({ status, code: 'eligibility_required', handled: true })
  expect(error.denial).toBe(denial)
  expect(error.meta.eligibilityMissing).toEqual(['content_access'])
  expect(wx.terminal).toHaveBeenCalledOnce()
})

it.each(['json', 'preview', 'export'])('preserves an early WeChat 403 when the %s body fails', async kind => {
  const wx = wechat()
  const signal = new AbortController().signal
  const result = kind === 'json' ? wx.http.api().GET(schools)
    : kind === 'preview' ? wx.http.preview(preview, signal) : wx.http.downloadBlob(calendar, signal)
  wx.head(403)
  expect(wx.http.cache.size).toBe(0)
  wx.tasks[0].fail({ errMsg: 'request:fail' })
  const error = await result.catch(e => e)
  expect(error).toMatchObject({ status: 403, code: 'forbidden', handled: true })
  expect(error.denial).toBe(wx.terminal.mock.calls[0][0])
  expect(wx.terminal).toHaveBeenCalledOnce()
})

it('keeps unknown status, refreshable 401 and challenged 403 out of early denial', async () => {
  const wx = wechat({
    authMode: 'bearer',
    getAccessToken: () => 'old',
    refreshAccessToken: async () => 'new',
    guard: new GuardChallengeCoordinator(async () => 'retry'),
  })
  const result = wx.http.api().GET(schools)
  wx.head()
  wx.head(401)
  expect(wx.http.cache.size).toBe(1)
  wx.finish(401)
  await vi.waitFor(() => expect(wx.tasks).toHaveLength(2))
  wx.head(403, { 'X-Guard-Challenge': 'mode=member' })
  wx.finish(403)
  await vi.waitFor(() => expect(wx.tasks).toHaveLength(3))
  wx.finish(200, '[]')
  await expect(result).resolves.toMatchObject({ data: [] })
  expect(wx.terminal).not.toHaveBeenCalled()
})

it('handles the second WeChat 401 immediately and ignores late headers after session replacement', async () => {
  const wx = wechat({ authMode: 'bearer', refreshAccessToken: async () => 'new' })
  const result = wx.http.api().GET(schools)
  wx.finish(401)
  await vi.waitFor(() => expect(wx.tasks).toHaveLength(2))
  wx.head(401)
  expect(wx.terminal).toHaveBeenCalledOnce()
  wx.finish(401)
  await expect(result).rejects.toMatchObject({ status: 401 })
  const next = wx.http.api().GET(schools)
  wx.http.clear()
  wx.http.cache.set('new', '"b"', 'b')
  wx.head(403)
  await expect(next).rejects.toMatchObject({ name: 'AbortError' })
  expect(wx.http.cache.size).toBe(1)
  expect(wx.terminal).toHaveBeenCalledOnce()
})

it.each([undefined, '"valid"'])('aborts stale GET body with tag %s without aborting a concurrent POST', async tag => {
  const started = deferred<void>()
  const cancelled = vi.fn()
  const reply = deferred<Response>()
  const http = client(async request => request.method === 'POST' ? reply.promise
    : new Response(new ReadableStream({
      pull() { started.resolve() },
      cancel: cancelled,
    }, { highWaterMark: 0 }), { headers: tag ? { ETag: tag } : { 'Cache-Control': 'no-store' } }))
  const read = http.api().GET(schools)
  const write = http.api().POST('/api/v1/auth/logout')
  await started.promise
  expect(cancelled).not.toHaveBeenCalled()
  http.purgeCache()
  reply.resolve(new Response(null, { status: 204 }))
  await expect(read).rejects.toMatchObject({ name: 'AbortError' })
  await expect(write).resolves.toMatchObject({ response: { status: 204 } })
  expect(cancelled).toHaveBeenCalledOnce()
  expect(http.cache.size).toBe(0)
})

it.each(['purge', 'cancel'])('checks %s after buffered JSON parsing even without a stream constructor', async action => {
  const started = deferred<void>()
  const finish = deferred<unknown>()
  const response = Response.json([], { headers: { 'Content-Length': '2' } })
  response.json = () => { started.resolve(); return finish.promise }
  const http = client(async () => response)
  vi.stubGlobal('ReadableStream', undefined)
  try {
    const cancel = new AbortController()
    const read = http.api().request('get', schools, { signal: cancel.signal })
    await started.promise
    if (action === 'purge') http.purgeCache()
    else cancel.abort()
    finish.resolve([{ slug: 'old' }])
    await expect(read).rejects.toMatchObject({ name: 'AbortError' })
  } finally { vi.unstubAllGlobals() }
})

it.each(['W/"weak"', 'bare', '"two", "values"', '"bad value"', '"open'])(
  'does not use an invalid or weak validator %s', async tag => {
    const headers: (string | null)[] = []
    const http = client(async request => {
      headers.push(request.headers.get('If-None-Match'))
      return Response.json([], { headers: { ETag: tag } })
    })
    await http.api().GET(schools)
    await http.api().GET(schools)
    expect(headers).toEqual([null, null])
    expect(http.cache.size).toBe(0)
  },
)

it.each([
  ['Cache-Control', 'no-store'],
  ['ETag', '"different"'],
  ['ETag', 'W/"same"'],
  ['X-StuHelper-Delivery-Purpose', 'memory_only'],
])('discards a 304 with %s %s before retrying unconditionally', async (name, value) => {
  const queryClient = createScopedQueryClient()
  const queryKey = ['directory']
  const validators: (string | null)[] = []
  const last = deferred<Response>()
  const http = client(async request => {
    validators.push(request.headers.get('If-None-Match'))
    if (validators.length === 1) return Response.json([{ slug: 'old' }], { headers: { ETag: '"same"' } })
    if (validators.length === 2) return new Response(null, { status: 304, headers: { [name]: value } })
    return last.promise
  })
  const observer = new QueryObserver(queryClient, {
    enabled: false, queryKey,
    queryFn: async ctx => (await http.forQuery(ctx)().GET(schools)).data,
  })
  const off = observer.subscribe(() => {})
  try {
    await observer.refetch()
    expect(observer.getCurrentResult().data).toEqual([{ slug: 'old' }])
    const retry = observer.refetch()
    await vi.waitFor(() => expect(validators).toEqual([null, '"same"', null]))
    expect(http.cache.size).toBe(0)
    expect(queryClient.getQueryData(queryKey)).toBeUndefined()
    expect(observer.getCurrentResult()).toMatchObject({ data: undefined, dataUpdatedAt: 0 })
    last.resolve(Response.json([{ slug: 'fresh' }], { headers: { 'Cache-Control': 'no-store' } }))
    expect((await retry).data).toEqual([{ slug: 'fresh' }])
    expect(observer.getCurrentResult().data).toEqual([{ slug: 'fresh' }])
  } finally { off() }
})

it('allows only one unconditional retry after an unusable 304', async () => {
  const send = vi.fn(async () => new Response(null, { status: 304, headers: { 'Cache-Control': 'no-store' } }))
  await expect(client(send).api().GET(schools)).rejects.toBeInstanceOf(DeliveryError)
  expect(send).toHaveBeenCalledTimes(2)
})

it.each([
  [206, 'text/calendar', 'no-store', 'part', false],
  [200, 'text/calendar', 'private', 'full', false],
  [200, 'text/plain', 'no-store', 'full', false],
  [200, 'text/calendar', 'no-store', '', false],
  [200, 'text/calendar', 'no-store', 'part', true],
] as const)('rejects malformed calendar delivery (%i, %s, %s, %s, range %s)', async (status, mime, policy, body, range) => {
  const denied = vi.fn()
  const http = client(async () => new Response(body, { status, headers: {
    'Content-Type': mime, 'Cache-Control': policy, 'X-StuHelper-Delivery-Purpose': 'explicit_export',
    ...(range && { 'Content-Range': 'bytes 0-3/40' }),
  } }), { onAuthError: denied })
  await expect(http.downloadBlob(calendar, new AbortController().signal)).rejects.toBeInstanceOf(DeliveryError)
  expect(denied).not.toHaveBeenCalled()
})

it('validates the calendar MIME separately from exported attachments', async () => {
  const http = client(async request => new Response('full', { headers: {
    'Content-Type': request.url.endsWith('.ics') ? 'Text/Calendar; charset=utf-8' : 'application/pdf',
    'Cache-Control': 'private, no-store', 'X-StuHelper-Delivery-Purpose': 'explicit_export',
  } }))
  const signal = new AbortController().signal
  expect((await http.downloadBlob(calendar, signal)).type).toBe('text/calendar')
  const attachment = await http.downloadBlob('/api/v1/admin/feedback/tickets/a/attachments/b', signal)
  expect(attachment.type).toBe('application/pdf')
})

it('closes only the abandoned challenge round and does not join it on retry', async () => {
  const signals: AbortSignal[] = []
  const pending = deferred<'retry'>()
  const coord = new GuardChallengeCoordinator(async (_, ctx) => {
    signals.push(ctx!.signal)
    if (signals.length === 1) return pending.promise
    return 'retry'
  })
  const http = client(vi.fn())
  const a = new AbortController()
  const b = new AbortController()
  const first = coord.resolve(challenge(), { http, signal: a.signal })
  const second = coord.resolve(challenge(), { http, signal: b.signal })
  a.abort()
  await expect(first).rejects.toMatchObject({ name: 'AbortError' })
  expect(signals[0].aborted).toBe(false)
  b.abort()
  const next = coord.resolve(challenge(), { http })
  expect(signals[0].aborted).toBe(true)
  await expect(second).rejects.toMatchObject({ name: 'AbortError' })
  await expect(next).resolves.toBe(true)
  expect(signals).toHaveLength(2)
  pending.resolve('retry')
})

it('lets a waiting challenge mode start after the only active waiter cancels', async () => {
  const handler = vi.fn()
    .mockImplementationOnce(() => new Promise(() => {}))
    .mockResolvedValueOnce('retry')
  const coord = new GuardChallengeCoordinator(handler)
  const a = new AbortController()
  const first = coord.resolve(challenge(), { signal: a.signal })
  const next = coord.resolve(challenge('public'))
  a.abort()
  await expect(first).rejects.toMatchObject({ name: 'AbortError' })
  await expect(next).resolves.toBe(true)
  expect(handler).toHaveBeenCalledTimes(2)
})

it('honours an explicit signal alongside QueryFunctionContext before and during transport', async () => {
  const queryClient = createScopedQueryClient()
  const start = deferred<AbortSignal>()
  const send = vi.fn((r: Request) => new Promise<Response>((_, reject) => {
    start.resolve(r.signal)
    r.signal.addEventListener('abort', () => reject(r.signal.reason))
  }))
  const http = client(send)
  const run = (signal: AbortSignal) => queryClient.fetchQuery({
    queryKey: ['schools'],
    queryFn: ctx => http.forQuery(ctx)().GET(schools, { signal }),
  })
  const before = new AbortController()
  before.abort()
  await expect(run(before.signal)).rejects.toMatchObject({ name: 'AbortError' })
  expect(send).not.toHaveBeenCalled()
  const during = new AbortController()
  const request = run(during.signal)
  const live = await start.promise
  during.abort()
  await expect(request).rejects.toMatchObject({ name: 'AbortError' })
  expect(live.aborted).toBe(true)
})

it('allows a single caller to leave a shared bearer refresh immediately', async () => {
  const token = deferred<string>()
  const refresh = vi.fn(() => token.promise)
  const send = vi.fn(async (request: Request) => request.headers.get('Authorization') === 'Bearer fresh'
    ? Response.json([]) : new Response(null, { status: 401 }))
  const http = client(send, { authMode: 'bearer', getAccessToken: () => 'old', refreshAccessToken: refresh })
  const controller = new AbortController()
  const first = http.api().GET(schools, { signal: controller.signal })
  const second = http.api().GET(schools)
  await vi.waitFor(() => expect(refresh).toHaveBeenCalledOnce())
  controller.abort()
  await expect(first).rejects.toMatchObject({ name: 'AbortError' })
  token.resolve('fresh')
  await expect(second).resolves.toMatchObject({ data: [] })
  expect(send).toHaveBeenCalledTimes(3)
  expect(refresh).toHaveBeenCalledOnce()
})

it('preserves one real refresh-endpoint denial for all waiters when it clears the session', async () => {
  const terminal = vi.fn()
  const http: HttpClient = client(async () => new Response(null, { status: 401 }), {
    authMode: 'bearer', onTerminalDenial: terminal,
    refreshAccessToken: async signal => {
      await http.api().POST('/api/v1/auth/tokens/refresh', {
        body: { refresh_token: 'fixture' }, signal,
      })
      return null
    },
  })
  const results = await Promise.allSettled([http.api().GET(schools), http.api().GET(schools)])
  expect(terminal).toHaveBeenCalledOnce()
  for (const result of results) {
    expect(result.status).toBe('rejected')
    if (result.status === 'rejected') {
      expect(result.reason).toMatchObject({ status: 401, handled: true })
      expect(result.reason.denial).toBe(terminal.mock.calls[0][0])
    }
  }
})

it('retains a late write receipt for same-session cleanup after caller cancellation only', async () => {
  for (const logout of [true, false]) {
    const reply = deferred<Response>()
    const http = client(() => reply.promise)
    const cancel = new AbortController()
    const write = http.api().POST('/api/v1/auth/logout', { signal: cancel.signal })
    cancel.abort()
    if (logout) http.clear()
    reply.resolve(Response.json({ id: 'late' }))
    if (logout) await expect(write).rejects.toMatchObject({ name: 'AbortError' })
    else await expect(write).resolves.toMatchObject({ data: { id: 'late' } })
  }
})

it('rejects an otherwise valid calendar whose declared length exceeds the delivered bytes', async () => {
  const http = client(async () => new Response('truncated', { headers: {
    'Content-Type': 'text/calendar', 'Cache-Control': 'no-store',
    'Content-Length': '120', 'X-StuHelper-Delivery-Purpose': 'explicit_export',
  } }))
  await expect(http.downloadBlob(calendar, new AbortController().signal)).rejects.toThrow('Incomplete export')
})

it('does not revive a validator removed by a concurrent no-store response', async () => {
  const pending = deferred<Response>()
  const send = vi.fn()
    .mockResolvedValueOnce(Response.json([{ slug: 'old' }], { headers: { ETag: '"same"' } }))
    .mockReturnValueOnce(pending.promise)
    .mockResolvedValueOnce(Response.json([], { headers: { 'Cache-Control': 'no-store' } }))
    .mockResolvedValueOnce(Response.json([{ slug: 'fresh' }]))
  const http = client(send)
  await http.api().GET(schools)
  const late = http.api().GET(schools)
  await http.api().GET(schools)
  pending.resolve(new Response(null, { status: 304, headers: { ETag: '"same"' } }))
  await expect(late).resolves.toMatchObject({ data: [{ slug: 'fresh' }] })
  expect(send.mock.calls[3][0].headers.get('If-None-Match')).toBeNull()
})

it('does not expose a HEAD response after the read epoch changed', async () => {
  type HeadPaths = { [schools]: { head: { responses: { 200: { content: never } } } } }
  const reply = deferred<Response>()
  const http = client(() => reply.promise)
  const read = http.api<HeadPaths>().HEAD(schools)
  http.purgeCache()
  reply.resolve(new Response(null, { status: 200 }))
  await expect(read).rejects.toMatchObject({ name: 'AbortError' })
})
