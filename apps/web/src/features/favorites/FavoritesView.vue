<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Download, Folder, FolderPlus, Bookmark } from 'lucide-vue-next'
import {
  useScopedPages,
  useDebouncedValue,
  useScopedMutation,
  errorCode,
} from '@stuhelper/vue-core'
import { usePageFilters } from '../../shared/pageFilters'
import MeLayout from '../account/MeLayout.vue'
import ChipScroller from '../../shared/ui/ChipScroller.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import ConfirmDialog from '../../shared/ui/ConfirmDialog.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import {
  useFolders,
  useFavorites,
  useFavoriteChange,
  type Folder as FolderRow,
  type Item,
  type Kind,
} from './state'
import { wikiPath } from '../wiki/paths'
import type { Schema } from '../../shared/school'
const { t } = useI18n()
const {
  values: f,
  replace,
  signature,
} = usePageFilters(['folder_id', 'kind', 'sort', 'q'] as const, { defaults: { sort: 'newest' } })
const { move, invalidate } = useFavorites()
const folders = useFolders()
const folder = computed(() => folders.folders.value.find((x) => x.id === f.value.folder_id))
const kinds: Kind[] = ['course', 'teacher', 'resource', 'post', 'review', 'wiki']
const kindName = (k: Kind) => t(k === 'review' ? 'browse.reviews' : 'search.kinds.' + k)
const paths = {
  course: '/courses/',
  teacher: '/teachers/',
  resource: '/resources/',
  post: '/community/posts/',
  review: '/reviews/',
}
const searchQuery = useDebouncedValue(() => f.value.q, {
  resetOn: () => [f.value.folder_id, f.value.kind, f.value.sort],
})
const requestFilters = computed(() => ({ ...f.value, q: searchQuery.value }))
const { data, error, isPending, refetch, isRefetching, isRefetchError, isFetchNextPageError, isFetchingNextPage, fetchNextPage } = useScopedPages<
  Schema['FavoritePage']
