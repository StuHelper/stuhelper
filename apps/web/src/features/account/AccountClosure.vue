<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useErrorText, errorCode, useRuntime, useFormat } from '@stuhelper/vue-core'
import { useLeaveGuard } from '../../shared/composables/leave'
import ConfirmDialog from '../../shared/ui/ConfirmDialog.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import { useToast } from '../../shared/ui/toast'
import { useClosure, useClosureStatus } from './api'

const { t } = useI18n()
const format = useFormat()
const toast = useToast()
const { principal } = useRuntime()
const closureStatus = useClosureStatus()
const active = computed(() => principal.value?.closure_effective_at)
const coolingDays = computed(() => closureStatus.data.value?.cooling_days)
const graceDescription = computed(() =>
  coolingDays.value
    ? t('security.closure.coolingDays', { days: format.value.number(coolingDays.value) })
    : t('profile.grace'),
)
const requestOpen = ref(false)
const acknowledged = ref(false)
const phrase = ref('')
const confirmPhrase = computed(() => t('security.closure.phrase'))
const cancelOpen = ref(false)
const closure = useClosure()
const working = closure.isPending
useLeaveGuard(() => (working.value ? t('common.leaveUnsaved') : ''))
function close() {
  if (working.value) return
  closure.reset()
  clearForm()
}
function clearForm() {
  cancelOpen.value = requestOpen.value = acknowledged.value = false
  phrase.value = ''
}
function submit(cancel: boolean) {
  if (
    working.value ||
    (!cancel && (!acknowledged.value || phrase.value.trim() !== confirmPhrase.value))
  )
    return
  closure.mutate(cancel, {
    onSuccess() {
      clearForm()
      toast(t(cancel ? 'security.closure.cancelled' : 'security.closure.requested'))
    },
  })
}
const errorText = useErrorText()
</script>

<template>
  <section class="section" aria-labelledby="security-closure">
    <h2 id="security-closure" class="d-title">
      {{ t('security.closure.title') }}
    </h2>
    <div v-if="active" class="card stack-sm" role="status">
      <p>{{ t('profile.effective', { time: format.dateTime(active) }) }}</p>
      <div class="row">
        <button class="btn btn-sm" type="button" :disabled="working" @click="cancelOpen = true">
          {{ t('security.closure.cancel') }}
        </button>
      </div>
    </div>
    <div v-else class="card row-between">
      <p class="muted small grow">
        {{ t('security.closure.hint') }}
      </p>
      <button class="btn btn-sm btn-danger" type="button" @click="requestOpen = true">
        {{ t('security.closure.request') }}
      </button>
    </div>
  </section>
  <ConfirmDialog
    :open="cancelOpen"
    :title="t('security.closure.cancel')"
    :confirm-label="t('security.closure.cancel')"
    :error="closure.error.value ? errorCode(closure.error.value) : ''"
    :busy="working"
    @confirm="submit(true)"
    @cancel="close"
  />
  <SheetDialog
    :open="requestOpen"
    :title="t('security.closure.request')"
    :description="graceDescription"
    @close="close"
  >
    <p v-if="closure.error.value" role="alert">{{ errorText(closure.error.value) }}</p>
    <label class="check">
      <input v-model="acknowledged" type="checkbox" />
      <span>{{ t('security.closure.scope') }}</span>
    </label>
    <label class="field">
      <span class="field-label">
        {{ t('security.closure.typeToConfirm', { phrase: confirmPhrase }) }}
      </span>
      <input v-model="phrase" class="input" autocomplete="off" />
      <span class="field-hint">{{ t('security.closure.typeHint', { phrase: confirmPhrase }) }}</span>
    </label>
    <div class="form-actions">
      <button
        class="btn btn-danger"
        type="button"
        :disabled="!acknowledged || phrase.trim() !== confirmPhrase || working"
        @click="submit(false)"
      >
        {{ t('security.closure.submit') }}
      </button>
      <button class="btn" type="button" :disabled="working" @click="close">
        {{ t('common.cancel') }}
      </button>
    </div>
  </SheetDialog>
</template>
<style scoped>
.grow { flex: 1 1 14rem; }
.check { display: flex; align-items: flex-start; gap: .5rem; font-size: .9375rem; }
.check input { margin-block-start: .25rem; }
</style>
