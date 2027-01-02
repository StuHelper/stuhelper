<script setup lang="ts">
import { ref, watch } from 'vue'
import { Alert, Button, Card, Space, Textarea } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useErrorText, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { useCatalogAccess, type Schema } from './api'

const { t } = useI18n()
const { school, manages } = useCatalogAccess()
const errorText = useErrorText()
const reason = ref('')
const text = ref('')
const invalid = ref(false)
const endpoint = '/api/v1/admin/schools/{school}/catalog/directory'
const { data, error, refetch } = useScopedQuery('admin-directory', async (api) => {
  if (!school.value || !manages()) return null
  return (await api().GET(endpoint, { params: { path: { school: school.value } } })).data!
}, () => [school.value, manages()])
watch(data, (value) => {
  if (value) text.value = JSON.stringify(value.policy, null, 2)
}, { immediate: true })
const write = useScopedMutation<Schema['DirectoryAction']>(async (http, body, key) => {
  await http.api().POST(endpoint, { params: { path: { school: school.value }, header: { 'Idempotency-Key': key } }, body })
  reason.value = ''
  await refetch()
})
function submit(action: Schema['DirectoryAction']['action']) {
  if (!data.value || write.isPending.value) return
  invalid.value = false
  const body: Schema['DirectoryAction'] = { action, expected_revision: data.value.policy_revision, reason: reason.value }
  if (action === 'publish') {
    try { body.policy = JSON.parse(text.value) } catch { invalid.value = true; return }
  }
  write.mutate(body)
}
</script>
<template>
  <Card v-if="manages()" size="small">
    <details>
      <summary>{{ t('catalog.directory.title') }}</summary>
      <Alert v-if="error || write.error.value" type="error" :message="errorText(error || write.error.value)" />
      <div v-if="data" class="grid gap-3 pt-3">
        <p>{{ t('catalog.directory.active') }} #{{ data.active_edition_id }} · {{ t('catalog.directory.stats', data.current) }}</p>
        <p v-if="data.previous_edition_id">{{ t('catalog.directory.prior') }} #{{ data.previous_edition_id }} · {{ t('catalog.directory.stats', data.prior) }}</p>
        <label>{{ t('catalog.directory.policy') }}<Textarea v-model:value="text" :rows="12" /></label>
        <Alert v-if="invalid" type="error" :message="t('catalog.directory.invalid')" />
        <ReasonInput v-model="reason" />
        <Space wrap>
          <Button type="primary" :loading="write.isPending.value" @click="submit('publish')">{{ t('catalog.directory.publish') }}</Button>
          <Button :disabled="!data.policy_revision || write.isPending.value" @click="submit('rebuild')">{{ t('catalog.directory.rebuild') }}</Button>
          <Button :disabled="!data.previous_edition_id || write.isPending.value" @click="submit('rollback')">{{ t('catalog.directory.rollback') }}</Button>
        </Space>
      </div>
    </details>
  </Card>
</template>
