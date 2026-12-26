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
type Channel = Schema['CommunityChannelSpec']
export function specs(meta: Meta | null | undefined, zone: string) {
  return (meta?.extension_channels ?? []).filter((spec) => !zone || zone === spec.zone)
}
export function channels(zone: string, meta?: Meta | null): string[] {
  const base = zone === 'square' ? square : zone === 'mutual_aid' ? aid : [...square, ...aid]
  return [...new Set([...base, ...specs(meta, zone).map((item) => item.channel)])]
}
export const channelLabel = (name: string, options: Channel[]) =>
  options.find((item) => item.channel === name)?.label_key || 'community.' + name
export function linkedKinds(options: Channel[]) {
  return [...new Set([...kinds, ...options.flatMap((item) => item.linked_kinds ?? [])])]
}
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
