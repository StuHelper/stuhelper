<script setup lang="ts">
import { TabsRoot, TabsList, TabsTrigger, TabsContent } from 'reka-ui'
import { useI18n } from 'vue-i18n'
import { direction } from '@stuhelper/i18n'
defineProps<{ tabs: { value: string; label: string }[]; label: string; modelValue: string }>()
defineEmits<{ 'update:modelValue': [value: string] }>()
const { locale } = useI18n()
</script>
<template>
  <TabsRoot
    :dir="direction(locale)"
    :model-value="modelValue"
    class="stack"
    @update:model-value="$emit('update:modelValue', String($event))"
  >
    <TabsList class="tab-list" :aria-label="label">
      <TabsTrigger v-for="tab in tabs" :key="tab.value" :value="tab.value">{{
        tab.label
      }}</TabsTrigger>
    </TabsList>
    <slot name="filters" />
    <TabsContent :value="modelValue" class="stack"><slot /></TabsContent>
  </TabsRoot>
</template>
<style scoped>
.tab-list {
  display: flex;
  gap: 1.25rem;
  overflow: auto;
  scrollbar-width: none;
  box-shadow: inset 0 -1px var(--separator);
}
.tab-list button {
  flex: none;
  background: none;
  border: 0;
  padding: 0.625rem 0.125rem;
  color: var(--label-2);
  font: inherit;
  font-weight: 550;
  cursor: pointer;
  outline-offset: -3px;
}
.tab-list [data-state='active'] {
  color: var(--accent);
  box-shadow: inset 0 -2px var(--accent);
}
</style>
