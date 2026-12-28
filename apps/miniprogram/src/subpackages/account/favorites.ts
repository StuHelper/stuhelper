import { HttpError } from '@stuhelper/client-core'
import { screen, pagination, visibleFavorite, type Binding } from '../../runtime/page'
import { api, http, mutation } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import { allowed, targets } from '../../runtime/routes'
import { session, type Schema } from '../../runtime/session'

type Item = Schema['FavoriteItem']
const kinds: Item['target_kind'][] = ['course', 'teacher', 'resource', 'post', 'review', 'wiki']
const initial = () => ({
  form: { folder: '', destination: '', name: '', q: '', kind: '', sort: 'newest' },
  model: { folders: [], items: [], editable: false, selected: 0, kinds: ['', ...kinds] },
})

function folderName(name: string) {
  const value = name.trim().normalize('NFC')
  if (!value || [...value].length > 20) throw new HttpError(422, 'invalid')
  return value
}

Page({
  ...screen(
    'favorites',
    (v) => {
      let folders: Schema['FavoriteFolder'][] = []
      const items = new Map<string, Item>()
      let single: Item | undefined
      const kind = kinds.find((k) => k === v.query.kind)
      const identifier = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i
      let focused = kind && identifier.test(v.query.target_id) ? v.query.target_id : undefined
      v.fill({
        kind: kind ?? '',
        folder: !focused && identifier.test(v.query.folder_id) ? v.query.folder_id : '',
        sort: v.query.sort === 'name' ? 'name' : 'newest',
      })
      v.signal.addEventListener(
        'abort',
        () => {
          folders = []
          items.clear()
          single = undefined
        },
        { once: true },
      )
      const selected = () => folders.find((f) => f.id === v.form.folder)
      const ids = () => [...items.keys()].filter((id) => v.flags[id])
      const label = (f: Schema['FavoriteFolder']) =>
        f.is_default ? t('favorites.default') : f.name
      const writable = () => !!session.principal && !session.principal.closure_effective_at
      function project() {
        const folder = selected()
        v.set({
          folders: folders.map((f) => ({ label: label(f), value: f.id })),
          folderLabel: folder ? label(folder) : t('common.all'),
          editable: writable() && folder?.is_default === false,
        })
      }
      function filters() {
        const q = v.form.q.trim()
        if ([...q].length > 150) throw new HttpError(422, 'invalid')
        return {
          folder_id: selected()?.id,
          target_ids: focused,
          kind: kinds.find((k) => k === v.form.kind),
          sort: v.form.sort === 'name' ? ('name' as const) : ('newest' as const),
          q: q || undefined,
        }
      }
      // A cursor is signed over the exact applied query. Keep unsubmitted text separate.
      let applied = filters()
      const list = pagination(v, async (cursor) => {
        const { data } = await api().GET('/api/v1/favorites/items', {
          signal: v.signal,
          params: { query: { ...applied, cursor } },
        })
        v.signal.throwIfAborted()
        const rows = data!.items.map((row) => {
          const item = visibleFavorite(row)
          const linked =
            item.available &&
            /^[1-9]\d{9}$/.test(item.target_code) &&
            /^[a-z0-9][a-z0-9-]{1,47}$/.test(item.school_slug) &&
            allowed(targets[item.target_kind], item.school_slug)
          const visible =
            item.target_kind === 'wiki' && !linked
              ? { ...item, target_code: '', title_snapshot: '' }
              : item
          items.set(item.id, visible)
          return { ...visible, linked }
        })
        return { ...data!, items: rows }
      })
      function clearSelection() {
        single = undefined
        v.clearFlags({ destination: '' })
        v.set({ selected: 0, moving: false, current: '' })
      }
      async function refresh() {
        clearSelection()
        items.clear()
        v.set({ items: [], more: false })
        await list()
      }
      async function apply() {
        applied = filters()
        v.query.kind = applied.kind || ''
        v.query.sort = applied.sort
        v.query.folder_id = applied.folder_id || ''
        v.set({ choosing: false, focused: !!focused })
        project()
        await refresh()
      }
      function browse() {
        focused = undefined
        delete v.query.target_id
        return apply()
      }
      async function load() {
        folders = []
        let cursor: string | undefined
        const cursors = new Set<string>()
        do {
          const page: Schema['FavoriteFolders'] = (
            await api().GET('/api/v1/favorites/folders', {
              params: { query: { cursor } },
              signal: v.signal,
            })
          ).data!
          v.signal.throwIfAborted()
          folders.push(...page.items)
          cursor = page.next_cursor
          if (cursor && cursors.has(cursor)) throw new HttpError(422, 'invalid')
          if (cursor) cursors.add(cursor)
        } while (cursor)
        if (!selected()) v.fill({ folder: '' })
        await apply()
      }
      return {
        load,
        project,
        async exportAll({ mode }) {
          const signal = AbortSignal.any([v.signal, http.binarySignal])
          const client = http.api(undefined, { requireNoStore: true })
          let after_id: string | undefined
          let result: Omit<Schema['FavoriteExport'], 'delivery_purpose'> | undefined
          const cursors = new Set<string>()
          do {
            const page: Schema['FavoriteExport'] = (
              await client.GET('/api/v1/favorites/export', {
                params: { query: { after_id, limit: 100 } },
                signal,
              })
            ).data!
            signal.throwIfAborted()
            if (page.delivery_purpose !== 'explicit_export') throw new HttpError(403, 'forbidden')
            if (!result)
              result = { folders: page.folders, items: [], exported_at: page.exported_at }
            result.items.push(...page.items)
            after_id = page.next_after_id
            if (after_id && cursors.has(after_id)) throw new HttpError(422, 'invalid')
            if (after_id) cursors.add(after_id)
          } while (after_id)
          const data = JSON.stringify(result, null, 2)
          if (mode === 'copy') await wx.setClipboardData({ data })
          else await v.files.share('favorites.json', data)
        },
        list: browse,
        choose({ mode }) {
          v.set({ choosing: mode === 'open' })
        },
        async filter({ field, value }) {
          if (!['folder', 'kind', 'sort'].includes(field)) return
          v.fill({ [field]: value || '' })
          await browse()
        },
        more: () => list(true),
        conflict: load,
        async create() {
          if (!writable()) return
          const { data } = await api().POST('/api/v1/favorites/folders', {
            signal: v.signal,
            params: mutation(),
            body: { name: folderName(v.form.name) },
          })
          focused = undefined
          delete v.query.target_id
          v.fill({ name: '', folder: data!.id })
          await load()
        },
        async rename() {
          const folder = selected()
          if (!writable() || !folder || folder.is_default) return
          await api().PATCH('/api/v1/favorites/folders/{id}', {
            signal: v.signal,
            params: { path: { id: folder.id }, ...mutation() },
            body: { name: folderName(v.form.name), expected_revision: folder.revision },
          })
          v.fill({ name: '' })
          await load()
        },
        async remove() {
          const folder = selected()
          if (!writable() || !folder || folder.is_default) return
          await api().DELETE('/api/v1/favorites/folders/{id}', {
            signal: v.signal,
            params: { path: { id: folder.id }, ...mutation() },
            body: { expected_revision: folder.revision },
          })
          v.fill({ folder: '', name: '' })
          await load()
        },
        async refresh({ id }) {
          if (!writable() || !items.has(id)) return
          await api().POST('/api/v1/favorites/items/{id}/refresh', {
            signal: v.signal,
            params: { path: { id }, ...mutation() },
          })
          await refresh()
        },
        check({ field }) {
          if (!items.has(field) || !writable() || ids().length > 100) v.fill({}, { [field]: false })
          v.set({ selected: ids().length })
        },
        clear: clearSelection,
        pick({ id }) {
          if (!writable() || (id && !items.has(id)) || (!id && !ids().length)) return
          single = items.get(id)
          const current = single?.folder_id ?? selected()?.id ?? ''
          v.fill({ destination: current })
          v.set({ moving: true, current }, () => v.scroll.revealAnchor('move-folder'))
        },
        cancelMove() {
          single = undefined
          v.fill({ destination: '' })
          v.set({ moving: false, current: '' })
        },
        async move() {
          const folder_id = v.form.destination
          if (!writable() || !folders.some((f) => f.id === folder_id)) return
          if (folder_id === (single?.folder_id ?? selected()?.id)) return
          const params = mutation()
          if (single?.available) {
            const { target_id, target_kind } = single
            await api().POST('/api/v1/favorites/targets/set', {
              signal: v.signal,
              params,
              body: { target_id, target_kind, folder_id },
            })
          } else {
            const item_ids = single ? [single.id] : ids()
            if (!item_ids.length || item_ids.length > 100) return
            await api().POST('/api/v1/favorites/items/batch-move', {
              signal: v.signal,
              params,
              body: { folder_id, item_ids },
            })
          }
          await refresh()
        },
        async discard({ id }) {
          if (!writable()) return
          if (id) {
            const item = items.get(id)
            if (!item) return
            await api().POST('/api/v1/favorites/targets/remove', {
              signal: v.signal,
              params: mutation(),
              body: { target_kind: item.target_kind, target_id: item.target_id },
            })
          } else {
            const item_ids = ids()
            if (!item_ids.length || item_ids.length > 100) return
            await api().POST('/api/v1/favorites/items/batch-remove', {
              signal: v.signal,
              params: mutation(),
              body: { item_ids },
            })
          }
          await refresh()
        },
      }
    },
    { initial, incremental: true },
  ),
  navbarMeasured(this: Binding, event: WechatMiniprogram.CustomEvent<{ height: number }>) {
    this.setData({ navbarHeight: event.detail.height })
  },
})
