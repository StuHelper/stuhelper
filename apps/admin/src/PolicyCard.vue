<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Input, Select, Switch, Tag } from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import { errorKey, useScopedMutation, useSchoolScope, useRuntime } from '@stuhelper/vue-core'
import ReasonInput from './ReasonInput.vue'
import { covers, schoolScope } from './scope'

const props = defineProps<{
  policy: components['schemas']['Policy']
  reload: () => Promise<unknown>
}>()
const { t, te } = useI18n()
const selected = useSchoolScope()
const school = computed(() => (props.policy.school ? selected.value : ''))
const { principal } = useRuntime()
const writable = computed(
  () =>
    principal.value?.is_super_admin ||
    principal.value?.grants.some(
      (g) => g.permission === 'platform.policies.manage' && covers(g, schoolScope(school.value)),
    ),
)
const reason = ref('')
const label = (value: string) => (te('policies.' + value) ? t('policies.' + value) : value)
type Selection = string | string[]
function snapshot(p: components['schemas']['Policy']): Selection | boolean {
  const value = p.effective
  return p.kind === 'list'
    ? Array.isArray(value)
      ? [...value]
      : []
    : typeof value === 'boolean'
      ? value
      : String(value)
}
const synced = ref<components['schemas']['Policy']>()
let lastSchool = school.value
const draft = ref<Selection | boolean>(snapshot(props.policy))
watch(
  [() => props.policy, school],
  ([p, currentSchool]) => {
    const prev = synced.value
    const schoolChanged = currentSchool !== lastSchool
    const dirty =
      prev !== undefined && JSON.stringify(draft.value) !== JSON.stringify(snapshot(prev))
    if (schoolChanged || !dirty || p.revision !== prev?.revision) {
      draft.value = snapshot(p)
    }
    synced.value = p
    lastSchool = currentSchool
  },
  { immediate: true },
)
const update = useScopedMutation<void>(async (http, _, key) => {
  const { kind, revision, key: name } = props.policy
  const value = kind === 'int' ? Number(draft.value) : draft.value
  try {
    await http.api().PUT('/api/v1/admin/policies/{key}', {
      params: { path: { key: name }, header: { 'Idempotency-Key': key } },
      body: {
        value,
        expected_revision: revision,
        school: school.value,
        reason: reason.value.trim() || undefined,
      },
    })
  } catch (err) {
    if (errorKey(err) === 'error.conflict') await props.reload()
    throw err
  }
  reason.value = ''
  await props.reload()
})
function clearFeedback() {
  if (!update.isPending.value) update.reset()
}
function change(value: Selection | boolean) {
  draft.value = value
  clearFeedback()
}
</script>
<template>
  <Card class="policy-card" :data-testid="policy.key" :title="t(policy.title)">
    <p class="policy-description">{{ t(policy.description) }}</p>
    <div class="row">
      <Tag>{{ school || t('scope.global') }}</Tag>
      <small>{{ t('policies.revision') }} {{ policy.revision }}</small>
    </div>
    <form class="stack" @submit.prevent="update.mutate()" @input="clearFeedback">
      <div class="policy-control">
        <Switch
          v-if="policy.kind === 'bool'"
          :checked="!!draft"
          :disabled="!writable || update.isPending.value"
          :aria-label="t(policy.title)"
          :checked-children="t('policies.enabled')"
          :un-checked-children="t('policies.disabled')"
          @update:checked="change(!!$event)"
        />
        <Select
          v-else-if="policy.kind === 'list' || policy.kind === 'enum'"
          :value="draft as Selection"
          :mode="policy.kind === 'list' ? 'multiple' : undefined"
          :aria-label="t(policy.title)"
          :disabled="!writable || update.isPending.value"
          :options="policy.choices?.map((value) => ({ value, label: label(value) }))"
          @change="change($event as Selection)"
        />
        <Input
          v-else
          v-model:value="draft as string"
          :type="policy.kind === 'int' ? 'number' : 'text'"
          :min="policy.min"
          :max="policy.max"
          :disabled="!writable || update.isPending.value"
          :aria-label="t(policy.title)"
          required
        />
      </div>
      <template v-if="writable">
        <ReasonInput v-model="reason" />
        <Alert v-if="update.error.value" type="error" :message="t(errorKey(update.error.value))" />
        <div class="row">
          <Button html-type="submit" type="primary" :loading="update.isPending.value">
            {{ t('policies.save') }}
          </Button>
          <span v-if="update.isSuccess.value" role="status">{{ t('policies.saved') }}</span>
        </div>
      </template>
    </form>
  </Card>
</template>
