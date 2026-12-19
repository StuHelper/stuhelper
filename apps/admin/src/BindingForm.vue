<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Input, Select } from 'ant-design-vue'
import { errorKey, useScopedMutation } from '@stuhelper/vue-core'
import type { components } from '@stuhelper/client-core'
import type { Scope } from './scope'
import ReasonInput from './ReasonInput.vue'
import ScopeTags from './ScopeTags.vue'
const props = defineProps<{
  scope: Scope
  roles: components['schemas']['RolesRow'][]
  blocked?: boolean
  reload: () => Promise<unknown>
}>()
const { t } = useI18n()
const username = ref('')
const role = ref<string>()
const reason = ref('')
watch(
  () => props.roles,
  (next) => {
    if (role.value && !next.some((item) => item.id === role.value)) role.value = undefined
  },
)
const bind = useScopedMutation<void>(async (http) => {
  if (!role.value || props.blocked) return
  await http.api().POST('/api/v1/admin/bindings', {
    body: {
      ...props.scope,
      username: username.value.trim(),
      role_id: role.value,
      reason: reason.value.trim() || undefined,
    },
  })
  username.value = ''
  role.value = undefined
  reason.value = ''
  await props.reload()
})
</script>
<template>
  <Card :title="t('bindings.create')">
    <p>{{ t('bindings.scope') }}</p>
    <ScopeTags :scope="scope" />
    <Alert v-if="blocked" type="info" show-icon :message="t('bindings.applyFirst')" />
    <form class="row filters" @submit.prevent="bind.mutate()">
      <label>
        {{ t('bindings.user') }}
        <Input
          v-model:value="username"
          name="username"
          pattern="[a-z][a-z0-9_]{2,31}"
          required
        />
      </label>
      <label>
        {{ t('roles.code') }}
        <Select
          v-model:value="role"
          :aria-label="t('roles.code')"
          :options="roles.map((r) => ({ value: r.id, label: r.code }))"
        />
      </label>
      <ReasonInput v-model="reason" />
      <Button
        type="primary"
        html-type="submit"
        :loading="bind.isPending.value"
        :disabled="blocked || !role"
      >
        {{ t('bindings.create') }}
      </Button>
    </form>
    <Alert v-if="bind.error.value" type="error" :message="t(errorKey(bind.error.value))" />
  </Card>
</template>
