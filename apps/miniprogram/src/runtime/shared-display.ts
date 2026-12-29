import { fileTone } from './gradients'
import { formatInstant, ratingState } from '@stuhelper/client-core'
import { t, ui } from './i18n'
import type { Schema } from './session'
export { avatarTone } from './gradients'

export function formatBytes(bytes: number) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 2 ** 20) return (bytes / 1024).toFixed(1).replace(/\.0$/, '') + ' KB'
  if (bytes < 2 ** 30) return (bytes / 2 ** 20).toFixed(1) + ' MB'
  return (bytes / 2 ** 30).toFixed(2) + ' GB'
}

export function fileBadge(name: string) {
  const ext = name.match(/\.([a-z0-9]{1,5})$/i)?.[1].toUpperCase() ?? ''
  return { ext, fileTone: fileTone(ext) }
}

export function resourceSummary({ id, short_code, course_name, version }: Schema['Resource']) {
  const files = version.files
  return {
    id, short_code, course_name,
    title: version.title,
    tags: version.tags?.slice(0, 3),
    ...fileBadge(files[0]?.display_name ?? ''),
    size: formatBytes(files.reduce((sum, file) => sum + file.size_bytes, 0)),
    count: t('resources.fileCount', { count: files.length }),
  }
}

export function dateGroup(value: string, now = Date.now()) {
  if (!value) return ''
  const date = (instant: string | number) =>
    formatInstant(instant, ui.loadedLocale, 'Asia/Shanghai', { dateStyle: 'medium' })
  const day = date(value)
  if (day === date(now)) return t('home.today')
  if (day === date(now - 86400000)) return t('common.yesterday')
  return day
}

export function relativeTime(value: string, now = Date.now()) {
  if (!value) return ''
  const minutes = Math.floor((now - Date.parse(value)) / 60000)
  if (minutes < 1) return t('common.justNow')
  if (minutes < 60) return t('common.minutesAgo', { count: minutes })
  if (minutes < 1440) return t('common.hoursAgo', { count: Math.floor(minutes / 60) })
  return dateGroup(value, now)
}

const recommendation = {
  unrated: '',
  not_recommended: 'browse.levelNotRecommended',
  average: 'browse.levelAverage',
  recommended: 'browse.levelRecommended',
  strongly_recommended: 'browse.levelStrongly',
}

export function reviewSummary(item: Schema['CoursesPage']['items'][number] | Schema['TeachersPage']['items'][number]) {
  const state = ratingState(item)
  return {
    count: state === 'empty' ? t('browse.noReviews') : t('academic.stats.reviews', { count: item.review_count }),
    badge: state === 'rated' ? recommendation[item.recommendation] : '',
    tone: state === 'rated' ? {
      strongly_recommended: 'gold', recommended: 'good', average: 'neutral',
      not_recommended: 'danger', unrated: 'neutral',
    }[item.recommendation] : 'neutral',
  }
}
