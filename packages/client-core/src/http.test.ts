import { deferred } from '../../test-utils/deferred'
import { expect, it, vi } from 'vitest'
import { QueryObserver } from '@tanstack/query-core'
import {
  createScopedQueryClient,
  purgeQueryCache,
  HttpClient,
  HttpError,
  GuardChallengeCoordinator,
  RateLimitTracker,
} from './index'
function setup(send: (r: Request) => Promise<Response>, guard?: GuardChallengeCoordinator) {
  const scope = { principal: 'a', school: 's', locale: 'en-US' }
  const http = new HttpClient({
    scope: () => scope,
    baseUrl: 'http://localhost',
    csrf: () => '',
    guard,
    transport: send,
    onAuthError: () => {},
  })
  return { http, scope }
}
const path = '/api/v1/auth/session'
it('evicts no-store on last observer removal even with a long default', async () => {
  const client = createScopedQueryClient()
  const { http } = setup(async () =>
    Response.json({ name: 'user' }, { headers: { 'Cache-Control': 'no-store' } }),
  )
  const queryKey = ['session']
  const observer = new QueryObserver(client, {
    queryKey,
    gcTime: 60000,
    enabled: false,
    queryFn: async (ctx) => (await http.forQuery(ctx)().GET(path)).data,
  })
  const off = observer.subscribe(() => {})
  await observer.refetch()
  expect(client.getQueryData(queryKey)).toEqual({ name: 'user' })
  expect(client.getQueryCache().getAll()[0].gcTime).toBe(0)
  off()
  expect(client.getQueryCache().getAll()).toHaveLength(0)
})
it.each([401, 403])('purges stale data after %s', async (status) => {
  const client = createScopedQueryClient()
  const queryKey = ['restricted']
  client.setQueryData(queryKey, 'dirty')
  await expect(
    client.fetchQuery({
      queryKey,
      queryFn: async () => {
        throw new HttpError(status, 'forbidden')
      },
    }),
  ).rejects.toThrow()
  expect(client.getQueryData(queryKey)).toBeUndefined()
})
it('waits through a pending challenge then replays the frozen mutation', async () => {
  const handler = vi.fn().mockResolvedValueOnce('pending').mockResolvedValueOnce('retry')
  const keys: string[] = []
  const { http } = setup(async (r) => {
    keys.push(r.headers.get('Idempotency-Key')!)
    return keys.length === 1
      ? new Response(null, { status: 403, headers: { 'X-Guard-Challenge': 'required' } })
      : Response.json({ revision: 1 })
  }, new GuardChallengeCoordinator(handler))
  const key = crypto.randomUUID()
  await http.api().PUT('/api/v1/admin/policies/{key}', {
    params: { path: { key: 'k' }, header: { 'Idempotency-Key': key } },
    body: { expected_revision: 0, reason: 'x', value: true },
  })
  expect(handler).toHaveBeenCalledTimes(2)
  expect(keys).toEqual([key, key])
})
it('tracks 429 cooldown', async () => {
  vi.useFakeTimers()
  try {
    const { http } = setup(
      async () => new Response(null, { status: 429, headers: { 'Retry-After': '3' } }),
    )
    await expect(http.api().GET(path)).rejects.toMatchObject({ status: 429 })
    expect(http.rate.remaining()).toBe(3)
    vi.advanceTimersByTime(3000)
    expect(http.rate.remaining()).toBe(0)
    expect(new RateLimitTracker().remaining()).toBe(0)
  } finally {
    vi.useRealTimers()
  }
})
it('partitions ETags by principal, school and locale', async () => {
  const tags: (string | null)[] = []
  const { http, scope } = setup(async (r) => {
    const tag = r.headers.get('If-None-Match')
    tags.push(tag)
    return tag
      ? new Response(null, { status: 304 })
      : Response.json({ display_name: 'a' }, { headers: { ETag: '"a"' } })
  })
  await http.api().GET(path)
  expect((await http.api().GET(path)).data?.display_name).toBe('a')
  for (const field of ['principal', 'school', 'locale'] as const) {
    scope[field] = 'other'
    await http.api().GET(path)
  }
  expect(tags).toEqual([null, '"a"', null, null, null])
})
it.each([401, 403] as const)('evicts every query on query and mutation %s', async (status) => {
  for (const source of ['query', 'mutation']) {
    const notify = vi.fn()
    const client = createScopedQueryClient(undefined, notify)
    client.setQueryData(['session'], { is_super_admin: true })
    client.setQueryData(['audit'], ['restricted'])
    const fail = async () => {
      throw new HttpError(status, 'forbidden')
    }
    const request =
      source === 'query'
        ? client.fetchQuery({ queryKey: ['other'], queryFn: fail })
        : client.getMutationCache().build(client, { mutationFn: fail }).execute(undefined)
    await expect(request).rejects.toMatchObject({ status })
    expect(client.getQueryCache().getAll()).toHaveLength(0)
    expect(notify).toHaveBeenCalledWith(status)
  }
})
it.each([401, 403] as const)('rejects late responses after terminal %s', async (status) => {
  let finish!: (response: Response) => void
  const delayed = new Promise<Response>((resolve) => {
    finish = resolve
  })
  const notify = vi.fn()
  const send = vi
    .fn()
    .mockReturnValueOnce(delayed)
    .mockResolvedValueOnce(Response.json({ code: 'forbidden' }, { status }))
  const http = new HttpClient({
    scope: () => ({ principal: 'admin', school: '', locale: 'en-US' }),
    baseUrl: 'http://localhost',
    csrf: () => '',
    transport: send,
    onAuthError: notify,
  })
  const old = http.api().GET(path)
  await expect(http.api().GET(path)).rejects.toMatchObject({ status })
  finish(Response.json({ is_super_admin: true }, { headers: { ETag: '"old"' } }))
  await expect(old).rejects.toMatchObject({ name: 'AbortError' })
  expect(notify).toHaveBeenCalledWith(status)
  expect(
    http.cache.get(
      http.cache.key(
        { principal: 'admin', school: '', locale: 'en-US' },
        'http://localhost' + path,
      ),
    ),
  ).toBeUndefined()
})
it.each([
  [401, 'unauthorized'],
  [403, 'forbidden'],
] as const)('falls back to %s code when purge aborts body read', async (status, code) => {
  const client = createScopedQueryClient()
  const http = new HttpClient({
    scope: () => ({ principal: 'admin', school: 'west', locale: 'en-US' }),
    baseUrl: 'http://localhost',
    csrf: () => '',
    transport: async (request) => {
      const response = Response.json({ code: 'other' }, { status })
      const readJson = response.json.bind(response)
      response.json = async () => {
        if (request.signal.aborted) throw new DOMException('Aborted', 'AbortError')
        return readJson()
      }
      return response
    },
    onAuthError: () => purgeQueryCache(client.getQueryCache()),
  })
  let error!: Promise<unknown>
  await client
    .fetchQuery({
      queryKey: ['policies'],
      queryFn: (ctx) => {
        const req = http.forQuery(ctx)().GET(path)
        error = req.then(
          () => undefined,
          (err) => err,
        )
        return req
      },
    })
    .catch(() => {})
  await expect(error).resolves.toMatchObject({ status, code, handled: true })
  expect(client.getQueryCache().getAll()).toHaveLength(0)
  expect(http.cache.size).toBe(0)
})
it('preserves exact error code for non-query 403 responses', async () => {
  const { http } = setup(async () => Response.json({ code: 'csrf' }, { status: 403 }))
  await expect(http.api().POST('/api/v1/auth/logout')).rejects.toMatchObject({
    status: 403,
    code: 'csrf',
    handled: true,
  })
})

