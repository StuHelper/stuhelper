<script setup lang="ts">
import { ref, watch } from 'vue'
const props = defineProps<{ name: string; src?: string }>()
const failed = ref(false)
watch(
  () => props.src,
  () => {
    failed.value = false
  },
)
</script>
<template>
  <img
    v-if="src && !failed"
    :key="src"
    class="avatar"
    :src="src"
    referrerpolicy="no-referrer"
    alt=""
    @error="failed = true"
  />
  <span v-else class="avatar" aria-hidden="true">{{ [...name.trim()][0] ?? '?' }}</span>
</template>
