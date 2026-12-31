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
const invalidActor = computed(() => !!draft.actor.trim() && !/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(draft.actor.trim()))
function search(retry = false) {
  if (invalidRange.value || invalidActor.value) return
  const next = {
    ...Object.fromEntries(fields.map((key) => [key, draft[key].trim() || undefined])),
    from: draft.from ? new Date(draft.from + '+08:00').toISOString() : undefined,
    until: draft.until ? new Date(draft.until + '+08:00').toISOString() : undefined,
  }
  if ((retry || (error.value && !cursor.value)) && JSON.stringify(next) === JSON.stringify(applied.value)) {
    void refetch()
    return
  }
  firstPage()
  applied.value = next
}
const query = () => ({ ...filter.value, ...applied.value, cursor: cursor.value })
const { data, error, refetch } = useAudit(query)
const columns = computed(() => [
  { key: 'time', title: t('page.audit.time'), width: 178 },
  { key: 'action', title: t('page.audit.action'), width: 200 },
  { key: 'actor', title: t('page.audit.actor'), width: 180, ellipsis: true },
  { key: 'target', title: t('page.audit.target'), width: 216, ellipsis: true },
  { key: 'scope', title: t('scope.title'), width: 240 },
  { key: 'reason', dataIndex: 'reason', title: t('policies.reason'), minWidth: 192, width: 216 },
])
</script>
<template>
  <AdminPage :title="t('audit.title')" :description="t('page.audit.time') + ' · Asia/Shanghai (UTC+08:00)'">
    <div class="flex flex-col gap-4">
      <Card :bordered="false">
        <ScopeFilter v-model="filter" />
        <form
          data-testid="audit-search"
          class="mt-3 grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-4 [&>label]:grid [&>label]:min-w-0 [&>label]:gap-1 [&>label]:text-muted-foreground"
          @submit.prevent="search()"
        >
          <label v-for="key in fields" :key="key">{{ t('page.audit.' + key) }}
            <Input v-model:value="draft[key]" :name="key" allow-clear />
          </label>
          <label>{{ t('page.audit.from') }}<Input v-model:value="draft.from" name="from" type="datetime-local" /></label>
          <label>{{ t('page.audit.until') }}<Input v-model:value="draft.until" name="until" type="datetime-local" :min="draft.from" /></label>
          <Button :disabled="invalidRange || invalidActor" type="primary" html-type="submit" class="w-full sm:col-start-2 xl:col-start-4">{{ t('page.common.search') }}</Button>
          <span v-if="invalidActor" role="alert" class="col-span-full text-destructive">{{ t('page.audit.actor') }} · xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx</span>
          <span v-if="invalidRange"  class="col-span-full text-destructive" role="alert">{{ t('page.audit.invalidRange') }}</span>
        </form>
      </Card>
      <Card :bordered="false">
        <LoadState
          :status="error ? 'error' : data ? 'ready' : 'loading'"
          :error="error ? errorCode(error) : ''"
          :empty="!data?.items?.length"
          :empty-text="t('audit.empty')"
          @retry="search(true)"
        >
          <Table class="audit-table"
            :columns="columns"
            :data-source="data?.items ?? []"
            :pagination="false"
            row-key="id"
            size="small"
            :scroll="{ x: 'max-content' }"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'time'">{{
                format.dateTime(record.created_at)
              }}</template>
              <code v-else-if="column.key === 'action'" class="block max-w-56 text-xs [overflow-wrap:anywhere]">{{ record.action }}</code>
              <bdi v-else-if="column.key === 'actor'" class="block max-w-40 truncate" :title="record.actor_id">{{ record.actor_id }}</bdi>
              <bdi v-else-if="column.key === 'target'" class="block max-w-48 truncate" :title="`${record.target_type} · ${record.target_id}`">
                {{ record.target_type }} · {{ record.target_id }}
              </bdi>
              <div v-else-if="column.key === 'reason'" class="min-w-48 max-w-80 [overflow-wrap:anywhere]">{{ record.reason }}</div>
              <ScopeTags v-else-if="column.key === 'scope'" :scope="record as Scope" />
            </template>
            <template #expandedRowRender="{ record }">
              <div class="audit-values grid gap-3 sm:grid-cols-2" :aria-label="t('audit.change')">
                <div class="col-span-full flex flex-wrap gap-x-4 [overflow-wrap:anywhere]">
                  <span>{{ record.action }} · {{ record.reason }}</span>
                  <span>{{ t('page.audit.actor') }} · <bdi>{{ record.actor_id }}</bdi></span>
                  <span>{{ t('page.audit.target') }} · <bdi>{{ record.target_type }} · {{ record.target_id }}</bdi></span>
                </div>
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

<style scoped>
.audit-table { container-type: inline-size; }
.audit-values {
  position: sticky;
  inset-inline-start: 0;
  width: calc(100cqi - 32px);
  max-width: 100%;
  white-space: normal;
  overflow-wrap: anywhere;
}
</style>
