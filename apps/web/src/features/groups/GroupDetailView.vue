<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import GroupDetailPage from './GroupDetailPage.vue'

const route = useRoute()
const code = computed(() => String(route.params.code ?? ''))
</script>

<template>
  <GroupDetailPage :key="code" :code="code" />
</template>
