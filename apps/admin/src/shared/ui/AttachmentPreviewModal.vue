<script setup lang="ts">
import { onBeforeUnmount, onMounted, onUnmounted, ref, watch } from 'vue'
import { Button, Modal, Space } from 'ant-design-vue'
import { errorCode, useRuntime } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import LoadState from './LoadState.vue'

const props = defineProps<{ url: string; name: string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { http, sessionEpoch } = useRuntime()
const session = http.binarySignal
const open = ref(false)
const text = ref(''),
  image = ref(''),
  failure = ref('')
const canvas = ref<HTMLCanvasElement>()
const page = ref(1),
  pages = ref(0),
  loading = ref(true)
let controller: AbortController | undefined
function clear() {
  controller?.abort()
  if (image.value) URL.revokeObjectURL(image.value)
  image.value = text.value = failure.value = ''
  if (canvas.value) canvas.value.width = 0
  pages.value = 0
  page.value = 1
}
function close() {
  open.value = false
  clear()
  emit('close')
}
async function load() {
  clear()
  loading.value = true
  controller = new AbortController()
  const { signal } = controller
  try {
    const blob = await http.preview(props.url, signal)
    signal.throwIfAborted()
    if (blob.type === 'application/pdf') {
      const { renderPdf } = await import('@stuhelper/vue-core/pdf')
      signal.throwIfAborted()
      const count = await renderPdf(
        blob,
        page,
        canvas,
        signal,
        (e) => (failure.value = errorCode(e)),
      )
      signal.throwIfAborted()
      pages.value = count
    } else if (blob.type.startsWith('image/')) image.value = URL.createObjectURL(blob)
    else {
      const content = await blob.text()
      signal.throwIfAborted()
      text.value = content
    }
  } catch (error) {
    if (!signal.aborted) failure.value = errorCode(error)
  } finally {
    if (!signal.aborted) loading.value = false
  }
}
watch(sessionEpoch, close, { flush: 'sync' })
session.addEventListener('abort', close, { once: true })
onMounted(() => {
  if (session.aborted) return close()
  open.value = true
  void load()
})
onBeforeUnmount(clear)
onUnmounted(() => session.removeEventListener('abort', close))
</script>
<template>
  <Modal :open="open" :title="name" :footer="null" width="min(90vw, 960px)" @cancel="close">
    <LoadState
      :status="failure ? 'error' : loading ? 'loading' : 'ready'"
      :error="failure"
      @retry="load"
    >
      <Space v-if="pages > 1" class="mb-3">
        <Button :disabled="page <= 1" @click="page--">{{ t('page.common.prevPage') }}</Button>
        {{ page }} / {{ pages }}
        <Button :disabled="page >= pages" @click="page++">{{ t('page.common.nextPage') }}</Button>
      </Space>
      <div class="max-h-[70vh] overflow-auto">
        <canvas v-if="pages" ref="canvas" width="0" class="max-w-full" />
        <img v-else-if="image" :src="image" :alt="name" class="max-w-full" />
        <pre v-else dir="auto" class="whitespace-pre-wrap break-words">{{ text }}</pre>
      </div>
    </LoadState>
  </Modal>
</template>
