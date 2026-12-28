import createClient from 'openapi-fetch'
import { PREVIEW_MAX_BYTES, isPreviewableMime } from './content'
import type { paths, components } from './generated/openapi.gen'
import type { QueryFunctionContext } from '@tanstack/query-core'
import { DenialCancellation, markNoStore } from './query'

export interface Scope {
  principal: string
  school: string
  locale: string
}
export interface HttpErrorMeta {
  eligibilityMissing?: string[]
  entitlementFeature?: string
  readingSlug?: string
}
/** Identity shared by the synchronous header notification and the final error.
 * Epochs describe the originating HTTP scope. No query string or body is retained. */
export interface TerminalDenial {
  readonly status: 401 | 403
  readonly source: 'response' | 'refresh'
  readonly pathname?: string
  readonly method?: string
  readonly sessionCheck: boolean
  readonly sessionEpoch: number
  readonly cacheEpoch: number
}
export class HttpError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly handled = false,
    readonly meta?: HttpErrorMeta,
    readonly denial?: TerminalDenial,
  ) {
    super(code)
  }
}
export function isTerminalDenial(error: unknown): error is HttpError & { status: 401 | 403 } {
  return error instanceof HttpError && (error.status === 401 || error.status === 403)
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
export interface ChallengeContext {
  signal: AbortSignal
  http: HttpClient
}
export type ChallengeHandler = (
  response: Response,
  ctx?: ChallengeContext,
) => Promise<'retry' | 'cancel' | 'pending'>
function parseChallengeMode(response: Response): string {
  const hdr = response.headers.get('X-Guard-Challenge') ?? ''
  const mm = /mode=(public|member)/.exec(hdr)
  if (mm) return mm[1]!
  const sm = /scope=(auth|read|write|download)/.exec(hdr)
  if (sm && sm[1] === 'auth') return 'public'
  return 'member'
}
export class GuardChallengeCoordinator {
  private active?: Promise<boolean>
  private activeMode?: string
  private controller?: AbortController
  constructor(private handler?: ChallengeHandler) {}
  reset() {
    const previous = this.controller
    this.controller = undefined
    this.active = undefined
    this.activeMode = undefined
    previous?.abort(new DOMException('Session changed', 'AbortError'))
  }
  async resolve(response: Response, ctx?: { signal?: AbortSignal; http?: HttpClient }) {
    if (!this.handler) return false
    const signal = ctx?.signal
    if (signal?.aborted) throw new DOMException('Session changed', 'AbortError')
    const mode = parseChallengeMode(response)
    for (;;) {
      if (signal?.aborted) throw new DOMException('Session changed', 'AbortError')
      if (this.active && this.activeMode !== mode) {
        await this.awaitWithSignal(this.active, signal).catch(() => {})
        continue
      }
      if (!this.active) {
        const controller = new AbortController()
        this.controller = controller
        this.activeMode = mode
        const promise = this.wait(response, this.handler, controller.signal, ctx?.http).finally(
          () => {
            if (this.active === promise) {
              this.active = undefined
              this.activeMode = undefined
            }
            if (this.controller === controller) this.controller = undefined
          },
        )
        // Avoid unhandledRejection when all callers abort via session switch before handler settles.
        promise.catch(() => {})
        this.active = promise
      }
      return await this.awaitWithSignal(this.active, signal)
    }
  }
  private awaitWithSignal<T>(target: Promise<T>, signal?: AbortSignal): Promise<T> {
    if (!signal) return target
    return new Promise<T>((resolve, reject) => {
      const onAbort = () => reject(new DOMException('Session changed', 'AbortError'))
      if (signal.aborted) {
        onAbort()
        return
      }
      signal.addEventListener('abort', onAbort, { once: true })
      target.then(
        (value) => {
          signal.removeEventListener('abort', onAbort)
          resolve(value)
        },
        (err) => {
          signal.removeEventListener('abort', onAbort)
          reject(err)
        },
      )
    })
  }
  private async wait(
    response: Response,
    handler: ChallengeHandler,
    signal: AbortSignal,
    http?: HttpClient,
  ) {
    for (;;) {
      if (signal.aborted) throw new DOMException('Session changed', 'AbortError')
      const decision = http
        ? await handler(response.clone(), { signal, http })
        : await handler(response.clone())
      if (signal.aborted) throw new DOMException('Session changed', 'AbortError')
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
// Some Fetch implementations accept a Blob even without a global stream constructor.
export function bufferedResponse(body: string | ArrayBuffer, init: ResponseInit) {
  const data =
    typeof ReadableStream === 'undefined' && typeof Blob !== 'undefined' ? new Blob([body]) : body
  return new Response(data, init)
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
function problemMeta(response: Response): HttpErrorMeta | undefined {
  const missing = response.headers.get('X-Eligibility-Missing')
  const feature = response.headers.get('X-Entitlement-Feature')
  const slug = response.headers.get('X-Reading-Slug')
  if (!missing && !feature && !slug) return undefined
  return {
    eligibilityMissing: missing ? missing.split(',').map((s) => s.trim()).filter(Boolean) : undefined,
    entitlementFeature: feature || undefined,
    readingSlug: slug || undefined,
  }
}
async function problemCode(response: Response) {
  const problem = await response.json().catch(() => null)
  return typeof problem?.code === 'string' ? problem.code : fallbackErrorCode(response.status)
}
/** Opt into protected delivery before any bytes are exposed to the caller. */
export interface ResponsePolicy {
  requireNoStore: true
  onEventChunk?: (bytes: Uint8Array) => void
  onExportChunk?: (bytes: Uint8Array) => void
}

export interface ChunkDelivery {
  kind: 'event' | 'export'
  consume: (bytes: Uint8Array) => void
}

export function hasNoStore(headers: Headers) {
  const value = headers.get('Cache-Control')
  return !!value && !value.includes('"') &&
    value.split(',').some(directive => directive.trim().toLowerCase() === 'no-store')
}

const PREVIEW_PATH_PATTERN = /^\/api\/v1\/(?:(?:[a-z0-9_-]+\/)+(?:files\/[0-9a-f-]+\/preview|images\/[0-9a-f-]+(?:\/preview)?)|admin\/profiles\/[0-9a-f-]+\/pending-avatar|admin\/teacher-homepage\/requests\/[0-9a-f-]+\/photo|schools\/[a-z0-9-]+\/teachers\/[1-9]\d{9}\/homepage\/photo)$/

export function isAllowedPreviewPath(pathname: string): boolean {
  return PREVIEW_PATH_PATTERN.test(pathname)
}

export interface HttpClientOptions {
  scope: () => Scope
  baseUrl: string
  authMode?: 'cookie' | 'bearer'
  getAccessToken?: () => string | undefined
  refreshAccessToken?: (signal: AbortSignal) => Promise<string | null>
  csrf?: () => string
  onAuthError: (status: 401 | 403) => void
  onSessionDenied?: () => void
  onTerminalDenial?: (denial: TerminalDenial) => void
  onSessionMismatch?: () => void
  guard?: GuardChallengeCoordinator
  extraHeaders?: () => Record<string, string>
  transport?: (r: Request, chunk?: ChunkDelivery) => Promise<Response>
}
const RESERVED_EXTRA_HEADERS = /^(?:accept-language|authorization|x-csrf-token|cookie|if-none-match)$/i
export class HttpClient {
  readonly cache = new EtagMemoryCache()
  readonly rate = new RateLimitTracker()
  private readonly scope: () => Scope
  private readonly baseUrl: string
  private readonly csrf: () => string
  private readonly guard: GuardChallengeCoordinator
  private readonly extraHeaders?: HttpClientOptions['extraHeaders']
  private readonly transport: NonNullable<HttpClientOptions['transport']>
  private readonly onAuthError: (status: 401 | 403) => void
  private readonly onSessionDenied?: () => void
  private readonly onTerminalDenial?: HttpClientOptions['onTerminalDenial']
  private readonly bearer: boolean
  private readonly getAccessToken?: HttpClientOptions['getAccessToken']
  private readonly refreshAccessToken?: HttpClientOptions['refreshAccessToken']
  private refreshPromise?: Promise<string | null>
  private boundToken?: string
  private readonly onSessionMismatch?: () => void
  bindSession(token: string | undefined) {
    this.boundToken = token
  }
  private cacheEpoch = 0
  private sessionEpoch = 0
  private sessionController = new AbortController()
  constructor(options: HttpClientOptions) {
    this.scope = options.scope
    this.baseUrl = options.baseUrl
    this.bearer = options.authMode === 'bearer'
    this.getAccessToken = options.getAccessToken
    this.refreshAccessToken = options.refreshAccessToken
    this.csrf = options.csrf ?? (() => '')
    this.onSessionMismatch = options.onSessionMismatch
    this.onAuthError = options.onAuthError
    this.onSessionDenied = options.onSessionDenied
    this.onTerminalDenial = options.onTerminalDenial
    this.guard = options.guard ?? new GuardChallengeCoordinator()
    this.extraHeaders = options.extraHeaders
    this.transport = options.transport ?? ((r) => fetch(r))
  }
  private applyExtraHeaders(target: Headers) {
    const extra = this.extraHeaders?.()
    if (!extra) return
    for (const [name, value] of Object.entries(extra)) {
      if (!value || RESERVED_EXTRA_HEADERS.test(name)) continue
      if (!target.has(name)) target.set(name, value)
    }
  }
  clear() {
    this.sessionEpoch++
    this.refreshPromise = undefined
    this.guard.reset()
    const previous = this.sessionController
    this.sessionController = new AbortController()
    previous.abort(new DOMException('Session changed', 'AbortError'))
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
    file: Blob | ArrayBuffer | { size: number }
    chunkReader?: (
      offset: number,
      length: number,
    ) => Blob | ArrayBuffer | Promise<Blob | ArrayBuffer>
    offset: number
    signal: AbortSignal
    progress: (bytes: number) => void
  }) {
    const { id, file, progress } = options
    const signal = AbortSignal.any([options.signal, this.binarySignal])
    const size = file instanceof ArrayBuffer ? file.byteLength : file.size
    const token = this.boundToken
    let offset = options.offset
    const api = this.api()
    for (;;) {
      signal.throwIfAborted()
      if (!this.bearer && (!token || token !== this.boundToken || token !== this.csrf())) {
        this.clear()
        this.onSessionMismatch?.()
        throw new DOMException('Session changed', 'AbortError')
      }
      const length = Math.min(size - offset, 4 * 1024 * 1024)
      const body = options.chunkReader
        ? await options.chunkReader(offset, length)
        : file instanceof ArrayBuffer
          ? file.slice(offset, offset + length)
          : 'slice' in file
            ? file.slice(offset, offset + length, 'application/octet-stream')
            : null
      signal.throwIfAborted()
      if (!body || (body instanceof ArrayBuffer ? body.byteLength : body.size) !== length)
        throw new HttpError(409, 'conflict')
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
      if (!data || !length || data.uploaded_bytes !== offset + length)
        throw new HttpError(409, 'conflict')
      offset = data.uploaded_bytes
      progress(offset)
      if (offset === size) return data
    }
  }
  private authenticated(request: Request, check: () => void, chunk?: ChunkDelivery) {
    // Keep the cookie path synchronous up to transport. Even an extra promise
    // hop here can delay a denial past the completion of a concurrent write.
    if (this.bearer) return this.sendBearer(request, check, chunk)
    return chunk ? this.transport(request, chunk) : this.transport(request)
  }
  private async sendBearer(request: Request, check: () => void, chunk?: ChunkDelivery) {
    const session = this.sessionController.signal
    const token = this.getAccessToken?.()
    const send = (value?: string) => {
      check()
      request.signal.throwIfAborted()
      const next = new Request(request.clone(), {
        signal: request.signal,
        credentials: 'omit',
        redirect: 'error',
      })
      next.headers.delete('X-CSRF-Token')
      if (value) next.headers.set('Authorization', 'Bearer ' + value)
      else next.headers.delete('Authorization')
      return chunk ? this.transport(next, chunk) : this.transport(next)
    }
    const response = await send(token)
    if (
      response.status !== 401 ||
      !this.refreshAccessToken ||
      /^\/api\/v1\/auth\/tokens(?:\/|$)/.test(new URL(request.url).pathname)
    )
      return response
    check()
    session.throwIfAborted()
    void response.body?.cancel().catch(() => {})
    const fresh = await this.refreshBearer(token, request)
    session.throwIfAborted()
    return send(fresh)
  }
  // Native downloads share the same rotation as JSON and binary requests.
  async refreshBearer(token: string | undefined, request?: Pick<Request, 'url' | 'method'>) {
    const session = this.sessionController.signal
    const latest = this.getAccessToken?.()
    // A late 401 may arrive after another request has already finished rotating.
    let fresh: string | null | undefined = latest !== token ? latest : null
    if (!fresh) {
      if (!this.refreshPromise) {
        const refresh = this.refreshAccessToken
        if (!refresh) throw new HttpError(401, 'unauthorized')
        const pending = Promise.resolve()
          .then(() => {
            session.throwIfAborted()
            return refresh(session)
          })
          .catch(() => null)
          .then((value) => {
            if (!value && !session.aborted) {
              const denial = this.terminalDenial(
                401,
                request && new URL(request.url).pathname,
                request?.method,
                'refresh',
              )
              throw new HttpError(401, 'unauthorized', true, undefined, denial)
            }
            return value
          })
          .finally(() => {
            if (this.refreshPromise === pending) this.refreshPromise = undefined
          })
        this.refreshPromise = pending
      }
      fresh = await this.refreshPromise
    }
    if (!fresh) throw new HttpError(401, 'unauthorized', true)
    session.throwIfAborted()
    return fresh
  }
  private async guarded(send: () => Promise<Response>, check: () => void, signal?: AbortSignal) {
    const response = await send()
    if (response.status !== 403 || !response.headers.has('X-Guard-Challenge')) return response
    check()
    if (await this.guard.resolve(response, { signal, http: this })) {
      void response.body?.cancel().catch(() => {})
      check()
      return send()
    }
    return response
  }
  private handleErrorHeaders(response: Response, pathname: string, method = 'GET') {
    const { status } = response
    if (status === 429) this.rate.record(response.headers.get('Retry-After'))
    if (status === 401 || status === 403)
      return this.terminalDenial(status, pathname, method, 'response')
  }
  private terminalDenial(
    status: 401 | 403,
    pathname: string | undefined,
    method: string | undefined,
    source: TerminalDenial['source'],
  ) {
    const sessionCheck = pathname === '/api/v1/auth/session'
    const denial: TerminalDenial = {
      status,
      source,
      pathname,
      method,
      sessionCheck,
      sessionEpoch: this.sessionEpoch,
      cacheEpoch: this.cacheEpoch,
    }
    if (status === 401 || sessionCheck) this.clear()
    else this.purgeCache()
    try {
      this.onTerminalDenial?.(denial)
    } finally {
      if (status === 403 && sessionCheck && this.onSessionDenied) this.onSessionDenied()
      else this.onAuthError(status)
    }
    return denial
  }
  private guardResponse(response: Response, expectedSession: number, signal: AbortSignal) {
    if (signal.aborted || expectedSession !== this.sessionEpoch)
      throw new DOMException('Session changed', 'AbortError')
    if (!response.body || [101, 204, 205, 304].includes(response.status)) return response
    // WeChat transports deliver buffered responses. api() and the ETag path
    // recheck the epoch after parsing, just as they do for a streamed response.
    if (typeof ReadableStream === 'undefined' || !response.body.getReader) return response
    const reader = response.body.getReader()
    let onAbort: (() => void) | undefined
    const cleanup = () => {
      if (onAbort) signal.removeEventListener('abort', onAbort)
      onAbort = undefined
    }
    const stream = new ReadableStream({
      start: (controller) => {
        const abort = () => {
          cleanup()
          void reader.cancel().catch(() => {})
          try {
            controller.error(new DOMException('Session changed', 'AbortError'))
          } catch {
            /* Stream already settled. */
          }
        }
        if (signal.aborted || expectedSession !== this.sessionEpoch) return abort()
        onAbort = abort
        signal.addEventListener('abort', abort, { once: true })
      },
      pull: async (controller) => {
        try {
          const { done, value } = await reader.read()
          if (signal.aborted || expectedSession !== this.sessionEpoch) {
            cleanup()
            void reader.cancel().catch(() => {})
            try {
              controller.error(new DOMException('Session changed', 'AbortError'))
            } catch {
              /* Stream already settled. */
            }
            return
          }
          if (done) {
            cleanup()
            controller.close()
          } else {
            controller.enqueue(value)
          }
        } catch (err) {
          cleanup()
          try {
            controller.error(err)
          } catch {
            /* Stream already settled. */
          }
        }
      },
      cancel: (reason) => {
        cleanup()
        return reader.cancel(reason)
      },
    })
    return new Response(stream, {
      status: response.status,
      statusText: response.statusText,
      headers: response.headers,
    })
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
        credentials: this.bearer ? 'omit' : 'same-origin',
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
  async preview(path: string, abort: AbortSignal, onForbidden?: () => void) {
    const session = this.binarySignal
    const signal = AbortSignal.any([abort, session])
    const url = this.safeURL(path, PREVIEW_PATH_PATTERN)
    const response = await this.guarded(
      () => {
        const headers = new Headers()
        this.applyExtraHeaders(headers)
        headers.set('Accept-Language', this.scope().locale)
        return this.authenticated(
          new Request(url, {
            headers,
            credentials: this.bearer ? 'omit' : 'same-origin',
            cache: 'no-store',
            redirect: 'error',
            signal,
          }),
          () => signal.throwIfAborted(),
        )
      },
      () => signal.throwIfAborted(),
      signal,
    )
    if (!response.ok) {
      // A response belonging to a previous session cannot invalidate its successor.
      if (session.aborted) session.throwIfAborted()
      const cancelled = abort.aborted
      const terminal = this.handleErrorHeaders(response, url.pathname)
      // Session recovery can remount the preview before the error body arrives.
      if (response.status === 403 && !signal.aborted) onForbidden?.()
      // A synchronous consumer may abort its own controller in response to clear().
      const cancelledByClear = !cancelled && abort.aborted
      const code = await problemCode(response)
      const meta = problemMeta(response)
      if (response.status !== 401) signal.throwIfAborted()
      else if (!cancelledByClear) abort.throwIfAborted()
      throw new HttpError(response.status, code, !!terminal, meta, terminal)
    }
    signal.throwIfAborted()
    const mime = response.headers.get('Content-Type')?.split(';')[0] ?? ''
    if (!isPreviewableMime(mime)) {
      await response.body?.cancel()
      throw new HttpError(415, 'unsupported_media_type')
    }
    if (typeof ReadableStream === 'undefined' || !response.body?.getReader) {
      const bytes = await response.arrayBuffer()
      signal.throwIfAborted()
      if (bytes.byteLength > PREVIEW_MAX_BYTES) throw new HttpError(413, 'payload_too_large')
      return new Blob([bytes], { type: mime })
    }
    if (Number(response.headers.get('Content-Length')) > PREVIEW_MAX_BYTES) {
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
  async downloadBlob(path: string, abort: AbortSignal) {
    const session = this.binarySignal
    const signal = AbortSignal.any([abort, session])
    const url = this.safeURL(
      path,
      /^\/api\/v1\/(?:admin\/feedback\/tickets\/[0-9a-f-]+\/attachments\/[0-9a-f-]+|me\/schedule\/terms\/[0-9a-f-]+\/calendar\.ics)$/,
    )
    const response = await this.guarded(
      () => {
        const headers = new Headers()
        this.applyExtraHeaders(headers)
        headers.set('Accept-Language', this.scope().locale)
        return this.authenticated(
          new Request(url, {
            headers,
            credentials: this.bearer ? 'omit' : 'same-origin',
            cache: 'no-store',
            redirect: 'error',
            signal,
          }),
          () => signal.throwIfAborted(),
        )
      },
      () => signal.throwIfAborted(),
      signal,
    )
    if (!response.ok) {
      if (session.aborted) session.throwIfAborted()
      const cancelled = abort.aborted
      const terminal = this.handleErrorHeaders(response, url.pathname)
      const cancelledByClear = !cancelled && abort.aborted
      const code = await problemCode(response)
      const meta = problemMeta(response)
      if (response.status !== 401) signal.throwIfAborted()
      else if (!cancelledByClear) abort.throwIfAborted()
      throw new HttpError(response.status, code, !!terminal, meta, terminal)
    }
    if (response.headers.get('X-StuHelper-Delivery-Purpose') !== 'explicit_export') {
      await response.body?.cancel()
      throw new HttpError(403, 'forbidden')
    }
    const bytes = await response.arrayBuffer()
    signal.throwIfAborted()
    const mime = response.headers.get('Content-Type')?.split(';')[0] ?? 'application/octet-stream'
    return new Blob([bytes], { type: mime })
  }
  forQuery(ctx: QueryFunctionContext) {
    return <P extends object = paths>() => this.api<P>(ctx)
  }
  api<P extends object = paths>(ctx?: QueryFunctionContext | readonly QueryFunctionContext[], policy?: ResponsePolicy) {
    const client = createClient<P>({
      baseUrl: this.baseUrl,
      credentials: this.bearer ? 'omit' : 'same-origin',
      fetch: this.fetcher(ctx, policy),
    })
    const currentSession = () => this.sessionEpoch
    const methods = new Set([
      'GET',
      'PUT',
      'POST',
      'DELETE',
      'OPTIONS',
      'HEAD',
      'PATCH',
      'TRACE',
      'request',
    ])
    return new Proxy(client, {
      get(target, prop, receiver) {
        const value = Reflect.get(target, prop, receiver)
        if (typeof prop !== 'string' || !methods.has(prop) || typeof value !== 'function')
          return value
        return async (...args: unknown[]) => {
          const startedSession = currentSession()
          const result = await value.apply(target, args)
          if (startedSession !== currentSession())
            throw new DOMException('Session changed', 'AbortError')
          return result
        }
      },
    })
  }
  private fetcher(ctx?: QueryFunctionContext | readonly QueryFunctionContext[], policy?: ResponsePolicy) {
    const scope = { ...this.scope() }
    const session = this.sessionEpoch
    const cache = this.cacheEpoch
    const sessionSignal = this.sessionController.signal
    const contexts: readonly QueryFunctionContext[] = !ctx ? [] : 'signal' in ctx ? [ctx] : ctx
    const querySignal = ctx && 'signal' in ctx ? ctx.signal : undefined
    return async (request: Request) => {
      const parsed = new URL(request.url)
      if (parsed.origin !== new URL(this.baseUrl).origin)
        throw new Error('Cross-origin API request')
      const key = this.cache.key(scope, request.url)
      const get = request.method === 'GET'
      const read = get || request.method === 'HEAD'
      if (policy?.onExportChunk && (!get || policy.onEventChunk))
        throw new HttpError(400, 'invalid')
      if (policy?.requireNoStore) this.cache.delete(key)
      const entry = get && !policy?.requireNoStore ? this.cache.get(key) : undefined
      const authFlow = [
        '/api/v1/auth/login',
        '/api/v1/auth/logout',
        '/api/v1/auth/oidc/start',
      ].includes(parsed.pathname)
      const sessionCheck = parsed.pathname === '/api/v1/auth/session'
      const checkSession = (expectedSession = session) => {
        if (expectedSession !== this.sessionEpoch)
          throw new DOMException('Session changed', 'AbortError')
      }
      const checkEpoch = (expectedSession = session, expectedCache = cache) => {
        checkSession(expectedSession)
        if (read && expectedCache !== this.cacheEpoch)
          throw new DOMException('Session changed', 'AbortError')
      }
      const requestAbort = new AbortController()
      const abortRequest = () =>
        requestAbort.abort(new DOMException('Session changed', 'AbortError'))
      if (sessionSignal.aborted) abortRequest()
      else sessionSignal.addEventListener('abort', abortRequest, { once: true })
      const detachSession = () => sessionSignal.removeEventListener('abort', abortRequest)
      // The query may be cancelled by its own 403 purge. Keep its cancellation
      // detachable from the session signal until we know the response status.
      let cancelled: DenialCancellation | undefined
      const onQueryAbort = () => {
        const c = contexts[0]
        const error = c?.client.getQueryCache().find({ queryKey: c.queryKey })?.state.error
        if (error instanceof DenialCancellation) cancelled = error
        abortRequest()
      }
      if (querySignal?.aborted) abortRequest()
      else querySignal?.addEventListener('abort', onQueryAbort, { once: true })
      const signal = !querySignal && request.signal
        ? AbortSignal.any([requestAbort.signal, request.signal])
        : requestAbort.signal
      const send = () => {
        checkEpoch()
        let csrfToken: string | undefined
        if (!read && !this.bearer) {
          const token = this.csrf()
          if (!authFlow && this.boundToken !== undefined && (!token || token !== this.boundToken)) {
            this.clear()
            this.onSessionMismatch?.()
            throw new DOMException('Session changed', 'AbortError')
          }
          csrfToken = token
        }
        const next = new Request(request.clone(), {
          cache: 'no-store',
          signal,
        })
        this.applyExtraHeaders(next.headers)
        next.headers.set('Accept-Language', scope.locale)
        if (entry) next.headers.set('If-None-Match', entry.tag)
        if (csrfToken !== undefined) next.headers.set('X-CSRF-Token', csrfToken)
        const onChunk = policy?.onEventChunk ?? policy?.onExportChunk
        return this.authenticated(next, checkEpoch, onChunk && {
          kind: policy?.onExportChunk ? 'export' : 'event',
          consume: (bytes) => {
            signal.throwIfAborted()
            checkSession()
            if (cache !== this.cacheEpoch) throw new DOMException('Scope changed', 'AbortError')
            onChunk(bytes)
          },
        })
      }
      let response: Response
      try {
        response = await this.guarded(send, checkEpoch, signal)
      } catch (err) {
        detachSession()
        throw err
      }
      try {
        checkSession()
      } catch (err) {
        detachSession()
        throw err
      }
      // A 401 (or 403 on /auth/session itself) belongs to the live session even if
      // an earlier scoped 403 already advanced cacheEpoch.
      if (response.status === 401 || (response.status === 403 && sessionCheck)) {
        // Keep this response's own error body readable (e.g. login invalid_credentials)
        // while clear() aborts all other requests in the ended session.
        detachSession()
        const terminal = this.handleErrorHeaders(response, parsed.pathname, request.method)
        const errorSession = this.sessionEpoch
        const code = await problemCode(response)
        checkSession(errorSession)
        throw new HttpError(response.status, code, !!terminal, problemMeta(response), terminal)
      }
      // A concurrent purge can abort a read whose 403 headers have already
      // arrived. Only its own still-current cancellation may become a denial.
      const denied =
        response.status === 403
          ? contexts
              .map((c) => c.client.getQueryCache().find({ queryKey: c.queryKey }))
              .filter((q): q is NonNullable<typeof q> => !!q)
          : []
      try {
        if (!cancelled || !denied.some((q) => q.state.error === cancelled)) checkEpoch()
      } catch (err) {
        detachSession()
        throw err
      }
      const purpose = response.headers.get('X-StuHelper-Delivery-Purpose')
      // Evict on any hint of no-store, but require an exact directive in hasNoStore before delivery.
      const sensitive = (purpose !== null && purpose !== 'public_cacheable') || /\bno-store\b/i.test(response.headers.get('Cache-Control') ?? '')
      if (sensitive) {
        this.cache.delete(key)
        for (const c of contexts) markNoStore(c)
      }
      if (response.status === 304 && entry && !sensitive) {
        detachSession()
        return this.guardResponse(
          bufferedResponse(entry.body, { headers: { 'Content-Type': 'application/json' } }),
          session,
          sessionSignal,
        )
      }
      if (!response.ok) {
        // Mark denied observers before a fast session recheck can select them for recovery.
        const meta = problemMeta(response)
        const denial = denied.length ? new HttpError(403, 'forbidden', true, meta) : undefined
        if (denial) {
          // Purge immediately, but let the problem body refine the inline error.
          // Ending the session still aborts the read.
          querySignal?.removeEventListener('abort', onQueryAbort)
          for (const q of denied) {
            q.setState({ data: undefined, status: 'error', error: denial })
            const onDenied = q.meta?.onDenied
            if (typeof onDenied === 'function') onDenied(denial, q.queryKey)
          }
        }
        const terminal = this.handleErrorHeaders(response, parsed.pathname, request.method)
        const errorSession = this.sessionEpoch
        const errorCache = this.cacheEpoch
        try {
          const code = await problemCode(response)
          if (denial) checkSession(errorSession)
          else checkEpoch(errorSession, errorCache)
          const error = new HttpError(response.status, code, !!terminal, meta, terminal)
          if (denial)
            for (const q of denied)
              if (q.state.error === denial) {
                q.setState({ error })
                const onDenied = q.meta?.onDenied
                if (typeof onDenied === 'function') onDenied(error, q.queryKey, denial)
              }
          throw error
        } finally {
          detachSession()
        }
      }
      if (policy?.requireNoStore && (!hasNoStore(response.headers) ||
        (policy.onExportChunk && (response.status !== 200 || purpose !== 'explicit_export')))) {
        detachSession()
        void response.body?.cancel().catch(() => {})
        // The server may already have committed this mutation. A malformed
        // success response must not masquerade as an authorization refusal.
        if (!hasNoStore(response.headers)) throw new TypeError('Missing no-store response policy')
        throw new HttpError(403, 'forbidden')
      }
      const tag = response.headers.get('ETag')
      if (get && tag && !sensitive) {
        try {
          const body = await this.guardResponse(response, session, sessionSignal).text()
          checkEpoch()
          this.cache.set(key, tag, body)
          return bufferedResponse(body, {
            status: response.status,
            statusText: response.statusText,
            headers: response.headers,
          })
        } finally {
          detachSession()
        }
      }
      detachSession()
      return this.guardResponse(response, session, sessionSignal)
    }
  }
}
