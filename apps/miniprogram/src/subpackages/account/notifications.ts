import { screen, pagination } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'

import { notificationTarget } from './targets'
import { allowed, go } from '../../runtime/routes'
import type { Schema } from '../../runtime/session'
type Box = '' | 'interaction' | 'review' | 'verification' | 'system'
const boxes: Box[] = ['', 'interaction', 'review', 'verification', 'system']

Page(
  screen('notifications', (v) => {
    let revision = 0
    let box: Box = ''
    const items = new Map<string, Schema['Notification']>()
    const list = pagination(v, async (cursor) => {
      const page = (
        await api().GET('/api/v1/notifications', {
          params: {
            query: {
              cursor,
              unread_only: v.flags.unread,
              box: box || undefined,
            },
          },
        })
      ).data!
      if (!cursor) items.clear()
      for (const row of page.items) items.set(row.id, row)
      return {
        ...page,
        items: page.items.map((row) => {
          const target = notificationTarget(row)
          const linked = !!target && allowed(target.route)
          return row.target_kind === 'wiki_page' && !linked
            ? { ...row, target_title: '', target_code: '', linked }
            : { ...row, linked }
        }),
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
      async open({ id }) {
        const item = items.get(id)
        if (!item) return
        const target = notificationTarget(item)
        if (!target || !allowed(target.route)) return v.done('notifications.unavailable')
        if (!item.read_at)
          await api().POST('/api/v1/notifications/{id}/read', {
            params: { path: { id }, ...mutation() },
            signal: v.signal,
          })
        v.signal.throwIfAborted()
        go(target.route, target.params)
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
