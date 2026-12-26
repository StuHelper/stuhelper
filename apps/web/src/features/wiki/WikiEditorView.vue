<script setup lang="ts">
import { useRoute } from 'vue-router'
import { useRuntime } from '@stuhelper/vue-core'
import WikiEditor from './WikiEditor.vue'
const route = useRoute()
const { sessionEpoch, principal } = useRuntime()
</script>
<template>
  <WikiEditor
    v-if="principal"
    :key="sessionEpoch + ':' + route.path"
    :school="String(route.params.school)"
    :code="String(route.params.code || '')"
  />
</template>
