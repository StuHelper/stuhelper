<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Input, Select } from 'ant-design-vue'
import { useErrorText } from '@stuhelper/vue-core'
import { useBind, type AssignableRole } from './api'
import type { Scope } from '../../shared/scope'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import ScopeTags from './ScopeTags.vue'
const props = defineProps<{
  scope: Scope
  roles: AssignableRole[]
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
const bind = useBind()
function submit() {
  if (!role.value || props.blocked || bind.isPending.value) return
  bind.mutate(
    {
      ...props.scope,
      username: username.value.trim(),
      role_id: role.value,
      reason: reason.value.trim() || undefined,
    },
    {
      onSuccess: async () => {
        username.value = ''
        role.value = undefined
        reason.value = ''
        await props.reload()
      },
    },
  )
}
const errorText = useErrorText()
</script>
<template>
  <Card data-testid="binding-form" :title="t('bindings.create')">
    <p>{{ t('bindings.scope') }}</p>
    <ScopeTags :scope="scope" />
    <Alert v-if="blocked" type="info" show-icon :message="t('bindings.applyFirst')" />
    <form class="mt-3 flex flex-wrap items-end gap-3" @submit.prevent="submit">
      <label class="grid min-w-0 flex-[1_1_10rem] gap-1 text-muted-foreground">
        {{ t('bindings.user') }}
        <Input v-model:value="username" name="username" pattern="[a-z][a-z0-9_]{2,31}" required />
      </label>
      <label class="grid min-w-0 flex-[1_1_10rem] gap-1 text-muted-foreground">
        {{ t('roles.code') }}
        <Select
          v-model:value="role"
          :aria-label="t('roles.code')"
          :options="roles.map((r) => ({ value: r.id, label: r.code }))"
        />
      </label>
      <ReasonInput class="flex-[1_1_12rem]" v-model="reason" />
      <Button
        type="primary"
        html-type="submit"
        :loading="bind.isPending.value"
        :disabled="blocked || !role"
      >
        {{ t('bindings.create') }}
      </Button>
    </form>
    <Alert v-if="bind.error.value" type="error" :message="errorText(bind.error.value)" />
  </Card>
</template>
