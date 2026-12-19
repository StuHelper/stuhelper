import type { MaybeRefOrGetter } from 'vue'
import { useI18n } from 'vue-i18n'
import { dimensions, type Review } from './api'
import { dimensionLabelKeys, dimensionNames, levelKeys } from './ratings/levels'

export function useRatingText(
  _school?: MaybeRefOrGetter<string | undefined>,
  style: 'academic' | 'browse' = 'academic',
) {
  const { t } = useI18n()
  return (dimension: number, level: number) => {
    if (style === 'browse') {
      const name = dimensionNames[dimension] ?? 'recommendation'
      return level === 0 ? t(dimensionLabelKeys[name]) : t(levelKeys[name][level] ?? 'browse.levelNone')
    }
    const name = dimensions[dimension] ?? 'recommendation'
    return level === 0
      ? t(`academic.ratings.${name}.label`)
      : t(`academic.ratings.${name}.level${level}`)
  }
}

export function useAuthorName() {
  const { t } = useI18n()
  return (review: Pick<Review, 'author'>) =>
    review.author?.display_name || review.author?.username || t('academic.author.anonymous')
}

/** Only http(s) avatar URLs are rendered. */
export function safeAvatar(value: string | undefined) {
  if (!value) return ''
  try {
    const url = new URL(value, location.origin)
    return url.protocol === 'https:' || url.protocol === 'http:' ? url.href : ''
  } catch {
    return ''
  }
}

/** Own entries that are not public open in the personal area; others open in the discussion. */
export function reviewLink(review: Pick<Review, 'id' | 'short_code' | 'mine' | 'state'>) {
  if (review.mine && review.state !== 'published') return `/me/reviews/${encodeURIComponent(review.id)}`
  return `/reviews/${encodeURIComponent(review.short_code)}`
}

const stateTones: Record<string, 'success' | 'warning' | 'danger'> = {
  published: 'success',
  pending: 'warning',
  withdrawn: 'warning',
  hidden: 'danger',
  removed: 'danger',
  flagged: 'warning',
}

export function stateTone(state: string) {
  return stateTones[state] ?? 'neutral'
}
