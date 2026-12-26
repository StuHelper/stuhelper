import { screen, pagination } from '../../runtime/page'
import { api, mutation, refreshUnread } from '../../runtime/http'

import { notificationTarget } from './targets'
import { allowed, go } from '../../runtime/routes'
import type { Schema } from '../../runtime/session'
type Box = '' | 'interaction' | 'review' | 'verification' | 'system'
const boxes: Box[] = ['', 'interaction', 'review', 'verification', 'system']

Page(
  screen('notifications', (v) => {
    let revision = 0
    let box: Box = ''
    let preferences = v.query.section === 'preferences'
    const items = new Map<string, Schema['Notification']>()
    const list = pagination(v, async (cursor) => {
      const page = (
        await api().GET('/api/v1/notifications', {
          signal: v.signal,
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
          return { ...row, linked: !!target && allowed(target.route) }
        }),
      }
    })
    async function load() {
      const [{ data }, unread] = await Promise.all([
        api().GET('/api/v1/notifications/preferences', { signal: v.signal }),
        refreshUnread(),
      ])
      revision = data!.revision
      v.fill({}, { like_enabled: data!.like_enabled, reply_enabled: data!.reply_enabled })
      v.set({ box, boxes, preferences, byBox: unread?.by_box })
      await list()
    }
    async function update() {
      const [summary] = await Promise.all([refreshUnread(), list()])
      v.set({ byBox: summary?.by_box })
    }
    async function read(id: string) {
      await api().POST('/api/v1/notifications/{id}/read', {
        params: { path: { id }, ...mutation() },
        signal: v.signal,
      })
      v.signal.throwIfAborted()
    }
    return {
      load,
      preferences() {
        preferences = !preferences
        v.set({ preferences })
      },
      filter: () => list(),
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
        await update()
      },
      async open({ id }) {
        const item = items.get(id)
        if (!item) return
        const target = notificationTarget(item)
        if (!item.read_at) {
          await read(id)
          const summary = await refreshUnread()
          v.set({ byBox: summary?.by_box })
        }
        if (!target || !allowed(target.route)) {
          await list()
          return v.done('notifications.unavailable')
        }
        go(target.route, target.params)
      },
      async read({ id }) {
        await read(id)
        await update()
      },
      async remove({ id }) {
        await api().DELETE('/api/v1/notifications/{id}', {
          params: { path: { id }, ...mutation() },
        })
        await update()
      },
    }
  }),
)
