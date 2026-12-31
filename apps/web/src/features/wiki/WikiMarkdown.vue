<script setup lang="ts">
import { defineAsyncComponent, h, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Bold, Italic, Code, SquareCode, Heading, Table, Link, ImagePlus } from 'lucide-vue-next'
import { useDebouncedValue, useErrorText, useRuntime } from '@stuhelper/vue-core'
import { useUploadSession } from '../../shared/composables/upload'
import type { Schema } from '../../shared/school'
import WikiAstRenderer from './WikiAstRenderer.vue'

const props = defineProps<{
  school: string
  code: string
  base?: string
  draft?: Schema['WikiDraft']
  busy: boolean
}>()
const model = defineModel<string>({ required: true })
const uploading = defineModel<boolean>('uploading', { required: true })
const { t } = useI18n()
const errorText = useErrorText()
const { http, sessionEpoch, denialEpoch } = useRuntime()
const uploader = useUploadSession()
const failed = ref(false)
const WikiCodeMirror = defineAsyncComponent({
  loader: () => import('./WikiCodeMirror.vue'),
  delay: 150,
  loadingComponent: () => h('div', { role: 'status', class: 'subtle' }, t('common.loading')),
  errorComponent: () => null,
  onError(_, _retry, fail) {
    failed.value = true
    fail()
  },
})
const mirror = ref<{ insert: (before: string, after: string, fallback?: string) => void }>()
const plain = ref<HTMLTextAreaElement>()
const media = window.matchMedia('(min-width: 760px)')
const desktop = ref(media.matches)
function resize() {
  desktop.value = media.matches
}
media.addEventListener('change', resize)
const file = ref<HTMLInputElement>()
const uploads = ref(new Map<string, string>())
const uploadError = ref('')
const percent = ref(0)
const preview = shallowRef<Schema['WikiPreview']>()
const failure = ref('')
const text = useDebouncedValue(() => model.value, 450)
const tools = [
  { key: 'heading', icon: Heading, start: '## ' },
  { key: 'bold', icon: Bold, start: '**', end: '**' },
  { key: 'italic', icon: Italic, start: '*', end: '*' },
  { key: 'inline', icon: Code, start: '`', end: '`' },
  { key: 'block', icon: SquareCode, start: '\n```\n', end: '\n```\n' },
  { key: 'table', icon: Table, start: '\n| A | B |\n| --- | --- |\n|   |   |\n' },
  { key: 'link', icon: Link, start: '[', end: '](https://example.com)' },
]
function insert(start: string, end = '', fallback = '') {
  if (mirror.value) return mirror.value.insert(start, end, fallback)
  const el = plain.value
  if (!el) return
  const { selectionStart: from, selectionEnd: to } = el
  if (start.startsWith('#') && from && el.value[from - 1] !== '\n') start = '\n' + start
  const selected = el.value.slice(from, to) || fallback
  el.setRangeText(start + selected + end, from, to)
  el.setSelectionRange(from + start.length, from + start.length + selected.length)
  model.value = el.value
  el.focus()
}
async function addImage() {
  const input = file.value!
  const image = input.files?.[0]
  input.value = ''
  if (!image || props.busy || uploading.value) return
  if (!['image/jpeg', 'image/png'].includes(image.type) || !image.size || image.size > 20 * 1024 * 1024) {
    uploadError.value = t('wiki.imageLimit')
    return
  }
  uploadError.value = ''
  percent.value = 0
  uploading.value = true
  const signal = uploader.start()
  try {
    const asset = await uploader.upload(
      props.school,
      image,
      { purpose: 'wiki_image', filename: image.name, declared_size: image.size },
      (bytes) => { percent.value = Math.min(100, Math.round(100 * bytes / image.size)) },
    )
    signal.throwIfAborted()
    // Staging has no read endpoint. The local file is used only until a draft binds it.
    const prev = uploads.value.get(asset.asset_id!)
    if (prev) URL.revokeObjectURL(prev)
    uploads.value.set(asset.asset_id!, URL.createObjectURL(image))
    const alt = image.name.replace(/[\\[\]\r\n]/g, '')
    insert('![' + alt + '](wiki-asset://' + asset.asset_id + ')')
  } catch (err) {
    if (!signal.aborted) uploadError.value = errorText(err)
  } finally {
    uploading.value = false
  }
}
function revoke() {
  for (const url of uploads.value.values()) URL.revokeObjectURL(url)
  uploads.value.clear()
}
// A saved draft now owns the submitted images. Discard even files removed before saving.
watch(() => props.draft, revoke)
let controller: AbortController | undefined
watch(
  [text, () => props.code],
  async ([markdown, short_code], _, cleanup) => {
    failure.value = ''
    if (!markdown.trim()) {
      preview.value = undefined
      return
    }
    controller = new AbortController()
    const current = controller
    cleanup(() => current.abort())
    try {
      const result = await http.api().POST('/api/v1/schools/{school}/wiki/preview', {
        params: { path: { school: props.school } },
        body: { markdown, short_code: short_code || undefined },
        signal: current.signal,
      })
      if (!current.signal.aborted) preview.value = result.data
    } catch (err) {
      if (!current.signal.aborted) failure.value = errorText(err)
    }
  },
  { immediate: true },
)
function clear() {
  controller?.abort()
  uploader.cancel()
  preview.value = undefined
  revoke()
}
watch([denialEpoch, sessionEpoch], clear, { flush: 'sync' })
onBeforeUnmount(() => {
  media.removeEventListener('change', resize)
  clear()
})
</script>

