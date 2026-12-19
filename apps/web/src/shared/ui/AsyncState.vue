<script setup lang="ts">
import { useI18n } from 'vue-i18n'
export type LoadStatus = 'idle' | 'loading' | 'ready' | 'error'
import EmptyState from './EmptyState.vue'
import ErrorNotice from './ErrorNotice.vue'
import PageSkeleton from './PageSkeleton.vue'

withDefaults(defineProps<{ status: LoadStatus; skeleton?: 'list' | 'detail' | 'bands'; error?: string; empty?: boolean; emptyText?: string; retryLabel?: string; notFoundRetryMessage?: string; refreshing?: boolean }>(), { skeleton: 'list', error: '', empty: false, emptyText: '', retryLabel: '', notFoundRetryMessage: '', refreshing: false })
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<template>
  <PageSkeleton
    v-if="status === 'loading' && !refreshing"
    :variant="skeleton"
  />
  <ErrorNotice
    v-else-if="status === 'error'"
    :code="error"
    :retry-label="retryLabel"
    :not-found-retry-message="notFoundRetryMessage"
    @retry="emit('retry')"
  />
  <template v-else-if="status === 'ready' || refreshing">
    <slot
      v-if="empty"
      name="empty"
    >
      <EmptyState :text="emptyText || t('common.empty')" />
    </slot>
    <slot v-else />
  </template>
</template>