it('refreshes LRU order on reads and replacements without losing an unrelated entry', () => {
  const { cache } = setup(vi.fn()).http
  for (let i = 0; i < 128; i++) cache.set(String(i), 'tag', 'value')
  expect(cache.get('0')?.body).toBe('value')
  cache.set('1', 'new', 'updated')
  expect(cache.size).toBe(128)
  cache.set('128', 'tag', 'value')
  expect(cache.get('0')).toBeDefined()
  expect(cache.get('1')?.body).toBe('updated')
  expect(cache.get('2')).toBeUndefined()
})

it.each(['', 'second'])('aborts before transport if confirmed CSRF becomes "%s"', async (live) => {
  const transport = vi.fn()
  const mismatch = vi.fn()
  const http = new HttpClient({
    baseUrl: 'http://localhost',
    scope: () => ({ principal: 'one', school: '', locale: 'en-US' }),
    csrf: () => live,
    onAuthError: vi.fn(),
    onSessionMismatch: mismatch,
    transport,
  })
  http.bindSession('first')
  http.cache.set('private', 'etag', 'secret')
  await expect(
    http.api().PATCH('/api/v1/profile/me', { body: { expected_revision: 3, bio: 'old' } }),
  ).rejects.toMatchObject({ name: 'AbortError' })
  expect(transport).not.toHaveBeenCalled()
  expect(mismatch).toHaveBeenCalledOnce()
  expect(http.cache.size).toBe(0)
})

