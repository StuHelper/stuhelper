<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Eye, X } from 'lucide-vue-next'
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
import QuickView from './QuickView.vue'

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
const nature = ref(typeof route.query.nature === 'string' ? route.query.nature : '')
const teacherCode = ref(typeof route.query.teacher === 'string' ? route.query.teacher : '')
const sort = ref<'name' | 'recent' | 'code'>('name')
const grouped = ref(false)
const quick = ref<{ kind: 'course' | 'teacher'; code: string; name: string; note?: string }>()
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
  nature.value = ''
  teacherCode.value = ''
  sort.value = 'name'
}
watch([courses, scope], () => {
  clear()
  grouped.value = false
  quick.value = undefined
})
watch(
  () => [route.query.department, route.query.category, route.query.nature, route.query.teacher],
  ([dept, cat, nat, teach]) => {
    if (typeof dept === 'string') department.value = dept
    if (typeof cat === 'string') category.value = cat
    if (typeof nat === 'string') nature.value = nat
    if (typeof teach === 'string') teacherCode.value = teach
  },
)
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
const teacherFilter = useScopedQuery(
  'teacher-filter-name',
  async (api) => {
    if (!teacherCode.value || !/^[1-9][0-9]{9}$/.test(teacherCode.value)) return null
    return (
      await api().GET('/api/v1/catalog/teachers/{short_code}', {
        params: { path: { short_code: teacherCode.value } },
      })
    ).data!
  },
  () => (courses.value && teacherCode.value ? teacherCode.value : null),
)
const filters = computed(() => ({
  q: keyword.value || undefined,
  campus: campus.value || undefined,
  department_id: department.value || undefined,
  sort: sort.value,
}))
const courseFilters = computed(() => ({
  ...filters.value,
  category_id: category.value || undefined,
  nature_id: nature.value || undefined,
  teacher_code: teacherCode.value || undefined,
}))
const query = useScopedPages<Schema['CoursesPage'] | Schema['TeachersPage']>({
  name: 'directory',
  args: () =>
    courses.value
      ? [slug.value, true, courseFilters.value]
      : [slug.value, false, filters.value],
  enabled: () => !!slug.value,
  load: async (api, cursor) => {
    const path = { school: slug.value! }
    if (courses.value) {
      const params = { path, query: { ...courseFilters.value, cursor } }
      return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
    }
    const params = {
      path,
      query: {
        ...filters.value,
        cursor,
        sort: sort.value === 'recent' ? ('recent' as const) : ('name' as const),
      },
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
// based on the same school, campus, department, nature, teacher and search term.
const counts = useScopedQuery(
  'category-counts',
  async (api) => {
    if (!slug.value || !courses.value || !category.value) return null
    const params = {
      path: { school: slug.value },
      query: {
        ...filters.value,
        nature_id: nature.value || undefined,
        teacher_code: teacherCode.value || undefined,
        limit: 1,
      },
    }
    return (await api().GET('/api/v1/schools/{school}/courses', { params })).data!
  },
  () => (category.value ? [slug.value, filters.value, nature.value, teacherCode.value] : null),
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
    {
      label: courses.value
        ? info.value?.natures.find((item) => item.id === nature.value)?.name
        : '',
      remove: () => (nature.value = ''),
    },
    {
      label:
        courses.value && teacherCode.value
          ? t('catalog.taughtBy', {
              name: teacherFilter.data.value?.teacher.name || t('catalog.unknown'),
            })
          : '',
      remove: () => (teacherCode.value = ''),
    },
  ].filter((item) => item.label),
)
const failure = computed(() => [schools, structure, counts, query].find((q) => q.error.value))
function retry() {
  if (query.isFetchNextPageError.value) void query.fetchNextPage()
  else void failure.value?.refetch()
}
function openCourse(course: Schema['CourseItem']) {
  const credits =
    course.credits === null ? '' : t('catalog.credits', { credits: n(course.credits) })
  const dept = info.value?.departments.find((d) => d.id === course.department_id)?.name
  quick.value = {
    kind: 'course',
    code: course.short_code,
    name: course.name,
    note: [course.course_code, dept, credits].filter(Boolean).join(' \u00b7 '),
  }
}
function openTeacher(teacher: Schema['TeacherItem']) {
  const dept = info.value?.departments.find((d) => d.id === teacher.department_id)?.name
  quick.value = {
    kind: 'teacher',
    code: teacher.short_code,
    name: teacher.name,
    note: [teacher.title, dept].filter(Boolean).join(' \u00b7 '),
  }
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
    <div class="stack-sm toolbar">
      <ChipScroller
        v-if="courses && categories.length"
        :active="category"
        :label="t('catalog.courseCategory')"
      >
        <button class="d-chip" type="button" :aria-pressed="!category" @click="category = ''">
          {{ t('catalog.all') }}
          <span class="num">{{ n((category ? counts.data.value : first)?.total ?? 0) }}</span>
        </button>
        <button
          v-for="item in categories"
          :key="item.id"
          class="d-chip"
          type="button"
          :aria-pressed="item.id === category"
          @click="category = item.id"
        >
          <span class="d-chip-dot" :style="{ '--hue': hue(item.id) }" aria-hidden="true" />{{
            item.name
          }}
          <span class="num">{{ n(item.count) }}</span>
        </button>
      </ChipScroller>
      <div class="row filters">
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
        <div v-if="courses" class="d-seg view" role="group" :aria-label="t('catalog.listMode')">
          <button
            class="btn btn-sm"
            type="button"
            :aria-pressed="!grouped"
            @click="grouped = false"
          >
            {{ t('catalog.all') }}
          </button>
          <button
            class="btn btn-sm"
            type="button"
            :aria-pressed="grouped"
            @click="grouped = true"
          >
            {{ t('catalog.byDepartment') }}
          </button>
        </div>
      </div>
      <div
        v-if="active.length"
        class="d-active"
        role="group"
        :aria-label="t('catalog.activeFilters')"
      >
        <button
          v-for="(item, i) in active"
          :key="i"
          class="d-active-item"
          type="button"
          @click="item.remove"
        >
          {{ item.label }}<X aria-hidden="true" />
        </button>
        <button v-if="active.length > 1" class="d-active-all" type="button" @click="clear">
          {{ t('catalog.clearAll') }}
        </button>
      </div>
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
      <button v-if="active.length" class="btn btn-sm" type="button" @click="clear">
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
        :filters="courseFilters"
        @quick="openCourse"
      />
      <CourseRows v-else-if="courses" :rows="courseRows" :info="info" @quick="openCourse" />
      <ul v-else class="rows d-list-in">
        <li v-for="teacher in teacherRows" :key="teacher.id">
          <div class="row-item teacher-row">
            <ProfileAvatar
              class="teacher-face"
              :name="teacher.name"
              :src="/^https?:\/\//.test(teacher.avatar_url) ? teacher.avatar_url : ''"
              :style="{
                background: 'linear-gradient(145deg,' + hue(teacher.id) + ',var(--c-blue))',
              }"
            />
            <div class="row-main">
              <RouterLink class="row-title" :to="'/teachers/' + teacher.short_code">
                {{ teacher.name }}
              </RouterLink>
              <p class="row-meta">
                <span
                  v-if="info.departments.find((d) => d.id === teacher.department_id)?.name"
                  class="wrap"
                  >{{ info.departments.find((d) => d.id === teacher.department_id)?.name }}</span
                >
                <span v-if="teacher.title">{{ teacher.title }}</span>
                <span v-if="info.campuses.find((c) => c.id === teacher.campus_id)?.name">{{
                  info.campuses.find((c) => c.id === teacher.campus_id)?.name
                }}</span>
                <span>{{ t('catalog.totalCourses', { p0: n(teacher.course_count) }) }}</span>
              </p>
            </div>
            <div class="row-end">
              <button
                class="btn btn-sm btn-icon btn-quiet"
                type="button"
                :aria-label="t('catalog.quickViewItem', { p0: teacher.name })"
                @click="openTeacher(teacher)"
              >
                <Eye aria-hidden="true" />
              </button>
            </div>
          </div>
        </li>
      </ul>
      <button
        v-if="!grouped && query.hasNextPage.value"
        class="btn catalog-more"
        type="button"
        :disabled="query.isFetching.value"
        @click="query.fetchNextPage()"
      >
        {{ t('catalog.loadMore') }}
      </button>
    </div>
    <QuickView
      :kind="quick?.kind ?? (courses ? 'course' : 'teacher')"
      :code="quick?.code"
      :name="quick?.name"
      :note="quick?.note"
      @close="quick = undefined"
    />
  </div>
</template>
<style scoped>
.list-page {
  gap: 1rem;
}
@media (min-width: 761px) {
  .toolbar {
    position: sticky;
    inset-block-start: var(--nav-height);
    z-index: 30;
    margin-inline: -0.5rem;
    padding: 0.5rem;
    background: var(--bg);
  }
}
.filters {
  gap: 0.5rem;
}
.mini {
  flex: 1 1 8rem;
  width: auto;
}
@media (min-width: 761px) {
  .mini {
    flex: 0 1 11rem;
  }
}
.num {
  margin-inline-start: 0.125rem;
  opacity: 0.6;
  font-size: 0.8125rem;
  font-variant-numeric: tabular-nums;
}
.view {
  flex: none;
  margin-inline-start: auto;
}
.view .btn {
  width: auto;
  padding-inline: 0.75rem;
  font-size: 0.8125rem;
  box-shadow: none;
  white-space: nowrap;
}
.teacher-face {
  --avatar: 36px;
}
.directory-results {
  transition: opacity 0.15s;
}
.directory-results.stale {
  opacity: 0.55;
}
@media (max-width: 760px) {
  .filters .d-search {
    flex-basis: 100%;
  }
}
</style>
