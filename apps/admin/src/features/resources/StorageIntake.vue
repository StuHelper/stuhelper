<script setup lang="ts">
import { ref, watch, computed } from 'vue'
import { Alert, Button, Switch } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import type { components } from '@stuhelper/client-core'
import { useRuntime, hasPermission, useScopedQuery, useScopedMutation, errorCode, useErrorText } from '@stuhelper/vue-core'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
const { t } = useI18n()
const errorText = useErrorText()
const { principal, sessionEpoch } = useRuntime()
const canManage = computed(() => hasPermission(principal.value, 'storage.manage', true))
const path = '/api/v1/admin/storage/intake'
const { data, error, refetch } = useScopedQuery('storage-intake', async api => (await api().GET(path)).data!)
type Change = components['schemas']['IntakeChangeBody']
const edit = ref<Change>()
const reason = ref('')
watch(data, value => { if (value && !edit.value) edit.value = { ...value } }, { immediate: true })
watch(sessionEpoch, () => { edit.value = undefined; reason.value = '' })
const save = useScopedMutation<Change>(async (http, body, key) => {
  const res = await http.api().PUT(path, { params: { header: { 'Idempotency-Key': key } }, body })
  edit.value = { ...res.data! }
  reason.value = ''
  await refetch()
})
</script>
<template>
  <LoadState :status="error ? 'error' : data ? 'ready' : 'loading'" :error="errorCode(error)" @retry="refetch()">
    <form v-if="edit" class="grid max-w-xl gap-4" @submit.prevent="save.mutate({ ...edit, reason })">
      <p>{{ t('resources.intakeHint') }}</p>
      <label class="flex justify-between gap-4">{{ t('resources.externalAdmissions') }}
        <Switch v-model:checked="edit.external_admissions" :disabled="!canManage || save.isPending.value" />
      </label>
      <label class="flex justify-between gap-4">{{ t('resources.restrictedIntake') }}
        <Switch v-model:checked="edit.restricted_intake" :disabled="!canManage || save.isPending.value" />
      </label>
      <template v-if="canManage">
        <ReasonInput v-model="reason" />
        <Alert v-if="save.error.value" type="error" :message="errorText(save.error.value)" />
        <Button type="primary" html-type="submit" :loading="save.isPending.value">{{ t('resources.saveIntake') }}</Button>
      </template>
    </form>
  </LoadState>
</template>
