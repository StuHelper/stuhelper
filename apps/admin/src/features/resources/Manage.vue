<script setup lang="ts">
import { useInvalidateModeration } from '../../shared/moderationCache'
import { PREVIEW_MAX_BYTES, isPreviewableMime } from '@stuhelper/client-core'
import { computed, ref, watch } from 'vue'
import {
  useScopedPages,
  useScopedMutation,
  useRuntime,
  useDebouncedValue,
  useFormat,
  useErrorText,
  errorCode,
} from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Card, Button, Tag, Alert, Select, Input, Space, Drawer, Table } from 'ant-design-vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import AttachmentPreviewModal from '../../shared/ui/AttachmentPreviewModal.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { stateColor } from '../../shared/ui/state-color'
import { useFilter } from '../../shared/scope'
import type { Schema } from '../moderation/api'

const { t } = useI18n()
const { principal } = useRuntime()
const invalidate = useInvalidateModeration()
const format = useFormat()
const selection = useFilter('resources')
const state = ref(''),
  q = ref(''),
  reason = ref('')
const item = ref<Schema['Resource']>()
const attachment = ref<{ url: string; name: string }>()
const searchQuery = useDebouncedValue(() => q.value, {
  resetOn: () => [selection.value.school, selection.value.campus, state.value],
})
const query = computed(() => ({
  school: selection.value.school === '*' ? undefined : selection.value.school,
  campus: selection.value.campus === '*' ? undefined : selection.value.campus,
  state: state.value || undefined,
  q: searchQuery.value || undefined,
}))
const options = ['', 'published', 'pending', 'hidden', 'removed', 'withdrawn']
const columns = computed(() => [
  { key: 'title', title: t('resources.name') },
  { dataIndex: 'course_name', title: t('resources.course') },
  { key: 'state', title: t('page.common.status') },
  { key: 'actions', title: t('page.common.operation') },
])
const { data, error, refetch, fetchNextPage, isFetchingNextPage, hasNextPage } = useScopedPages<
  Schema['ResourcesPage']
>({
  name: 'admin-resources',
  args: () => query.value,
  load: async (api, cursor) =>
    (await api().GET('/api/v1/admin/resources', { params: { query: { ...query.value, cursor } } }))
      .data!,
})
const rows = computed(() => data.value?.pages.flatMap((p) => p.items) ?? [])
watch(
  () => JSON.stringify(query.value),
  () => {
    item.value = undefined
  },
)
watch(item, () => {
  attachment.value = undefined
  reason.value = ''
  moderate.reset()
})
const moderate = useScopedMutation<{ id: string; body: Schema['DecideInputBody'] }>(
  async (http, { id, body }, key) => {
    await http.api().POST('/api/v1/admin/resources/{id}/moderate', {
      params: { path: { id }, header: { 'Idempotency-Key': key } },
      body,
    })
    item.value = undefined
    await invalidate()
  },
)
const actions = computed(() =>
  item.value?.state === 'published'
    ? (['hide', 'remove'] as const)
    : ['hidden', 'removed'].includes(item.value?.state ?? '')
      ? (['restore'] as const)
      : [],
)
const errorText = useErrorText()
</script>
<template>
  <AdminPage :title="t('resources.title')">
    <Space class="mb-3">
      <Input v-model:value="q" allow-clear :placeholder="t('resources.search')" />
      <Select
        v-model:value="state"
        class="min-w-36"
        :options="
          options.map((value) => ({
            value,
            label: value ? t('resources.' + value) : t('page.common.all'),
          }))
        "
      />
    </Space>
    <LoadState
      :status="error ? 'error' : data ? 'ready' : 'loading'"
      :error="errorCode(error)"
      :empty="!rows.length"
      retain-rows
      @retry="refetch()"
    >
      <Table
        :columns="columns"
        :data-source="rows"
        :pagination="false"
        row-key="id"
        size="middle"
        :scroll="{ x: 680 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'title'"
            >{{ record.version.title }} · <code>{{ record.short_code }}</code></template
          >
          <Tag v-else-if="column.key === 'state'" :color="stateColor(record.state)">{{
            t('resources.' + record.state)
          }}</Tag>
          <Button
            v-else-if="column.key === 'actions'"
            type="link"
            @click="item = record as Schema['Resource']"
            >{{ t('resources.history') }}</Button
          >
        </template>
      </Table>
      <Button
        v-if="hasNextPage"
        class="mt-3"
        :loading="isFetchingNextPage"
        @click="fetchNextPage()"
        >{{ t('page.common.loadMore') }}</Button
      >
    </LoadState>
    <Drawer :open="!!item" :title="item?.version.title" @close="item = undefined">
      <template v-if="item">
        <Card v-for="v in item.history" :key="v.id" class="mb-3" size="small">
          <strong>#{{ v.version_no }} · {{ t('resources.' + v.state) }} · {{ v.title }}</strong>
          <p>{{ v.description }}</p>
          <p v-for="file in v.files" :key="file.id" class="break-words">
            {{ file.display_name }} · {{ format.bytes(file.size_bytes) }}
            <Button
              v-if="file.size_bytes <= PREVIEW_MAX_BYTES && isPreviewableMime(file.mime_type)"
              type="link"
              size="small"
              @click="
                attachment = {
                  name: file.display_name,
                  url: `/api/v1/admin/resources/${item.id}/versions/${v.id}/files/${file.id}/preview`,
                }
              "
              >{{ t('resources.preview') }}</Button
            >
          </p>
          <p>{{ v.decision_reason }}</p>
        </Card>
        <ReasonInput v-if="actions.length" v-model="reason" />
        <Space class="mt-3">
          <Button
            v-for="action in actions"
            :key="action"
            :disabled="!principal?.is_super_admin && !reason.trim()"
            :loading="moderate.isPending.value"
            @click="
              moderate.mutate({
                id: item.id,
                body: { action, expected_revision: item.revision, reason: reason.trim() },
              })
            "
            >{{ t('page.moderation.actions.' + action) }}</Button
          >
        </Space>
        <Alert
          v-if="moderate.error.value"
          type="error"
          :message="errorText(moderate.error.value)"
        />
      </template>
    </Drawer>
    <AttachmentPreviewModal v-if="attachment" v-bind="attachment" @close="attachment = undefined" />
  </AdminPage>
</template>
