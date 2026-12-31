<script setup lang="ts">
import { computed } from 'vue'
import { Bookmark, BookmarkCheck, RefreshCw } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useAccess } from '../account/access'
import { useScopedQuery, useErrorText } from '@stuhelper/vue-core'
import { useFavorites, useFavoriteChange, type Kind } from './state'
const props = defineProps<{ kind: Kind; id: string }>()
const { t } = useI18n()
const { principal, data: capabilities } = useAccess()
const enabled = computed(
  () => !!principal.value && !!capabilities.value?.enabled?.includes('favorites'),
)
const { lookup, move, markDenied, clearDenied } = useFavorites()
const {
  data: folder,
  error,
  refetch,
  isFetching,
  queryKey,
} = useScopedQuery(
  'favorite-status',
  async (_, ctx) => (enabled.value ? lookup(props.kind, props.id, ctx) : null),
  () => [enabled.value, props.kind, props.id],
  { onDenied: (err, key, previous) => markDenied(key, err, previous) },
)
const change = useFavoriteChange()
const label = computed(() =>
  error.value ? t('common.retry') : t(folder.value ? 'favorites.saved' : 'favorites.add'),
)
function toggle() {
  if (error.value) {
    clearDenied(queryKey.value)
    return void refetch()
  }
  const target = { target_kind: props.kind, target_id: props.id }
  if (folder.value) move.value = { target, folder: folder.value }
  else change.mutate({ action: 'set', target })
}
const errorText = useErrorText()
</script>
<template>
  <button
    v-if="enabled"
    type="button"
    class="btn btn-icon btn-sm btn-quiet favorite-button"
    :aria-label="label"
    :title="label"
    :aria-pressed="!!folder"
    :aria-busy="change.isPending.value || isFetching || undefined"
    :disabled="change.isPending.value || isFetching || (!error && folder === undefined)"
    @click.stop="toggle"
  >
    <RefreshCw v-if="error" /><BookmarkCheck v-else-if="folder" /><Bookmark v-else />
  </button>
  <small v-if="change.error.value" role="alert">{{ errorText(change.error.value) }}</small>
</template>
<style scoped>
.favorite-button {
  position: relative;
  z-index: 1;
  flex: none;
}
.favorite-button[aria-pressed='true'] {
  color: var(--accent);
  background: var(--accent-soft);
}
</style>
