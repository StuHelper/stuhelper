<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { errorCode } from '@stuhelper/vue-core'
import { Folder, Check } from 'lucide-vue-next'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { useFavorites, useFolders, useFavoriteChange } from './state'
const { t } = useI18n()
const { move } = useFavorites()
const { folders, data, error, refetch, isPending, isFetchNextPageError, isFetchingNextPage, fetchNextPage } = useFolders()
const change = useFavoriteChange()
function apply(folder?: string) {
  const item = move.value
  if (!item || change.isPending.value) return
  change.mutate(
    'target' in item
      ? { action: folder ? 'set' : 'remove', target: item.target, folder }
      : { action: 'batch', ids: item.ids, folder },
    {
      onSuccess: () => {
        if (move.value !== item) return
        if ('ids' in item) item.onMoved?.()
        move.value = undefined
      },
    },
  )
}
</script>
<template>
  <SheetDialog
    open
    :title="t('favorites.move')"
    @close="!change.isPending.value && (move = undefined)"
  >
    <div class="stack">
      <PagedState
        :status="error ? 'error' : isPending ? 'loading' : 'ready'"
        :count="folders.length"
        :error="errorCode(error)"
        :next="data?.pages.at(-1)?.next_cursor ?? ''"
        :appending="isFetchingNextPage"
        :append-error="isFetchNextPageError"
        @more="fetchNextPage()"
        @retry="refetch()"
      >
        <button
          v-for="folder in folders"
          :key="folder.id"
          class="btn"
          :disabled="change.isPending.value"
          @click="apply(folder.id)"
        >
          <Folder />{{ folder.is_default ? t('favorites.default') : folder.name
          }}<Check v-if="move && 'folder' in move && move.folder === folder.id" />
        </button>
      </PagedState>
      <button
        v-if="move && 'target' in move"
        class="btn btn-danger"
        :disabled="change.isPending.value"
        @click="apply()"
      >
        {{ t('favorites.remove') }}
      </button>
      <ErrorNotice
        v-if="change.error.value"
        :code="errorCode(change.error.value)"
        :retryable="false"
      />
    </div>
  </SheetDialog>
</template>