>({
  name: 'favorite-items',
  args: () => requestFilters.value,
  load: async (api, cursor) => {
    const { folder_id, kind, sort, q } = requestFilters.value
    return (
      await api().GET('/api/v1/favorites/items', {
        params: {
          query: {
            folder_id: folder_id || undefined,
            kind: kinds.find((x) => x === kind),
            sort: sort === 'name' ? 'name' : 'newest',
            q: q || undefined,
            cursor,
          },
        },
      })
    ).data!
  },
})
const rows = computed(() => data.value?.pages.flatMap((p) => p.items) ?? [])
// A cached page may predate an emergency hide. Wait for its visibility check.
function readable(row: Item) {
  return row.available && (row.target_kind !== 'wiki' || (!isRefetching.value && !isRefetchError.value))
}
function itemTitle(row: Item) {
  return row.target_kind === 'wiki' && !readable(row) ? '' : row.title_snapshot
}
const selected = ref<string[]>([])
const change = useFavoriteChange()
const removing = ref(false)
watch(signature, () => {
  selected.value = []
  removing.value = false
})
function moveSelected() {
  move.value = { ids: [...selected.value], onMoved: () => { selected.value = [] } }
}
const target = (i: Item) => ({ target_kind: i.target_kind, target_id: i.target_id })
type Edit = { action: 'create' } | { action: 'rename' | 'delete'; folder: FolderRow }
const edit = ref<Edit>()
const name = ref('')
const normalized = computed(() => name.value.trim().normalize('NFC'))
const save = useScopedMutation<Edit & { name: string }>(async (http, input, key) => {
  const api = http.api()
  const header = { 'Idempotency-Key': key }
  if (input.action === 'create')
    await api.POST('/api/v1/favorites/folders', { params: { header }, body: { name: input.name } })
  else {
    const params = { header, path: { id: input.folder.id } }
    const body = { expected_revision: input.folder.revision }
    if (input.action === 'rename')
      await api.PATCH('/api/v1/favorites/folders/{id}', {
        params,
        body: { ...body, name: input.name },
      })
    else {
      await api.DELETE('/api/v1/favorites/folders/{id}', { params, body })
      replace({ folder_id: '' })
    }
  }
  edit.value = undefined
  await invalidate()
})
function start(input: Edit) {
  save.reset()
  edit.value = input
  name.value = input.action === 'rename' ? input.folder.name : ''
}
function submit() {
  if (edit.value && !save.isPending.value) save.mutate({ ...edit.value, name: normalized.value })
}
function removeSelected() {
  change.mutate(
    { action: 'batch', ids: [...selected.value] },
    {
      onSuccess: () => {
        removing.value = false
        selected.value = []
      },
    },
  )
}
const exporting = useScopedMutation<void, void>(async (http) => {
  const api = http.api()
  let afterId: string | undefined
  let exportedAt = new Date().toISOString()
  let foldersList: Schema['ExportedFavoriteFolder'][] = []
  const itemsList: Schema['ExportedFavoriteItem'][] = []
  const seen = new Set<string>()
  const signal = http.binarySignal
  for (;;) {
    signal.throwIfAborted()
    const { data } = await api.GET('/api/v1/favorites/export', {
      params: { query: { after_id: afterId, limit: 100 } },
    })
    if (data?.delivery_purpose !== 'explicit_export') throw new Error('forbidden')
    if (!afterId) {
      exportedAt = data.exported_at
      foldersList = data.folders
    }
    for (const item of data.items) {
      const code = item.current_code || item.target_code
      const kind = kinds.find((k) => k === item.target_kind)
      const path = !item.available || !code || !kind ? undefined
        : kind === 'wiki' ? wikiPath(item.school_slug, code) : paths[kind] + encodeURIComponent(code)
      itemsList.push({ ...item, route_path: path })
    }
    if (!data.next_after_id) break
    if (seen.has(data.next_after_id)) throw new Error('Repeated export cursor')
    seen.add(data.next_after_id)
    afterId = data.next_after_id
  }
  signal.throwIfAborted()
  const blob = new Blob(
    [JSON.stringify({ exported_at: exportedAt, folders: foldersList, items: itemsList }, null, 2)],
    { type: 'application/json' },
  )
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'stuhelper-favorites.json'
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
})
function confirmRemoval() {
  change.reset()
  removing.value = true
}
</script>
<template>
  <MeLayout :title="t('favorites.title')">
    <template #actions>
      <button
        class="btn"
        type="button"
        data-testid="favorites-export-btn"
        :disabled="exporting.isPending.value"
        @click="exporting.mutate()"
      >
        <Download aria-hidden="true" />{{ t('favorites.export') }}
      </button>
      <button class="btn btn-primary" @click="start({ action: 'create' })">
        <FolderPlus />{{ t('favorites.create') }}
      </button>
    </template>
    <div class="favorites stack-lg appear">
      <ErrorNotice v-if="exporting.error.value" :code="errorCode(exporting.error.value)" @retry="exporting.mutate()" />
      <div class="layout">
        <aside class="card stack">
          <PagedState
            :status="folders.error.value ? 'error' : folders.isPending.value ? 'loading' : 'ready'"
            :error="errorCode(folders.error.value)"
            :count="folders.folders.value.length"
            :next="folders.data.value?.pages.at(-1)?.next_cursor ?? ''"
            :appending="folders.isFetchingNextPage.value"
            :append-error="folders.isFetchNextPageError.value"
            @more="folders.fetchNextPage()"
            @retry="folders.refetch()"
          >
            <div class="folders">
              <button class="btn" :aria-pressed="!f.folder_id" @click="replace({ folder_id: '' })">
                <Bookmark />{{ t('common.all') }}
              </button>
              <button
                v-for="row in folders.folders.value"
                :key="row.id"
                class="btn"
                :aria-pressed="f.folder_id === row.id"
                @click="replace({ folder_id: row.id })"
              >
                <Folder />{{ row.is_default ? t('favorites.default') : row.name }}
              </button>
            </div>
          </PagedState>
          <div v-if="folder && !folder.is_default" class="tools">
            <button class="btn btn-sm" @click="start({ action: 'rename', folder })">
              {{ t('favorites.rename') }}
            </button>
            <button class="btn btn-sm btn-danger" @click="start({ action: 'delete', folder })">
              {{ t('favorites.delete') }}
            </button>
          </div>
        </aside>
        <section class="stack">
          <ChipScroller :label="t('common.filters')" :active="f.kind">
            <button class="d-chip" :aria-pressed="!f.kind" @click="replace({ kind: '' })">
              {{ t('common.all') }}
            </button>
            <button
              v-for="kind in kinds"
              :key="kind"
              class="d-chip"
              :aria-pressed="f.kind === kind"
              @click="replace({ kind })"
            >
              {{ kindName(kind) }}
            </button>
          </ChipScroller>
          <div class="tools">
            <SearchField
              :model-value="f.q"
              :aria-label="t('common.search')"
              :placeholder="t('common.search')"
              maxlength="150"
              @update:model-value="replace({ q: $event })"
            />
            <AppSelect
              class="select"
              :aria-label="t('browse.sort')"
              :model-value="f.sort"
              @update:model-value="replace({ sort: $event })"
            >
              <option value="newest">{{ t('favorites.newest') }}</option>
              <option value="name">{{ t('resources.name') }}</option>
            </AppSelect>
          </div>
          <div v-if="selected.length" class="tools">
            {{ selected.length }} / 100
            <button class="btn" @click="moveSelected">
              {{ t('favorites.move') }}
            </button>
            <button class="btn btn-danger" @click="confirmRemoval">
              {{ t('favorites.remove') }}
            </button>
          </div>
          <ErrorNotice
            v-if="change.error.value && !removing"
            :code="errorCode(change.error.value)"
            :retryable="false"
          />
          <PagedState
            :status="error ? 'error' : isPending ? 'loading' : 'ready'"
            :count="rows.length"
            :error="errorCode(error)"
            :next="data?.pages.at(-1)?.next_cursor ?? ''"
            :appending="isFetchingNextPage"
            :append-error="isFetchNextPageError"
            @more="fetchNextPage()"
            @retry="refetch()"
          >
            <article v-for="row in rows" :key="row.id" class="card stack">
              <div class="tools">
                <input
                  v-model="selected"
                  type="checkbox"
                  :aria-label="itemTitle(row) || t('favorites.unavailable')"
                  :value="row.id"
                  :disabled="!selected.includes(row.id) && selected.length >= 100"
                />
                <StatusTag>{{ kindName(row.target_kind) }}</StatusTag>
                <RouterLink
                  v-if="readable(row)"
                  class="card-title"
                  :to="row.target_kind === 'wiki'
                    ? wikiPath(row.school_slug, row.target_code)
                    : paths[row.target_kind] + row.target_code"
                  >{{ row.title_snapshot }}</RouterLink
                >
                <span v-else-if="row.target_kind === 'wiki' && isRefetching" class="subtle">{{ t('common.loading') }}</span>
                <template v-else>
                  <strong v-if="itemTitle(row)">{{ itemTitle(row) }}</strong>
                  <StatusTag tone="warning">{{ t('favorites.unavailable') }}</StatusTag>
                </template>
              </div>
              <div class="tools">
                <button
                  class="btn btn-sm"
                  :disabled="change.isPending.value"
                  @click="change.mutate({ action: 'refresh', id: row.id })"
                >
                  {{ t('common.refresh') }}
                </button>
                <button
                  class="btn btn-sm"
                  @click="
                    move = row.available
                      ? { target: target(row), folder: row.folder_id }
                      : { ids: [row.id] }
                  "
                >
                  {{ t('favorites.move') }}
                </button>
                <button
                  class="btn btn-sm btn-danger"
                  :disabled="change.isPending.value"
                  @click="change.mutate({ action: 'remove', target: target(row) })"
                >
                  {{ t('favorites.remove') }}
                </button>
              </div>
            </article>
          </PagedState>
        </section>
      </div>
      <SheetDialog
        v-if="edit && edit.action !== 'delete'"
        open
        :title="t('favorites.' + edit.action)"
        @close="!save.isPending.value && (edit = undefined)"
      >
        <form class="stack" @submit.prevent="submit">
          <label class="field"
            >{{ t('favorites.name')
            }}<input v-model="name" name="folder-name" class="input" required maxlength="80"
          /></label>
          <ErrorNotice
            v-if="save.error.value"
            :code="errorCode(save.error.value)"
            :retryable="false"
          />
          <button
            class="btn btn-primary"
            :disabled="!normalized || [...normalized].length > 20 || save.isPending.value"
          >
            {{ t('common.confirm') }}
          </button>
        </form>
      </SheetDialog>
      <ConfirmDialog
        :open="edit?.action === 'delete'"
        danger
        :title="t('favorites.delete')"
        :message="t('favorites.migrate')"
        :busy="save.isPending.value"
        :error="save.error.value ? errorCode(save.error.value) : ''"
        @confirm="submit"
        @cancel="edit = undefined"
      />
      <ConfirmDialog
        :open="removing"
        danger
        :title="t('favorites.remove') + ' (' + selected.length + ')'"
        :busy="change.isPending.value"
        :error="change.error.value ? errorCode(change.error.value) : ''"
        @confirm="removeSelected"
        @cancel="removing = false"
      />
    </div>
  </MeLayout>
</template>
<style scoped>
.favorites,
.layout,
.favorites :where(section, aside, article, div) {
  min-inline-size: 0;
  overflow-wrap: anywhere;
}
.layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1rem;
  align-items: start;
}
.folders,
.tools {
  display: flex;
  gap: 0.5rem;
  align-items: center;
}
.folders {
  overflow-x: auto;
}
.folders .btn {
  flex: none;
  justify-content: start;
}
.folders [aria-pressed='true'] {
  background: var(--accent-soft);
  color: var(--accent);
}
.tools {
  flex-wrap: wrap;
}
.tools .select {
  width: auto;
}
@media (min-width: 761px) {
  .layout {
    grid-template-columns: minmax(13rem, 1fr) minmax(0, 3fr);
  }
  .folders {
    display: grid;
  }
  .folders .btn {
    white-space: normal;
  }
}
</style>
