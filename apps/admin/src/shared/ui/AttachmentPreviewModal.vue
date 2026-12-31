<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue'
import { Button, Modal, Space } from 'ant-design-vue'
import { useBinaryPreview } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import LoadState from './LoadState.vue'

const props = defineProps<{ url: string; name: string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const open = ref(true)
function close() {
  if (!open.value) return
  open.value = false
  clear()
  emit('close')
}
const { text, image, failure, canvas, page, pages, loading, load, clear } = useBinaryPreview(
  () => props.url,
  close,
)
const previous = useTemplateRef<{ focus: () => void }>('previous')
const next = useTemplateRef<{ focus: () => void }>('next')
async function turnPage(step: number) {
  page.value += step
  await nextTick()
  if (page.value === pages.value) previous.value?.focus()
  else if (page.value === 1) next.value?.focus()
}
defineExpose({ close })
</script>
<template>
  <Modal :open="open" :title="name" :footer="null" width="min(90vw, 960px)" @cancel="close">
    <LoadState
      :status="failure ? 'error' : loading ? 'loading' : 'ready'"
      :error="failure"
      @retry="load"
    >
      <Space v-if="pages > 1" class="mb-3">
        <Button ref="previous" :disabled="page <= 1" @click="turnPage(-1)">
          {{ t('page.common.prevPage') }}
        </Button>
        {{ page }} / {{ pages }}
        <Button ref="next" :disabled="page >= pages" @click="turnPage(1)">
          {{ t('page.common.nextPage') }}
        </Button>
      </Space>
      <div class="max-h-[70vh] overflow-auto">
        <canvas v-if="pages" ref="canvas" width="0" class="max-w-full" />
        <img v-else-if="image" :src="image" :alt="name" class="max-w-full" />
        <pre v-else dir="auto" class="whitespace-pre-wrap break-words">{{ text }}</pre>
      </div>
    </LoadState>
  </Modal>
</template>
