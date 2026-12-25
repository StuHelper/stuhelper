import { screen, pagination, favorite } from '../../runtime/page'
import { api } from '../../runtime/http'

Page(
  screen('subject', (v) => {
    const kind = v.query.kind === 'teacher' ? 'teacher' : 'course'
    const params = { path: { short_code: v.query.code } }
    let id = '',
      school = ''
    const list = pagination(
      v,
      async (cursor) =>
        (
          await api().GET('/api/v1/schools/{school}/reviews', {
            params: { path: { school }, query: { target_kind: kind, target_id: id, cursor } },
          })
        ).data!,
    )
    return {
      async load() {
        const data =
          kind === 'course'
            ? (await api().GET('/api/v1/catalog/courses/{short_code}', { params })).data!
            : (await api().GET('/api/v1/catalog/teachers/{short_code}', { params })).data!
        const subject = 'course' in data ? data.course : data.teacher
        id = subject.id
        school = data.school.slug
        let teacherNotes: { id: string; teacher_name: string; assessment: string; references_text: string; office_hours: string }[] = []
        if (kind === 'course') {
          try {
            const notesRes = await api().GET('/api/v1/schools/{school}/courses/{short_code}/teacher-notes', {
              params: { path: { school, short_code: subject.short_code } },
            })
            teacherNotes = notesRes.data?.items ?? []
          } catch {
            teacherNotes = []
          }
        }
        v.set({
          kind,
          subject,
          school: data.school,
          teacherNotes,
          links: 'course' in data ? data.teachers : data.courses,
        })
        await list()
      },
      more: () => list(true),
      async save() {
        await favorite(kind, id)
        v.done('favorites.saved')
      },
    }
  }),
)
