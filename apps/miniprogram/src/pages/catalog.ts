import { screen, pagination } from '../runtime/page'
import { menu } from '../runtime/routes'
import { api } from '../runtime/http'
import type { Schema } from '../runtime/session'

Page(
  screen('catalog', (v) => {
    v.set({ links: menu(['wiki']) })
    v.fill({ kind: 'course', q: '' })
    const load = pagination<Schema['CourseItem'] | Schema['TeacherItem']>(v, async (cursor) => {
      const params = { path: { school: v.school }, query: { q: v.form.q || undefined, cursor } }
      return v.form.kind === 'course'
        ? (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
        : (await api().GET('/api/v1/schools/{school}/teachers', { params })).data!
    })
    return { load: () => load(), more: () => load(true) }
  }),
)
