import { api, mutation } from '../runtime/http'
import { communityCard } from '../runtime/extensions'
import { avatarTone, coverHeight, coverTone } from '../runtime/gradients'
import { t } from '../runtime/i18n'
import type { Schema } from '../runtime/session'
import { relativeTime } from '../runtime/shared-display'

export type VisiblePost = Extract<Schema['CommunityPost'], { body: string }>
export function note(post: VisiblePost) {
  const authorName = post.anonymous
    ? post.anonymous_label || t('academic.author.anonymous')
    : post.author?.display_name || post.author?.username || t('academic.author.unavailable')
  const card = communityCard(post)
  const target = post.unavailable_reason || (card && !card.available)
    ? '' : card?.title || post.linked_title
  const refLabel = target && (post.linked_kind === 'course' || post.linked_kind === 'resource')
    ? t(post.linked_kind === 'course' ? 'mobile.courseLink' : 'mobile.resourceLink', { name: target })
    : target || t('community.link')
  const count = post.state === 'published' && !post.unavailable_reason ? post.images?.length : 0
  return {
    ...post,
    images: undefined,
    body: post.body.slice(0, 320),
    linked_card: card,
    refLabel,
    photoCount: count ? t('mobile.photos', { count }) : '',
    height: coverHeight(post.id),
    cover: coverTone(post.channel),
    author: post.anonymous ? null : post.author,
    authorName,
    initial: Array.from(authorName)[0],
    avatar: avatarTone(authorName),
    date: relativeTime(post.created_at),
  }
}

export async function toggleLike(post: VisiblePost, signal: AbortSignal) {
  const params = { path: { short_code: post.short_code }, ...mutation() }
  if (post.liked)
    await api().DELETE('/api/v1/community/posts/{short_code}/like', { params, signal })
  else await api().PUT('/api/v1/community/posts/{short_code}/like', { params, signal })
  signal.throwIfAborted()
  post.like_count = Math.max(0, post.like_count + (post.liked ? -1 : 1))
  post.liked = !post.liked
}
