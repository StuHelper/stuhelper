<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { BookOpen, Building2, ChevronRight, GraduationCap, X } from 'lucide-vue-next'
import { useScopedPages, useSchoolScope } from '@stuhelper/vue-core'
import { useSchools, type Schema } from './catalog'
import CourseCardLine from './CourseCardLine.vue'
import PageHeader from './PageHeader.vue'
import SearchField from './SearchField.vue'
import TabBar from './TabBar.vue'
import QueryNotice from './QueryNotice.vue'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const { data: schools, error, refetch } = useSchools()
const school = useSchoolScope()
const options = computed(() => schools.value?.find((s) => s.slug === school.value)?.campuses ?? [])
const campus = computed(() => String(route.query.campus ?? ''))
const kinds = [
  { value: 'school', label: 'schools', icon: Building2, color: 'var(--c-green)' },
  { value: 'course', label: 'courses', icon: BookOpen, color: 'var(--c-blue)' },
  { value: 'teacher', label: 'teachers', icon: GraduationCap, color: 'var(--c-purple)' },
] as const
const tabs = computed(() => [
  { value: 'all', label: t('catalog.all') },
  ...kinds.map((k) => ({ value: k.value, label: t('catalog.' + k.label) })),
])
const kind = computed<Schema['SearchHit']['kind'] | 'all'>(
  () => kinds.find((k) => k.value === route.query.kind)?.value ?? 'all',
)
const filtersOpen = ref(Boolean(school.value || campus.value))
const q = computed(() => String(route.query.q ?? '').trim())
const draft = ref(q.value)
watch(q, (value) => (draft.value = value))
function set(values: LocationQueryRaw) {
  void router.replace({ query: { ...route.query, ...values } })
}
function clear() {
  draft.value = ''
  set({ q: undefined, kind: undefined, school: undefined, campus: undefined })
}
const hasExtraFilters = computed(() => Boolean(kind.value !== 'all' || school.value || campus.value))
const filters = computed(() => ({
  q: q.value,
  kind: kind.value,
  school: school.value || undefined,
  campus: campus.value || undefined,
}))
const query = useScopedPages({
  name: 'search',
  args: () => filters.value,
  enabled: () => !!q.value,
  load: async (api, cursor) =>
    (await api().GET('/api/v1/search', { params: { query: { ...filters.value, cursor } } })).data!,
})
const groups = computed(() => {
  const hits = query.data.value?.pages.flatMap((p) => p.items) ?? []
  return kinds
    .map((k) => ({ ...k, items: hits.filter((hit) => hit.kind === k.value) }))
    .filter((group) => group.items.length)
})
function link(hit: Schema['SearchHit']) {
  if (hit.kind === 'school') return { path: '/courses', query: { school: hit.school } }
  return (hit.kind === 'course' ? '/courses/' : '/teachers/') + hit.short_code
}
</script>
<template>
  <div class="stack-lg">
    <PageHeader :title="t(String(route.meta.title))" />
    <form class="search-row" role="search" @submit.prevent="set({ q: draft.trim() || undefined })">
      <SearchField
        v-model="draft"
        :label="t('catalog.submit')"
        :placeholder="t('catalog.placeholder')"
      />
      <button class="btn btn-primary" type="submit" :disabled="!draft.trim() && !q">
        {{ t('catalog.submit') }}
      </button>
      <button
        v-if="hasExtraFilters"
        type="button"
        class="btn btn-icon btn-ghost"
        :aria-label="t('catalog.clearFilters')"
        @click="clear"
      >
        <X aria-hidden="true" />
      </button>
    </form>
    <TabBar
      :tabs="tabs"
      :model-value="kind"
      :label="t('catalog.filter')"
      @update:model-value="set({ kind: $event === 'all' ? undefined : $event })"
    >
      <template #filters>
        <details
          class="search-filters"
          :open="filtersOpen"
          @toggle="filtersOpen = ($event.target as HTMLDetailsElement).open"
        >
          <summary>{{ t('catalog.filters') }}</summary>
          <div class="filter-options">
            <label class="field"
              ><span class="field-label">{{ t('catalog.school') }}</span>
              <select
                class="select"
                :value="school"
                @change="
                  set({
                    school: ($event.target as HTMLSelectElement).value || undefined,
                    campus: undefined,
                  })
                "
              >
                <option value="">{{ t('catalog.all') }}</option>
                <option v-for="item in schools" :key="item.id" :value="item.slug">
                  {{ item.name }}
                </option>
              </select>
            </label>
            <label class="field"
              ><span class="field-label">{{ t('catalog.campus') }}</span>
              <select
                class="select"
                :disabled="!options.length"
                :value="campus"
                @change="set({ campus: ($event.target as HTMLSelectElement).value || undefined })"
              >
                <option value="">{{ t('catalog.allCampuses') }}</option>
                <option v-for="item in options" :key="item.id" :value="item.slug">
                  {{ item.name }}
                </option>
              </select>
            </label>
          </div>
        </details>
        <QueryNotice :error="error" @retry="refetch()" />
      </template>
      <p v-if="!q" class="muted">{{ t('catalog.typeToSearch') }}</p>
      <QueryNotice
        v-else-if="query.isPending.value || query.error.value"
        :error="query.error.value"
        busy
        @retry="query.isFetchNextPageError.value ? query.fetchNextPage() : query.refetch()"
      />
      <div v-else-if="!groups.length" class="catalog-empty card">
        {{ t('catalog.noMatch') }}
        <button
          v-if="kind !== 'all' || school || campus"
          class="btn btn-sm"
          type="button"
          @click="set({ kind: undefined, school: undefined, campus: undefined })"
        >
          {{ t('catalog.clearFilters') }}
        </button>
      </div>
      <section v-for="group in groups" :key="group.value" class="stack-sm">
        <h2 class="d-title">{{ t('catalog.' + group.label) }}</h2>
        <ul class="group">
          <li v-for="item in group.items" :key="item.id">
            <RouterLink :to="link(item)" class="group-row has-icon">
              <span class="icon-tile" :style="{ '--tile': group.color }"
                ><component :is="group.icon" aria-hidden="true"
              /></span>
              <CourseCardLine
                v-if="item.kind === 'course'"
                :name="item.name"
                :code="item.code"
                :credits="item.credits"
                :department="item.department"
                :category-id="item.category_id"
                :category="item.category"
              />
              <span v-else class="group-body">
                <span class="group-title truncate">{{ item.name }}</span>
                <span class="subtle">{{
                  [item.department, item.code, item.title].filter(Boolean).join(' \u00b7 ') ||
                  t('catalog.' + item.kind)
                }}</span>
              </span>
              <span class="subtle school-label">{{
                schools?.find((s) => s.slug === item.school)?.name ?? item.school
              }}</span>
              <ChevronRight class="chevron" aria-hidden="true" />
            </RouterLink>
          </li>
        </ul>
      </section>
      <button
        v-if="query.hasNextPage.value"
        class="btn catalog-more"
        type="button"
        :disabled="query.isFetching.value"
        @click="query.fetchNextPage()"
      >
        {{ t('catalog.loadMore') }}
      </button>
    </TabBar>
  </div>
</template>
<style scoped>
.search-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
.search-row .btn {
  flex: none;
}
.search-filters summary {
  cursor: pointer;
  color: var(--label-2);
  font-weight: 550;
}
.filter-options {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr));
  gap: 0.75rem;
  margin-block-start: 0.75rem;
}
.school-label {
  flex: none;
  max-width: 36%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
