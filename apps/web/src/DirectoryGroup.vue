<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronDown } from 'lucide-vue-next'
import { useScopedPages } from '@stuhelper/vue-core'
import CourseRows from './CourseRows.vue'
import QueryNotice from './QueryNotice.vue'
import { hue, type CourseFilter, type Schema } from './catalog'

const props = defineProps<{
  group: Schema['Facet'] & { rows: Schema['CourseItem'][] }
  info: Schema['Structure']
  filters: CourseFilter
  expanded: boolean
}>()
defineEmits<{ toggle: [] }>()
const { t, n } = useI18n()
const preview = 3
const element = ref<HTMLElement>()
const visible = ref(false)
let observer: IntersectionObserver | undefined
onMounted(() => {
  observer = new IntersectionObserver(([entry]) => (visible.value = entry.isIntersecting), {
    rootMargin: '400px',
  })
  if (element.value) observer.observe(element.value)
})
onBeforeUnmount(() => observer?.disconnect())

// Use the directory page when possible. Departments beyond that page are
// discovered from facets and read independently as they approach the viewport.
const wanted = computed(() =>
  props.expanded ? props.group.count : Math.min(preview, props.group.count),
)
const remote = computed(() => props.group.rows.length < wanted.value)
const limit = computed(() => (props.expanded || !props.group.id ? 100 : preview))
const query = useScopedPages({
  name: 'department-courses',
  args: () => [props.info.slug, props.filters, props.group.id, limit.value],
  enabled: () => remote.value && visible.value,
  load: async (api, cursor) => {
    const query = {
      ...props.filters,
      department_id: props.group.id || undefined,
      limit: limit.value,
      cursor,
    }
    const params = { path: { school: props.info.slug }, query }
    return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
  },
})
const rows = computed(() => {
  if (!remote.value || !query.data.value) return props.group.rows.slice(0, wanted.value)
  const loaded = query.data.value.pages.flatMap((page) => page.items)
  // Null departments have no UUID for the department_id predicate.
  return (props.group.id ? loaded : loaded.filter((item) => !item.department_id)).slice(
    0,
    wanted.value,
  )
})
watchEffect(() => {
  if (
    visible.value &&
    remote.value &&
    rows.value.length < wanted.value &&
    query.hasNextPage.value &&
    !query.isFetching.value &&
    !query.error.value
  )
    void query.fetchNextPage()
})
</script>
<template>
  <section ref="element" class="card flush" :style="{ '--hue': hue(group.id) }">
    <header class="group-head">
      <h2>{{ group.name }}</h2>
      <span class="subtle">{{ t('catalog.totalCourses', { p0: n(group.count) }) }}</span>
    </header>
    <CourseRows :rows="rows" :info="info" compact />
    <QueryNotice
      v-if="remote"
      :busy="query.isFetching.value"
      :error="query.error.value"
      @retry="query.refetch()"
    />
    <button
      v-if="group.count > preview"
      class="more"
      :aria-expanded="expanded"
      @click="$emit('toggle')"
    >
      <ChevronDown :size="16" />{{
        expanded ? t('catalog.collapse') : t('catalog.expandAll', { p0: n(group.count) })
      }}
    </button>
  </section>
</template>
<style scoped>
section {
  break-inside: avoid;
  margin-block-end: 0.875rem;
}
.group-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.625rem 0.875rem;
  border: 2px solid var(--hue);
  border-block-end: 0.5px solid var(--separator);
  border-start-start-radius: var(--radius-lg);
  border-start-end-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--hue) 9%, var(--surface));
  overflow-wrap: anywhere;
}
h2 {
  font-size: 1rem;
}
.more {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
  width: 100%;
  min-height: 40px;
  border: 0;
  border-block-start: 0.5px solid var(--separator);
  background: transparent;
  color: var(--accent);
  font: inherit;
  font-size: 0.875rem;
  cursor: pointer;
}
.more:hover {
  background: var(--fill);
}
.more[aria-expanded='true'] svg {
  transform: rotate(180deg);
}
</style>