it('sends sequential binary chunks and stops before a changed CSRF snapshot', async () => {
  let token = 'bound'
  const offsets: number[] = []
  const progress: number[] = []
  const http = new HttpClient({
    scope: () => ({ principal: 'a', school: 's', locale: 'en-US' }),
    baseUrl: 'http://localhost',
    csrf: () => token,
    onAuthError: () => {},
    transport: async (req) => {
      offsets.push(Number(req.headers.get('Upload-Offset')))
      expect(req.headers.get('X-CSRF-Token')).toBe('bound')
      expect(req.headers.get('Content-Type')).toBe('application/octet-stream')
      const n = (await req.arrayBuffer()).byteLength
      expect(n).toBe(4194304)
      token = 'switched'
      return Response.json({ uploaded_bytes: n })
    },
  })
  http.bindSession('bound')
  await expect(
    http.upload({
      id: 'abc',
      file: new Blob([new Uint8Array(4194305)]),
      offset: 0,
      signal: new AbortController().signal,
      progress: (n) => progress.push(n),
    }),
  ).rejects.toMatchObject({ name: 'AbortError' })
  expect(offsets).toEqual([0])
  expect(progress).toEqual([4194304])
})
it('never caches binary previews and revokes their lifetime on auth failure', async () => {
  let status = 200
  const { http } = setup(
    async () =>
      new Response('binary', { status, headers: { 'Content-Type': 'text/plain', ETag: 'tag' } }),
  )
  const session = http.binarySignal
  const preview = () =>
    http.preview('/api/v1/admin/resources/versions/1234567890/files/abc/preview', new AbortController().signal)
  expect(await (await preview()).text()).toBe('binary')
  expect(http.cache.size).toBe(0)
  status = 401
  await expect(preview()).rejects.toMatchObject({ status: 401 })
  expect(session.aborted).toBe(true)
})
it('rejects oversized and cross-origin previews before reading the body', async () => {
  const { http } = setup(
    async () =>
      new Response('binary', {
        headers: { 'Content-Type': 'application/pdf', 'Content-Length': '52428801' },
      }),
  )
  const path = '/api/v1/admin/resources/versions/1234567890/files/abc/preview'
  await expect(http.preview(path, new AbortController().signal)).rejects.toMatchObject({
    status: 413,
  })
  await expect(
    http.preview('https://example.org' + path, new AbortController().signal),
  ).rejects.toMatchObject({ status: 400 })
})
it('retries guarded previews once and preserves problem codes', async () => {
  const handler = vi.fn().mockResolvedValue('retry')
  const send = vi
    .fn()
    .mockResolvedValueOnce(
      Response.json(
        { code: 'guard_challenge' },
        { status: 403, headers: { 'X-Guard-Challenge': 'required' } },
      ),
    )
    .mockResolvedValueOnce(new Response('preview', { headers: { 'Content-Type': 'text/plain' } }))
    .mockResolvedValueOnce(Response.json({ code: 'consent_required' }, { status: 403 }))
  const { http } = setup(send, new GuardChallengeCoordinator(handler))
  const session = http.binarySignal
  const preview = () =>
    http.preview('/api/v1/admin/resources/versions/1234567890/files/abc/preview', new AbortController().signal)
  expect(await (await preview()).text()).toBe('preview')
  expect(handler).toHaveBeenCalledOnce()
  expect(session.aborted).toBe(false)
  await expect(preview()).rejects.toMatchObject({
    status: 403,
    code: 'consent_required',
    handled: true,
  })
  expect(session.aborted).toBe(false)
  expect(send).toHaveBeenCalledTimes(3)
})
it('cancels an unsupported preview stream without consuming it', async () => {
  const cancel = vi.fn()
  const { http } = setup(
    async () =>
      new Response(new ReadableStream({ cancel }), {
        headers: { 'Content-Type': 'image/svg+xml' },
      }),
  )
  await expect(
    http.preview('/api/v1/admin/resources/versions/1234567890/files/abc/preview', new AbortController().signal),
  ).rejects.toMatchObject({ status: 415 })
  expect(cancel).toHaveBeenCalledOnce()
})

