import { screen, options } from '../runtime/page'
import { api } from '../runtime/http'
import { miniProgramExtensions } from '../runtime/extensions'
import { allowed, go, menu, meta, openTarget } from '../runtime/routes'
import { selectSchool, session } from '../runtime/session'
import { t } from '../runtime/i18n'

Page(
  screen('discover', ({ set, form, fill }) => ({
    async load() {
      const { data } = await api().GET('/api/v1/schools')
      if (!session.school && data?.length) session.school = data[0].slug
      fill({ school: session.school, kind: 'course' })
      const extEntries = miniProgramExtensions()
        .flatMap((ext) => ext.discoverEntries ?? [])
        .filter(
          (e) =>
            (!e.capability || session.capabilities.includes(e.capability)) &&
            (!meta(e.route) || allowed(e.route)),
        )
        .map((e) => ({ value: e.route, name: t(e.label) }))
      set({
        schools: data?.map((s) => ({ value: s.slug, label: s.name })),
        member: !!session.principal,
        links: [...menu(['search', 'resources', 'wiki', 'groups', 'triage', 'settings']), ...extEntries],
        kinds: options('search.kinds.', [
          'course', 'teacher', 'post', 'resource', ...(allowed('wikiPage') ? ['wiki'] : []),
        ]),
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
