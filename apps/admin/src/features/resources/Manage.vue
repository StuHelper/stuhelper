<script setup lang="ts">
import CampusSelect from '../../shared/ui/CampusSelect.vue'
import { retryPages } from '../../shared/editing'
import ResourceDrawer from './ResourceDrawer.vue'
import { computed, ref, watch } from 'vue'
import {
  useScopedPages,
  useDebouncedValue,
  errorCode,
} from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import { Button, Tag, Select, Input, Table } from 'ant-design-vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import { stateColor } from '../../shared/ui/state-color'
import { useFilter } from '../../shared/scope'
import type { Schema } from '../moderation/api'

const { t } = useI18n()
const selection = useFilter('resources')
const state = ref('')
const q = ref('')
const selectedId = ref('')
const fallbackTitle = ref('')
function open(row: Schema['Resource']) {
  selectedId.value = row.id
  fallbackTitle.value = row.version.title
}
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
const pages = useScopedPages<
  Schema['ResourcesPage']
>({
  name: 'admin-resources',
  args: () => query.value,
  load: async (api, cursor) =>
    (await api().GET('/api/v1/admin/resources', { params: { query: { ...query.value, cursor } } }))
      .data!,
})
const { data, error, fetchNextPage, isFetchingNextPage, hasNextPage } = pages
const rows = computed(() => data.value?.pages.flatMap((p) => p.items) ?? [])
watch(
  () => JSON.stringify(query.value),
  () => {
    selectedId.value = ''
  },
)
</script>
<template>
  <AdminPage :title="t('resources.title')">
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <CampusSelect :campus="query.campus" module="resources" />
      <Input v-model:value="q" class="sm:w-56!" allow-clear :placeholder="t('resources.search')" />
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
    </div>
    <LoadState
      :status="error ? 'error' : data ? 'ready' : 'loading'"
      :error="errorCode(error)"
      :empty="!rows.length"
      retain-rows
      @retry="retryPages(pages)"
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
            @click="open(record as Schema['Resource'])"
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
    <ResourceDrawer
      v-if="selectedId"
      :key="selectedId"
      :id="selectedId"
      :title="fallbackTitle"
      @close="selectedId = ''"
    />
  </AdminPage>
</template>
