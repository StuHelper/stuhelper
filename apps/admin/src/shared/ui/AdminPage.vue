<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import { useRoute } from 'vue-router'

const props = defineProps<{ description?: string; title: string }>()
const route = useRoute()
const { t } = useI18n()
const heading = computed(() =>
  typeof route.meta.title === 'string' ? t(route.meta.title) : props.title,
)
</script>

<template>
  <section class="flex min-w-0 flex-col gap-3 px-4 pb-6 pt-4">
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <h1 class="m-0 text-xl font-semibold leading-tight text-foreground">
          {{ heading }}
        </h1>
        <p v-if="description" class="mb-0 mt-1 text-sm text-muted-foreground">
          {{ description }}
        </p>
      </div>
      <div v-if="$slots.extra" class="flex flex-wrap items-center gap-2">
        <slot name="extra"></slot>
      </div>
    </header>
    <div class="min-w-0">
      <slot></slot>
    </div>
  </section>
</template>
