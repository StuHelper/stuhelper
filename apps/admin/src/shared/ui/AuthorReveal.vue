<script setup lang="ts">
import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { Alert, Button, Modal } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useErrorText, useRuntime, useScopedMutation } from '@stuhelper/vue-core'
import type { HttpClient } from '@stuhelper/client-core'
import ReasonInput from './ReasonInput.vue'
const props = defineProps<{ path: string }>()
const emit = defineEmits<{ close: []; pending: [busy: boolean, dirty: boolean] }>()
const { t } = useI18n()
const { http, principal, sessionEpoch } = useRuntime()
const signal = http.binarySignal
const reason = ref('')
const author = shallowRef<Awaited<ReturnType<HttpClient['revealAuthor']>>>()
let active = true
// Never retain the response or the reason in mutation variables / results.
const reveal = useScopedMutation<void>(async (http) => {
  const result = await http.revealAuthor(props.path, reason.value)
  if (active && !signal.aborted) author.value = result
})
function clear() {
  active = false
  author.value = undefined
  reason.value = ''
  reveal.reset()
}
function close() {
  if (!active) return
  clear()
  emit('close')
}
signal.addEventListener('abort', close, { once: true })
watch([() => props.path, sessionEpoch], close, { flush: 'sync' })
watch([reveal.isPending, reason], ([busy, value]) => emit('pending', busy, !!value), {
  flush: 'sync',
})
onBeforeUnmount(() => {
  signal.removeEventListener('abort', close)
  clear()
  emit('pending', false, false)
})
function submit() {
  if (!reveal.isPending.value && (principal.value?.is_super_admin || reason.value.trim()))
    reveal.mutate()
}
const errorText = useErrorText()
</script>
<template>
  <Modal
    open
    :title="t('page.moderation.reveal')"
    :footer="null"
    :mask-closable="false"
    @cancel="close"
  >
    <div v-if="author" class="grid gap-1 text-base">
      <bdi>{{ author.display_name }}</bdi
      ><bdi class="font-mono">@{{ author.username }}</bdi>
    </div>
    <form v-else class="grid gap-4" @submit.prevent="submit">
      <Alert type="warning" show-icon :message="t('page.moderation.revealAudit')" />
      <ReasonInput v-model="reason" />
      <Alert v-if="reveal.error.value" type="error" :message="errorText(reveal.error.value)" />
      <Button type="primary" html-type="submit" :loading="reveal.isPending.value">{{
        t('page.moderation.confirmReveal')
      }}</Button>
    </form>
  </Modal>
</template>
