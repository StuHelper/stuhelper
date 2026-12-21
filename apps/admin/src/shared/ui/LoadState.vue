<script setup lang="ts">
type LoadStatus = 'idle' | 'loading' | 'error' | 'ready'

import { useI18n } from 'vue-i18n'

import { Alert, Button, Empty, Skeleton } from 'ant-design-vue'

import { useErrorText } from '@stuhelper/vue-core'

// Loading, failure with retry, and empty states for one request.
withDefaults(
  defineProps<{
    retainRows?: boolean
    empty?: boolean
    emptyText?: string
    error?: string
    status: LoadStatus
  }>(),
  { empty: false, emptyText: '', error: '' },
)
const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()
const errorText = useErrorText()
</script>

<template>
  <Skeleton v-if="status === 'loading' && (!retainRows || empty)" active :paragraph="{ rows: 3 }" />
  <Alert
    v-else-if="status === 'error'"
    type="error"
    show-icon
    :message="errorText(error)"
    role="alert"
  >
    <template #action>
      <Button size="small" @click="emit('retry')">
        {{ t('page.common.retry') }}
      </Button>
    </template>
  </Alert>
  <Empty
    v-else-if="status === 'ready' && empty"
    :description="emptyText || t('page.common.empty')"
  />
  <slot v-if="!empty && (status === 'ready' || (retainRows && status !== 'idle'))"></slot>
</template>
