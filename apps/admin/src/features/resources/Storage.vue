<script setup lang="ts">
import { useScopedQuery, errorCode, useFormat } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Card, Button, Tag, Statistic } from 'ant-design-vue'
import LoadState from '../../shared/ui/LoadState.vue'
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
    <LoadState
      :status="error ? 'error' : data ? 'ready' : 'loading'"
      :error="errorCode(error)"
      @retry="refetch()"
    >
      <div v-if="data" class="grid gap-4 md:grid-cols-3">
        <Card :title="t('resources.driver')"
          >{{ data.driver }}
          <Tag :color="data.healthy ? 'green' : 'red'">{{
            t(data.healthy ? 'resources.healthy' : 'resources.failed')
          }}</Tag></Card
        >
        <Card><Statistic :title="t('resources.blobs')" :value="format.number(data.blobs)" /></Card>
        <Card><Statistic :title="t('resources.bytes')" :value="format.bytes(data.bytes)" /></Card>
      </div>
    </LoadState>
  </AdminPage>
</template>
