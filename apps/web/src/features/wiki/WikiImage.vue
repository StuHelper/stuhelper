<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useBinaryPreview, useRuntime } from '@stuhelper/vue-core'

const props = defineProps<{ path?: string; alt: string }>()
const { t } = useI18n()
const { denialEpoch } = useRuntime()
const { image, loading, failure, load, clear } = useBinaryPreview(() => props.path)
// A same-account 403 purges queries without rotating the binary session.
watch(denialEpoch, clear, { flush: 'sync' })
const broken = ref(false)
watch(image, () => (broken.value = false))
</script>

<template>
  <img v-if="image && !broken" :src="image" :alt="alt" @error="broken = true" />
  <span v-else class="subtle" role="status">
    {{ [alt, loading ? t('common.loading') : t('wiki.imageFailed')].filter(Boolean).join(' · ') }}
    <button v-if="path && (broken || failure)" type="button" class="btn btn-sm" @click="load">
      {{ t('common.retry') }}
    </button>
  </span>
</template>

<style scoped>
img { display: block; height: auto; margin-block: .75rem; border-radius: var(--radius-sm); }
</style>
