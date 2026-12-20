import createClient from 'openapi-fetch'
import type { paths } from './generated/openapi.gen'
import type { QueryFunctionContext } from '@tanstack/query-core'
import { markNoStore } from './query'

export interface Scope {
  principal: string
  school: string
  locale: string
}
export class HttpError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly handled = false,
  ) {
    super(code)
  }
}
export class EtagMemoryCache {
  private entries = new Map<string, { tag: string; body: string }>()
  get size() {
    return this.entries.size
  }
  key(scope: Scope, url: string) {
    return JSON.stringify([scope.principal, scope.school, scope.locale, url])
  }
  get(k: string) {
    const entry = this.entries.get(k)
    if (entry) {
      this.entries.delete(k)
      this.entries.set(k, entry)
    }
    return entry
  }
  set(k: string, tag: string, body: string) {
    this.entries.delete(k)
    if (this.entries.size >= 128) this.entries.delete(this.entries.keys().next().value!)
    this.entries.set(k, { tag, body })
  }
  delete(k: string) {
    this.entries.delete(k)
  }
  clear() {
    this.entries.clear()
  }
}
export type ChallengeHandler = (response: Response) => Promise<'retry' | 'cancel' | 'pending'>
export class GuardChallengeCoordinator {
  private active?: Promise<boolean>
  constructor(private handler?: ChallengeHandler) {}
  async resolve(response: Response) {
    if (!this.handler) return false
    return (this.active ??= this.wait(response, this.handler).finally(() => {
      this.active = undefined
    }))
  }
  private async wait(response: Response, handler: ChallengeHandler) {
    for (;;) {
      const decision = await handler(response.clone())
      if (decision !== 'pending') return decision === 'retry'
    }
  }
}
export class RateLimitTracker {
  private until = 0
  record(value: string | null) {
    const delay =
      value && /^\d+$/.test(value) ? Number(value) * 1000 : Date.parse(value ?? '') - Date.now()
    this.until = Math.max(this.until, Date.now() + (Number.isFinite(delay) ? delay : 1000))
  }
  remaining() {
    return Math.max(0, Math.ceil((this.until - Date.now()) / 1000))
  }
}
export class Mutation<T> {
  readonly #key = crypto.randomUUID()
  get key() {
    return this.#key
  }
  constructor(private run: (key: string) => Promise<T>) {}
  replay() {
    return this.run(this.key)
  }
}
export interface HttpClientOptions {
  scope: () => Scope
  baseUrl: string
  csrf: () => string
  onAuthError: (status: 401 | 403) => void
  onSessionMismatch?: () => void
  guard?: GuardChallengeCoordinator
  transport?: (r: Request) => Promise<Response>
}
export class HttpClient {
  readonly cache = new EtagMemoryCache()
  readonly rate = new RateLimitTracker()
  private readonly scope: () => Scope
  private readonly baseUrl: string
  private readonly csrf: () => string
  private readonly guard: GuardChallengeCoordinator
  private readonly transport: (r: Request) => Promise<Response>
  private readonly onAuthError: (status: 401 | 403) => void
  private boundToken?: string
  private readonly onSessionMismatch?: () => void
  bindSession(token: string | undefined) {
    this.boundToken = token
  }
  private epoch = 0
  constructor(options: HttpClientOptions) {
    this.scope = options.scope
    this.baseUrl = options.baseUrl
    this.csrf = options.csrf
    this.onSessionMismatch = options.onSessionMismatch
    this.onAuthError = options.onAuthError
    this.guard = options.guard ?? new GuardChallengeCoordinator()
    this.transport = options.transport ?? ((r) => fetch(r))
  }
  clear() {
    this.binarySession.abort()
    this.binarySession = new AbortController()
    this.epoch++
    this.cache.clear()
  }
  private binarySession = new AbortController()
  get binarySignal() {
    return this.binarySession.signal
  }
  async upload(options: {
    id: string
    file: Blob
    offset: number
    signal: AbortSignal
    progress: (bytes: number) => void
  }) {
    const { id, file, progress } = options
    const signal = AbortSignal.any([options.signal, this.binarySignal])
    const token = this.boundToken
    let offset = options.offset
    const api = this.api()
    for (;;) {
      signal.throwIfAborted()
      if (!token || token !== this.boundToken || token !== this.csrf()) {
        this.clear()
        this.onSessionMismatch?.()
        throw new DOMException('Session changed', 'AbortError')
      }
      const body = file.slice(offset, offset + 4 * 1024 * 1024, 'application/octet-stream')
      const { data } = await api.PATCH('/api/v1/media/uploads/{id}/content', {
        params: {
          path: { id },
          header: { 'Upload-Offset': offset, 'Content-Type': 'application/octet-stream' },
        },
        body,
        bodySerializer: () => body,
        signal,
      })
      signal.throwIfAborted()
      if (!data || !body.size || data.uploaded_bytes !== offset + body.size)
        throw new HttpError(409, 'conflict')
      offset = data.uploaded_bytes
      progress(offset)
      if (offset === file.size) return data
    }
  }
  private async guarded(send: () => Promise<Response>, check: () => void) {
    const response = await send()
    check()
    if (
      response.status === 403 &&
      response.headers.has('X-Guard-Challenge') &&
      (await this.guard.resolve(response))
    ) {
      void response.body?.cancel().catch(() => {})
      check()
      return send()
    }
    return response
  }
  async revealAuthor(path: string, reason: string) {
    const url = new URL(path, this.baseUrl)
    const match = /^\/api\/v1\/admin\/(?:[a-z]+\/)+([\da-f-]+)\/author-reveal$/.exec(url.pathname)
    if (!match || url.origin !== new URL(this.baseUrl).origin || url.search || url.hash)
      throw new HttpError(400, 'invalid')
    type RevealPath = Extract<keyof paths, `${string}/author-reveal`>
    const route = url.pathname.replace(
      /\/[\da-f-]+\/author-reveal$/,
      '/{id}/author-reveal',
    ) as RevealPath
    const epoch = this.epoch
    const { data } = await this.api().POST(route, {
      params: { path: { id: match[1] } },
      body: { reason: reason.trim() || undefined },
      redirect: 'error',
    })
    if (epoch !== this.epoch) throw new DOMException('Session changed', 'AbortError')
    return data!
  }
  async preview(path: string, abort: AbortSignal) {
    const signal = AbortSignal.any([abort, this.binarySignal])
    const url = new URL(path, this.baseUrl)
    if (
      url.origin !== new URL(this.baseUrl).origin ||
      url.search ||
      url.hash ||
      ![
        /^\/api\/v1\/(?:resources\/[1-9]\d{9}|admin\/resources\/(?:[\da-f-]+\/)?versions\/[\da-f-]+)\/files\/[\da-f-]+\/preview$/,
        /^\/api\/v1\/community\/posts\/[1-9]\d{9}\/images\/[\da-f-]+$/,
        /^\/api\/v1\/admin\/community\/(?:posts|managed)\/[\da-f-]+\/images\/[\da-f-]+\/preview$/,
      ].some((pattern) => pattern.test(url.pathname))
    )
      throw new HttpError(400, 'invalid')
    const response = await this.guarded(
      () =>
        this.transport(
          new Request(url, {
            credentials: 'same-origin',
            cache: 'no-store',
            redirect: 'error',
            signal,
          }),
        ),
      () => signal.throwIfAborted(),
    )
    signal.throwIfAborted()
    if (!response.ok) {
      const status = response.status
      const auth = status === 401 || status === 403
      if (status === 429) this.rate.record(response.headers.get('Retry-After'))
      // Read the problem before clearing the session aborts this response's body.
      if (auth) this.cache.clear()
      const problem = await response.json().catch(() => null)
      signal.throwIfAborted()
      if (auth) {
        this.clear()
        this.onAuthError(status)
      }
      const fallback =
        status === 404
          ? 'not_found'
          : status === 403
            ? 'forbidden'
            : status === 401
              ? 'unauthorized'
              : 'invalid'
      throw new HttpError(status, problem?.code ?? fallback, auth)
    }
    const max = 50 * 1024 * 1024
    const mime = response.headers.get('Content-Type')?.split(';')[0] ?? ''
    if (!/^(application\/pdf|image\/(png|gif|jpeg|webp)|text\/(plain|markdown))$/.test(mime)) {
      await response.body?.cancel()
      throw new HttpError(415, 'unsupported_media_type')
    }
    if (!response.body || Number(response.headers.get('Content-Length')) > max) {
      await response.body?.cancel()
      throw new HttpError(413, 'payload_too_large')
    }
    const reader = response.body.getReader()
    const chunks: BlobPart[] = []
    let total = 0
    for (;;) {
      const { done, value } = await reader.read()
      signal.throwIfAborted()
      if (done) break
      total += value.length
      if (total > max) {
        await reader.cancel()
        throw new HttpError(413, 'payload_too_large')
      }
      chunks.push(value as Uint8Array<ArrayBuffer>)
    }
    return new Blob(chunks, { type: mime })
  }
  forQuery(ctx: QueryFunctionContext) {
    return <P extends object = paths>() => this.api<P>(ctx)
  }
  api<P extends object = paths>(ctx?: QueryFunctionContext) {
    const scope = { ...this.scope() }
    const epoch = this.epoch
    return createClient<P>({
      baseUrl: this.baseUrl,
      credentials: 'same-origin',
      fetch: async (request) => {
        if (new URL(request.url).origin !== new URL(this.baseUrl).origin)
          throw new Error('Cross-origin API request')
        const key = this.cache.key(scope, request.url)
        const read = request.method === 'GET'
        const entry = read ? this.cache.get(key) : undefined
        const headers = request.headers
        headers.set('Accept-Language', scope.locale)
        const authFlow = ['/api/v1/auth/login', '/api/v1/auth/logout'].includes(
          new URL(request.url).pathname,
        )
        if (entry) headers.set('If-None-Match', entry.tag)
        const checkEpoch = (expected = epoch) => {
          if (expected !== this.epoch) throw new DOMException('Session changed', 'AbortError')
        }
        const send = () => {
          checkEpoch()
          if (!read) {
            const token = this.csrf()
            if (
              !authFlow &&
              this.boundToken !== undefined &&
              (!token || token !== this.boundToken)
            ) {
              this.clear()
              this.onSessionMismatch?.()
              throw new DOMException('Session changed', 'AbortError')
            }
            headers.set('X-CSRF-Token', token)
          }
          return this.transport(
            new Request(request.clone(), {
              cache: 'no-store',
              signal: ctx?.signal ?? request.signal,
            }),
          )
        }
        const response = await this.guarded(send, checkEpoch)
        checkEpoch()
        const sensitive = /\bno-store\b/i.test(response.headers.get('Cache-Control') ?? '')
        if (sensitive) {
          this.cache.delete(key)
          if (ctx) markNoStore(ctx)
        }
        if (response.status === 304 && entry && !sensitive)
          return new Response(entry.body, { headers: { 'Content-Type': 'application/json' } })
        if (!response.ok) {
          if (response.status === 429) this.rate.record(response.headers.get('Retry-After'))
          let handled = false
          if (response.status === 401 || response.status === 403) {
            this.clear()
            handled = true
            this.onAuthError(response.status)
          }
          const errorEpoch = this.epoch
          const problem = await response.json().catch(() => null)
          checkEpoch(errorEpoch)
          const fallback =
            response.status === 401
              ? 'unauthorized'
              : response.status === 403
                ? 'forbidden'
                : 'internal'
          throw new HttpError(response.status, problem?.code ?? fallback, handled)
        }
        const tag = response.headers.get('ETag')
        if (read && tag && !sensitive) {
          const body = await response.clone().text()
          checkEpoch()
          this.cache.set(key, tag, body)
        }
        return response
      },
    })
  }
}
