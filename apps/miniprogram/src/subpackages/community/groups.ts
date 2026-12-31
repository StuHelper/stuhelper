import { screen, pagination } from '../../runtime/page'
import { api } from '../../runtime/http'
import { go } from '../../runtime/routes'
import { session } from '../../runtime/session'
import { t } from '../../runtime/i18n'
import {
  campuses,
  groupBody,
  groupForm,
  groupKind,
  groupOptions,
  schoolChoices,
  writes,
} from './fields'

Page(
  screen('groups', (v) => {
    const { school, signal } = v
    const write = writes(v)
    const active = () => !!session.principal && !session.principal.closure_effective_at
    let mine = false,
      creating = false
    let filters = { campus: '', filterKind: '', q: '' }
    v.fill({ ...filters, invite: '' })
    function project() {
      const choices = groupOptions()
      v.set({
        ...choices,
        filterKinds: [{ value: '', label: t('common.all') }, ...choices.kinds],
        campusFilters: schoolChoices(school, true),
        campuses: schoolChoices(school),
      })
    }
    const list = pagination(v, async (cursor) => {
      if (mine)
        return (
          await api().GET('/api/v1/me/groups', { params: { query: { cursor, limit: 20 } }, signal })
        ).data!
      return (
        await api().GET('/api/v1/schools/{school}/groups', {
          signal,
          params: {
            path: { school },
            query: {
              cursor,
              limit: 20,
              q: filters.q || undefined,
              kind: groupKind(filters.filterKind),
              campus: filters.campus || undefined,
            },
          },
        })
      ).data!
    })
    async function browse(own = false) {
      mine = own
      creating = false
      filters = { campus: v.form.campus, filterKind: v.form.filterKind, q: v.form.q.trim() }
      v.set({ create: false, mine, items: [], more: false })
      await list()
    }
    return {
      project,
      visibility() {
        if (v.form.visibility === 'members_only') v.fill({ mode: 'invite_only' })
      },
      async load() {
        if (creating) return project()
        project()
        await browse(mine)
      },
      more: () => (creating ? undefined : list(true)),
      browse: () => browse(),
      pickKind({ value }) {
        v.fill({ filterKind: value })
        return browse()
      },
      pickCampus({ value }) {
        v.fill({ campus: value })
        return browse()
      },
      mine: () => browse(true),
      clear() {
        v.fill({ q: '', filterKind: '', campus: '' })
        return browse()
      },
      create() {
        if (!active()) return
        creating = true
        groupForm(v)
        v.set({ create: true, more: false })
      },
      cancel: () => browse(mine),
      async submit() {
        if (!active() || !creating) return
        const body = groupBody(v),
          campus_id = v.form.campusId
        if (!body || (campus_id && !campuses(school).some((c) => c.id === campus_id)))
          return v.done('error.invalid')
        if (campus_id) body.campus_id = campus_id
        const { data } = await write(['create', school, body], (headers) =>
          api().POST('/api/v1/schools/{school}/groups', {
            signal,
            params: { path: { school }, ...headers },
            body,
          }),
        )
        creating = false
        v.set({ create: false })
        v.done('groups.created')
        go('group', { school, code: data!.short_code })
      },
      async invite() {
        if (!active()) return
        const code = v.form.invite.trim()
        if (code.length < 12 || code.length > 128) return v.done('error.invalid')
        const { data } = await write(['invite', code], (params) =>
          api().POST('/api/v1/groups/join-by-invite', { signal, params, body: { code } }),
        )
        v.fill({ invite: '' })
        v.done('groups.joined')
        go('group', { code: data!.short_code })
      },
    }
  }),
)