it('accepts queue and managed previews but rejects path normalization', async () => {
  const { http } = setup(
    async () => new Response('preview', { headers: { 'Content-Type': 'text/plain' } }),
  )
  const preview = (scope: string) =>
    http.preview('/api/v1/' + scope + '/files/abc/preview', new AbortController().signal)
  await expect(preview('admin/resources/versions/def')).resolves.toBeInstanceOf(Blob)
  await expect(preview('admin/resources/123/versions/def')).resolves.toBeInstanceOf(Blob)
  await expect(preview('resources/1234567890')).rejects.toMatchObject({ status: 400 })
  await expect(preview('resources/123/../def')).rejects.toMatchObject({ status: 400 })
  await expect(preview('admin/resources/123%2Fdef')).rejects.toMatchObject({ status: 400 })
  expect(http.cache.size).toBe(0)
})

it('previews same-origin community images and rejects non-image endpoints', async () => {
  const send = vi.fn(async (r: Request) => {
    expect([r.credentials, r.cache, r.redirect]).toEqual(['same-origin', 'no-store', 'error'])
    return new Response('image', { headers: { 'Content-Type': 'image/png' } })
  })
  const { http } = setup(send)
  const read = (path: string) => http.preview('/api/v1/' + path, new AbortController().signal)
  for (const path of [
    'community/posts/1234567890/images/abc',
    'admin/community/posts/abc/images/def/preview',
    'admin/community/managed/abc/images/def/preview',
  ])
    await expect(read(path)).resolves.toBeInstanceOf(Blob)
  for (const path of [
    'community/posts/123/images/not-an-id',
    'community/posts/1234567890/images/abc?download=1',
    'admin/community/comments/abc/images/def/download',
    'community/managed/abc/images/def#',
  ])
    await expect(read(path)).rejects.toMatchObject({ status: 400 })
  await expect(
    http.preview(
      'https://example.org/api/v1/community/posts/1234567890/images/abc',
      new AbortController().signal,
    ),
  ).rejects.toMatchObject({ status: 400 })
  expect(send).toHaveBeenCalledTimes(3)
})

