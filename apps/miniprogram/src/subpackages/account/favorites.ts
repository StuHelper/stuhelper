import { screen, pagination, visibleFavorite } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import type { Schema } from '../../runtime/session'

const initial = () => ({
  form: { folder: '', destination: '', name: '' },
  model: { folders: [], items: [], editable: false },
})

Page(
  screen('favorites', (v) => {
    let folders: Schema['FavoriteFolder'][] = []
    const list = pagination(v, async (cursor) => {
      const { data } = await api().GET('/api/v1/favorites/items', {
        signal: v.signal,
        params: { query: { cursor, folder_id: v.form.folder || undefined } },
      })
      return { ...data!, items: data!.items.map(visibleFavorite) }
    })
    async function refresh() {
      v.set({ editable: selected()?.is_default === false })
      v.fill({}, Object.fromEntries(Object.keys(v.flags).map((k) => [k, false])))
      await list()
    }
    async function load() {
      folders = []
      let cursor: string | undefined
      do {
        const page: Schema['FavoriteFolders'] = (
          await api().GET('/api/v1/favorites/folders', {
            params: { query: { cursor } },
            signal: v.signal,
          })
        ).data!
        folders.push(...page.items)
        cursor = page.next_cursor
      } while (cursor)
      if (!folders.some((f) => f.id === v.form.folder)) v.fill({ folder: folders[0]?.id || '' })
      if (!folders.some((f) => f.id === v.form.destination)) v.fill({ destination: '' })
      v.set({
        folders: folders.map((f) => ({
          label: f.is_default ? t('favorites.default') : f.name,
          value: f.id,
        })),
      })
      await refresh()
    }
    const selected = () => folders.find((f) => f.id === v.form.folder)
    const ids = () => Object.keys(v.flags).filter((k) => v.flags[k])
    return {
      load,
      async exportAll({ mode }) {
        let after_id: string | undefined
        let result: Omit<Schema['FavoriteExport'], 'delivery_purpose'> | undefined
        do {
          const page: Schema['FavoriteExport'] = (
            await api().GET('/api/v1/favorites/export', {
              params: { query: { after_id } },
              signal: v.signal,
            })
          ).data!
          if (page.delivery_purpose !== 'explicit_export') throw new Error('forbidden')
          if (!result) result = { folders: page.folders, items: [], exported_at: page.exported_at }
          result.items.push(...page.items)
          after_id = page.next_after_id
        } while (after_id)
        v.signal.throwIfAborted()
        const data = JSON.stringify(result, null, 2)
        if (mode === 'copy') await wx.setClipboardData({ data })
        else await v.files.share('favorites.json', data)
      },
      list: refresh,
      more: () => list(true),
      conflict: load,
      async create() {
        await api().POST('/api/v1/favorites/folders', {
          params: mutation(),
          body: { name: v.form.name },
        })
        await load()
      },
      async rename() {
        const folder = selected()
        if (!folder || folder.is_default) return
        const { id, revision } = folder
        await api().PATCH('/api/v1/favorites/folders/{id}', {
          params: { path: { id }, ...mutation() },
          body: { name: v.form.name, expected_revision: revision },
        })
        await load()
      },
      async remove() {
        const folder = selected()
        if (!folder || folder.is_default) return
        const { id, revision } = folder
        await api().DELETE('/api/v1/favorites/folders/{id}', {
          params: { path: { id }, ...mutation() },
          body: { expected_revision: revision },
        })
        await load()
      },
      async move() {
        await api().POST('/api/v1/favorites/items/batch-move', {
          params: mutation(),
          body: { folder_id: v.form.destination, item_ids: ids() },
        })
        await refresh()
      },
      async discard() {
        await api().POST('/api/v1/favorites/items/batch-remove', {
          params: mutation(),
          body: { item_ids: ids() },
        })
        await refresh()
      },
    }
  }, { initial }),
)
