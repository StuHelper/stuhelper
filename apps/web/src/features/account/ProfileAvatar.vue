<script setup lang="ts">
import { ref, watch } from 'vue'
const props = defineProps<{ nickname: string; src?: string }>()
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
    referrerpolicy="no-referrer"
    class="avatar"
    :src="src"
    alt=""
    @error="failed = true"
  />
  <span v-else class="avatar" aria-hidden="true">{{ [...nickname][0] ?? '?' }}</span>
</template>