it('binds author reveal to the approved path, CSRF session and response epoch', async () => {
  const path = '/api/v1/admin/community/posts/abc-def/author-reveal'
  const author = { user_id: '1', username: 'demo', display_name: 'Demo' }
  let token = 'initial'
  const send = vi.fn(async (r: Request) => {
    expect(r.url).toBe('http://localhost' + path)
    expect(r.method).toBe('POST')
    expect(r.cache).toBe('no-store')
    expect(r.headers.get('X-CSRF-Token')).toBe('initial')
    expect(await r.json()).toEqual({ reason: 'audit' })
    return Response.json(author)
  })
  const http = new HttpClient({
    baseUrl: 'http://localhost',
    scope: () => ({ principal: 'a', school: '', locale: 'en-US' }),
    csrf: () => token,
    onAuthError: () => {},
    transport: send,
  })
  http.bindSession(token)
  for (const invalid of [
    'https://example.org' + path,
    path + '?a',
    path + '#test',
    path.replace('admin/', ''),
    path.replace('abc-def', 'invalid'),
  ])
    await expect(http.revealAuthor(invalid, 'audit')).rejects.toMatchObject({ status: 400 })
  await expect(http.revealAuthor(path, 'audit')).resolves.toEqual(author)
  const stale = http.revealAuthor(path, 'audit')
  http.clear()
  await expect(stale).rejects.toMatchObject({ name: 'AbortError' })
  token = 'switched'
  await expect(http.revealAuthor(path, 'audit')).rejects.toMatchObject({ name: 'AbortError' })
  expect(send).toHaveBeenCalledTimes(2)
})

it('revalidates a challenged reveal and purges active work on a terminal denial', async () => {
  const denied = vi.fn()
  const send = vi
    .fn()
    .mockResolvedValueOnce(new Response('', { status: 403, headers: { 'X-Guard-Challenge': '1' } }))
    .mockResolvedValueOnce(Response.json({ code: 'forbidden' }, { status: 403 }))
  const http = new HttpClient({
    baseUrl: 'http://localhost',
    scope: () => ({ principal: 'a', school: '', locale: 'en-US' }),
    csrf: () => 'bound',
    guard: new GuardChallengeCoordinator(async () => 'retry'),
    transport: send,
    onAuthError: denied,
  })
  http.bindSession('bound')
  http.cache.set('a', 'validator', 'private')
  const signal = http.binarySignal
  await expect(
    http.revealAuthor('/api/v1/admin/community/comments/abc/author-reveal', 'audit'),
  ).rejects.toMatchObject({ status: 403, handled: true })
  expect(send).toHaveBeenCalledTimes(2)
  expect(denied).toHaveBeenCalledWith(403)
  expect(signal.aborted).toBe(false)
  expect(http.cache.size).toBe(0)
})

const previewPath = '/api/v1/groups/team_1/files/abc-def/preview'
it.each([401, 403] as const)(
  'handles preview %s on headers before the problem body completes',
  async (status) => {
    const body = deferred<unknown>()
    const started = deferred<void>()
    const response = new Response(null, { status })
    vi.spyOn(response, 'json').mockImplementation(() => {
      started.resolve()
      return body.promise
    })
    const denied = vi.fn()
    const http = new HttpClient({
      baseUrl: 'http://localhost',
      scope: () => ({ principal: 'p', school: '', locale: 'en-US' }),
      csrf: () => '',
      onAuthError: denied,
      transport: async () => response,
    })
    http.cache.set('cached', 'tag', 'data')
    const old = http.api()
    const binary = http.binarySignal
    const onForbidden = vi.fn()
    const result = http.preview(previewPath, new AbortController().signal, onForbidden)
    await started.promise
    expect(onForbidden).toHaveBeenCalledTimes(status === 403 ? 1 : 0)
    expect(denied).toHaveBeenCalledWith(status)
    expect(http.cache.size).toBe(0)
    expect(binary.aborted).toBe(status === 401)
    await expect(old.GET(path)).rejects.toMatchObject({ name: 'AbortError' })
    body.reject(new DOMException('Aborted', 'AbortError'))
    await expect(result).rejects.toMatchObject({
      status,
      handled: true,
      code: status === 401 ? 'unauthorized' : 'forbidden',
    })
    http.clear()
    expect(binary.aborted).toBe(true)
    expect(http.binarySignal.aborted).toBe(false)
  },
)
it('honours caller cancellation without skipping 401 header processing', async () => {
  const caller = new AbortController()
  const { http } = setup(async () => {
    caller.abort()
    return new Response(null, { status: 401 })
  })
  const signal = http.binarySignal
  await expect(http.preview(previewPath, caller.signal)).rejects.toMatchObject({
    name: 'AbortError',
  })
  expect(signal.aborted).toBe(true)
})
it('accepts scoped module paths and rejects normalized, encoded and non-preview routes', async () => {
  const send = vi.fn(async (r: Request) => {
    expect([r.redirect, r.cache, r.credentials]).toEqual(['error', 'no-store', 'same-origin'])
    return r.method === 'POST'
      ? Response.json({ username: 'demo' })
      : new Response('ok', { headers: { 'Content-Type': 'text/plain' } })
  })
  const { http } = setup(send)
  const reveal = '/api/v1/admin/ee_guard/items/abc/author-reveal'
  const signal = new AbortController().signal
  await expect(http.revealAuthor(reveal, '')).resolves.toMatchObject({ username: 'demo' })
  await expect(http.preview('/api/v1/ee_assets/images/ab/preview', signal)).resolves.toBeInstanceOf(
    Blob,
  )
  for (const part of ['.', '..', '%2e%2e', 'a%2Fb', 'a%5cb', 'a\\b', 'a?b', 'a#b']) {
    await expect(http.revealAuthor(reveal.replace('items', part), '')).rejects.toMatchObject({
      status: 400,
    })
    await expect(http.preview(previewPath.replace('team_1', part), signal)).rejects.toMatchObject({
      status: 400,
    })
  }
  for (const route of [
    path,
    reveal,
    'http://localhost' + previewPath,
    previewPath + '?',
    previewPath + '#',
  ])
    await expect(http.preview(route, signal)).rejects.toMatchObject({ status: 400 })
  expect(send).toHaveBeenCalledTimes(2)
})
it.each([
  [404, 'not_found'],
  [409, 'conflict'],
  [413, 'payload_too_large'],
  [415, 'unsupported_media_type'],
  [422, 'invalid'],
  [429, 'rate_limited'],
  [503, 'internal'],
] as const)('maps non-JSON %s on JSON and binary requests', async (status, code) => {
  const { http } = setup(async () => new Response('proxy', { status }))
  await expect(http.api().GET(path)).rejects.toMatchObject({ status, code })
  await expect(http.preview(previewPath, new AbortController().signal)).rejects.toMatchObject({
    status,
    code,
  })
})

