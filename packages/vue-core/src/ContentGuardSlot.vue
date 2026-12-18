<script setup lang="ts">
import { useRuntime } from './index'
const { extensions } = useRuntime()
</script>
<template>
  <slot /><template v-for="e in extensions" :key="e.id"
    ><component :is="e.contentOverlay" v-if="e.contentOverlay"
  /></template>
</template>
