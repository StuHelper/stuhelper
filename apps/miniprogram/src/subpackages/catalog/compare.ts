import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import type { Schema } from '../../runtime/session'
Page(
  screen('compare', (v) => {
    const school = v.school
    const selected = new Map<string, { id: string; name: string; short_code: string }>()
    let courses: Schema['CoursesPage']['items'] = []
    async function refresh() {
      const ids = [...selected.keys()].join(',')
      const result = ids
        ? (
            await api().GET('/api/v1/schools/{school}/reviews/summaries', {
              params: { path: { school }, query: { ids, target_kind: 'course' } },
            })
          ).data?.items
        : []
      const items = [...selected.values()].map((course) => ({
        ...course,
        summary: result?.find((s) => s.target_id === course.id),
      }))
      const rows = (
        ['quality', 'grading', 'difficulty', 'recommendation', 'workload'] as const
      ).map((key) => ({
        label: t('academic.dimensions.' + key),
        values: items.map(({ id, summary }) => ({
          id,
          score: summary?.rated_count ? summary.averages[key].toFixed(2) : '—',
        })),
      }))
      v.set({ items, rows })
    }
    async function search() {
      courses = (
        await api().GET('/api/v1/schools/{school}/courses', {
          params: { path: { school }, query: { q: v.form.q?.trim() || undefined, limit: 15 } },
        })
      ).data!.items
      v.set({ courses })
    }
    return {
      async load() {
        if (v.query.id) {
          const first = (
            await api().GET('/api/v1/schools/{school}/courses', {
              params: { path: { school }, query: { id: v.query.id } },
            })
          ).data?.items.find((c) => c.id === v.query.id)
          if (first) selected.set(first.id, first)
        }
        await refresh()
        await search()
      },
      search,
      async add({ id }) {
        const course = courses.find((c) => c.id === id)
        if (!course || selected.size >= 4) return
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
  }),
)
