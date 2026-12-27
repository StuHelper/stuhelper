import { HttpError } from '@stuhelper/client-core'
import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'
import { campusSchools, switchCampus } from './campusSchool'

const initial = () => ({
  model: { schools: [], departments: [], items: [], more: false, department: '', recent: true },
})

Page(
  screen(
    'campusDirectory',
    (v) => {
      const { signal, school } = v
      let department = ''
      let submitted = ''
      let departments: { id: string; name: string }[] = []
      let rows: Schema['CourseItem'][] = []
      let cursor: string | undefined
      function project() {
        const numbers = new Intl.NumberFormat(ui.loadedLocale)
        v.set({
          schools: campusSchools(school),
          activeSchool: session.school === school,
          departments,
          department,
          recent: !department && !submitted,
          items: rows.map(({ id, course_code, short_code, name, credits }) => ({
            id,
            short_code,
            name,
            caption: [
              course_code,
              credits == null
                ? ''
                : t('academic.subject.credits', { credits: numbers.format(credits) }),
            ]
              .filter(Boolean)
              .join(' · '),
          })),
          more: !!cursor,
        })
      }
      async function search(more = false) {
        const q = v.form.q.trim()
        more = more && submitted === q && !!cursor
        const { data } = await api().GET('/api/v1/schools/{school}/courses', {
          params: {
            path: { school },
            query: {
              q: q || undefined,
              department_id: department || undefined,
              limit: 15,
              cursor: more ? cursor : undefined,
              sort: !q && !department ? 'recent' : 'name',
            },
          },
          signal,
        })
        signal.throwIfAborted()
        rows = more ? [...rows, ...data!.items] : data!.items
        submitted = q
        cursor = data!.next_cursor
        project()
      }
      return {
        async load() {
          const { data } = await api().GET('/api/v1/schools/{school}', {
            params: { path: { school } },
            signal,
          })
          if (!data || data.slug !== school) throw new HttpError(400, 'invalid')
          departments = data.departments.filter((d) => d.id).map(({ id, name }) => ({ id, name }))
          if (!departments.some((d) => d.id === department)) department = ''
          v.set({ name: data.name, description: data.description })
          await search()
        },
        project,
        pickSchool: ({ value }) => switchCampus('campusDirectory', school, value),
        pickDepartment({ value }) {
          if (value === department || (value !== '' && !departments.some((d) => d.id === value)))
            return
          department = value
          return search()
        },
        search: () => search(),
        more: () => (cursor ? search(true) : undefined),
      }
    },
    { initial, incremental: true },
  ),
)
