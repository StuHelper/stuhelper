import { formatInstant, HttpError } from '@stuhelper/client-core'
import { deterministic, http, retryable, type mutation } from '../../runtime/http'
import { ui } from '../../runtime/i18n'
import type { View } from '../../runtime/page'
import { session } from '../../runtime/session'

export const privateApi = () => http.api(undefined, { requireNoStore: true })

export function displayTime(value?: string) {
  return value ? formatInstant(value, ui.loadedLocale) : ''
}

export function canWrite() {
  const user = session.principal
  return (
    !!user &&
    !user.consent_required &&
    !user.closure_effective_at &&
    session.foreground &&
    session.capabilities.includes('open_platform')
  )
}

export function uncertain(error: unknown) {
  return !deterministic(error)
}

export async function removeIfPresent(request: Promise<unknown>) {
  try {
    await request
  } catch (error) {
    if (!(error instanceof HttpError && error.status === 404)) throw error
  }
}

// Only mutations with a replay key or an idempotent DELETE use this helper.
// Keep the original immutable input and key, never the response or follow-up GET.
export function writes(v: View) {
  const write = retryable(v.signal)
  let attempt = 0
  let retry: (() => Promise<void>) | undefined
  v.signal.addEventListener('abort', () => {
    retry = undefined
  })
  function clear() {
    retry = undefined
    v.set({ uncertain: false })
  }
  async function run<T>(request: (params: ReturnType<typeof mutation>) => Promise<T>, saved: (value: T) => void | Promise<void>) {
    if (retry) return
    // The shortest server replay window for these operations is ten minutes.
    const id = ++attempt
    const expires = Date.now() + 10 * 60_000
    async function send() {
      v.signal.throwIfAborted()
      if (Date.now() >= expires) {
        clear()
        throw new HttpError(409, 'conflict')
      }
      let result: T
      try {
        result = await write(id, request)
      } catch (error) {
        if (v.signal.aborted) throw error
        if (!uncertain(error)) {
          clear()
          throw error
        }
        retry = send
        v.set({ uncertain: true })
        return
      }
      clear()
      await saved(result)
    }
    await send()
  }
  return { run, clear, locked: () => !!retry, retryWrite: () => retry?.() }
}

export function webURL(raw: string, loopback = false) {
  if (!/^https?:\/\//i.test(raw) || /[\s\\#<>]|%0[ad]|%(?![a-f\d]{2})/i.test(raw)) return
  const authority = raw.split(/[/?]/)[2]
  if (!authority || /[@%]|:$|:0\d*$/.test(authority)) return
  try {
    const url = new URL(raw)
    if (!url.hostname || url.username || url.password) return
    if (url.protocol === 'https:') return url
    if (
      loopback &&
      /^(localhost|\[::1\]|127\.(?:\d{1,3}\.){2}\d{1,3})$/i.test(url.hostname) &&
      authority.toLowerCase().replace(/:80$/, '') === url.host
    )
      return url
  } catch {
    return
  }
}
