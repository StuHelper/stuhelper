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
    let destroy: (() => void) | undefined
    const clear = () => {
      abort.abort()
      if (image.value) URL.revokeObjectURL(image.value)
      image.value = ''
      text.value = ''
      pages.value = 0
      page.value = 1
      if (canvas.value) canvas.value.width = 0
      destroy?.()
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
        const [pdf, worker] = await Promise.all([
          import('pdfjs-dist'),
          import('pdfjs-dist/build/pdf.worker.min.mjs?url'),
        ])
        pdf.GlobalWorkerOptions.workerSrc = worker.default
        const options = {
          data: await blob.arrayBuffer(),
          isEvalSupported: false,
          disableAutoFetch: true,
          useWorkerFetch: false,
          enableXfa: false,
        }
        abort.signal.throwIfAborted()
        const loading = pdf.getDocument(options)
        destroy = () => {
          void loading.destroy()
        }
        const doc = await loading.promise
        abort.signal.throwIfAborted()
        pages.value = doc.numPages
        const stop = watch(
          page,
          async (n, _, onCleanup) => {
            let cancelled = false
            onCleanup(() => {
              cancelled = true
            })
            try {
              const sheet = await doc.getPage(n)
              if (cancelled || abort.signal.aborted || !canvas.value) return
              const size = sheet.getViewport({ scale: 1 })
              const viewport = sheet.getViewport({
                scale: Math.min(2, 1600 / size.width, 2400 / size.height),
              })
              const target = canvas.value
              target.width = viewport.width
              target.height = viewport.height
              const job = sheet.render({ canvas: target, viewport })
              onCleanup(() => job.cancel())
              await job.promise
            } catch (e) {
              if (!cancelled && !abort.signal.aborted) failure.value = errorKey(e)
            }
          },
          { immediate: true },
        )
        destroy = () => {
          stop()
          void loading.destroy()
        }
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
    <canvas v-show="pages" ref="canvas" />
  </div>
</template>
