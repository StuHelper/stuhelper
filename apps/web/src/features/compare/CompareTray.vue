<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Scale, X } from 'lucide-vue-next'
import { useRoute } from 'vue-router'
import { useCompareStore } from './state'

const { t } = useI18n()
const route = useRoute()
const compare = useCompareStore()
const showTray = computed(
  () =>
    compare.entries.value.length > 0 &&
    /^\/(?:campus|courses|teachers|search)(?:\/|$)/.test(route.path),
)
</script>

<template>
  <aside
    v-if="showTray"
    class="compare-tray card"
    :aria-label="t('compare.title')"
  >
    <div class="row tray-items">
      <Scale :size="16" aria-hidden="true" />
      <span v-for="entry in compare.entries.value" :key="entry.id" class="tag">
        <bdi>{{ entry.name }}</bdi>
        <button
          type="button"
          class="tray-x"
          :aria-label="t('common.remove')"
          @click="compare.remove(entry.kind, entry.short_code)"
        >
          <X :size="12" />
        </button>
      </span>
    </div>
    <RouterLink class="btn btn-primary btn-sm" to="/compare">
      {{ t('compare.open') }} ({{ compare.entries.value.length }}/{{ compare.max }})
    </RouterLink>
  </aside>
</template>

<style scoped>
.compare-tray {
  position: fixed;
  inset-block-end: calc(var(--tab-height, 0px) + 1rem);
  inset-inline-end: 1rem;
  z-index: 40;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem 0.75rem;
  max-inline-size: min(92vw, 36rem);
  padding: 0.625rem 0.875rem;
  box-shadow: var(--shadow-lift);
}
.tray-items { flex-wrap: wrap; gap: 0.375rem; }
.tray-x { border: 0; background: none; color: inherit; padding: 0; margin-inline-start: 0.25rem; cursor: pointer; display: inline-flex; }
</style>
