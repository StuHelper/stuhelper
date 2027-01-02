<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useScopedQuery, useFormat, errorCode } from '@stuhelper/vue-core'
import LoadState from '../../shared/ui/LoadState.vue'
import { useCatalogAccess } from './api'
const { t } = useI18n()
const { school, allows } = useCatalogAccess()
const format = useFormat()
const { data, error, refetch } = useScopedQuery('catalog-imports', async api => {
  if (!school.value || !allows('catalog.read')) return null
  return (await api().GET('/api/v1/admin/schools/{school}/catalog/imports', {
    params: { path: { school: school.value } },
  })).data!
}, () => [school.value, allows('catalog.read')])
</script>
<template>
  <LoadState :status="error ? 'error' : data ? 'ready' : 'loading'" :error="errorCode(error)" @retry="refetch()">
    <p v-if="!data?.items.length">{{ t('catalog.imports.empty') }}</p>
    <article v-for="run in data?.items" :key="run.run_id" class="mb-3 grid gap-2 rounded-lg border p-4">
      <header class="flex flex-wrap justify-between gap-2">
        <strong>{{ t('catalog.imports.run') }} #{{ run.run_id }} · {{ run.source_group ? 'G' + run.source_group : t('catalog.imports.full') }}</strong>
        <span>{{ t('catalog.imports.' + run.status) }} · {{ format.dateTime(run.started_at) }}</span>
      </header>
      <p>{{ t('catalog.imports.stats', run) }}</p>
      <p v-if="run.edition !== '0'">{{ t('catalog.imports.edition') }} #{{ run.edition }}</p>
      <p v-if="run.error_code" class="text-destructive">{{ run.error_code }}</p>
      <ul class="grid gap-2 md:grid-cols-2">
        <li v-for="(count, i) in run.coverage" :key="i">G{{ i + 1 }} · {{ t('catalog.imports.tables', { count }) }} · {{ format.dateTime(run.source_times[i]) }}</li>
      </ul>
    </article>
  </LoadState>
</template>
