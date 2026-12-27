import { ratingLevels, ratingState } from '@stuhelper/client-core'
import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import type { Schema } from '../../runtime/session'

const dimensions = ['quality', 'grading', 'difficulty', 'recommendation', 'workload'] as const
const initial = () => ({
  form: { q: '' },
  model: { items: [], rows: [], courses: [], selected: {} },
})

Page(
  screen('compare', (v) => {
    const { school, signal } = v
    const selected = new Map<string, Schema['CourseItem']>()
    let courses: Schema['CourseItem'][] = []
    let seed = v.query.id

    async function refresh() {
      const ids = [...selected.keys()].join(',')
      const result = ids
        ? (
            await api().GET('/api/v1/schools/{school}/reviews/summaries', {
              params: { path: { school }, query: { ids, target_kind: 'course' } },
              signal,
            })
          ).data!.items
        : []
      const items = [...selected.values()].map(({ id, name, short_code }) => {
        const summary = result.find((s) => s.target_id === id)
        const levels = ratingLevels(summary)
        const samples = !summary
          ? t('browse.notEnoughData')
          : ratingState(summary) === 'empty'
            ? t('browse.noReviews')
            : t('academic.stats.reviews', { count: summary.review_count })
        return { id, name, short_code, levels, samples }
      })
      const rows = items.some((item) => item.levels)
        ? dimensions.map((key) => ({
            label: t('academic.dimensions.' + key),
            values: items.map(({ id, levels }) => ({
              id,
              level: levels ? t('academic.ratings.' + key + '.level' + levels[key]) : '',
            })),
          }))
        : []
      v.set({
        items: items.map(({ id, name, short_code, samples }) => ({
          id,
          name,
          short_code,
          samples,
        })),
        rows,
        selected: Object.fromEntries(items.map(({ id }) => [id, true])),
      })
    }

    async function search() {
      courses = (
        await api().GET('/api/v1/schools/{school}/courses', {
          params: { path: { school }, query: { q: v.form.q.trim() || undefined, limit: 15 } },
          signal,
        })
      ).data!.items
      v.set({ courses: courses.map(({ id, name, course_code }) => ({ id, name, course_code })) })
    }
    return {
      async load() {
        if (seed) {
          const first = (
            await api().GET('/api/v1/schools/{school}/courses', {
              params: { path: { school }, query: { id: seed } },
              signal,
            })
          ).data!.items.find((c) => c.id === seed)
          if (first) selected.set(first.id, first)
          seed = ''
        }
        await refresh()
        await search()
      },
      search,
      async add({ id }) {
        const course = courses.find((c) => c.id === id)
        if (!course || selected.has(id) || selected.size >= 4) return
        selected.set(id, course)
        await refresh()
      },
      async remove({ id }) {
        selected.delete(id)
        await refresh()
      },
      async clear() {
        selected.clear()
        await refresh()
      },
    }
  }, { initial }),
)
