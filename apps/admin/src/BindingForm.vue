<script setup lang="ts">
import { ref } from 'vue'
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
  reload: () => Promise<unknown>
}>()
const { t } = useI18n()
const user = ref('')
const role = ref<string>()
const reason = ref('')
const bind = useScopedMutation<void>(async (http) => {
  if (!role.value) return
  await http.api().POST('/api/v1/admin/bindings', {
    body: {
      ...props.scope,
      user_id: user.value.trim(),
      role_id: role.value,
      reason: reason.value.trim() || undefined,
    },
  })
  user.value = ''
  role.value = undefined
  reason.value = ''
  await props.reload()
})
</script>
<template>
  <Card :title="t('bindings.create')">
    <p>{{ t('bindings.scope') }}</p>
    <ScopeTags :scope="scope" />
    <form class="row filters" @submit.prevent="bind.mutate()">
      <label>
        {{ t('bindings.user') }}
        <Input v-model:value="user" name="user_id" required />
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
      <Button type="primary" html-type="submit" :loading="bind.isPending.value" :disabled="!role">
        {{ t('bindings.create') }}
      </Button>
    </form>
    <Alert v-if="bind.error.value" type="error" :message="t(errorKey(bind.error.value))" />
  </Card>
</template>
