<script setup lang="ts">
import { computed, ref } from 'vue'
import { useScopedQuery, useScopedMutation, errorKey } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Card, Button, Tag, Alert, Select, Input, Space, Drawer } from 'ant-design-vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import { useFilter } from '../../shared/scope'
import type { Schema } from '../moderation/api'
const { t } = useI18n()
const selection = useFilter('resources')
const state = ref(''),
  q = ref(''),
  reason = ref(''),
  offset = ref(0)
const item = ref<Schema['Resource']>()
const query = computed(() => ({
  school: selection.value.school === '*' ? undefined : selection.value.school,
  campus: selection.value.campus === '*' ? undefined : selection.value.campus,
  state: state.value,
  q: q.value,
  offset: offset.value,
}))
const options = ['', 'draft', 'published', 'pending', 'flagged', 'hidden', 'removed', 'withdrawn']
const { data, error, refetch } = useScopedQuery(
  'admin-resources',
  async (api) =>
    (await api().GET('/api/v1/admin/resources', { params: { query: query.value } })).data ?? [],
  () => query.value,
)
const moderate = useScopedMutation<{ id: string; body: Schema['DecideInputBody'] }>(
  async (http, { id, body }, key) => {
    await http.api().POST('/api/v1/admin/resources/{id}/moderate', {
      params: { path: { id }, header: { 'Idempotency-Key': key } },
      body,
    })
    item.value = undefined
    await refetch()
  },
)
</script>
<template>
  <AdminPage :title="t('resources.title')">
    <Space class="mb-3"
      ><Input
        v-model:value="q"
        allow-clear
        :placeholder="t('resources.search')"
        @change="offset = 0" /><Select
        v-model:value="state"
        class="min-w-36"
        :options="
          options.map((value) => ({
            value,
            label: value ? t('resources.' + value) : t('page.common.all'),
          }))
        "
        @change="offset = 0"
    /></Space>
    <Alert v-if="error" type="error" :message="t(errorKey(error))" />
    <div class="grid gap-3">
      <Card v-for="r in data" :key="r.id" size="small">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <span
            ><Tag>{{ t('resources.' + r.state) }}</Tag
            >{{ r.version.title }} · {{ r.course_name }} · {{ r.short_code }}</span
          >
          <Button
            @click="
              () => {
                item = r
                reason = ''
              }
            "
            >{{ t('resources.history') }}</Button
          >
        </div></Card
      >
      <Space
        ><Button v-if="offset" @click="offset -= 50">←</Button
        ><Button v-if="data?.length === 50" @click="offset += 50">→</Button></Space
      >
    </div>
    <Drawer :open="!!item" :title="item?.version.title" @close="item = undefined">
      <template v-if="item">
        <Card v-for="v in item.history" :key="v.id" class="mb-3" size="small">
          <strong>#{{ v.version_no }} · {{ t('resources.' + v.state) }} · {{ v.title }}</strong>
          <p>{{ v.description }}</p>
          <p v-for="file in v.files" :key="file.id">
            {{ file.display_name }} · {{ file.size_bytes }} B
          </p>
          <p>{{ v.decision_reason }}</p>
        </Card>
        <Input v-model:value="reason" :placeholder="t('resources.reason')" />
        <Space class="mt-3">
          <Button
            v-for="action in item.state === 'published'
              ? (['hide', 'remove'] as const)
              : ['hidden', 'removed'].includes(item.state)
                ? (['restore'] as const)
                : []"
            :key="action"
            :loading="moderate.isPending.value"
            @click="
              moderate.mutate({
                id: item.id,
                body: { action, expected_revision: item.revision, reason },
              })
            "
            >{{ t('page.moderation.actions.' + action) }}</Button
          >
        </Space>
        <Alert
          v-if="moderate.error.value"
          type="error"
          :message="t(errorKey(moderate.error.value))"
        /> </template
    ></Drawer>
  </AdminPage>
</template>
