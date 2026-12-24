import { screen, pagination, options } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { go } from '../../runtime/routes'
import type { Schema } from '../../runtime/session'
Page(
  screen('groups', (v) => {
    let mine = false
    const path = { school: v.school }
    const list = pagination(v, async (cursor) =>
      mine
        ? (await api().GET('/api/v1/me/groups', { params: { query: { cursor } } })).data!
        : (
            await api().GET('/api/v1/schools/{school}/groups', {
              params: { path, query: { cursor, q: v.form.q || undefined } },
            })
          ).data!,
    )
    async function browse(own = false) {
      mine = own
      v.set({ create: false })
      await list()
    }
    return {
      load: () => list(),
      more: () => list(true),
      browse: () => browse(),
      mine: () => browse(true),
      create() {
        v.fill({ kind: 'study', mode: 'open', visibility: 'school' })
        v.set({
          create: true,
          kinds: options('groups.kinds.', ['study', 'club', 'course', 'project', 'interest']),
          modes: options('groups.joinModes.', ['open', 'approval', 'invite_only']),
          visibility: options('groups.visibilities.', ['school', 'members_only']),
        })
      },
      async submit() {
        type Body = Schema['CreateGroupBody']
        const { name, kind, mode, description, visibility } = v.form
        await api().POST('/api/v1/schools/{school}/groups', {
          params: { path, ...mutation() },
          body: {
            name,
            description,
            kind: kind as Body['kind'],
            join_mode: mode as Body['join_mode'],
            visibility: visibility as Body['visibility'],
          },
        })
        v.done('groups.created')
        await browse(true)
      },
      async invite() {
        const { data } = await api().POST('/api/v1/groups/join-by-invite', {
          params: mutation(),
          body: { code: v.form.invite },
        })
        v.signal.throwIfAborted()
        go('group', { code: data!.short_code })
      },
    }
  }),
)
