<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ChevronRight, X } from 'lucide-vue-next'
import { useScopedPages, useScopedQuery } from '@stuhelper/vue-core'
import { hue, useActiveSchool, type Schema } from './catalog'
import SchoolPicker from './SchoolPicker.vue'
import PageHeader from './PageHeader.vue'
import QueryNotice from './QueryNotice.vue'
import SearchField from './SearchField.vue'
import ChipScroller from './ChipScroller.vue'
import CourseRows from './CourseRows.vue'
import DirectoryGroups from './DirectoryGroups.vue'
import ProfileAvatar from './ProfileAvatar.vue'

const route = useRoute()
const { t, n } = useI18n()
const { school, schools, scope } = useActiveSchool()
const slug = computed(() => school.value?.slug)
const courses = computed(() => route.meta.kind === 'course')
const text = ref('')
const keyword = ref('')
const campus = ref('')
const department = ref(typeof route.query.department === 'string' ? route.query.department : '')
const category = ref(typeof route.query.category === 'string' ? route.query.category : '')
const sort = ref<'name' | 'recent' | 'code'>('name')
const grouped = ref(false)
watch(text, (value, _, cleanup) => {
  const timer = setTimeout(() => (keyword.value = value.trim()), 220)
  cleanup(() => clearTimeout(timer))
})
function clear() {
  text.value = ''
  keyword.value = ''
  campus.value = ''
  department.value = ''
  category.value = ''
  sort.value = 'name'
}
watch([courses, scope], () => {
  clear()
  grouped.value = false
})
const structure = useScopedQuery(
  'structure',
  async (api) => {
    if (!slug.value) return null
    return (
      await api().GET('/api/v1/schools/{school}', { params: { path: { school: slug.value } } })
    ).data!
  },
  () => slug.value,
)
const info = structure.data
const filters = computed(() => ({
  q: keyword.value || undefined,
  campus: campus.value || undefined,
  department_id: department.value || undefined,
  sort: sort.value,
}))
const query = useScopedPages<Schema['CoursesPage'] | Schema['TeachersPage']>({
  name: 'directory',
  args: () => [slug.value, courses.value, filters.value, category.value],
  enabled: () => !!slug.value,
  load: async (api, cursor) => {
    const path = { school: slug.value! }
    const query = { ...filters.value, cursor }
    if (courses.value) {
      const params = { path, query: { ...query, category_id: category.value || undefined } }
      return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
    }
    const params = {
      path,
      query: { ...query, sort: sort.value === 'recent' ? ('recent' as const) : ('name' as const) },
    }
    return (await api().GET('/api/v1/schools/{school}/teachers', { params })).data!
  },
})
const pages = computed(() => query.data.value?.pages ?? [])
const first = computed(() => pages.value[0])
const rows = computed(() =>
  pages.value.flatMap<Schema['CourseItem'] | Schema['TeacherItem']>((page) => page.items),
)
const courseRows = computed(() => rows.value.filter((row) => 'course_code' in row))
const teacherRows = computed(() => rows.value.filter((row) => 'course_count' in row))
// Category facets include the category predicate. Keep counts for the other chips
// based on the same school, campus, department and search term.
const counts = useScopedQuery(
  'category-counts',
  async (api) => {
    if (!slug.value || !courses.value || !category.value) return null
    const params = { path: { school: slug.value }, query: { ...filters.value, limit: 1 } }
    return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
  },
  () => (category.value ? [slug.value, filters.value] : null),
)
const facets = computed(() => {
  const data = category.value ? counts.data.value : first.value
  return data && 'categories' in data.facets ? data.facets.categories : []
})
const categories = computed(
  () =>
    info.value?.categories.map((item) => ({
      ...item,
      count: facets.value.find((f) => f.id === item.id)?.count ?? 0,
    })) ?? [],
)
const active = computed(() =>
  [
    {
      label: keyword.value,
      remove: () => {
        text.value = ''
        keyword.value = ''
      },
    },
    {
      label: info.value?.campuses.find((c) => c.slug === campus.value)?.name,
      remove: () => (campus.value = ''),
    },
    {
      label: info.value?.departments.find((d) => d.id === department.value)?.name,
      remove: () => (department.value = ''),
    },
    {
      label: categories.value.find((c) => c.id === category.value)?.name,
      remove: () => (category.value = ''),
    },
  ].filter((item) => item.label),
)
const failure = computed(() => [schools, structure, counts, query].find((q) => q.error.value))
function retry() {
  if (query.isFetchNextPageError.value) void query.fetchNextPage()
  else void failure.value?.refetch()
}
</script>
<template>
  <div class="stack list-page">
    <PageHeader
      :title="t(String(route.meta.title))"
      :eyebrow="school?.name"
      :description="
        first
          ? t(courses ? 'catalog.totalCourses' : 'catalog.totalTeachers', { p0: n(first.total) })
          : ''
      "
    >
      <SchoolPicker v-if="school" :school="school" :options="schools.data.value ?? []" />
    </PageHeader>
    <ChipScroller
      v-if="courses && categories.length"
      :active="category"
      :label="t('catalog.courseCategory')"
    >
      <button class="d-chip" :aria-pressed="!category" @click="category = ''">
        {{ t('catalog.all') }}
        <span>{{ n((category ? counts.data.value : first)?.total ?? 0) }}</span>
      </button>
      <button
        v-for="item in categories"
        :key="item.id"
        class="d-chip"
        :aria-pressed="item.id === category"
        @click="category = item.id"
      >
        <i class="d-chip-dot" :style="{ '--hue': hue(item.id) }" />{{ item.name }}
        <span>{{ n(item.count) }}</span>
      </button>
    </ChipScroller>
    <div class="row directory-tools">
      <SearchField
        v-model="text"
        :label="t(courses ? 'catalog.searchCourses' : 'catalog.searchTeachers')"
        :placeholder="t(courses ? 'catalog.searchCourseHint' : 'catalog.searchTeacherName')"
      />
      <select
        v-if="info?.campuses.length"
        v-model="campus"
        class="select mini"
        :aria-label="t('catalog.campus')"
      >
        <option value="">{{ t('catalog.allCampuses') }}</option>
        <option v-for="item in info.campuses" :key="item.id" :value="item.slug">
          {{ item.name }}
        </option>
      </select>
      <select v-model="department" class="select mini" :aria-label="t('catalog.department')">
        <option value="">{{ t('catalog.allDepartments') }}</option>
        <option v-for="item in info?.departments" :key="item.id" :value="item.id">
          {{ item.name }}
        </option>
      </select>
      <select v-model="sort" class="select mini" :aria-label="t('catalog.sort')">
        <option value="name">{{ t('catalog.byName') }}</option>
        <option v-if="courses" value="code">{{ t('catalog.byCode') }}</option>
        <option value="recent">{{ t('catalog.byRecent') }}</option>
      </select>
      <div v-if="courses" class="d-seg" role="group" :aria-label="t('catalog.listMode')">
        <button class="btn btn-sm" :aria-pressed="!grouped" @click="grouped = false">
          {{ t('catalog.all') }}
        </button>
        <button class="btn btn-sm" :aria-pressed="grouped" @click="grouped = true">
          {{ t('catalog.byDepartment') }}
        </button>
      </div>
    </div>
    <div
      v-if="active.length"
      class="row filter-bar"
      role="group"
      :aria-label="t('catalog.activeFilters')"
    >
      <button v-for="(item, i) in active" :key="i" class="btn btn-sm" @click="item.remove">
        {{ item.label }}<X :size="14" />
      </button>
      <button class="btn btn-sm btn-ghost" @click="clear">{{ t('catalog.clearFilters') }}</button>
    </div>
    <QueryNotice v-if="failure" :error="failure.error.value" @retry="retry" />
    <QueryNotice
      v-else-if="
        schools.isPending.value ||
        (schools.data.value?.length && (structure.isPending.value || query.isPending.value))
      "
      busy
    />
    <div v-else-if="!rows.length" class="card catalog-empty">
      {{ t(courses ? 'catalog.noMatchCourses' : 'catalog.noMatchTeachers') }}
      <button v-if="active.length" class="btn btn-sm" @click="clear">
        {{ t('catalog.clearFilters') }}
      </button>
    </div>
    <div
      v-if="info && rows.length"
      class="stack directory-results"
      :class="{ stale: query.isFetching.value }"
    >
      <DirectoryGroups
        v-if="courses && grouped && first"
        :rows="courseRows"
        :info="info"
        :facets="first.facets.departments"
        :filters="{ ...filters, category_id: category || undefined }"
      />
      <CourseRows v-else-if="courses" :rows="courseRows" :info="info" />
      <ul v-else class="card flush">
        <li v-for="teacher in teacherRows" :key="teacher.id">
          <RouterLink class="entry" :to="'/teachers/' + teacher.short_code">
            <ProfileAvatar
              :name="teacher.name"
              :src="/^https?:\/\//.test(teacher.avatar_url) ? teacher.avatar_url : ''"
              :style="{
                background: 'linear-gradient(145deg,' + hue(teacher.id) + ',var(--c-blue))',
              }"
            />
            <span class="group-body">
              <strong
                >{{ teacher.name }} <span class="subtle">{{ teacher.title }}</span></strong
              >
              <span class="subtle">{{
                [
                  info.departments.find((d) => d.id === teacher.department_id)?.name,
                  info.campuses.find((c) => c.id === teacher.campus_id)?.name,
                ]
                  .filter(Boolean)
                  .join(' · ')
              }}</span>
            </span>
            <span class="catalog-badge">{{
              t('catalog.totalCourses', { p0: n(teacher.course_count) })
            }}</span>
            <ChevronRight class="chevron" :size="16" />
          </RouterLink>
        </li>
      </ul>
      <button
        v-if="!grouped && query.hasNextPage.value"
        class="btn catalog-more"
        :disabled="query.isFetching.value"
        @click="query.fetchNextPage()"
      >
        {{ t('catalog.loadMore') }}
      </button>
    </div>
  </div>
