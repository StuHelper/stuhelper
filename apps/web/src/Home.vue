<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Separator } from 'reka-ui'
import { useCapabilities } from '@stuhelper/vue-core'
const { t, te } = useI18n()
const { data } = useCapabilities()
const capabilities = computed(() =>
  (data.value?.enabled ?? []).filter((cap) => te('capability.' + cap)),
)
</script>
<template>
  <section class="min-w-0 py-3 md:pe-10">
    <h1 class="text-4xl font-bold tracking-tight md:text-5xl">{{ t('common.capabilities') }}</h1>
    <p class="mt-4 font-mono text-sm text-indigo-600">API {{ data?.version }}</p>
    <Separator class="my-6 h-px bg-slate-200" />
    <ul class="grid gap-4">
      <li v-for="cap in capabilities" :key="cap" class="flex items-center gap-3 font-medium">
        <span class="size-2 rounded-full bg-teal-500" />{{ t('capability.' + cap) }}
      </li>
    </ul>
  </section>
</template>
