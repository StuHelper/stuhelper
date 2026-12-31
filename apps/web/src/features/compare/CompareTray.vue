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
      <span v-for="entry in compare.entries.value" :key="entry.id" class="tag" :title="entry.name">
        <bdi>{{ entry.name }}</bdi>
        <button
          type="button"
          class="tray-x"
          :aria-label="`${t('common.remove')} · ${entry.name}`"
          @click="compare.remove(entry.kind, entry.short_code)"
        >
          <X :size="12" />
        </button>
      </span>
    </div>
    <RouterLink
      class="btn btn-primary btn-sm"
      :to="{
        path: '/compare',
        query: {
          school: compare.entries.value[0]?.school,
          kind: compare.entries.value[0]?.kind,
        },
      }"
    >
      {{ t('compare.open') }} ({{ compare.entries.value.length }}/{{ compare.max }})
    </RouterLink>
  </aside>
</template>

<style scoped>
.compare-tray {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: .5rem;
  margin-block-end: 1rem;
  padding: .5rem .75rem;
  min-inline-size: 0;
}
.tray-items { flex: 1 1 10rem; min-inline-size: 0; flex-wrap: nowrap; overflow-x: auto; gap: .375rem; }
.tray-items > * { flex: none; }
.tray-items .tag { max-inline-size: min(100%, 13rem); }
.tray-items bdi { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tray-x { border: 0; background: none; color: inherit; padding: 0; cursor: pointer; display: inline-grid; place-items: center; flex: none; inline-size: 36px; block-size: 36px; }
</style>
