import { formatInstant, HttpError } from '@stuhelper/client-core'
import { screen } from '../../runtime/page'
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
  screen(
    'notifications',
    (v) => {
      let prefs: Schema['NotificationPreferences'] | undefined
      let preferences = v.query.section === 'preferences' || v.query.tab === 'preferences'
      let box: Box = boxes.find((b) => b === v.query.box) ?? ''
      const items = new Map<string, Schema['Notification']>()
      let revision = 0
      let reading = false,
        writing = false,
        polling = false
      let summary: Schema['UnreadSummary'] | undefined
      let cursor: string | undefined
      function project() {
        const rows = Array.from(items.values(), projectNotification)
        v.set({ items: rows, more: !!cursor, hasUnread: rows.some((n) => !n.read_at) })
      }
      async function list(more = false, silent = false) {
        if (more && !cursor) return
        const request = ++revision
        reading = true
        v.query.box = box
        v.query.unread_only = String(v.flags.unread)
        if (!more && !silent) {
          items.clear()
          cursor = undefined
          project()
        }
        try {
          const { data } = await api().GET('/api/v1/notifications', {
            signal: v.signal,
            params: {
              query: {
                cursor: more ? cursor : undefined,
                unread_only: v.flags.unread,
                box: box || undefined,
                limit: 20,
              },
            },
          })
          v.signal.throwIfAborted()
          if (request !== revision) return
          if (!more) items.clear()
          for (const row of data!.items) items.set(row.id, row)
          cursor = more && data!.next_cursor === cursor ? undefined : data!.next_cursor
          v.set({ refreshFailed: false })
          project()
        } finally {
          if (revision === request) reading = false
        }
      }
      function restorePreferences() {
        if (!prefs) return
        v.fill({}, { like_enabled: prefs.like_enabled, reply_enabled: prefs.reply_enabled })
        v.set({ dirty: false })
      }
      async function loadPreferences() {
        prefs = undefined
        v.set({ preferencesError: false, conflict: false, dirty: false })
        try {
          const { data } = await api().GET('/api/v1/notifications/preferences', {
            signal: v.signal,
          })
          v.signal.throwIfAborted()
          prefs = data!
          restorePreferences()
        } catch (error) {
          if (v.signal.aborted || (error instanceof HttpError && [401, 403].includes(error.status))) throw error
          v.set({ preferencesError: true })
        }
      }
      async function counts() {
        // The session coordinator discards stale responses and exposes a separate retry.
        const next = await refreshUnread(v.signal).catch((error) => {
          if (v.signal.aborted || (error instanceof HttpError && [401, 403].includes(error.status))) throw error
          return undefined
        })
        v.signal.throwIfAborted()
        if (next) {
          summary = next
          v.set({ byBox: { ...next.by_box, '': next.count } })
        }
        return next
      }
      async function update() {
        await Promise.all([counts(), list()])
      }
      async function receipt(write: Promise<unknown>) {
        ++revision
        reading = false
        writing = true
        try {
          await write
          v.signal.throwIfAborted()
        } catch (error) {
          if (!v.signal.aborted && error instanceof HttpError && error.status === 404)
            await update()
          throw error
        } finally {
          writing = false
        }
      }
      async function read(id: string) {
        await receipt(
          api().POST('/api/v1/notifications/{id}/read', {
            params: { path: { id }, ...mutation() },
            signal: v.signal,
          }),
        )
      }
      async function poll() {
        if (reading || writing || polling || v.signal.aborted) return
        const before = summary,
          snapshot = revision
        polling = true
        try {
          const after = await counts()
          if (!after || revision !== snapshot) return
          const changed =
            !before ||
            boxes.some(
              (name) =>
                name && (!box || box === name) && before.by_box[name] !== after.by_box[name],
            )
          const unread = box ? after.by_box[box] : after.count
          if (changed || (unread > 0 && before?.latest_updated_at !== after.latest_updated_at))
            await list(false, true)
        } catch {
          if (!v.signal.aborted) v.set({ refreshFailed: true })
        } finally {
          polling = false
        }
      }
      const timer = setInterval(() => void poll(), 60_000)
      v.signal.addEventListener(
        'abort',
        () => {
          clearInterval(timer)
          items.clear()
          prefs = summary = undefined
        },
        { once: true },
      )
      v.fill({}, { unread: v.query.unread_only === 'true' })
      return {
        async load() {
          v.set({ box, boxes, preferences })
          await Promise.all([loadPreferences(), update()])
        },
        project,
        loadPreferences,
        preferences() {
          preferences = !preferences
          restorePreferences()
          v.set({ preferences, conflict: false })
        },
        edit() {
          v.set({
            conflict: false,
            dirty:
              !!prefs &&
              (prefs.like_enabled !== v.flags.like_enabled ||
                prefs.reply_enabled !== v.flags.reply_enabled),
          })
        },
        filter: () => list(),
        more: () => list(true),
        refresh: update,
        counts,
        async selectBox({ box: next }) {
          box = boxes.find((b) => b === next) ?? ''
          v.set({ box })
          await list()
        },
        async save() {
          const { like_enabled, reply_enabled } = v.flags
          if (
            !prefs ||
            !preferences ||
            (like_enabled === prefs.like_enabled && reply_enabled === prefs.reply_enabled)
          )
            return
          try {
            const { data } = await api().PUT('/api/v1/notifications/preferences', {
              signal: v.signal,
              params: mutation(),
              body: { expected_revision: prefs.revision, like_enabled, reply_enabled },
            })
            v.signal.throwIfAborted()
            prefs = data!
            preferences = false
            restorePreferences()
            v.set({ preferences, conflict: false })
            v.done('profile.saved')
          } catch (error) {
            if (!(error instanceof HttpError) || error.status !== 409) throw error
            await loadPreferences()
            v.set({ conflict: !!prefs })
          }
        },
        async all() {
          await receipt(
            api().POST('/api/v1/notifications/read-all', {
              signal: v.signal,
              params: mutation(),
              body: box ? { box } : {},
            }),
          )
          v.done('notifications.allRead')
          await update()
        },
        async open({ id }) {
          const item = items.get(id)
          if (!item) return
          if (!item.read_at) {
            await read(id)
            await counts()
          }
          v.signal.throwIfAborted()
          const target = items.get(id) === item && destination(item)
          if (target) return go(target.route, target.params)
          if (item.target_status === 'unavailable') v.done('notifications.unavailable')
          await list()
        },
        async read({ id }) {
          const item = items.get(id)
          if (!item || item.read_at) return
          await read(id)
          await update()
        },
        async remove({ id }) {
          if (!items.has(id)) return
          await receipt(
            api().DELETE('/api/v1/notifications/{id}', {
              signal: v.signal,
              params: { path: { id }, ...mutation() },
            }),
          )
          v.done('notifications.deleted')
          await update()
        },
      }
    },
    { initial, incremental: true },
  ),
)
