<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorKey, useRuntime } from '@stuhelper/vue-core'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
const props = withDefaults(
  defineProps<{ code: string; asset: string; lazy?: boolean; overflow?: number }>(),
  { lazy: true, overflow: 0 },
)
const { t } = useI18n()
const { http, sessionEpoch } = useRuntime()
const element = ref<HTMLElement>(),
  src = ref(''),
  failure = ref(''),
  open = ref(false)
watch(
  [element, () => props.code, () => props.asset, () => props.lazy, sessionEpoch],
  ([node, code, id, lazy, epoch], previous, cleanup) => {
    if (!node || (previous && previous[4] !== epoch)) return
    const abort = new AbortController()
    const session = http.binarySignal
    let observer: IntersectionObserver | undefined
    function clear() {
      observer?.disconnect()
      abort.abort()
      if (src.value) URL.revokeObjectURL(src.value)
      src.value = ''
      failure.value = ''
      open.value = false
    }
    session.addEventListener('abort', clear, { once: true })
    cleanup(() => {
      session.removeEventListener('abort', clear)
      clear()
    })
    async function load() {
      observer?.disconnect()
      try {
        const blob = await http.preview(
          '/api/v1/community/posts/' + code + '/images/' + id,
          abort.signal,
        )
        if (abort.signal.aborted || epoch !== sessionEpoch.value) return
        if (blob.type.startsWith('image/')) src.value = URL.createObjectURL(blob)
        else failure.value = 'error.unsupported_media_type'
      } catch (e) {
        if (!abort.signal.aborted) failure.value = errorKey(e)
      }
    }
    if (lazy && typeof IntersectionObserver !== 'undefined') {
      observer = new IntersectionObserver((entries) => {
        if (entries.some((e) => e.isIntersecting)) void load()
      })
      observer.observe(node)
    } else void load()
  },
  { flush: 'sync' },
)
</script>
<template>
  <button
    ref="element"
    type="button"
    class="community-thumb"
    :aria-label="t('community.image')"
    :disabled="!src"
    @click="open = true"
  >
    <img v-if="src" :src="src" :alt="t('community.image')" /><small v-else-if="failure">{{
      t(failure)
    }}</small>
    <span v-if="overflow">+{{ overflow }}</span>
  </button>
  <SheetDialog v-if="src && open" open wide :title="t('community.image')" @close="open = false"
    ><img class="lightbox" :src="src" :alt="t('community.image')"
  /></SheetDialog>
</template>
<style scoped>
.community-thumb {
  position: relative;
  display: grid;
  place-items: center;
  overflow: hidden;
  aspect-ratio: 1;
  inline-size: 100%;
  padding: 0;
  border: 0;
  border-radius: var(--radius);
  background: var(--fill);
  cursor: zoom-in;
}
.community-thumb img {
  inline-size: 100%;
  block-size: 100%;
  object-fit: cover;
  position: absolute;
}
.community-thumb span {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  color: white;
  background: #0007;
  font-weight: 650;
}
.lightbox {
  inline-size: 100%;
  max-block-size: 75dvh;
  object-fit: contain;
}
</style>
