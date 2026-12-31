<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Paperclip, X } from 'lucide-vue-next'
import { useErrorText } from '@stuhelper/vue-core'
import { useUploadSession } from '../../shared/composables/upload'

const props = defineProps<{ disabled: boolean }>()
const attachments = defineModel<{ id: string; name: string }[]>({ required: true })
const uploading = defineModel<boolean>('uploading', { required: true })
const { t } = useI18n()
const uploader = useUploadSession()
const errorText = useErrorText()
const progress = ref(0)
const uploadError = ref('')
let active = true
onBeforeUnmount(() => { active = false; uploading.value = false })
async function onPickFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || props.disabled || uploading.value || attachments.value.length >= 5) return
  uploadError.value = ''
  uploading.value = true
  progress.value = 0
  const signal = uploader.start()
  try {
    const res = await uploader.upload(
      '',
      file,
      { purpose: 'feedback_attachment', filename: file.name, declared_size: file.size },
      (bytes) => { progress.value = bytes / file.size },
    )
    if (!signal.aborted && !props.disabled && res.asset_id) attachments.value.push({ id: res.asset_id, name: file.name })
  } catch (err) {
    if (!signal.aborted) uploadError.value = errorText(err)
  } finally {
    if (active) uploading.value = false
  }
}

</script>
<template>
        <div class="stack-sm">
          <label class="btn btn-sm attach-label">
            <Paperclip aria-hidden="true" />
            {{ t('feedback.addAttachment') }} ({{ attachments.length }}/5)
            <input
              type="file"
              class="visually-hidden"
              accept="image/*,application/pdf,text/plain"
              :disabled="disabled || uploading || attachments.length >= 5"
              @change="onPickFile"
            />
          </label>
          <div v-if="uploading" class="row">
            <progress :value="progress" />
            <button type="button" class="btn btn-sm" @click="uploader.cancel">{{ t('common.cancel') }}</button>
          </div>
          <p v-if="uploadError" class="notice notice-error small" role="alert">{{ uploadError }}</p>
          <ul v-if="attachments.length" class="row attach-list">
            <li v-for="att in attachments" :key="att.id" class="tag">
              <span>{{ att.name }}</span>
              <button
                type="button"
                class="icon-x" :disabled="disabled"
                :aria-label="t('common.remove')"
                @click="attachments = attachments.filter((x) => x.id !== att.id)"
              >
                <X :size="14" />
              </button>
            </li>
          </ul>
        </div>
</template>
<style scoped>
.attach-label { justify-self: start; cursor: pointer; }
.attach-list { flex-wrap: wrap; gap: .375rem; list-style: none; padding: 0; margin: 0; }
.attach-list .tag { max-inline-size: 100%; overflow-wrap: anywhere; }
.icon-x { border: 0; background: none; color: inherit; cursor: pointer; display: inline-grid; place-items: center; min-inline-size: 36px; min-block-size: 36px; }
</style>
