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
defineEmits<{ toggle: []; quick: [course: Schema['CourseItem']] }>()
const { t, n } = useI18n()
const preview = 5
const element = ref<HTMLElement>()
const visible = ref(false)
let observer: IntersectionObserver | undefined
onMounted(() => {
  observer = new IntersectionObserver(
    (entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return
      visible.value = true
      observer?.disconnect()
    },
    { rootMargin: '400px' },
  )
  if (element.value) observer.observe(element.value)
})
onBeforeUnmount(() => observer?.disconnect())

// Use the directory page when possible. Departments beyond that page are
// discovered from facets and read independently once they approach the viewport.
const wanted = computed(() =>
  props.expanded ? props.group.count : Math.min(preview, props.group.count),
)
const remote = computed(() => props.group.rows.length < wanted.value)
const query = useScopedPages({
  name: 'department-courses',
  args: () => [props.info.slug, props.filters, props.group.id],
  enabled: () => remote.value && visible.value,
  load: async (api, cursor) => {
    const params = {
      path: { school: props.info.slug },
      query: { ...props.filters, department_id: props.group.id, limit: 100, cursor },
    }
    return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
  },
})
const rows = computed(() => {
  if (!remote.value || !query.data.value) return props.group.rows.slice(0, wanted.value)
  return query.data.value.pages.flatMap((page) => page.items).slice(0, wanted.value)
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
      <h2 class="card-title truncate">{{ group.name }}</h2>
      <span class="subtle group-summary">{{ t('catalog.totalCourses', { p0: n(group.count) }) }}</span>
    </header>
    <CourseRows :rows="rows" :info="info" compact @quick="$emit('quick', $event)" />
    <QueryNotice
      v-if="remote"
      :busy="query.isFetching.value"
      :error="query.error.value"
      @retry="query.isFetchNextPageError.value ? query.fetchNextPage() : query.refetch()"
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
  min-width: 0;
}
.group-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.75rem;
  min-width: 0;
  padding: 0.625rem 0.875rem;
  border: 2px solid var(--hue);
  border-block-end: 0.5px solid var(--separator);
  border-start-start-radius: var(--radius-lg);
  border-start-end-radius: var(--radius-lg);
  background: color-mix(in srgb, var(--hue) 9%, var(--surface));
}
.group-head .card-title {
  min-width: 0;
}
.group-summary {
  flex: none;
  font-size: 0.8125rem;
  white-space: nowrap;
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
.more svg {
  width: 1rem;
  height: 1rem;
  transition: transform 0.2s;
}
.more[aria-expanded='true'] svg {
  transform: rotate(180deg);
}
</style>
