import { screen, pagination } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
Page(
  screen('notifications', (v) => {
    let revision = 0
    const list = pagination(
      v,
      async (cursor) =>
        (
          await api().GET('/api/v1/notifications', {
            params: { query: { cursor, unread_only: v.flags.unread } },
          })
        ).data!,
    )
    async function load() {
      const { data } = await api().GET('/api/v1/notifications/preferences')
      revision = data!.revision
      v.fill({}, { like_enabled: data!.like_enabled, reply_enabled: data!.reply_enabled })
      await list()
    }
    return {
      load,
      conflict: load,
      more: () => list(true),
      async save() {
        const { like_enabled, reply_enabled } = v.flags
        await api().PUT('/api/v1/notifications/preferences', {
          params: mutation(),
          body: { expected_revision: revision, like_enabled, reply_enabled },
        })
        v.done('profile.saved')
        await load()
      },
      async all() {
        await api().POST('/api/v1/notifications/read-all', { params: mutation(), body: {} })
        await list()
      },
      async read({ id }) {
        await api().POST('/api/v1/notifications/{id}/read', {
          params: { path: { id }, ...mutation() },
        })
        await list()
      },
      async remove({ id }) {
        await api().DELETE('/api/v1/notifications/{id}', {
          params: { path: { id }, ...mutation() },
        })
        await list()
      },
    }
  }),
)
