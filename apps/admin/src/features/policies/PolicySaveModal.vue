<script setup lang="ts">
import { Alert, Button, Modal } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import type { Policy } from './api'
import { useSchoolScope } from '@stuhelper/vue-core'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
const props = defineProps<{
  target: Policy | null
  before: unknown
  after: unknown
  busy: boolean
  conflict: boolean
  error: string
}>()
const reason = defineModel<string>('reason', { required: true })
const emit = defineEmits<{ confirm: []; cancel: []; reload: [] }>()
const { t, te } = useI18n()
function formatPolicyValue(value: unknown): string {
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    const fields = props.target?.fields ?? []
    return fields.map(field => t(field.title) + ' · ' + formatPolicyValue((value as Record<string, unknown>)[field.key])).join(' / ')
  }
  return (Array.isArray(value) ? value : [value]).map(item => {
    if (typeof item === 'boolean') return t(item ? 'policies.enabled' : 'policies.disabled')
    const key = 'policies.' + item
    return te(key) ? t(key) : String(item)
  }).join(', ')
}
const school = useSchoolScope()
</script>

<template>
  <Modal
    :open="Boolean(target)"
    :title="t('policyCenter.diffModal.title')"
    :footer="null"
    :mask-closable="false"
    :closable="!busy"
    :keyboard="!busy"
    @cancel="emit('cancel')"
  >
    <form
      @submit.prevent="!busy && !conflict && emit('confirm')"
      v-if="target"
      class="flex flex-col gap-3"
      data-testid="policy-diff-modal"
    >
      <div class="rounded-lg bg-muted p-3 text-sm [overflow-wrap:anywhere]">
        <div class="font-medium">
          {{ target.key }} · {{ (target.school && school) || t('scope.global') }} · r{{
            target.revision
          }}
        </div>
        <div class="mt-2 grid grid-cols-2 gap-2">
          <div>
            <div class="text-xs text-muted-foreground">
              {{ t('policyCenter.diffModal.before') }}
            </div>
            <code class="text-foreground">{{ formatPolicyValue(before) }}</code>
          </div>
          <div>
            <div class="text-xs text-muted-foreground">{{ t('policyCenter.diffModal.after') }}</div>
            <code class="font-semibold text-foreground underline decoration-primary underline-offset-2">{{ formatPolicyValue(after) }}</code>
          </div>
        </div>
      </div>

      <Alert
        v-if="conflict"
        type="warning"
        show-icon
        :message="error"
        data-testid="policy-conflict-alert"
      >
        <template #action>
          <Button size="small" @click="emit('reload')">
            {{ t('policyCenter.actions.reloadLatest') }}
          </Button>
        </template>
      </Alert>
      <Alert
        v-else-if="error"
        type="error"
        show-icon
        :message="error"
        data-testid="policy-error-alert"
      />

      <ReasonInput v-model="reason" />
      <div class="flex justify-end gap-2">
        <Button :disabled="busy" @click="emit('cancel')">{{ t('page.common.cancel') }}</Button>
        <Button type="primary" html-type="submit" :disabled="conflict || busy" :loading="busy">
          {{ t('policyCenter.diffModal.confirm') }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
