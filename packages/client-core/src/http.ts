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
// Only a definite client rejection consumes the retry key. A timeout can
// have committed on the server even if the client never received a receipt.
export function isUncertainMutation(error: unknown) {
  if (error instanceof HttpError)
    return error.status === 0 || error.status === 408 || error.status >= 500
  return !(error && typeof error === 'object' && 'name' in error && error.name === 'AbortError')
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
// A waiter may leave a shared operation without cancelling its peers.
function awaitWithSignal<T>(target: Promise<T>, signal?: AbortSignal, onCancel?: () => void) {
  if (!signal) return target
  return new Promise<T>((resolve, reject) => {
    const cancel = () => {
      signal.removeEventListener('abort', cancel)
      onCancel?.()
      reject(signal.reason ?? new DOMException('Cancelled', 'AbortError'))
    }
    target.then(
      value => { signal.removeEventListener('abort', cancel); resolve(value) },
      error => { signal.removeEventListener('abort', cancel); reject(error) },
    )
    if (signal.aborted) cancel()
    else signal.addEventListener('abort', cancel, { once: true })
  })
}

export class GuardChallengeCoordinator {
  private active?: {
    mode: string
    controller: AbortController
    promise: Promise<boolean>
    waiters: number
  }
  private generation = 0
  constructor(private handler?: ChallengeHandler) {}
  reset() {
    this.generation++
    const previous = this.active
    this.active = undefined
    previous?.controller.abort(new DOMException('Session changed', 'AbortError'))
  }
  async resolve(response: Response, ctx?: { signal?: AbortSignal; http?: HttpClient }) {
    if (!this.handler) return false
    const signal = ctx?.signal
    const mode = parseChallengeMode(response)
    const generation = this.generation
    while (this.active && this.active.mode !== mode) {
      // A different mode waits for the panel, but is not a consumer of its decision.
      await awaitWithSignal(this.active.promise, signal).catch(() => {})
      signal?.throwIfAborted()
      if (generation !== this.generation) throw new DOMException('Session changed', 'AbortError')
    }
    signal?.throwIfAborted()
    if (!this.active) {
      const controller = new AbortController()
      const result = this.wait(response, this.handler, controller.signal, ctx?.http)
      const promise = awaitWithSignal(result, controller.signal).finally(() => {
        if (this.active?.controller === controller) this.active = undefined
      })
      this.active = { mode, controller, promise, waiters: 0 }
    }
    const round = this.active
    round.waiters++
    let left = false
    const leave = () => {
      if (left) return
      left = true
      if (--round.waiters === 0 && this.active === round) {
        this.active = undefined
        round.controller.abort(new DOMException('Cancelled', 'AbortError'))
      }
    }
    try {
      return await awaitWithSignal(round.promise, signal, leave)
    } finally {
      leave()
    }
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

const PREVIEW_PATH_PATTERN = /^\/api\/v1\/(?!resources\/)(?:(?:[a-z0-9_-]+\/)+(?:files\/[0-9a-f-]+\/preview|images\/[0-9a-f-]+(?:\/preview)?)|admin\/profiles\/[0-9a-f-]+\/pending-avatar|admin\/teacher-homepage\/requests\/[0-9a-f-]+\/photo|schools\/[a-z0-9-]+\/teachers\/[1-9]\d{9}\/homepage\/photo)$/

export function isAllowedPreviewPath(pathname: string): boolean {
  return PREVIEW_PATH_PATTERN.test(pathname)
}

export type ResponseHeaders = (status: number, headers: Headers) => void

export class DeliveryError extends TypeError {
  readonly name = 'DeliveryError'
}

export function isCompleteExport(status: number, headers: Headers) {
  return status === 200 && hasNoStore(headers) &&
    headers.get('X-StuHelper-Delivery-Purpose') === 'explicit_export' &&
    !headers.has('Content-Range') && !headers.has('Location')
}

function terminalStatus(status: number, headers: Headers): status is 401 | 403 {
  return status === 401 || (status === 403 && !headers.has('X-Guard-Challenge'))
}

function isStrongETag(tag: string | null): tag is string {
  return tag !== null && /^"[!#-~\x80-\xff]*"$/.test(tag)
}

function sensitiveResponse(headers: Headers) {
  const purpose = headers.get('X-StuHelper-Delivery-Purpose')
  return (purpose !== null && purpose !== 'public_cacheable') ||
    /\bno-store\b/i.test(headers.get('Cache-Control') ?? '')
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
  transport?: (r: Request, chunk?: ChunkDelivery, onHeaders?: ResponseHeaders) => Promise<Response>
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
  private readonly endedBy = new WeakMap<AbortSignal, TerminalDenial>()
  private boundToken?: string
  private readonly onSessionMismatch?: () => void
  bindSession(token: string | undefined) {
    this.boundToken = token
  }
  private cacheEpoch = 0
  private readBodies = new AbortController()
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
    const previous = this.readBodies
    this.readBodies = new AbortController()
    previous.abort(new DOMException('Read invalidated', 'AbortError'))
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
  private authenticated(
    request: Request,
    check: () => void,
    chunk: ChunkDelivery | undefined,
    onHeaders: ResponseHeaders,
  ) {
    // Keep the cookie path synchronous up to transport. Even an extra promise
    // hop here can delay a denial past the completion of a concurrent write.
    if (!this.bearer) return this.transport(request, chunk, onHeaders)
    return this.sendBearer(request, check, chunk, onHeaders)
  }
  private async sendBearer(
    request: Request,
    check: () => void,
    chunk: ChunkDelivery | undefined,
    onHeaders: ResponseHeaders,
  ) {
    const session = this.sessionController.signal
    const token = this.getAccessToken?.()
    const refreshable = !!this.refreshAccessToken &&
      !/^\/api\/v1\/auth\/tokens(?:\/|$)/.test(new URL(request.url).pathname)
    const send = (value?: string, mayRefresh = false) => {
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
      return this.transport(next, chunk, (status, headers) => {
        if (status !== 401 || !mayRefresh) onHeaders(status, headers)
      })
    }
    const response = await send(token, refreshable)
    if (response.status !== 401 || !refreshable) return response
    check()
    session.throwIfAborted()
    request.signal.throwIfAborted()
    void response.body?.cancel().catch(() => {})
    const rotation = this.refreshBearer(token, request)
    const fresh = await awaitWithSignal(rotation, request.signal).catch(error => {
      // A failed rotation itself clears the session. Return its original
      // terminal denial to every waiter instead of masking it as cancellation.
      if (session.aborted) return rotation
      throw error
    })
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
            return awaitWithSignal(refresh(session), session)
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
    // A refresh endpoint can itself return a terminal denial. Its own
    // session cancellation must not erase the status or notify a second time.
    const denial = this.endedBy.get(session)
    if (!fresh && denial)
      throw new HttpError(denial.status, fallbackErrorCode(denial.status), true, undefined, denial)
    session.throwIfAborted()
    if (!fresh) throw new HttpError(401, 'unauthorized', true)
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
    if (status === 401 || sessionCheck) {
      this.endedBy.set(this.sessionController.signal, denial)
      this.clear()
    } else this.purgeCache()
    try {
      this.onTerminalDenial?.(denial)
    } finally {
      if (status === 403 && sessionCheck && this.onSessionDenied) this.onSessionDenied()
      else this.onAuthError(status)
    }
    return denial
  }
  private guardResponse(response: Response, signal: AbortSignal, cleanup: () => void) {
    // Buffered responses are checked after parsing in api(). For a stream,
    // keep cancellation connected until the last byte or consumer cancellation.
    if (!response.body?.getReader || typeof ReadableStream === 'undefined' ||
      [101, 204, 205, 304].includes(response.status)) {
      cleanup()
      return response
    }
    const reader = response.body.getReader()
    let done = false
    const release = () => {
      done = true
      signal.removeEventListener('abort', abort)
      cleanup()
    }
    let streamController: ReadableStreamDefaultController<Uint8Array>
    const abort = () => {
      release()
      void reader.cancel(signal.reason).catch(() => {})
      streamController.error(signal.reason ?? new DOMException('Cancelled', 'AbortError'))
    }
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        streamController = controller
        if (signal.aborted) return abort()
        signal.addEventListener('abort', abort, { once: true })
      },
      async pull(controller) {
        try {
          const result = await reader.read()
          if (done) return
          if (result.done) {
            release()
            controller.close()
          } else controller.enqueue(result.value)
        } catch (err) {
          if (!done) {
            release()
            controller.error(err)
          }
        }
      },
      cancel(reason) {
        release()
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
    abort?: AbortSignal,
  ): Promise<components['schemas']['RevealReviewAuthorRow']> {
    const url = this.safeURL(
      path,
      /^\/api\/v1\/admin\/(?:[a-z0-9_-]+\/)+[0-9a-f-]+\/author-reveal$/,
    )
    const epoch = this.sessionEpoch
    const signal = abort ? AbortSignal.any([abort, this.binarySignal]) : this.binarySignal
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
  private async binaryResponse(url: URL, abort: AbortSignal, onForbidden?: () => void) {
    const session = this.binarySignal
    const signal = AbortSignal.any([abort, session])
    const check = () => signal.throwIfAborted()
    const begin = (status: 401 | 403, headers: Headers) => {
      session.throwIfAborted()
      const cancelled = abort.aborted
      const denial = this.terminalDenial(status, url.pathname, 'GET', 'response')
      const epoch = this.sessionEpoch
      if (status === 403 && !signal.aborted) onForbidden?.()
      const cancelledByClear = !cancelled && abort.aborted
      return async (response?: Response): Promise<never> => {
        const source = response?.status === status ? response : new Response(null, { status, headers })
        const code = await problemCode(source)
        if (epoch !== this.sessionEpoch) throw new DOMException('Session changed', 'AbortError')
        if (status !== 401) check()
        else if (!cancelledByClear) abort.throwIfAborted()
        throw new HttpError(status, code, true, problemMeta(source), denial)
      }
    }
    let early: ReturnType<typeof begin> | undefined
    let response: Response
    try {
      response = await this.guarded(() => {
        check()
        const headers = new Headers()
        this.applyExtraHeaders(headers)
        headers.set('Accept-Language', this.scope().locale)
        return this.authenticated(new Request(url, {
          headers,
          credentials: this.bearer ? 'omit' : 'same-origin',
          cache: 'no-store',
          redirect: 'error',
          signal,
        }), check, undefined, (status, headers) => {
          if (!early && !signal.aborted && terminalStatus(status, headers))
            early = begin(status, headers)
        })
      }, check, signal)
    } catch (error) {
      if (early) return early()
      throw error
    }
    if (early) return early(response)
    if (response.status === 401 || response.status === 403)
      return begin(response.status, response.headers)(response)
    check()
    if (!response.ok) {
      if (response.status === 429) this.rate.record(response.headers.get('Retry-After'))
      const code = await problemCode(response)
      check()
      throw new HttpError(response.status, code, false, problemMeta(response))
    }
    return { response, signal }
  }
  async preview(path: string, abort: AbortSignal, onForbidden?: () => void) {
    const url = this.safeURL(path, PREVIEW_PATH_PATTERN)
    const { response, signal } = await this.binaryResponse(url, abort, onForbidden)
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
    const url = this.safeURL(
      path,
      /^\/api\/v1\/(?:admin\/feedback\/tickets\/[0-9a-f-]+\/attachments\/[0-9a-f-]+|me\/schedule\/terms\/[0-9a-f-]+\/calendar\.ics)$/,
    )
    const { response, signal } = await this.binaryResponse(url, abort)
    const calendar = url.pathname.endsWith('/calendar.ics')
    const mime = response.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase() ?? 'application/octet-stream'
    if (!isCompleteExport(response.status, response.headers) || (calendar && mime !== 'text/calendar')) {
      void response.body?.cancel().catch(() => {})
      throw new DeliveryError('Invalid export response')
    }
    const bytes = await response.arrayBuffer()
    signal.throwIfAborted()
    const length = response.headers.get('Content-Length')
    if (length !== null && !response.headers.has('Content-Encoding') &&
      (!/^\d+$/.test(length) || Number(length) !== bytes.byteLength))
      throw new DeliveryError('Incomplete export')
    if (calendar && !bytes.byteLength) throw new DeliveryError('Empty calendar export')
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
      get: (target, prop, receiver) => {
        const value = Reflect.get(target, prop, receiver)
        if (typeof prop !== 'string' || !methods.has(prop) || typeof value !== 'function')
          return value
        return async (...args: unknown[]) => {
          const session = this.sessionEpoch
          const cache = this.cacheEpoch
          const method = prop === 'request' ? String(args[0]).toUpperCase() : prop
          const read = method === 'GET' || method === 'HEAD'
          const result = await value.apply(target, args)
          if (session !== this.sessionEpoch || (read && cache !== this.cacheEpoch))
            throw new DOMException('Session changed', 'AbortError')
          if (read) {
            // Buffered transports have no stream listener while the parser runs.
            const init = args[prop === 'request' ? 2 : 1] as RequestInit | undefined
            init?.signal?.throwIfAborted()
            if (ctx && 'signal' in ctx) ctx.signal.throwIfAborted()
          }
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
      let entry = get && !policy?.requireNoStore ? this.cache.get(key) : undefined
      if (entry && !isStrongETag(entry.tag)) {
        this.cache.delete(key)
        entry = undefined
      }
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
      const signal = requestAbort.signal
      const readSignal = read ? this.readBodies.signal : undefined
      const abortRequest = () => requestAbort.abort(new DOMException('Session changed', 'AbortError'))
      const abortCaller = () => requestAbort.abort(request.signal.reason)
      // A query can be cancelled by its own 403 purge. Keep that listener
      // detachable without dropping the caller's independent signal.
      let cancelled: DenialCancellation | undefined
      const onQueryAbort = () => {
        const c = contexts[0]
        const error = c?.client.getQueryCache().find({ queryKey: c.queryKey })?.state.error
        if (error instanceof DenialCancellation) cancelled = error
        abortRequest()
      }
      const cleanup = () => {
        sessionSignal.removeEventListener('abort', abortRequest)
        querySignal?.removeEventListener('abort', onQueryAbort)
        request.signal?.removeEventListener('abort', abortCaller)
        readSignal?.removeEventListener('abort', abortRequest)
      }
      checkEpoch()
      request.signal?.throwIfAborted()
      querySignal?.throwIfAborted()
      sessionSignal.addEventListener('abort', abortRequest, { once: true })
      querySignal?.addEventListener('abort', onQueryAbort, { once: true })
      request.signal?.addEventListener('abort', abortCaller, { once: true })

      const evict = () => {
        this.cache.delete(key)
        for (const c of contexts) markNoStore(c)
      }
      // Process a terminal status once, synchronously at the first definitive
      // headers. A late body can refine the same denial, never start another.
      const beginDenial = (status: 401 | 403, headers: Headers) => {
        checkSession()
        const endsSession = status === 401 || sessionCheck
        const denied = endsSession ? [] : contexts
          .map(c => c.client.getQueryCache().find({ queryKey: c.queryKey }))
          .filter((q): q is NonNullable<typeof q> => !!q)
        if (!endsSession && (!cancelled || !denied.some(q => q.state.error === cancelled)))
          checkEpoch()
        if (sensitiveResponse(headers)) evict()
        if (endsSession) sessionSignal.removeEventListener('abort', abortRequest)
        else querySignal?.removeEventListener('abort', onQueryAbort)
        const head = new Response(null, { status, headers })
        const meta = problemMeta(head)
        const initial = new HttpError(status, fallbackErrorCode(status), true, meta)
        for (const q of denied) {
          q.setState({ data: undefined, dataUpdatedAt: 0, status: 'error', error: initial })
          const onDenied = q.meta?.onDenied
          if (typeof onDenied === 'function') onDenied(initial, q.queryKey)
        }
        const terminal = this.terminalDenial(status, parsed.pathname, request.method, 'response')
        const errorSession = this.sessionEpoch
        return async (response?: Response): Promise<never> => {
          const source = response?.status === status ? response : head
          const code = await problemCode(source)
          checkSession(errorSession)
          const error = new HttpError(status, code, true, problemMeta(source) ?? meta, terminal)
          for (const q of denied) {
            if (q.state.error !== initial) continue
            q.setState({ error })
            const onDenied = q.meta?.onDenied
            if (typeof onDenied === 'function') onDenied(error, q.queryKey, initial)
          }
          throw error
        }
      }
      let early: ReturnType<typeof beginDenial> | undefined
      const onHeaders: ResponseHeaders = (status, headers) => {
        if (!early && !signal.aborted && terminalStatus(status, headers))
          early = beginDenial(status, headers)
      }
      let unconditional = false
      const send = () => {
        checkEpoch()
        signal.throwIfAborted()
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
        else if (unconditional || policy?.requireNoStore) next.headers.delete('If-None-Match')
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
        }, onHeaders)
      }
      let streaming = false
      try {
        for (;;) {
          let response: Response
          try {
            response = await this.guarded(send, checkEpoch, signal)
          } catch (error) {
            if (early) return await early()
            throw error
          }
          if (early) return await early(response)
          if (response.status === 401 || response.status === 403)
            return await beginDenial(response.status, response.headers)(response)
          checkEpoch()
          // A transport may finish a committed write despite cancellation.
          // The caller still needs its receipt for same-session cleanup.
          if (read || !response.ok) signal.throwIfAborted()
          const sensitive = sensitiveResponse(response.headers)
          if (sensitive) evict()
          const tag = response.headers.get('ETag')
          const revalidated = response.status === 304
          if (revalidated) {
            if (entry && !sensitive && (tag === null || tag === entry.tag) && this.cache.get(key) === entry) {
              response = bufferedResponse(entry.body, { headers: { 'Content-Type': 'application/json' } })
            } else {
              // Drop both representations before an unconditional retry. An
              // observer must never keep the invalid entity on a failed retry.
              this.cache.delete(key)
              for (const c of contexts) {
                const q = c.client.getQueryCache().find({ queryKey: c.queryKey })
                q?.setState({ data: undefined, dataUpdatedAt: 0, status: 'pending', error: null })
              }
              if (!get || unconditional || policy?.onExportChunk || policy?.onEventChunk)
                throw new DeliveryError('Unusable conditional response')
              entry = undefined
              unconditional = true
              continue
            }
          }
          if (!response.ok) {
            if (response.status === 429) this.rate.record(response.headers.get('Retry-After'))
            const code = await problemCode(response)
            checkEpoch()
            signal.throwIfAborted()
            throw new HttpError(response.status, code, false, problemMeta(response))
          }
          if (policy?.requireNoStore && (!hasNoStore(response.headers) ||
            (policy.onExportChunk && !isCompleteExport(response.status, response.headers)))) {
            void response.body?.cancel().catch(() => {})
            if (!hasNoStore(response.headers)) throw new DeliveryError('Missing no-store response policy')
            throw new DeliveryError('Invalid export response')
          }
          // A scoped purge must not silence a late 401 or a concurrent POST.
          // It may cancel an accepted GET/HEAD body immediately.
          readSignal?.addEventListener('abort', abortRequest, { once: true })
          if (get && !revalidated && !sensitive && response.status === 200 &&
            !response.headers.has('Content-Range') && isStrongETag(tag)) {
            const body = await this.guardResponse(response, signal, cleanup).text()
            checkEpoch()
            signal.throwIfAborted()
            this.cache.set(key, tag, body)
            return bufferedResponse(body, {
              status: response.status,
              statusText: response.statusText,
              headers: response.headers,
            })
          }
          if (get && !revalidated) this.cache.delete(key)
          const guarded = this.guardResponse(response, read ? signal : sessionSignal, cleanup)
          streaming = true
          return guarded
        }
      } finally {
        if (!streaming) cleanup()
      }
    }
  }
}
