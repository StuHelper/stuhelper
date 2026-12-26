import { screen, pagination } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'

type Box = '' | 'interaction' | 'review' | 'verification' | 'system'
const boxes: Box[] = ['', 'interaction', 'review', 'verification', 'system']

Page(
  screen('notifications', (v) => {
    let revision = 0
    let box: Box = ''
    const list = pagination(v, async (cursor) => {
      const { data } = await api().GET('/api/v1/notifications', {
        params: { query: { cursor, unread_only: v.flags.unread, box: box || undefined } },
      })
      return {
        ...data!,
        items: data!.items.map((item) =>
          item.target_kind === 'wiki_page' && item.target_status !== 'accessible'
            ? { ...item, target_title: '', target_code: '' }
            : item,
        ),
      }
    })
    async function load() {
      const [{ data }, { data: unread }] = await Promise.all([
        api().GET('/api/v1/notifications/preferences'),
        api().GET('/api/v1/notifications/unread-count'),
      ])
      revision = data!.revision
      v.fill({}, { like_enabled: data!.like_enabled, reply_enabled: data!.reply_enabled })
      v.set({ box, boxes, byBox: unread?.by_box })
      await list()
    }
    return {
      load,
      conflict: load,
      more: () => list(true),
      async selectBox({ box: next }) {
        box = (boxes.includes(next as Box) ? next : '') as Box
        v.set({ box })
        await list()
      },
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
        await api().POST('/api/v1/notifications/read-all', {
          params: mutation(),
          body: box ? { box } : {},
        })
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
