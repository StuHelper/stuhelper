<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useScopedQuery, useFormat, errorCode } from '@stuhelper/vue-core'
import LoadState from '../../shared/ui/LoadState.vue'
const { t } = useI18n()
const format = useFormat()
const { data, error, refetch } = useScopedQuery('closure-audit', async api =>
  (await api().GET('/api/v1/admin/closures/audit')).data!)
</script>
<template>
  <LoadState :status="error ? 'error' : data ? 'ready' : 'loading'" :error="errorCode(error)" @retry="refetch()">
    <p v-if="!data?.items.length">{{ t('closures.auditEmpty') }}</p>
    <ul class="divide-y">
      <li v-for="event in data?.items" :key="event.id" class="flex flex-wrap justify-between gap-3 py-3">
        <strong>{{ t('closures.event.' + event.action.split('.').pop()) }}</strong>
        <code>{{ event.user_id }}</code>
        <time :datetime="event.at">{{ format.dateTime(event.at) }}</time>
      </li>
    </ul>
  </LoadState>
</template>
