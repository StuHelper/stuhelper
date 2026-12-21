import { useScopedQuery } from '@stuhelper/vue-core'
import type { Schema } from '../../shared/school'
export type Post = Exclude<Schema['CommunityPost'], Schema['UnavailablePost']>
export const isStub = (post: Schema['CommunityPost']): post is Schema['UnavailablePost'] =>
  !('title' in post)
export type Comment = Schema['CommunityComment']
export type Meta = Schema['CommunityMeta']
export type NewPost = Schema['NewPost']
export type Receipt = Schema['CommunityReceipt']
export const zones = ['square', 'mutual_aid'] as const
export const kinds = ['course', 'teacher', 'resource'] as const
const square = ['course', 'resource', 'campus', 'market', 'team'] as const
const aid = ['errand', 'agency'] as const
export const channels = (zone: string): readonly NewPost['channel'][] =>
  zone === 'square' ? square : zone === 'mutual_aid' ? aid : [...square, ...aid]
export const postPath = (code: string) => '/community/posts/' + code
export function useMeta(school: () => string) {
  return useScopedQuery(
    'community-meta',
    async (api) =>
      school()
        ? (
            await api().GET('/api/v1/schools/{school}/community/meta', {
              params: { path: { school: school() } },
            })
          ).data!
        : null,
    school,
  )
}
