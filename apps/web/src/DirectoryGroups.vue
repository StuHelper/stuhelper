<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronsDownUp, ChevronsUpDown } from 'lucide-vue-next'
import DirectoryGroup from './DirectoryGroup.vue'
import type { CourseFilter, Schema } from './catalog'

const props = defineProps<{
  rows: Schema['CourseItem'][]
  info: Schema['Structure']
  filters: CourseFilter
  facets: Schema['Facet'][]
}>()
const emit = defineEmits<{ quick: [course: Schema['CourseItem']] }>()
const { t } = useI18n()
const expanded = ref(new Set<string>())
const groups = computed(() => {
  const departments = new Map(
    props.facets
      .filter((d) => d.count > 0)
      .map((d) => [d.id, { ...d, rows: [] as Schema['CourseItem'][] }]),
  )
  for (const row of props.rows) {
    if (row.department_id) departments.get(row.department_id)?.rows.push(row)
  }
  return [...departments.values()]
})
const masonry = ref<HTMLElement>()
const columnCount = ref(1)
const columnWidth = 26 * 16
let sizes: ResizeObserver | undefined
watch(masonry, (el) => {
  sizes?.disconnect()
  if (!el || typeof ResizeObserver === 'undefined') return
  const measure = () => {
    columnCount.value = Math.max(1, Math.floor((el.clientWidth + 14) / (columnWidth + 14)))
  }
  measure()
  sizes = new ResizeObserver(measure)
  sizes.observe(el)
})
onBeforeUnmount(() => sizes?.disconnect())
const columns = computed(() => {
  const preview = 5
  const out = Array.from({ length: columnCount.value }, () => ({
    height: 0,
    items: [] as typeof groups.value,
  }))
  for (const group of groups.value) {
    const count = Math.min(group.count, preview)
    const height = 3 + count * 3.5 + (group.count > preview ? 2.5 : 0)
    const target = out.reduce((low, column) => (column.height < low.height ? column : low))
    target.items.push(group)
    target.height += height
  }
  return out.map((column) => column.items)
})
function toggle(id: string) {
  const next = new Set(expanded.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expanded.value = next
}
</script>
<template>
  <div class="stack">
    <div v-if="groups.length" class="bulk">
      <button
        class="btn btn-sm"
        type="button"
        @click="expanded = new Set(groups.map((group) => group.id))"
      >
        <ChevronsUpDown aria-hidden="true" />{{ t('catalog.expandGroups') }}
      </button>
      <button class="btn btn-sm" type="button" @click="expanded = new Set()">
        <ChevronsDownUp aria-hidden="true" />{{ t('catalog.collapseGroups') }}
      </button>
    </div>
    <div ref="masonry" class="masonry d-list-in">
      <div v-for="(column, index) in columns" :key="index" class="masonry-column">
        <DirectoryGroup
          v-for="group in column"
          :key="group.id"
          :group="group"
          :info="info"
          :filters="filters"
          :expanded="expanded.has(group.id)"
          @toggle="toggle(group.id)"
          @quick="emit('quick', $event)"
        />
      </div>
    </div>
  </div>
</template>
<style scoped>
.bulk {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 0.375rem;
}
.masonry {
  display: flex;
  gap: 0.875rem;
  align-items: flex-start;
}
.masonry-column {
  display: grid;
  flex: 1 1 0;
  min-width: 0;
  gap: 0.875rem;
}
</style>
