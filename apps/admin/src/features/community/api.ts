import { useInvalidateModeration } from '../../shared/moderationCache'
import { useScopedMutation, useScopedPages } from '@stuhelper/vue-core'
import type { paths, components } from '@stuhelper/client-core'
type Schema = components['schemas']
type Query = NonNullable<paths['/api/v1/admin/community/posts']['get']['parameters']['query']>
type Row = Schema['CommunityPost'] | Schema['CommunityComment']
export type Entry = Exclude<Row, Schema['UnavailablePost']>
export type Action = Schema['CommunityModeration']['action']
export function useEntries(comments: () => boolean, filters: () => Query) {
  return useScopedPages<{ items: Row[]; next_cursor?: string }>({
    name: 'admin-community',
    args: () => [comments(), filters()],
    load: async (api, cursor) => {
      const path = comments() ? '/api/v1/admin/community/comments' : '/api/v1/admin/community/posts'
      return (await api().GET(path, { params: { query: { ...filters(), cursor } } })).data!
    },
  })
}
export function useModerate() {
  const invalidate = useInvalidateModeration()
  return useScopedMutation<{ id: string; comment: boolean; body: Schema['CommunityModeration'] }>(
    async (http, { id, comment, body }, key) => {
      await http
        .api()
        .POST(
          comment
            ? '/api/v1/admin/community/comments/{id}/moderate'
            : '/api/v1/admin/community/posts/{id}/moderate',
          { params: { path: { id }, header: { 'Idempotency-Key': key } }, body },
        )
      await invalidate()
    },
  )
}
