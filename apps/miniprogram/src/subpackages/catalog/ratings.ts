import { ratingLevels, ratingState, recommendationLevel } from '@stuhelper/client-core'
import type { Schema } from '../../runtime/session'
import { t } from '../../runtime/i18n'

export const dimensions = [
  'recommendation',
  'quality',
  'difficulty',
  'workload',
  'grading',
] as const
const levelLabel = (key: (typeof dimensions)[number], level: number) =>
  t('academic.ratings.' + key + '.level' + level)
type Summary = Schema['ReviewSummary']
type Trend = Schema['ReviewTrend']

export function samples(row?: Summary | Trend) {
  if (!row) return t('browse.notEnoughData')
  return row.review_count
    ? t('academic.stats.reviews', { count: row.review_count })
    : t('browse.noReviews')
}

// Only a published verdict unlocks the five scores, including a term projection.
export function publishedScores(summary?: Summary, row?: Summary | Trend) {
  if (
    !summary || !recommendationLevel(summary.recommendation) ||
    !(summary.rated_count > 0) || !row || !(row.review_count > 0)
  ) return
  const scores = row.averages
  if (dimensions.every((key) =>
    Number.isFinite(scores?.[key]) && scores[key] >= 1 && scores[key] <= 5,
  )) return scores
}

export function summaryLevels(summary?: Summary) {
  return publishedScores(summary, summary) && ratingLevels(summary)
}

export function termLevels(summary: Summary | undefined, row?: Trend) {
  const scores = publishedScores(summary, row)
  if (!scores) return
  return Object.fromEntries(
    dimensions.map((key) => [key, Math.round(scores[key])]),
  ) as Record<(typeof dimensions)[number], number>
}

export function projectStats(summary?: Summary) {
  const levels = summaryLevels(summary)
  const bars = levels
    ? dimensions.map((key) => ({
        label: t('academic.dimensions.' + key),
        percent: levels[key] * 20,
        level: levelLabel(key, levels[key]),
      }))
    : []
  const methods = Object.entries(summary?.assessment_methods ?? {})
    .filter(([, count]) => count > 0)
    .map(([method, count]) => ({ label: t('academic.assessment.methods.' + method), count }))
  const counts = levels ? summary?.distribution?.recommendation : undefined
  const distribution =
    counts
      ?.map((count, i) => ({
        label: levelLabel('recommendation', i + 1),
        count,
        percent: Math.round((count * 100) / Math.max(1, ...counts)),
      }))
      .reverse() ?? []
  return {
    bars,
    radar: levels ? [{ id: 'subject', values: dimensions.map((key) => levels[key]) }] : [],
    methods,
    distribution,
    samples: samples(summary),
    insufficient: !!summary && ratingState(summary) === 'unrated',
  }
}

export function trends(summary?: Summary) {
  return (summary?.terms ?? []).map((row) => {
    const level = termLevels(summary, row)?.recommendation
    return {
      id: row.term_id,
      name: row.term_name,
      samples: samples(row),
      percent: level ? level * 20 : 0,
      level: level ? levelLabel('recommendation', level) : t('academic.stats.fewData'),
    }
  })
}
