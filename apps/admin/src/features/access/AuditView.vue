<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Card, Input, Table } from 'ant-design-vue'
import { useFormat, errorCode } from '@stuhelper/vue-core'
import { useAudit } from './api'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import type { Scope } from '../../shared/scope'
import { useFilter } from '../../shared/scope'
import ScopeFilter from './ScopeFilter.vue'
import ScopeTags from './ScopeTags.vue'
const { t } = useI18n()
const format = useFormat()
const filter = useFilter()
const cursor = ref('')
const history = ref<string[]>([])
watch(filter, firstPage, { flush: 'sync' })
function firstPage() {
  cursor.value = ''
  history.value = []
}
function prevPage() {
  cursor.value = history.value.pop() ?? ''
}
function nextPage(next: string) {
  history.value.push(cursor.value)
  cursor.value = next
}
const fields = ['actor', 'action', 'target_type', 'target_id'] as const
const draft = reactive({ actor: '', action: '', target_type: '', target_id: '', from: '', until: '' })
const applied = ref<Partial<typeof draft>>({})
const invalidRange = computed(() => !!draft.from && !!draft.until && draft.from >= draft.until)
function search() {
  if (invalidRange.value) return
  firstPage()
  applied.value = {
    ...Object.fromEntries(fields.map((key) => [key, draft[key].trim() || undefined])),
    from: draft.from ? new Date(draft.from).toISOString() : undefined,
    until: draft.until ? new Date(draft.until).toISOString() : undefined,
  }
}
const query = () => ({ ...filter.value, ...applied.value, cursor: cursor.value })
const { data, error, refetch } = useAudit(query)
const columns = computed(() => [
  { key: 'time', title: t('page.audit.time') },
  { key: 'action', title: t('page.audit.action') },
  { key: 'actor', title: t('page.audit.actor') },
  { key: 'target', title: t('page.audit.target') },
  { key: 'scope', title: t('scope.title') },
  { key: 'reason', dataIndex: 'reason', title: t('policies.reason') },
])
</script>
<template>
  <AdminPage :title="t('audit.title')" :description="t('page.audit.intro')">
    <div class="flex flex-col gap-4">
      <Card :bordered="false">
        <ScopeFilter v-model="filter" />
        <form data-testid="audit-search" class="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-4" @submit.prevent="search">
          <label v-for="key in fields" :key="key">{{ t('page.audit.' + key) }}
            <Input v-model:value="draft[key]" :name="key" allow-clear />
          </label>
          <label>{{ t('page.audit.from') }}<Input v-model:value="draft.from" name="from" type="datetime-local" /></label>
          <label>{{ t('page.audit.until') }}<Input v-model:value="draft.until" name="until" type="datetime-local" :min="draft.from" /></label>
          <Button :disabled="invalidRange" type="primary" html-type="submit" class="self-end">{{ t('page.common.search') }}</Button>
          <span v-if="invalidRange" role="alert">{{ t('page.audit.invalidRange') }}</span>
        </form>
      </Card>
      <Card :bordered="false">
        <LoadState
          :status="error ? 'error' : data ? 'ready' : 'loading'"
          :error="error ? errorCode(error) : ''"
          :empty="!data?.items?.length"
          :empty-text="t('audit.empty')"
          @retry="refetch()"
        >
          <Table
            :columns="columns"
            :data-source="data?.items ?? []"
            :pagination="false"
            row-key="id"
            size="small"
            :scroll="{ x: 900 }"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'time'">{{
                format.dateTime(record.created_at)
              }}</template>
              <code v-else-if="column.key === 'action'" class="text-xs">{{ record.action }}</code>
              <bdi v-else-if="column.key === 'actor'" class="break-all">{{ record.actor_id }}</bdi>
              <bdi v-else-if="column.key === 'target'" class="break-all"
                >{{ record.target_type }} · {{ record.target_id }}</bdi
              >
              <ScopeTags v-else-if="column.key === 'scope'" :scope="record as Scope" />
            </template>
            <template #expandedRowRender="{ record }">
              <div class="grid gap-3 sm:grid-cols-2" :aria-label="t('audit.change')">
                <div v-for="key in ['before', 'after']" :key="key">
                  <b>{{ t('policyCenter.diffModal.' + key) }}</b>
                  <pre
                    class="rounded-lg bg-muted p-3 whitespace-pre-wrap [overflow-wrap:anywhere]"
                    >{{ JSON.stringify(record[key + '_value'], null, 2) }}</pre>
                </div>
              </div>
            </template>
          </Table>
        </LoadState>
        <div class="mt-4 flex justify-center gap-2">
          <Button v-if="cursor" @click="firstPage">{{ t('audit.first') }}</Button>
          <Button v-if="history.length" @click="prevPage">{{ t('audit.prev') }}</Button>
          <Button v-if="data?.cursor" data-testid="audit-next" @click="nextPage(data.cursor)">{{ t('audit.next') }}</Button>
        </div>
      </Card>
    </div>
  </AdminPage>
</template>
