<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { errorKey } from '@stuhelper/vue-core'
defineProps<{ error?: unknown; busy?: boolean }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>
<template>
  <div v-if="error" class="notice notice-warning">
    <p role="alert">{{ t(errorKey(error)) }}</p>
    <button class="btn btn-sm" @click="$emit('retry')">{{ t('catalog.retry') }}</button>
  </div>
  <div v-else-if="busy" class="skeleton" :aria-label="t('catalog.loading')" aria-busy="true">
    <span v-for="i in 3" :key="i" aria-hidden="true" />
  </div>
</template>
