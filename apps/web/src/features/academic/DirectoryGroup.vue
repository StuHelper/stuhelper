<script setup lang="ts">
import { ChevronDown } from 'lucide-vue-next'
import { computed, onActivated, onBeforeUnmount, onDeactivated, ref, watch, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { useFormat, errorCode } from '@stuhelper/vue-core'
import { useDepartment, type CourseFilter, type Schema } from './api'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'

// One department in the grouped course directory. The section reads its own first rows when
// it comes near the screen, and "show all" reads every page of that department. Each section
// loads on its own, so no shared "load more" mixes departments.
const props = defineProps<{
  name: string
  /** Colour of the department, shared with its other appearances. */
  hue?: string
  count: number
  summary: string
  preview: number
  /** Page-wide expand or collapse; a new turn overrides this card's own choice. */
  bulk?: { expanded: boolean; turn: number }
  school: string
  filters: CourseFilter
  initial: Schema['CourseItem'][]
}>()
const { t } = useI18n()
const format = useFormat()
const expanded = ref(props.bulk?.expanded ?? false)
const active = ref(true)
onDeactivated(() => { active.value = false })
onActivated(() => { active.value = true })
const visible = ref(false)
const section = ref<HTMLElement>()
let observer: IntersectionObserver | undefined
watch(section, (element) => {
  observer?.disconnect()
  if (!element) return
  if (typeof IntersectionObserver === 'undefined') {
    visible.value = true
    return
  }
  observer = new IntersectionObserver(
    (entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return
      observer?.disconnect()
      visible.value = true
    },
    { rootMargin: '800px 0px' },
  )
  observer.observe(element)
})
onBeforeUnmount(() => observer?.disconnect())

watch(
  () => props.bulk?.turn,
  () => {
    expanded.value = !!props.bulk?.expanded
  },
)
const wanted = computed(() => (expanded.value ? props.count : Math.min(props.preview, props.count)))
const remote = computed(() => props.initial.length < wanted.value)
const query = useDepartment(
  () => props.school,
  () => props.filters,
  () => active.value && visible.value && remote.value,
)
const rows = computed(() =>
  remote.value && query.data.value
    ? query.data.value.pages.flatMap((page) => page.items)
    : props.initial,
)
const shown = computed(() => rows.value.slice(0, wanted.value))
const error = computed(() => errorCode(query.error.value))
const status = computed(() =>
  !remote.value
    ? 'ready'
    : query.error.value
      ? 'error'
      : !visible.value
        ? 'idle'
        : query.isFetching.value
          ? 'loading'
          : 'ready',
)
watchEffect(() => {
  if (
    active.value && visible.value &&
    remote.value &&
    rows.value.length < wanted.value &&
    query.hasNextPage.value &&
    !query.isFetching.value &&
    !query.error.value
  )
    void query.fetchNextPage()
})
function toggle() {
  expanded.value = !expanded.value
}
function retry() {
  if (query.isFetchNextPageError.value) void query.fetchNextPage()
  else void query.refetch()
}

// When rows appear or the card collapses, the card's height glides to the new size so the
// cards below it in the same column move smoothly instead of jumping. The inner body keeps
// its natural height; only the outer card is animated.
const body = ref<HTMLElement>()
let sizes: ResizeObserver | undefined
let last = 0
watch(body, (element) => {
  sizes?.disconnect()
  if (!element || typeof ResizeObserver === 'undefined') return
  last = element.offsetHeight
  sizes = new ResizeObserver(() => {
    const next = element.offsetHeight
    const from = last
    last = next
    const card = section.value
    if (!card || Math.abs(next - from) < 4 || matchMedia('(prefers-reduced-motion: reduce)').matches)
      return
    card.animate([{ height: `${from}px` }, { height: `${next}px` }], {
      duration: 280,
      easing: 'cubic-bezier(.2, .8, .2, 1)',
    })
  })
  sizes.observe(element)
})
onBeforeUnmount(() => sizes?.disconnect())
</script>

<template>
  <section
    ref="section"
    class="card flush"
    :style="hue ? { '--hue': hue } : undefined"
    :aria-label="name"
    :aria-busy="status === 'loading' || undefined"
  >
    <div ref="body" class="group-body">
      <header class="group-head">
        <h2 class="card-title truncate">
          {{ name }}
        </h2>
        <span class="subtle group-summary">{{ summary }}</span>
      </header>
      <ul
        v-if="status === 'idle' || (status === 'loading' && rows.length === 0)"
        class="placeholder"
        aria-hidden="true"
      >
        <li v-for="i in Math.min(preview, count)" :key="i" class="skeleton-line" />
      </ul>
      <slot v-else :rows="shown" />
      <ErrorNotice v-if="status === 'error'" class="group-error" :code="error" @retry="retry" />
      <button
        v-else-if="count > preview"
        class="more"
        type="button"
        :aria-expanded="expanded"
        :aria-busy="(expanded && status === 'loading') || undefined"
        @click="toggle"
      >
        <ChevronDown :class="{ flip: expanded }" aria-hidden="true" />
        {{
          expanded
            ? status === 'loading'
              ? t('common.loading')
              : t('browse.collapse')
            : t('browse.expandAll', { p0: format.number(count) })
        }}
      </button>
    </div>
  </section>
</template>
<style scoped>
.flush { border-radius: var(--radius-lg); min-width: 0; padding: 0; overflow: hidden; container-type: inline-size; }
/* The header carries the department colour: a rounded frame on its top and sides over a faint wash. */
.group-head { display: flex; align-items: baseline; justify-content: space-between; gap: .75rem; min-width: 0; padding: .625rem .875rem; border: 2px solid var(--hue, var(--fill-strong)); border-block-end: .5px solid var(--separator); border-start-start-radius: var(--radius-lg); border-start-end-radius: var(--radius-lg); background: color-mix(in srgb, var(--hue, var(--label-3)) 9%, var(--surface)); }
.group-head .card-title { min-width: 0; }
.group-summary { flex: none; font-size: .8125rem; white-space: nowrap; }
.placeholder { display: grid; gap: .5rem; padding: .75rem 1rem; }
.skeleton-line { height: 1.5rem; border-radius: .375rem; background: var(--fill); }
.group-error { margin: .75rem 1rem; }
.more { display: flex; align-items: center; justify-content: center; gap: .25rem; width: 100%; min-height: 40px; border: 0; border-block-start: .5px solid var(--separator); background: transparent; color: var(--accent); font: inherit; font-size: .875rem; cursor: pointer; }
.more:hover { background: var(--fill); }
.more svg { width: 1rem; height: 1rem; transition: transform .2s; }
.more svg.flip { transform: rotate(180deg); }
@media (prefers-reduced-motion: no-preference) { .skeleton-line { animation: pulse 1.2s ease-in-out infinite; } }
@keyframes pulse { 50% { opacity: .5; } }
</style>