</template>
<style scoped>
.d-chip {
  display: flex;
  gap: 0.4rem;
  align-items: center;
  flex: none;
  scroll-snap-align: start;
  min-height: 36px;
  padding: 0 0.875rem;
  border: none;
  border-radius: var(--pill);
  font: inherit;
  font-size: 0.875rem;
  background: var(--surface);
  box-shadow: var(--shadow-card);
  color: var(--label);
  cursor: pointer;
  transition: background 0.2s;
}
.d-chip:hover {
  background: var(--fill);
}
.d-chip[aria-pressed='true'] {
  background: var(--button-fill);
  color: var(--on-accent);
}
.d-chip span {
  font-size: 0.75rem;
  opacity: 0.85;
  font-variant-numeric: tabular-nums;
}
.d-chip-dot {
  height: 0.5rem;
  width: 0.5rem;
  background: var(--hue);
  border-radius: 50%;
  box-shadow: 0 0 0 1px #fff8;
}
.directory-tools .mini {
  flex: 1 1 8rem;
  width: auto;
}
.d-seg {
  display: flex;
  min-width: 0;
  max-width: 100%;
  background: var(--fill);
  border-radius: var(--pill);
  padding: 4px;
}
.d-seg .btn {
  background: none;
  font-size: 0.8125rem;
  height: auto;
  white-space: normal;
  min-width: 0;
  overflow-wrap: anywhere;
}
.d-seg [aria-pressed='true'] {
  background: var(--surface);
  box-shadow: var(--shadow-card);
}
.filter-bar button {
  max-width: 100%;
  white-space: normal;
  overflow-wrap: anywhere;
}
.directory-results {
  transition: opacity 0.15s;
}
.directory-results.stale {
  opacity: 0.55;
}
@media (max-width: 760px) {
  .directory-tools .search-field {
    flex-basis: 100%;
  }
}
</style>
