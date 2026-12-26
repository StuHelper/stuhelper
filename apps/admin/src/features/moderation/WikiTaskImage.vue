<script setup lang="ts">
import { watch } from 'vue'
import { useBinaryPreview, useRuntime, useErrorText } from '@stuhelper/vue-core'
const props = defineProps<{ task: string; school: string; url: string; name: string }>()
const { denialEpoch, sessionEpoch } = useRuntime()
const errorText = useErrorText()
const { image, clear, failure } = useBinaryPreview(() => {
  const prefix = '/api/v1/admin/schools/' + props.school + '/wiki/tasks/' + props.task + '/images/'
  if (props.url.startsWith(prefix) && /^[a-f0-9-]{36}$/.test(props.url.slice(prefix.length))) return props.url
})
watch([denialEpoch, sessionEpoch], clear, { flush: 'sync' })
</script>
<template>
  <img
    v-if="image"
    data-testid="wiki-task-image"
    class="max-h-80 max-w-full object-contain"
    :src="image"
    :alt="name"
  />
  <span v-if="failure" role="alert">{{ errorText(failure) }}</span>
</template>
