<script setup lang="ts">
import {
  Building2,
  BookOpen,
  FileText,
  Flame,
  MessagesSquare,
  MessageSquareText,
  GraduationCap,
  Search,
  SlidersHorizontal,
  X,
} from 'lucide-vue-next'
import { computed, onActivated, ref, watch, type Component } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { errorCode, useRuntime } from '@stuhelper/vue-core'
import EmptyState from '../../shared/ui/EmptyState.vue'
import { usePageFilters } from '../../shared/pageFilters'
import AppSelect from '../../shared/ui/AppSelect.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import TabBar from '../../shared/ui/TabBar.vue'
import {
  searchText,
  targetRoute,
  usePopularSearch,
  useSearch,
  type PopularKind,
  type SearchKind,
} from './api'
import { useRecentCourses } from '../compare/state'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { useSchools } from '../../shared/school'
import CourseCardLine from '../academic/CourseCardLine.vue'

const { t } = useI18n()
const page = usePageFilters(['q', 'kind', 'school', 'campus'] as const)
const kinds: readonly SearchKind[] = ['school', 'course', 'teacher', 'resource', 'post', 'review', 'wiki']
const icons: Record<SearchKind, Component> = {
  school: Building2,
  course: BookOpen,
  teacher: GraduationCap,
  resource: FileText,
  post: MessagesSquare,
  review: MessageSquareText,
  wiki: BookOpen,
}
const { activeSchool } = useRuntime()
const { data: schools, error: schoolError, refetch } = useSchools()
const ranking = useRoute().path === '/popular'
const q = computed(() => ranking ? '' : searchText(page.values.value.q))
const kind = computed(() => kinds.find((k) => k === page.values.value.kind))
const school = computed(() => page.values.value.school)
const campus = computed(() => page.values.value.campus)
const campuses = computed(() => schools.value?.find((s) => s.slug === school.value)?.campuses ?? [])
const popularKind = ref<PopularKind>('course')
const popularKinds: PopularKind[] = ['course', 'teacher', 'resource']
const effectiveSchool = computed(
  () => school.value || activeSchool.value || schools.value?.[0]?.slug || '',
)
// A kept-alive search must not send the old filters in a new school's scope.
const route = useRoute()
const suggestionsSchool = () => route.path === (ranking ? '/popular' : '/search') && !q.value ? effectiveSchool.value : ''
const popular = usePopularSearch(suggestionsSchool, () => popularKind.value)
const recentCourses = useRecentCourses(() => ranking ? '' : suggestionsSchool())
const suggestionFailure = computed(() => [popular, recentCourses].find((item) => item.error.value))
function popularRoute(item: { kind: PopularKind; short_code: string }) {
  if (item.kind === 'resource') return '/resources/' + item.short_code
  return (item.kind === 'course' ? '/courses/' : '/teachers/') + item.short_code
}
const filtersOpen = ref(Boolean(school.value || campus.value))
const draft = ref(q.value)
const filter = computed({
  get: () => kind.value || 'all',
  set: (value: string) => page.replace({ kind: value === 'all' ? undefined : value }),
})
const tabs = computed(() => [
  { value: 'all', label: t('search.all') },
  ...kinds.map((value) => ({ value, label: t(`search.kinds.${value}`) })),
])
const searching = computed(() => Boolean(q.value || kind.value || school.value || campus.value))
const list = useSearch(() => ({
  q: route.path === '/search' ? q.value : '',
  kind: kind.value,
  school: school.value || undefined,
  campus: campus.value || undefined,
}))
const hits = computed(() => list.data.value?.pages.flatMap((p) => p.items) ?? [])
// SearchView is kept alive while reading a result. Recheck Wiki visibility on return.
onActivated(() => {
  draft.value = q.value
  filtersOpen.value = Boolean(school.value || campus.value)
  if (!list.isFetching.value && hits.value.some((hit) => hit.kind === 'wiki')) void list.refetch()
})
const items = computed(() =>
  list.isRefetching.value || list.isRefetchError.value
    ? hits.value.filter((hit) => hit.kind !== 'wiki')
    : hits.value,
)
watch(q, (value) => {
  draft.value = value
})
function submit() {
  draft.value = searchText(draft.value)
  page.replace({ q: draft.value || undefined })
}
function clear() {
  draft.value = ''
  page.replace({ q: undefined, kind: undefined, school: undefined, campus: undefined })
}
</script>

