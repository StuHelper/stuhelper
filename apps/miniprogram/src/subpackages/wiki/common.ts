import { formatInstant, HttpError } from '@stuhelper/client-core'
import { http, mutation } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import type { View } from '../../runtime/page'
import type { Schema } from '../../runtime/session'

// All collaboration endpoints are registered as no-store, including reads.
export const privateApi = () => http.api(undefined, { requireNoStore: true })
export const dateLabel = (value?: string) =>
  value?.includes('T') ? formatInstant(value, ui.loadedLocale) : value ?? ''

export const sectionLabel = (s: Schema['WikiSection']) => s.names[ui.loadedLocale] || s.names['zh-CN'] || s.slug

export async function workspace(v: View) {
  const { data } = await privateApi().GET('/api/v1/schools/{school}/wiki/me/workspace', {
    params: { path: { school: v.school } }, signal: v.signal,
  })
  v.signal.throwIfAborted()
  return data!
}

export function workState(item: { decision_action: string; draft_id?: string; state?: string }) {
  if (item.draft_id) return 'wiki.draft'
  switch (item.decision_action) {
    case 'superseded': return 'wiki.superseded'
    case 'approve': return 'wiki.approved'
    case 'reject': return 'resources.rejected'
    case 'hide': return 'wiki.hidden'
    case 'withdrawn': return 'wiki.withdrawn'
    default: return item.decision_action || item.state === 'failed' ? 'wiki.closed' : 'resources.pending'
  }
}

export function lineChanges(r: { added_lines?: number | null; removed_lines?: number | null }) {
  return r.added_lines != null && r.removed_lines != null
    ? '\u2066+' + r.added_lines + ' −' + r.removed_lines + '\u2069' : ''
}

export function versionRow(r: Schema['WikiVersion']) {
  const stats = lineChanges(r)
  return {
    id: r.id, title: r.title, summary: r.summary,
    label: t('wiki.version', { version: r.version_no }),
    detail: [
      r.author?.display_name || t('academic.author.anonymous'), dateLabel(r.published_at),
      r.origin && t('wiki.origin.' + r.origin), stats,
    ].filter(Boolean).join(' · '),
  }
}

// Keep only the most recent uncertain write of this kind for this view.
export function retryable(signal: AbortSignal) {
  let pending: { input: string; params: ReturnType<typeof mutation> } | undefined
  signal.addEventListener('abort', () => { pending = undefined })
  return async <T>(body: unknown, send: (params: ReturnType<typeof mutation>) => Promise<T>) => {
    signal.throwIfAborted()
    const input = JSON.stringify(body)
    if (pending?.input !== input) pending = { input, params: mutation() }
    try {
      const result = await send(pending.params)
      signal.throwIfAborted()
      pending = undefined
      return result
    } catch (error) {
      if (error instanceof HttpError && error.status >= 400 && error.status < 500) pending = undefined
      throw error
    }
  }
}