it('preserves a concurrent write across a preview denial but rejects it after session loss', async () => {
  for (const status of [403, 401]) {
    const write = deferred<Response>()
    const http = new HttpClient({
      baseUrl: 'http://localhost',
      scope: () => ({ principal: 'one', school: 'east', locale: 'en-US' }),
      csrf: () => 'same',
      onAuthError: () => {},
      transport: async (r) =>
        r.method === 'POST' ? write.promise : new Response(null, { status }),
    })
    http.bindSession('same')
    const result = http.api().POST('/api/v1/resources/{id}/submit', {
      params: { path: { id: 'one' }, header: { 'Idempotency-Key': 'submit' } },
      body: { expected_revision: 1 },
    })
    await expect(http.preview(previewPath, new AbortController().signal)).rejects.toMatchObject({
      status,
    })
    write.resolve(Response.json({ revision: 2 }))
    if (status === 403) await expect(result).resolves.toMatchObject({ data: { revision: 2 } })
    else await expect(result).rejects.toMatchObject({ name: 'AbortError' })
  }
})

it('still handles a 401 on an older GET after a scoped 403 bumped cacheEpoch, and preserves custom 401 codes', async () => {
  const authErrors: number[] = []
  const oldGet = deferred<Response>()
  const write = deferred<Response>()
  const http = new HttpClient({
    baseUrl: 'http://localhost',
    scope: () => ({ principal: 'one', school: 'east', locale: 'en-US' }),
    csrf: () => 'same',
    onAuthError: (status) => authErrors.push(status),
    transport: async (r) => {
      const path = new URL(r.url).pathname
      if (path.endsWith('/schools')) return oldGet.promise
      if (r.method === 'POST' && path.endsWith('/login'))
        return Response.json({ code: 'invalid_credentials' }, { status: 401 })
      if (r.method === 'POST') return write.promise
      return new Response(null, { status: 403 })
    },
  })
  http.bindSession('same')
  const read = http.api().GET('/api/v1/schools')
  const submit = http.api().POST('/api/v1/resources/{id}/submit', {
    params: { path: { id: 'one' }, header: { 'Idempotency-Key': 'k1' } },
    body: { expected_revision: 1 },
  })
  await expect(http.preview(previewPath, new AbortController().signal)).rejects.toMatchObject({
    status: 403,
  })
  // Older GET returns 401 after scoped 403 advanced cacheEpoch -> must clear session and reject write.
  oldGet.resolve(Response.json({ code: 'unauthorized' }, { status: 401 }))
  await expect(read).rejects.toMatchObject({ status: 401, code: 'unauthorized' })
  write.resolve(Response.json({ revision: 2 }))
  await expect(submit).rejects.toMatchObject({ name: 'AbortError' })
  expect(authErrors).toEqual([403, 401])

  // Login 401 must still read its own custom error code body.
  await expect(
    http.api().POST('/api/v1/auth/login', { body: { username: 'u', password: 'wrong' } }),
  ).rejects.toMatchObject({ status: 401, code: 'invalid_credentials' })
})

