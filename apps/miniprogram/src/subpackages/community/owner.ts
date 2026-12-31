import { HttpError } from '@stuhelper/client-core'
import { api } from '../../runtime/http'
import type { Schema } from '../../runtime/session'

export type Post = Extract<Schema['CommunityPost'], { title: string }>
export const editable = (p: Post) =>
  p.mine && !p.locked && (p.state === 'published' || p.state === 'pending')

// A hidden or pending post is addressable only through the owner's cursor list.
export async function myPost(code: string, signal: AbortSignal) {
  const seen = new Set<string>()
  let cursor: string | undefined
  do {
    signal.throwIfAborted()
    const page: Schema['CommunityPageCommunityPost'] = (
      await api().GET('/api/v1/me/posts', { params: { query: { cursor } }, signal })
    ).data!
    const found = page.items.find((p) => p.short_code === code && 'mine' in p && p.mine)
    if (found) return found
    cursor = page.next_cursor
    if (!page.items.length || !cursor || seen.has(cursor)) break
    seen.add(cursor)
  } while (cursor)
  throw new HttpError(404, 'not_found')
}
