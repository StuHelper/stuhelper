<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Copy } from 'lucide-vue-next'
import { useToast } from '../../shared/ui/toast'

defineProps<{
  secret: { label: string; value: string } | null
  replayNotice: boolean
  replayHint: string
  testId: string
}>()
const emit = defineEmits<{ dismissSecret: []; dismissReplay: [] }>()
const { t } = useI18n()
const toast = useToast()

async function copyText(text: string) {
  try {
    if (!globalThis.navigator?.clipboard?.writeText) return toast(t('openPlatform.common.copyFailed'))
    await navigator.clipboard.writeText(text)
    toast(t('openPlatform.common.copied'))
  } catch {
    toast(t('openPlatform.common.copyFailed'))
  }
}
</script>

<template>
  <section v-if="secret" class="op-secret-box" aria-live="polite">
    <div class="op-card-head">
      <strong>{{ t('openPlatform.developers.oneTimeSecretTitle') }}</strong>
      <button class="btn btn-sm" type="button" @click="emit('dismissSecret')">
        {{ t('common.close') }}
      </button>
    </div>
    <p class="m-0 muted">{{ secret.label }}</p>
    <code class="op-secret-code" :data-testid="testId" dir="ltr">{{ secret.value }}</code>
    <p class="m-0 muted">{{ t('openPlatform.developers.oneTimeSecretHint') }}</p>
    <div class="op-actions">
      <button class="btn btn-sm" type="button" @click="copyText(secret.value)">
        <Copy aria-hidden="true" :size="14" />
        {{ t('openPlatform.common.copy') }}
      </button>
    </div>
  </section>

  <section v-if="replayNotice" class="op-secret-box" role="status">
    <div class="op-card-head">
      <p class="m-0">{{ replayHint }}</p>
      <button class="btn btn-sm" type="button" @click="emit('dismissReplay')">
        {{ t('common.close') }}
      </button>
    </div>
  </section>
</template>
