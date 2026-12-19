<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { X } from 'lucide-vue-next'
const { t: tr } = useI18n()
// List active filters. Hide the clear-all button for a single filter.
defineProps<{ items: { key: string; label: string; clear: () => void }[]; total?: string }>()
defineEmits<{ clearAll: [] }>()
</script>
<template>
  <div
    v-if="items.length"
    class="d-active"
    role="group"
    :aria-label="tr('browse.activeFilters')"
  >
    <span
      v-if="total"
      class="subtle"
    >{{ total }}</span>
    <button
      v-for="item in items"
      :key="item.key"
      class="d-active-item"
      type="button"
      :aria-label="tr('browse.removeFilter', { p0: item.label })"
      @click="item.clear()"
    >
      {{ item.label }}<X aria-hidden="true" />
    </button>
    <button
      v-if="items.length > 1"
      class="d-active-all"
      type="button"
      @click="$emit('clearAll')"
    >
      {{ tr('browse.clearAll') }}
    </button>
  </div>
</template>
