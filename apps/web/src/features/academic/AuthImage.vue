<script setup lang="ts">
import { useAuthenticatedImage } from './scheduleApi'

const props = withDefaults(
  defineProps<{
    url?: string
    alt?: string
    width?: number
    height?: number
  }>(),
  { url: undefined, alt: '', width: undefined, height: undefined },
)
const { src, failed } = useAuthenticatedImage(() => props.url)
</script>

<template>
  <img
    v-if="src && !failed"
    :src="src"
    :alt="alt"
    :width="width"
    :height="height"
    loading="lazy"
    referrerpolicy="no-referrer"
    @error="failed = true"
  />
</template>
