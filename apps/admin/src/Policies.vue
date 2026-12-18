<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button, Alert } from 'ant-design-vue'
import { HttpError, type components } from '@stuhelper/client-core'
import { useScopedQuery, useScopedMutation, useSchoolScope } from '@stuhelper/vue-core'
const { t } = useI18n()
type Policy = components['schemas']['Policy']
const school = useSchoolScope()
const saved = ref('')
const draft = reactive<Record<string, string>>({})
const reasons = reactive<Record<string, string>>({})
const { data, refetch, error } = useScopedQuery(
  'policies',
  async (api) => (await api().GET('/api/v1/admin/policies')).data ?? [],
)
const update = useScopedMutation<Policy>(async (h, p, key) => {
  saved.value = ''
  const raw = draft[p.key] ?? String(p.effective)
  const value = p.kind === 'int' ? Number(raw) : p.kind === 'bool' ? raw === 'true' : raw
  await h.api().PUT('/api/v1/admin/policies/{key}', {
    params: { path: { key: p.key }, header: { 'Idempotency-Key': key } },
    body: {
      value,
      expected_revision: p.revision,
      school: p.school ? school.value : '',
      reason: reasons[p.key] || t('policies.title'),
    },
  })
  delete draft[p.key]
  delete reasons[p.key]
  await refetch()
  saved.value = p.key
})
</script>
<template>
  <Alert
    v-if="error || update.error.value"
    type="error"
    :message="
      t(
        update.error.value instanceof HttpError
          ? 'error.' + update.error.value.code
          : 'error.internal',
      )
    "
  />
  <article v-for="p in data" :key="p.key" :data-testid="p.key">
    <h2>{{ t(p.title) }}</h2>
    <p>{{ t(p.description) }} · {{ t('policies.revision') }} {{ p.revision }}</p>
    <form @submit.prevent="update.mutate(p)">
      <input
        v-if="p.kind === 'int'"
        :aria-label="t(p.title)"
        type="number"
        required
        :value="draft[p.key] ?? p.effective"
        :min="p.min"
        :max="p.max"
        @input="draft[p.key] = ($event.target as HTMLInputElement).value"
      />
      <select
        v-else
        :aria-label="t(p.title)"
        :value="draft[p.key] ?? String(p.effective)"
        @change="draft[p.key] = ($event.target as HTMLSelectElement).value"
      >
        <template v-if="p.kind === 'bool'"
          ><option value="true">{{ t('policies.enabled') }}</option>
          <option value="false">{{ t('policies.disabled') }}</option></template
        >
        <option v-for="choice of p.choices" v-else :key="choice" :value="choice">
          {{ t('policies.' + choice) }}
        </option>
      </select>
      <input
        v-model="reasons[p.key]"
        maxlength="500"
        :placeholder="t('policies.reason')"
        :aria-label="t('policies.reason')"
      />
      <Button html-type="submit" type="primary" :disabled="update.isPending.value">{{
        t('policies.save')
      }}</Button>
      <span v-if="saved === p.key" role="status">{{ t('policies.saved') }}</span>
    </form>
  </article>
</template>
