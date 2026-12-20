<script setup lang="ts">
import { useScopedQuery, errorKey, useFormat } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Card, Button, Tag, Alert, Statistic } from 'ant-design-vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
const { t } = useI18n(),
  format = useFormat()
const { data, error, refetch, isFetching } = useScopedQuery(
  'storage-status',
  async (api) => (await api().GET('/api/v1/admin/storage/status')).data!,
)
</script>
<template>
  <AdminPage :title="t('resources.storage')">
    <template #extra
      ><Button :loading="isFetching" @click="refetch()">{{
        t('resources.refresh')
      }}</Button></template
    >
    <Alert v-if="error" type="error" :message="t(errorKey(error))" />
    <div v-if="data" class="grid gap-4 md:grid-cols-3">
      <Card :title="t('resources.driver')"
        >{{ data.driver }}
        <Tag :color="data.healthy ? 'green' : 'red'">{{
          t(data.healthy ? 'resources.healthy' : 'resources.failed')
        }}</Tag></Card
      >
      <Card><Statistic :title="t('resources.blobs')" :value="format.number(data.blobs)" /></Card>
      <Card
        ><Statistic :title="t('resources.bytes')" :value="format.number(data.bytes)" suffix="B"
      /></Card>
    </div>
  </AdminPage>
</template>
