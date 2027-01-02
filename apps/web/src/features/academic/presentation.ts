import { useScopedQuery, useSchoolScope } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { dimensions, type Review } from './api'
import { dimensionLabelKeys, dimensionNames, levelKeys } from './ratings/levels'

export function useRatingText(style: 'academic' | 'browse' = 'academic') {
  const { t, locale } = useI18n()
  const school = useSchoolScope()
  const labels = useScopedQuery('review-presentation', async (api) => {
    if (!school.value) return null
    const path = { school: school.value }
    const { data } = await api().GET('/api/v1/schools/{school}/reviews/presentation', { params: { path } })
    return { school: path.school, labels: data?.rating_texts }
  }, () => [school.value])
  return (dimension: number, level: number) => {
    const custom = labels.data.value
    if (level > 0 && custom?.school === school.value) {
      const text = custom?.labels?.[`${locale.value}.${dimensions[dimension]}.${level}`]
      if (text) return text
    }
    if (style === 'browse') {
      const name = dimensionNames[dimension] ?? 'recommendation'
      return level === 0
        ? t(dimensionLabelKeys[name])
        : t(levelKeys[name][level] ?? 'browse.levelNone')
    }
    const name = dimensions[dimension] ?? 'recommendation'
    return level === 0
      ? t(`academic.ratings.${name}.label`)
      : t(`academic.ratings.${name}.level${level}`)
  }
}

export function useAuthorName() {
  const { t } = useI18n()
  return (review: Pick<Review, 'author' | 'teacher_name' | 'is_anonymous' | 'is_root_author' | 'anonymous_label' | 'signed'>) =>
    review.is_root_author ? t('academic.author.root')
      : review.anonymous_label || review.teacher_name || review.author?.display_name || review.author?.username ||
        t(review.signed ? 'academic.author.unavailable' : 'academic.author.anonymous')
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
  if (review.mine && review.state !== 'published')
    return `/me/reviews/${encodeURIComponent(review.id)}`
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
