<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card } from 'ant-design-vue'
import { errorKey, useScopedQuery } from '@stuhelper/vue-core'
import { type Scope, useFilter } from './scope'
import ScopeFilter from './ScopeFilter.vue'
import ScopeTags from './ScopeTags.vue'
const { t, locale } = useI18n()
const filter = useFilter()
const cursor = ref('')
const history = ref<string[]>([])
function onFilter(next: Scope) {
  filter.value = next
  cursor.value = ''
  history.value = []
}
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
const query = () => ({ ...filter.value, cursor: cursor.value })
const { data, error } = useScopedQuery(
  'audit',
  async (api) =>
    (await api().GET('/api/v1/admin/audit-logs', { params: { query: query() } })).data!,
  query,
)
</script>
<template>
  <ScopeFilter :model-value="filter" @update:model-value="onFilter" />
  <Alert v-if="error" type="error" :message="t(errorKey(error))" />
  <p v-if="data && !data.items?.length">{{ t('audit.empty') }}</p>
  <article v-for="item in data?.items" :key="item.id">
    <Card>
      <h2>{{ item.action }} · {{ item.target_type }} · {{ item.target_id }}</h2>
      <ScopeTags :scope="item" />
      <p>{{ t('policies.reason') }} · {{ item.reason || '—' }}</p>
      <div class="change">
        <pre>{{ JSON.stringify(item.before_value, null, 2) }}</pre>
        <span :aria-label="t('audit.change')">→</span>
        <pre>{{ JSON.stringify(item.after_value, null, 2) }}</pre>
      </div>
      <small>
        {{ t('audit.actor') }} · {{ item.actor_id }} · {{ t('audit.time') }} ·
        {{ new Date(item.created_at).toLocaleString(locale) }}
      </small>
    </Card>
  </article>
  <div class="row">
    <Button v-if="cursor" @click="firstPage">{{ t('audit.first') }}</Button>
    <Button v-if="history.length" @click="prevPage">{{ t('audit.prev') }}</Button>
    <Button v-if="data?.cursor" @click="nextPage(data.cursor)">{{ t('audit.next') }}</Button>
  </div>
</template>
