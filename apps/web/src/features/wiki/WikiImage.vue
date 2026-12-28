<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useBinaryPreview, useRuntime } from '@stuhelper/vue-core'

const props = defineProps<{ path?: string; alt: string; width?: number; height?: number }>()
const { t } = useI18n()
const { denialEpoch, sessionEpoch } = useRuntime()
const placeholder = ref<HTMLElement>()
const visible = ref(typeof IntersectionObserver === 'undefined')
const denied = ref(false)
const { image, loading, failure, load, clear } = useBinaryPreview(() => visible.value && !denied.value ? props.path : undefined)
let observer: IntersectionObserver | undefined
function stop() {
  observer?.disconnect()
  observer = undefined
}
function observe() {
  if (visible.value || denied.value || !props.path || !placeholder.value) return
  const current = new IntersectionObserver(entries => {
    if (observer !== current || !entries.some(entry => entry.isIntersecting)) return
    stop()
    visible.value = true
  }, { rootMargin: '300px' })
  observer = current
  observer.observe(placeholder.value)
}
onMounted(observe)
onBeforeUnmount(stop)
watch(() => props.path, () => {
  stop()
  denied.value = false
  observe()
}, { flush: 'sync' })
watch([denialEpoch, sessionEpoch], () => {
  denied.value = true
  stop()
  clear()
}, { flush: 'sync' })
const broken = ref(false)
watch(image, () => (broken.value = false))
</script>

<template>
  <img v-if="image && !broken" :src="image" :alt="alt" :width="width || undefined" :height="height || undefined" @error="broken = true" />
  <span v-else ref="placeholder" class="subtle" role="status"
    :style="width && height && !denied && !broken && !failure ? { width: width + 'px', aspectRatio: width + ' / ' + height, overflow: 'hidden' } : undefined">
    {{ [alt, !denied && ((path && !visible) || loading) ? t('common.loading') : t('wiki.imageFailed')].filter(Boolean).join(' · ') }}
    <button v-if="path && (broken || failure)" type="button" class="btn btn-sm" @click="load">
      {{ t('common.retry') }}
    </button>
  </span>
</template>

<style scoped>
img, span { display: block; max-width: 100%; margin-block: .75rem; border-radius: var(--radius-sm); }
img { height: auto; }
</style>
