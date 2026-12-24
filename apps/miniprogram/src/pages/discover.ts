import { screen, options } from '../runtime/page'
import { api } from '../runtime/http'
import { menu, openTarget, go } from '../runtime/routes'
import { selectSchool, session } from '../runtime/session'

Page(
  screen('discover', ({ set, form, fill }) => ({
    async load() {
      const { data } = await api().GET('/api/v1/schools')
      if (!session.school && data?.length) session.school = data[0].slug
      fill({ school: session.school, kind: 'course' })
      set({
        schools: data?.map((s) => ({ value: s.slug, label: s.name })),
        member: !!session.principal,
        links: menu(['search', 'resources', 'groups', 'triage', 'settings']),
        kinds: options('search.kinds.', ['course', 'teacher', 'post', 'resource']),
      })
    },
    choose() {
      selectSchool(form.school)
      go('catalog')
    },
    open() {
      openTarget(form.kind, form.code, form.school)
    },
  })),
)
