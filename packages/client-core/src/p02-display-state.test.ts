import { describe, expect, it, vi } from 'vitest'
import { deferred } from '../../test-utils/deferred'
import {
  formatDateOnly,
  formatInstant,
  formatIsoWeekday,
  HttpClient,
  HttpError,
  isTerminalDenial,
  ratingLevels,
  ratingState,
  recommendationLevel,
  type TerminalDenial,
} from './index'
import { createWechatTransport, wechatErrorCode } from './miniprogram'

describe('calendar and instant semantics', () => {
  it('keeps calendar days fixed while rendering instants in the requested zone', () => {
    const instant = '2024-02-29T23:30:00-08:00'
    expect(formatInstant(instant, 'en-US', 'America/Los_Angeles')).toContain('Feb 29, 2024')
    expect(formatInstant(instant, 'en-US')).toContain('Mar 1, 2024')
    expect(formatDateOnly('2024-02-29', 'en-US')).toBe('Feb 29, 2024')
    expect(() => formatDateOnly('2023-02-29', 'en-US')).toThrow(RangeError)
    expect(() => formatDateOnly(instant, 'en-US')).toThrow(RangeError)
    expect(() => formatInstant('2024-02-29', 'en-US')).toThrow(RangeError)
    expect(() => formatInstant('2024-02-29Z', 'en-US')).toThrow(RangeError)
    expect(() => formatInstant('2023-02-29T10:00:00Z', 'en-US')).toThrow(RangeError)
    expect(() => formatInstant('2024-02-29T23:30:00', 'en-US')).toThrow(RangeError)
  })

  const locales = ['zh-CN', 'en-US', 'ar-EG', 'fr-FR', 'es-ES', 'ja-JP', 'ko-KR', 'ru-RU']
  it.each(locales)('formats ISO Monday to Sunday in %s', (locale) => {
    const fmt = new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone: 'UTC' })
    for (let day = 1; day <= 7; day++)
      expect(formatIsoWeekday(day, locale)).toBe(fmt.format(Date.UTC(2024, 0, day)))
    for (const day of [0, 1.5, 8, NaN]) expect(() => formatIsoWeekday(day, locale)).toThrow(RangeError)
  })
})

describe('server-controlled rating display', () => {
  const averages = { recommendation: 1, quality: 1.49, difficulty: 1.5, workload: 3.5, grading: 5 }
  it('distinguishes an absent summary, no reviews and a withheld recommendation', () => {
    const empty = { review_count: 0, recommendation: 'unrated' as const }
    const one = { ...empty, review_count: 1, averages }
    expect(ratingState(empty)).toBe('empty')
    expect(ratingState(one)).toBe('unrated')
    expect(ratingLevels(undefined)).toBeUndefined()
    expect(ratingLevels(one)).toBeUndefined()
    const many = { ...one, review_count: 100 }
    expect(ratingLevels(many)).toBeUndefined()
    expect(recommendationLevel('unrated')).toBe(0)
  })

  it.each([
    ['not_recommended', 2],
    ['average', 3],
    ['recommended', 4],
    ['strongly_recommended', 5],
  ] as const)('uses the server verdict %s and rounds only the other four dimensions', (verdict, level) => {
    const summary = { review_count: 1, recommendation: verdict, averages }
    expect(ratingState(summary)).toBe('rated')
    expect(recommendationLevel(verdict)).toBe(level)
    const many = { ...summary, review_count: 23 }
    expect(ratingLevels(summary)).toEqual({
      recommendation: level,
      quality: 1,
      difficulty: 2,
      workload: 4,
      grading: 5,
    })
    expect(ratingLevels(many)).toEqual(ratingLevels(summary))
  })
})

it.each([
  [401, '/api/v1/schools', false],
  [403, '/api/v1/schools', false],
  [403, '/api/v1/auth/session', true],
] as const)('exposes terminal %i on %s before reading the problem body', async (status, path, sessionCheck) => {
  const body = deferred<{ code: string }>()
  const events: TerminalDenial[] = []
  const cleared = vi.fn()
  const http = new HttpClient({
    baseUrl: 'https://example.test',
    scope: () => ({ principal: 'u', school: 'east', locale: 'en-US' }),
    transport: async () => {
      const response = new Response(null, { status })
      response.json = () => body.promise
      return response
    },
    onTerminalDenial: (event) => events.push(event),
    onAuthError: cleared,
    onSessionDenied: cleared,
  })
  http.cache.set('key', 'tag', 'private')
  const request = http.api().GET(path).catch((error: unknown) => error)
  try {
    await vi.waitFor(() => expect(cleared).toHaveBeenCalledOnce())
    expect(http.cache.size).toBe(0)
    expect(events).toHaveLength(1)
    expect(events[0]).toMatchObject({
      status, pathname: path, method: 'GET', sessionCheck, source: 'response',
      sessionEpoch: 0, cacheEpoch: 0,
    })
  } finally {
    body.resolve({ code: 'denied' })
  }
  const error = await request
  expect(isTerminalDenial(error)).toBe(true)
  expect((error as HttpError).denial).toBe(events[0])
  expect(isTerminalDenial(new DOMException('Cancelled', 'AbortError'))).toBe(false)
})

it('emits a single terminal failure when bearer rotation fails, and none on a successful rotation', async () => {
  for (const fresh of [null, 'fresh']) {
    const events: TerminalDenial[] = []
    const clear = vi.fn()
    const http = new HttpClient({
      baseUrl: 'https://example.test',
      scope: () => ({ principal: 'u', school: 'east', locale: 'en-US' }),
      authMode: 'bearer',
      getAccessToken: () => 'old',
      refreshAccessToken: async () => fresh,
      transport: async (request) => request.headers.get('Authorization') === 'Bearer fresh'
        ? Response.json([])
        : new Response(null, { status: 401 }),
      onTerminalDenial: (event) => events.push(event),
      onAuthError: clear,
    })
    const results = await Promise.allSettled([
      http.api().GET('/api/v1/schools'),
      http.api().GET('/api/v1/schools'),
    ])
    expect(clear).toHaveBeenCalledTimes(fresh ? 0 : 1)
    expect(events).toHaveLength(fresh ? 0 : 1)
    if (!fresh) expect(events[0]).toMatchObject({ source: 'refresh', status: 401 })
    for (const result of results) {
      if (fresh) expect(result.status).toBe('fulfilled')
      else {
        expect(result.status).toBe('rejected')
        if (result.status === 'rejected') expect(result.reason.denial).toBe(events[0])
      }
    }
  }
})

it('classifies only real WeChat transport failures as network errors', async () => {
  const bug = new TypeError('request setup')
  const transport = createWechatTransport({
    request({ fail }) {
      fail({ errMsg: 'request:fail timeout' })
      return { abort: vi.fn() }
    },
  })
  const broken = createWechatTransport({ request() { throw bug } })
  const request = new Request('https://example.test')
  await expect(transport(request)).rejects.toMatchObject({ status: 0, code: 'network' })
  await expect(broken(request)).rejects.toBe(bug)
  expect(wechatErrorCode(bug)).toBe('internal')
  expect(wechatErrorCode(new HttpError(0, 'network'))).toBe('network')
  expect(wechatErrorCode(new HttpError(403, 'forbidden'))).toBe('forbidden')
})
