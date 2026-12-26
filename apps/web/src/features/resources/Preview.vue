<script setup lang="ts">
import { computed } from 'vue'
import { PREVIEW_MAX_BYTES, isPreviewableMime } from '@stuhelper/client-core'
import { useBinaryPreview, useErrorText } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import type { Schema } from '../../shared/school'
const props = defineProps<{ file: Schema['ResourceFile']; url: string }>()
const emit = defineEmits<{ forbidden: [] }>()
const { t } = useI18n()
const errorText = useErrorText()
const supported = computed(
  () => props.file.size_bytes <= PREVIEW_MAX_BYTES && isPreviewableMime(props.file.mime_type),
)
const { text, image, failure, page, pages, canvas } = useBinaryPreview(
  () => (supported.value ? props.url : undefined),
  undefined,
  () => emit('forbidden'),
)
</script>
<template>
  <div class="preview" data-protected-content>
    <p v-if="!supported" role="status">{{ t('resources.downloadOnly') }}</p>
    <p v-else-if="failure" role="status">{{ errorText(failure) }}</p>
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