<template>
  <div class="markdown">
    <div class="stack-sm source-pane">
      <div class="row toolbar">
        <button
          v-for="tool in tools"
          :key="tool.key"
          class="btn btn-sm"
          type="button"
          :disabled="!mirror && !plain"
          :title="t('wiki.' + tool.key)"
          :aria-label="t('wiki.' + tool.key)"
          @click="insert(tool.start, tool.end, tool.key === 'link' ? t('wiki.linkPlaceholder') : '')"
        >
          <component :is="tool.icon" />
        </button>
        <button
          class="btn btn-sm"
          type="button"
          :aria-label="t('wiki.image')"
          :title="t('wiki.imageLimit')"
          :disabled="busy || uploading || (!mirror && !plain)"
          @click="file?.click()"
        >
          <ImagePlus />
        </button>
        <input ref="file" hidden type="file" accept="image/png,image/jpeg" @change="addImage" />
      </div>
      <p v-if="uploadError" role="alert">{{ uploadError }}</p>
      <p v-if="uploading" role="status">{{ t('wiki.image') }} · <bdi>{{ percent }}%</bdi></p>
      <div v-if="desktop && !failed" style="min-height: 22rem">
        <WikiCodeMirror ref="mirror" v-model="model" :school="school" />
      </div>
      <template v-else>
        <textarea ref="plain" v-model="model" class="input" aria-label="Markdown" rows="16" />
        <button v-if="desktop" type="button" class="btn" :disabled="uploading" @click="failed = false">
          {{ t('common.retry') }} <bdi dir="ltr">CodeMirror</bdi>
        </button>
      </template>
      <small v-if="desktop && !failed" class="subtle">{{ t('wiki.complete').replace('[[', '\u2066[[\u2069') }}</small>
    </div>
    <section class="card stack-sm" data-testid="wiki-preview">
      <h2>{{ t('wiki.preview') }}</h2>
      <p v-if="failure" role="alert">{{ failure }}</p>
      <WikiAstRenderer
        v-if="preview"
        :page="{ ...preview, school, short_code: code, revision: { id: base || '' } }"
        :draft="draft?.id"
        :uploads="uploads"
      />
    </section>
  </div>
</template>

<style scoped>
.markdown {
  display: grid;
  gap: 1rem;
  align-items: start;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.toolbar {
  flex-wrap: wrap;
}
.markdown > * {
  min-inline-size: 0;
}
.markdown section {
  max-height: 72vh;
  overflow: auto;
}
textarea {
  min-height: 18rem;
  font-family: monospace;
}
@media (max-width: 960px) {
  .markdown {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
