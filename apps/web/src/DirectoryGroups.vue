<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DirectoryGroup from './DirectoryGroup.vue'
import type { CourseFilter, Schema } from './catalog'

const props = defineProps<{
  rows: Schema['CourseItem'][]
  info: Schema['Structure']
  filters: CourseFilter
  facets: Schema['Facet'][]
  total: number
}>()
const { t } = useI18n()
const expanded = ref(new Set<string>())
const groups = computed(() => {
  const departments = new Map(
    props.facets.map((d) => [d.id, { ...d, rows: [] as Schema['CourseItem'][] }]),
  )
  const unassigned = props.total - props.facets.reduce((sum, d) => sum + d.count, 0)
  if (unassigned > 0)
    departments.set('', { id: '', name: t('catalog.unassigned'), count: unassigned, rows: [] })
  for (const row of props.rows) departments.get(row.department_id ?? '')?.rows.push(row)
  return [...departments.values()]
})
function toggle(id: string) {
  if (expanded.value.has(id)) expanded.value.delete(id)
  else expanded.value.add(id)
}
</script>
<template>
  <div class="stack">
    <div class="row">
      <button class="btn btn-sm" @click="expanded = new Set(groups.map((group) => group.id))">
        {{ t('catalog.expandGroups') }}
      </button>
      <button class="btn btn-sm btn-ghost" @click="expanded.clear()">
        {{ t('catalog.collapseGroups') }}
      </button>
    </div>
    <div class="masonry">
      <DirectoryGroup
        v-for="group in groups"
        :key="group.id"
        :group="group"
        :info="info"
        :filters="filters"
        :expanded="expanded.has(group.id)"
        @toggle="toggle(group.id)"
      />
    </div>
  </div>
</template>
<style scoped>
.masonry {
  columns: 22rem 3;
  column-gap: 0.875rem;
}
</style>
