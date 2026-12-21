import createClient from 'openapi-fetch'
import { PREVIEW_MAX_BYTES, isPreviewableMime } from './content'
import type { paths, components } from './generated/openapi.gen'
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
function fallbackErrorCode(status: number) {
  const codes: Record<number, string> = {
    401: 'unauthorized',
    403: 'forbidden',
    404: 'not_found',
    409: 'conflict',
    413: 'payload_too_large',
    415: 'unsupported_media_type',
    422: 'invalid',
    429: 'rate_limited',
  }
  return codes[status] ?? 'internal'
}
async function problemCode(response: Response) {
  const problem = await response.json().catch(() => null)
  return typeof problem?.code === 'string' ? problem.code : fallbackErrorCode(response.status)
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
  private cacheEpoch = 0
  private sessionEpoch = 0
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
    this.sessionEpoch++
    this.purgeCache()
    this.revokeBinaries()
  }
  revokeBinaries() {
    const previous = this.binarySession
    this.binarySession = new AbortController()
    previous.abort()
  }
  purgeCache() {
    this.cacheEpoch++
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
    if (response.status !== 403 || !response.headers.has('X-Guard-Challenge')) return response
    check()
    if (await this.guard.resolve(response)) {
      void response.body?.cancel().catch(() => {})
      check()
      return send()
    }
    return response
  }
  private handleErrorHeaders(response: Response) {
    const { status } = response
    if (status === 429) this.rate.record(response.headers.get('Retry-After'))
    if (status !== 401 && status !== 403) return false
    if (status === 401) this.clear()
    else this.purgeCache()
    this.onAuthError(status)
    return true
  }
  private safeURL(path: string, pattern: RegExp) {
    if (!path.startsWith('/api/v1/') || !pattern.test(path)) throw new HttpError(400, 'invalid')
    const url = new URL(path, this.baseUrl)
    if (
      url.origin !== new URL(this.baseUrl).origin ||
      url.pathname !== path ||
      url.search ||
      url.hash
    )
      throw new HttpError(400, 'invalid')
    return url
  }
  async revealAuthor(
    path: string,
    reason: string,
  ): Promise<components['schemas']['RevealReviewAuthorRow']> {
    const url = this.safeURL(
      path,
      /^\/api\/v1\/admin\/(?:[a-z0-9_-]+\/)+[0-9a-f-]+\/author-reveal$/,
    )
    const epoch = this.sessionEpoch
    const signal = this.binarySignal
    const response = await this.fetcher()(
      new Request(url, {
        method: 'POST',
        credentials: 'same-origin',
        redirect: 'error',
        signal,
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ reason: reason.trim() || undefined }),
      }),
    )
    const data = await response.json()
    signal.throwIfAborted()
    if (epoch !== this.sessionEpoch) throw new DOMException('Session changed', 'AbortError')
    return data
  }
  async preview(path: string, abort: AbortSignal) {
    const session = this.binarySignal
    const signal = AbortSignal.any([abort, session])
    const url = this.safeURL(
      path,
      /^\/api\/v1\/(?:[a-z0-9_-]+\/)+(?:files\/[0-9a-f-]+\/preview|images\/[0-9a-f-]+(?:\/preview)?)$/,
    )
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
    if (!response.ok) {
      // A response belonging to a previous session cannot invalidate its successor.
      if (session.aborted) session.throwIfAborted()
      const cancelled = abort.aborted
      const handled = this.handleErrorHeaders(response)
      // A synchronous consumer may abort its own controller in response to clear().
      const cancelledByClear = !cancelled && abort.aborted
      const code = await problemCode(response)
      if (response.status !== 401) signal.throwIfAborted()
      else if (!cancelledByClear) abort.throwIfAborted()
      throw new HttpError(response.status, code, handled)
    }
    signal.throwIfAborted()
    const mime = response.headers.get('Content-Type')?.split(';')[0] ?? ''
    if (!isPreviewableMime(mime)) {
      await response.body?.cancel()
      throw new HttpError(415, 'unsupported_media_type')
    }
    if (!response.body || Number(response.headers.get('Content-Length')) > PREVIEW_MAX_BYTES) {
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
      if (total > PREVIEW_MAX_BYTES) {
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
    return createClient<P>({
      baseUrl: this.baseUrl,
      credentials: 'same-origin',
      fetch: this.fetcher(ctx),
    })
  }
  private fetcher(ctx?: QueryFunctionContext) {
    const scope = { ...this.scope() }
    const session = this.sessionEpoch
    const cache = this.cacheEpoch
    return async (request: Request) => {
      if (new URL(request.url).origin !== new URL(this.baseUrl).origin)
        throw new Error('Cross-origin API request')
      const key = this.cache.key(scope, request.url)
      const get = request.method === 'GET'
      const read = get || request.method === 'HEAD'
      const entry = get ? this.cache.get(key) : undefined
      const headers = request.headers
      headers.set('Accept-Language', scope.locale)
      const authFlow = ['/api/v1/auth/login', '/api/v1/auth/logout'].includes(
        new URL(request.url).pathname,
      )
      if (entry) headers.set('If-None-Match', entry.tag)
      const checkEpoch = (expectedSession = session, expectedCache = cache) => {
        if (expectedSession !== this.sessionEpoch || (read && expectedCache !== this.cacheEpoch))
          throw new DOMException('Session changed', 'AbortError')
      }
      const send = () => {
        checkEpoch()
        if (!read) {
          const token = this.csrf()
          if (!authFlow && this.boundToken !== undefined && (!token || token !== this.boundToken)) {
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
        // Mark the denied observer before a fast session recheck can select it for recovery.
        const denied =
          response.status === 403 && ctx
            ? ctx.client.getQueryCache().find({ queryKey: ctx.queryKey })
            : undefined
        const denial = denied && new HttpError(403, 'forbidden', true)
        if (denied && denial) denied.setState({ data: undefined, status: 'error', error: denial })
        const handled = this.handleErrorHeaders(response)
        const errorSession = this.sessionEpoch
        const errorCache = this.cacheEpoch
        const code = await problemCode(response)
        checkEpoch(errorSession, errorCache)
        const error = new HttpError(response.status, code, handled)
        if (denied && denied.state.error === denial) denied.setState({ error })
        throw error
      }
      const tag = response.headers.get('ETag')
      if (get && tag && !sensitive) {
        const body = await response.clone().text()
        checkEpoch()
        this.cache.set(key, tag, body)
      }
      return response
    }
  }
}