it('aborts an in-flight POST response body stream on 401 while keeping it alive across scoped 403', async () => {
  for (const status of [401, 403] as const) {
    let pushChunk!: (chunk: string) => void
    let closeStream!: () => void
    const stream = new ReadableStream({
      start(controller) {
        pushChunk = (chunk) => controller.enqueue(new TextEncoder().encode(chunk))
        closeStream = () => controller.close()
      },
    })
    const headersSent = deferred<void>()
    const http = new HttpClient({
      baseUrl: 'http://localhost',
      scope: () => ({ principal: 'one', school: 'east', locale: 'en-US' }),
      csrf: () => 'same',
      onAuthError: () => {},
      transport: async (r) => {
        if (r.method === 'POST') {
          headersSent.resolve()
          return new Response(stream, {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response(null, { status })
      },
    })
    http.bindSession('same')
    const write = http.api().POST('/api/v1/resources/{id}/submit', {
      params: { path: { id: 'one' }, header: { 'Idempotency-Key': 'k-body' } },
      body: { expected_revision: 1 },
    })
    await headersSent.promise
    await expect(http.preview(previewPath, new AbortController().signal)).rejects.toMatchObject({
      status,
    })
    if (status === 401) {
      await expect(write).rejects.toMatchObject({ name: 'AbortError' })
    } else {
      pushChunk('{"revision":2}')
      closeStream()
      await expect(write).resolves.toMatchObject({ data: { revision: 2 } })
    }
  }
})

it('passes null-body 204 responses through even when the browser exposes a non-null empty stream', async () => {
  const http = new HttpClient({
    baseUrl: 'http://localhost',
    scope: () => ({ principal: '', school: '', locale: 'en-US' }),
    csrf: () => '',
    onAuthError: () => {},
    transport: async () => {
      const res = new Response(null, { status: 204 })
      Object.defineProperty(res, 'body', {
        value: new ReadableStream({ start: (c) => c.close() }),
      })
      return res
    },
  })
  await expect(
    http.api().POST('/api/v1/auth/login', { body: { username: 'admin', password: 'ok' } }),
  ).resolves.toMatchObject({ response: { status: 204 } })
})

it('aborts an in-flight guard challenge on session clear and isolates the successor session', async () => {
  let firstSignal!: AbortSignal
  let finishFirst!: (decision: 'retry' | 'cancel') => void
  let call = 0
  const handler = vi.fn(async (_resp: Response, ctx?: { signal: AbortSignal; http: HttpClient }) => {
    call++
    expect(ctx?.http).toBeDefined()
    if (call === 1) {
      firstSignal = ctx!.signal
      return await new Promise<'retry' | 'cancel'>((resolve) => {
        finishFirst = resolve
      })
    }
    expect(ctx!.signal.aborted).toBe(false)
    return 'retry' as const
  })
  let requests = 0
  const { http } = setup(async () => {
    requests++
    if (requests === 1 || requests === 2) {
      return new Response(null, { status: 403, headers: { 'X-Guard-Challenge': `c-${requests}` } })
    }
    return Response.json({ display_name: 'next-user' })
  }, new GuardChallengeCoordinator(handler))

  const first = http.api().GET(path)
  await vi.waitFor(() => expect(handler).toHaveBeenCalledTimes(1))
  expect(firstSignal.aborted).toBe(false)

  // Session clear (logout / cross-tab switch / 401) immediately aborts the pending challenge.
  http.clear()
  expect(firstSignal.aborted).toBe(true)
  await expect(first).rejects.toMatchObject({ name: 'AbortError' })

  // A new session starts a fresh challenge cleanly even before the stale handler settles.
  const second = http.api().GET(path)
  await vi.waitFor(() => expect(handler).toHaveBeenCalledTimes(2))
  finishFirst('retry')
  await expect(second).resolves.toMatchObject({ data: { display_name: 'next-user' } })
})

it('serializes concurrent public and member guard challenges without sharing results across modes', async () => {
  const seenModes: string[] = []
  let finishPublic!: (decision: 'retry' | 'cancel') => void
  let finishMember!: (decision: 'retry' | 'cancel') => void
  const handler = vi.fn(async (resp: Response) => {
    const hdr = resp.headers.get('X-Guard-Challenge') ?? ''
    if (hdr.includes('mode=public')) {
      seenModes.push('public')
      return await new Promise<'retry' | 'cancel'>((resolve) => {
        finishPublic = resolve
      })
    }
    seenModes.push('member')
    return await new Promise<'retry' | 'cancel'>((resolve) => {
      finishMember = resolve
    })
  })
  const coord = new GuardChallengeCoordinator(handler)
  const pubResp = new Response(null, {
    status: 403,
    headers: { 'X-Guard-Challenge': 'required; scope=auth; mode=public' },
  })
  const memResp = new Response(null, {
    status: 403,
    headers: { 'X-Guard-Challenge': 'required; scope=read; mode=member' },
  })

  const p1 = coord.resolve(pubResp)
  const p2 = coord.resolve(pubResp) // same mode coalesces
  const m1 = coord.resolve(memResp) // different mode waits and runs separately

  await vi.waitFor(() => expect(seenModes).toEqual(['public']))
  finishPublic('cancel')
  expect(await p1).toBe(false)
  expect(await p2).toBe(false)

  await vi.waitFor(() => expect(seenModes).toEqual(['public', 'member']))
  finishMember('retry')
  expect(await m1).toBe(true)
})

it('preserves cookie-mode CSRF, locale and ETag precedence over extraHeaders', async () => {
  const seen: Array<{ custom: string | null; csrf: string | null; lang: string | null; inm: string | null }> = []
  const http = new HttpClient({
    baseUrl: 'http://localhost',
    scope: () => ({ principal: 'user', school: 'east', locale: 'en-US' }),
    csrf: () => 'real-csrf',
    onAuthError: () => {},
    extraHeaders: () => ({
      'X-Custom-Ext': 'ok',
      'X-CSRF-Token': 'spoof-csrf',
      'Accept-Language': 'fr-FR',
      'If-None-Match': '"spoof-etag"',
    }),
    transport: async (r) => {
      seen.push({
        custom: r.headers.get('X-Custom-Ext'),
        csrf: r.headers.get('X-CSRF-Token'),
        lang: r.headers.get('Accept-Language'),
        inm: r.headers.get('If-None-Match'),
      })
      return r.headers.get('If-None-Match')
        ? new Response(null, { status: 304 })
        : Response.json({ id: 'u1' }, { headers: { ETag: '"real-etag"' } })
    },
  })
  http.bindSession('real-csrf')
  await http.api().GET(path)
  await http.api().GET(path)
  await http.api().POST('/api/v1/auth/logout')
  expect(seen).toEqual([
    { custom: 'ok', csrf: null, lang: 'en-US', inm: null },
    { custom: 'ok', csrf: null, lang: 'en-US', inm: '"real-etag"' },
    { custom: 'ok', csrf: 'real-csrf', lang: 'en-US', inm: null },
  ])
})
