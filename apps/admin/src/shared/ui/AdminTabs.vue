<script setup lang="ts">
import { computed } from 'vue'
import { hasPermission, useRuntime } from '@stuhelper/vue-core'
import type { RouteMeta } from '@stuhelper/client-core'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const { router, principal } = useRuntime()
const route = computed(() => router.currentRoute.value)
const tabs = computed(() => ((route.value.meta as RouteMeta).tabs ?? []).filter(
  tab => !tab.permission || hasPermission(principal.value, tab.permission, tab.globalScope),
))
const selected = computed(() => tabs.value.find(tab => tab.id === route.value.query.tab)?.id ?? 'default')
function show(id: string) {
  void router.push({ query: { ...route.value.query, tab: id === 'default' ? undefined : id } })
}
</script>
<template>
  <nav v-if="tabs.length > 1" class="mb-4 flex flex-wrap gap-2" :aria-label="t(String(route.meta.title))">
    <button v-for="tab in tabs" :key="tab.id" type="button"
      class="rounded-lg border px-3 py-1.5 text-sm font-medium"
      :class="selected === tab.id ? 'bg-primary text-primary-foreground' : 'bg-background'"
      :aria-pressed="selected === tab.id" @click="show(tab.id)">{{ t(tab.title) }}</button>
  </nav>
  <slot :name="selected" />
</template>
