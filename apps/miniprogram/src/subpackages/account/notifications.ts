import { formatInstant } from '@stuhelper/client-core'
import { screen, pagination } from '../../runtime/page'
import { api, mutation, refreshUnread } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { notificationTarget } from './targets'
import { allowed, go } from '../../runtime/routes'
import type { Schema } from '../../runtime/session'

type Box = '' | Schema['Notification']['box']
const boxes: Box[] = ['', 'interaction', 'review', 'verification', 'system']

function destination(row: Schema['Notification']) {
  const target = notificationTarget(row)
  return target && allowed(target.route, target.params?.school) ? target : undefined
}

function roleDetails(params: Schema['NotificationParams']) {
  const scope = (value: string) =>
    value === '*' ? t('common.all') : ui.dir === 'rtl' ? '\u2068' + value + '\u2069' : value
  return [
    params.role_code && t('notifications.role', { role: scope(params.role_code) }),
    params.school && t('notifications.school', { school: scope(params.school) }),
    params.module && t('notifications.module', { module: scope(params.module) }),
  ]
    .filter(Boolean)
    .join(' · ')
}

function projectNotification(row: Schema['Notification']) {
  const linked = !!destination(row)
  const hiddenWiki = row.target_kind === 'wiki_page' && !linked
  let status = ''
  if (hiddenWiki) status = t('wiki.unavailable')
  else if (row.target_status === 'unavailable') status = t('notifications.unavailable')
  else if (row.target_status === 'owner_only')
    status = linked ? t('notifications.ownerOnly') : t('notifications.ownerOnlyStatus')
  return {
    id: row.id,
    box: row.box,
    title_key: row.title_key,
    read_at: row.read_at,
    target_title: hiddenWiki || row.target_status === 'unavailable' ? '' : row.target_title,
    linked,
    status,
    count:
      row.kind === 'interaction' && row.actor_count > 1
        ? t('notifications.count', { count: row.actor_count })
        : '',
    reason: row.reason_code
      ? t('violation.receipt', { name: t('violation.categories.' + row.reason_code + '.name') })
      : '',
    role: row.target_kind === 'role_binding' ? roleDetails(row.params) : '',
    updated: row.updated_at ? formatInstant(row.updated_at, ui.loadedLocale) : '',
  }
}

const initial = () => ({
  flags: { unread: false, like_enabled: false, reply_enabled: false },
  model: { items: [], boxes, box: '', preferences: false, byBox: {} },
})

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
      return { ...page, items: page.items.map(projectNotification) }
    })
    async function load() {
      const [{ data }, unread] = await Promise.all([
        api().GET('/api/v1/notifications/preferences', { signal: v.signal }),
        refreshUnread(v.signal),
      ])
      revision = data!.revision
      v.fill({}, { like_enabled: data!.like_enabled, reply_enabled: data!.reply_enabled })
      v.set({ box, boxes, preferences, byBox: unread?.by_box ?? {} })
      await list()
    }
    async function update() {
      const [summary] = await Promise.all([refreshUnread(v.signal), list()])
      v.set({ byBox: summary?.by_box ?? {} })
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
        if (!item.read_at) {
          await read(id)
          const summary = await refreshUnread(v.signal)
          v.set({ byBox: summary?.by_box ?? {} })
        }
        const target = destination(item)
        if (target) return go(target.route, target.params)
        await list()
        if (item.target_status === 'unavailable') v.done('notifications.unavailable')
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
  }, { initial }),
)