<template>
  <div class="stack-lg">
    <PageHeader :title="ranking ? t('search.popular.title') : t('search.title')" />
    <form v-if="!ranking" class="search-row" role="search" @submit.prevent="submit">
      <label class="field">
        <Search aria-hidden="true" />
        <input
          v-model="draft"
          type="search" maxlength="128"
          :placeholder="t('search.placeholder')"
          :aria-label="t('search.title')"
        />
      </label>
      <button class="btn btn-primary" type="submit" :disabled="!draft.trim() && !q">
        {{ t('search.submit') }}
      </button>
      <button
        v-if="searching || draft"
        class="btn btn-icon btn-quiet"
        type="button"
        :aria-label="t('common.clearSearch')"
        @click="clear"
      >
        <X aria-hidden="true" />
      </button>
    </form>
    <div v-if="!ranking" class="search-filters">
      <div class="filter-row">
        <TabBar v-model="filter" :tabs="tabs" :label="t('search.filter')" id-prefix="search-kind" />
        <button
          type="button"
          class="btn btn-sm"
          :aria-expanded="filtersOpen"
          aria-controls="search-options"
          @click="filtersOpen = !filtersOpen"
        >
          <SlidersHorizontal aria-hidden="true" />{{ t('common.filters') }}
        </button>
      </div>
      <div v-show="filtersOpen" id="search-options" class="filter-options">
        <button v-if="schoolError" class="btn btn-sm" type="button" @click="refetch()">
          {{ t('common.retry') }}
        </button>
        <label class="stack-sm">
          <span class="field-label">{{ t('catalog.school') }}</span>
          <AppSelect
            :model-value="school"
            class="select"
            @update:model-value="(value) => page.replace({ school: value, campus: undefined })"
          >
            <option value="">{{ t('search.all') }}</option>
            <option v-for="item in schools" :key="item.slug" :value="item.slug">{{ item.name }}</option>
          </AppSelect>
        </label>
        <label class="stack-sm">
          <span class="field-label">{{ t('catalog.campus') }}</span>
          <AppSelect
            :model-value="campus"
            class="select"
            :disabled="!school"
            @update:model-value="(value) => page.replace({ campus: value })"
          >
            <option value="">{{ t('catalog.allCampuses') }}</option>
            <option v-for="item in campuses" :key="item.slug" :value="item.slug">{{ item.name }}</option>
          </AppSelect>
        </label>
      </div>
    </div>
    <div id="search-kind-panel" role="tabpanel" :aria-labelledby="`search-kind-tab-${filter}`">
      <div v-if="!q" class="stack-lg">
        <p v-if="!ranking" class="muted">
          {{ t('search.typeToSearch') }}
        </p>
        <section v-if="effectiveSchool" class="stack-sm">
          <div class="row-between">
            <h2 class="d-title row">
              <Flame :size="18" aria-hidden="true" />
              {{ t('search.popular.title') }}
            </h2>
            <div class="row">
              <button
                v-for="pk in popularKinds"
                :key="pk"
                type="button"
                class="d-chip"
                :aria-pressed="popularKind === pk"
                @click="popularKind = pk"
              >
                {{ t('search.kinds.' + pk) }}
              </button>
            </div>
          </div>
          <ErrorNotice
            v-if="suggestionFailure || popular.cancellation.value"
            :code="suggestionFailure ? errorCode(suggestionFailure.error.value) : 'forbidden'"
            @retry="popular.refetch(); recentCourses.refetch()"
          />
          <p v-else-if="popular.isPending.value" role="status">{{ t('common.loading') }}</p>
          <ul v-else-if="popular.data.value?.items.length" class="group">
            <li v-for="(item, idx) in popular.data.value.items" :key="item.id">
              <RouterLink class="group-row has-icon" :to="popularRoute(item)">
                <span class="icon-tile">{{ idx + 1 }}</span>
                <span class="group-body">
                  <span class="group-title">{{ item.name }}</span>
                  <span class="subtle">
                    {{ [item.code, item.subtitle].filter(Boolean).join(' · ') }}
                  </span>
                </span>
              </RouterLink>
            </li>
          </ul>
          <p v-else class="subtle small">{{ t('search.popular.empty') }}</p>
        </section>
        <section v-if="recentCourses.data.value?.length" class="stack-sm">
          <h2 class="d-title">{{ t('compare.recentCourses') }}</h2>
          <ul class="group">
            <li v-for="rc in recentCourses.data.value" :key="rc.course_id">
              <RouterLink class="group-row" :to="`/courses/${rc.short_code}`">
                <span class="group-body">
                  <span class="group-title">{{ rc.name }}</span>
                  <span class="subtle">
                    {{ [rc.course_code, rc.department].filter(Boolean).join(' · ') }}
                  </span>
                </span>
              </RouterLink>
            </li>
          </ul>
        </section>
      </div>
      <ErrorNotice v-else-if="list.cancellation.value" code="forbidden" @retry="list.refetch()" />
      <PagedState
        v-else
        :status="list.error.value ? 'error' : list.isPending.value || list.isRefetching.value ? 'loading' : 'ready'"
        :error="errorCode(list.error.value)"
        :count="items.length"
        :next="list.data.value?.pages.at(-1)?.next_cursor ?? ''"
        :appending="list.isFetchingNextPage.value"
        :append-error="list.isFetchNextPageError.value"
        :empty-text="t('search.noMatch')"
        filtered
        @retry="list.refetch()"
        @more="list.fetchNextPage()"
      >
        <template #empty>
          <EmptyState :text="t('search.noMatch')" tone="search">
            <button
              v-if="kind || school || campus"
              class="btn btn-sm"
              type="button"
              @click="page.replace({ kind: undefined, school: undefined, campus: undefined })"
            >
              {{ t('common.clearFilters') }}
            </button>
          </EmptyState>
        </template>
        <ul class="group" :aria-label="t('search.results')">
          <li v-for="item in items" :key="`${item.kind}:${item.id}`">
            <RouterLink class="group-row has-icon" :to="targetRoute(item)">
              <span class="icon-tile"><component :is="icons[item.kind]" aria-hidden="true" /></span>
              <CourseCardLine v-if="item.kind === 'course'" :card="item" />
              <span v-else class="group-body">
                <span class="group-title">{{ item.name }}</span>
                <span class="subtle">
                  {{
                    [
                      t('search.kinds.' + item.kind),
                      item.kind === 'post' && item.title ? t('community.' + item.title) : item.title,
                      item.department,
                    ]
                      .filter(Boolean)
                      .join(' · ')
                  }}
                </span>
              </span>
            </RouterLink>
          </li>
        </ul>
      </PagedState>
    </div>
  </div>
</template>
<style scoped>
.search-row { display: flex; gap: .5rem; }
.field { display: flex; flex: 1; align-items: center; gap: .5rem; min-width: 0; padding-inline: .75rem; border-radius: var(--radius-sm); background: var(--fill); }
.field svg { flex: none; width: 1.125rem; height: 1.125rem; color: var(--label-3); }
.field input { flex: 1; min-width: 0; height: 40px; border: 0; outline: 0; background: transparent; color: var(--label); font: inherit; }
.field:focus-within { outline: 2px solid var(--accent-fill); outline-offset: 1px; }
.search-filters { min-width: 0; }
.filter-row { display: flex; flex-wrap: wrap; align-items: center; gap: .75rem; }
.filter-row :deep(.tabs) { overscroll-behavior-inline: contain; scroll-padding-inline: 1.5rem; }
@media (max-width: 760px) {
  .filter-row :deep(.tabs-root) { flex-basis: 100%; grid-template-columns: minmax(0, 1fr); }
  .filter-row :deep(.tab) { padding-inline: .5rem; }
}
.filter-options { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr)); gap: .75rem; margin-block-start: .75rem; }
</style>
