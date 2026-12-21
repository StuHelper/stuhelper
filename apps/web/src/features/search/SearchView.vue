<script setup lang="ts">
import { Building2, BookOpen, FileText, MessagesSquare, GraduationCap, Search, X } from 'lucide-vue-next'
import { computed, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode } from '@stuhelper/vue-core'
import EmptyState from '../../shared/ui/EmptyState.vue'
import { usePageFilters } from '../../shared/pageFilters'
import AppSelect from '../../shared/ui/AppSelect.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import TabBar from '../../shared/ui/TabBar.vue'
import { searchText, targetRoute, useSearch, type SearchKind } from './api'
import { useSchools } from '../../shared/school'
import CourseCardLine from '../academic/CourseCardLine.vue'

const { t } = useI18n()
const page = usePageFilters(['q', 'kind', 'school', 'campus'] as const)
const kinds: readonly SearchKind[] = ['school', 'course', 'teacher', 'resource', 'post']
const icons: Record<SearchKind, Component> = {
  school: Building2,
  course: BookOpen,
  teacher: GraduationCap,
  resource: FileText,
  post: MessagesSquare,
}
const { data: schools, error: schoolError, refetch } = useSchools()
const q = computed(() => searchText(page.values.value.q))
const kind = computed(() => kinds.find((k) => k === page.values.value.kind))
const school = computed(() => page.values.value.school)
const campus = computed(() => page.values.value.campus)
const campuses = computed(() => schools.value?.find((s) => s.slug === school.value)?.campuses ?? [])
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
  q: q.value,
  kind: kind.value,
  school: school.value || undefined,
  campus: campus.value || undefined,
}))
const items = computed(() => list.data.value?.pages.flatMap((p) => p.items) ?? [])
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
    <PageHeader :title="t('search.title')" />
    <form class="search-row" role="search" @submit.prevent="submit">
      <label class="field">
        <Search aria-hidden="true" />
        <input
          v-model="draft"
          type="search"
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
    <TabBar v-model="filter" :tabs="tabs" :label="t('search.filter')" id-prefix="search-kind" />
    <details class="search-filters">
      <summary>{{ t('common.filters') }}</summary>
      <div class="filter-options">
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
    </details>
    <div id="search-kind-panel" role="tabpanel" :aria-labelledby="`search-kind-tab-${filter}`">
      <div v-if="!q" class="stack-lg">
        <p class="muted">
          {{ t('search.typeToSearch') }}
        </p>
      </div>
      <PagedState
        v-else
        :status="list.error.value ? 'error' : list.isPending.value ? 'loading' : 'ready'"
        :error="errorCode(list.error.value)"
        :count="items.length"
        :next="list.data.value?.pages.at(-1)?.next_cursor ?? ''"
        :appending="list.isFetchingNextPage.value"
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
.search-filters summary { cursor: pointer; }
.filter-options { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr)); gap: .75rem; margin-block-start: .75rem; }
</style>
