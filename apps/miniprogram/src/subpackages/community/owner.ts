import { HttpError } from '@stuhelper/client-core'
import { api } from '../../runtime/http'
import type { Schema } from '../../runtime/session'

// A hidden or pending post is addressable only through the owner's cursor list.
export async function myPost(code: string, signal: AbortSignal) {
  let cursor: string | undefined
  do {
    const page: Schema['CommunityPageCommunityPost'] = (
      await api().GET('/api/v1/me/posts', { params: { query: { cursor } }, signal })
    ).data!
    const found = page.items.find((p) => p.short_code === code)
    if (found) return found
    cursor = page.next_cursor
  } while (cursor)
  throw new HttpError(404, 'not_found')
}
