<script setup lang="ts">
import { hue } from '../../shared/hue'
import { useAuthenticatedImage } from './scheduleApi'
const props = defineProps<{ id: string; name: string; url?: string }>()
const { src, failed } = useAuthenticatedImage(() => props.url)
</script>

<template>
  <span class="face" :style="{ background: `color-mix(in srgb, ${hue(id)} 72%, black)` }">
    <img
      v-if="src && !failed"
      :src="src"
      loading="lazy"
      referrerpolicy="no-referrer"
      alt=""
      width="44"
      height="44"
      @error="failed = true"
    />
    <span v-else aria-hidden="true">{{ [...name][0] }}</span>
  </span>
</template>
<style scoped>
.face { display: grid; flex: none; place-items: center; width: 44px; height: 44px; overflow: hidden; border-radius: 50%; color: #fff; font-weight: 600; }
.face img { display: block; width: 100%; height: 100%; object-fit: cover; }
</style>
