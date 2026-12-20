<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRuntime, errorKey } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import type { Schema } from '../academic/api'
const props = defineProps<{ file: Schema['ResourceFile']; url: string }>()
const { http, sessionEpoch } = useRuntime()
const { t } = useI18n()
const text = ref(''),
  image = ref(''),
  failure = ref('')
const canvas = ref<HTMLCanvasElement>()
const page = ref(1),
  pages = ref(0)
watch(
  () => [props.url, sessionEpoch.value],
  async (_, prev, cleanup) => {
    const abort = new AbortController()
    const clear = () => {
      abort.abort()
      if (image.value) URL.revokeObjectURL(image.value)
      image.value = ''
      text.value = ''
      pages.value = 0
      page.value = 1
      if (canvas.value) canvas.value.width = 0
    }
    const session = http.binarySignal
    session.addEventListener('abort', clear, { once: true })
    cleanup(() => {
      session.removeEventListener('abort', clear)
      clear()
    })
    failure.value = ''
    if (prev && prev[1] !== sessionEpoch.value) return
    if (
      props.file.size_bytes > 52428800 ||
      !/^(image\/(png|jpeg|webp|gif)|application\/pdf|text\/(plain|markdown))$/.test(
        props.file.mime_type,
      )
    ) {
      failure.value = 'resources.downloadOnly'
      return
    }
    try {
      const blob = await http.preview(props.url, abort.signal)
      abort.signal.throwIfAborted()
      if (blob.type.startsWith('image/')) image.value = URL.createObjectURL(blob)
      else if (blob.type === 'application/pdf') {
        const { renderPdf } = await import('@stuhelper/vue-core/pdf')
        abort.signal.throwIfAborted()
        const count = await renderPdf(
          blob,
          page,
          canvas,
          abort.signal,
          (e) => (failure.value = errorKey(e)),
        )
        abort.signal.throwIfAborted()
        pages.value = count
      } else {
        const content = await blob.text()
        abort.signal.throwIfAborted()
        text.value = content
      }
    } catch (e) {
      if (!abort.signal.aborted) failure.value = errorKey(e)
    }
  },
  { immediate: true, flush: 'sync' },
)
</script>
<template>
  <div class="preview">
    <p v-if="failure" role="status">{{ t(failure) }}</p>
    <pre v-else-if="text" dir="auto">{{ text }}</pre>
    <img v-else-if="image" :src="image" :alt="file.display_name" />
    <div v-if="pages" class="line">
      <button class="btn" :disabled="page === 1" @click="page--">{{ t('common.back') }}</button>
      {{ page }} / {{ pages }}
      <button class="btn" :disabled="page === pages" @click="page++">{{ t('common.next') }}</button>
    </div>
    <canvas v-show="pages && !failure" ref="canvas" width="0" />
  </div>
</template>
