<script setup lang="ts">
import FavoriteButton from '../favorites/FavoriteButton.vue'
import RatingLevel from './ratings/RatingLevel.vue'
import { recommendationLevel } from './ratings/levels'
import { useCapabilities } from '@stuhelper/vue-core'
import { teacherPath } from './paths'
import { ChevronsDownUp, ChevronsUpDown, Eye } from 'lucide-vue-next'
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute } from 'vue-router'
import { useFormat, errorCode } from '@stuhelper/vue-core'
import { hue } from '../../shared/hue'
import { usePageFilters } from '../../shared/pageFilters'
import SchoolPicker from './SchoolPicker.vue'
import { useDirectory, useActiveSchool, useDetail, type CourseFilter, type Schema } from './api'
import AppSelect from '../../shared/ui/AppSelect.vue'
import ChipScroller from '../../shared/ui/ChipScroller.vue'
import FilterBar from '../../shared/ui/FilterBar.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import DirectoryCourseRows from './DirectoryCourseRows.vue'
import DirectoryGroup from './DirectoryGroup.vue'
import TeacherDirectoryAvatar from './TeacherDirectoryAvatar.vue'
import QuickView from './QuickView.vue'
import RowMore from '../../shared/ui/RowMore.vue'

const route = useRoute()
const kind = route.meta.kind === 'course' ? 'course' : 'teacher'
const { has } = useCapabilities()
const { t } = useI18n()
const format = useFormat()
const { school, schools, profile } = useActiveSchool()
const slug = computed(() => school.value?.slug)
const page = usePageFilters(
  ['q', 'campus', 'category', 'nature', 'department', 'teacher', 'sort', 'view'] as const,
  { defaults: { sort: 'name' } },
)
const applied = page.values
const filters = computed<CourseFilter>(() => {
  const { q, campus, department, category, nature, teacher, sort } = applied.value
  return {
    q: Array.from(q).slice(0, 128).join('') || undefined,
    campus: campus || undefined,
    department_id: department || undefined,
    sort:
      (has('reviews') && (sort === 'recommend' || sort === 'reviews')) ||
      sort === 'recent' ||
      (sort === 'code' && kind === 'course')
        ? sort
        : 'name',
    ...(kind === 'course'
      ? {
          category_id: category || undefined,
          nature_id: nature || undefined,
          teacher_code: teacher || undefined,
        }
      : {}),
  }
})
const { query, structure, counts, info, pages, first, facets, courseRows, teacherRows } = useDirectory(
  kind,
  slug,
  filters,
)
const { teacher: teacherFilter } = useDetail('teacher', () => filters.value.teacher_code)
const categories = computed(() =>
  facets.value.categories.filter((f) => f.count || f.id === applied.value.category),
)
const departments = computed(() => info.value?.departments ?? [])
const departmentName = (id: string) => departments.value.find((d) => d.id === id)?.name
const count = computed(() => first.value?.total ?? 0)
const sources = [schools, profile, structure, counts, query]
const failure = computed(() =>
  sources.find((item) => errorCode(item.error.value) === 'eligibility_required') ??
  sources.find((item) => item.error.value) ??
  sources.find((item) => item.cancellation.value),
)
function retryDirectory() {
  for (const item of sources)
    if (item.error.value || item.cancellation.value) void item.refetch()
}
const status = computed(() =>
  failure.value
    ? 'error'
    : (first.value && info.value) || schools.data.value?.length === 0
      ? 'ready'
      : 'loading',
)
const text = ref(applied.value.q)
// The row already knows the name, so the quick view shows its heading before anything loads.
const quick = ref<{ id: string; name: string; note: string }>()

// URL ?view= is authoritative (explicit ?view=list overrides saved browser preference);
// saved preference is used only when ?view= is absent from the URL.
const groupedKey = 'stuhelper.directory.grouped'
const savedGrouped = ref(
  (() => {
    try {
      return localStorage.getItem(groupedKey) === '1'
    } catch {
      return false
    }
  })(),
)
const grouped = computed({
  get: () => {
    if (kind !== 'course') return false
    const rawView = typeof route.query.view === 'string' ? route.query.view : ''
    if (rawView === 'dept') return true
    if (rawView === 'list') return false
    return savedGrouped.value
  },
  set: (value: boolean) => {
    savedGrouped.value = value
    try {
      localStorage.setItem(groupedKey, value ? '1' : '0')
    } catch {
      /* private windows keep the default */
    }
    page.replace({ view: value ? 'dept' : undefined })
  },
})

// Each branch has a different child tree. Never patch a department grid into the flat card.
const listKey = computed(() => JSON.stringify([kind, grouped.value, slug.value, filters.value]))

watch(
  () => applied.value.q,
  (value) => {
    text.value = value
  },
)

// Typing waits for a pause so each key press does not start a request.
let typing: ReturnType<typeof setTimeout> | undefined
// A pending search must not write into another page's state after this one is left.
onBeforeUnmount(() => clearTimeout(typing))
// The page stays alive behind a detail page (App.vue). Leaving drops the unsent search and the
// quick view, which must not float over the next page; filters, rows and position stay.
onDeactivated(() => {
  clearTimeout(typing)
  text.value = applied.value.q
  quick.value = undefined
})
watch(text, (value) => {
  clearTimeout(typing)
  if (value.trim() === applied.value.q) return
  typing = setTimeout(() => {
    page.replace({ q: value.trim() || undefined })
  }, 250)
})
const set = (
  changes: Partial<
    Record<
      'q' | 'campus' | 'category' | 'nature' | 'department' | 'teacher' | 'sort',
      string | undefined
    >
  >,
) => page.replace(changes)
const clear = () => {
  text.value = ''
  set({
    q: undefined,
    campus: undefined,
    category: undefined,
    nature: undefined,
    department: undefined,
    teacher: undefined,
  })
}

const activeFilters = computed(() => [
  ...(applied.value.campus
    ? [
        {
          key: 'campus',
          label:
            info.value?.campuses.find((c) => c.slug === applied.value.campus)?.name ||
            t('catalog.campus'),
          clear: () => set({ campus: undefined }),
        },
      ]
    : []),
  ...(applied.value.nature
    ? [
        {
          key: 'nature',
          label:
            info.value?.natures.find((n) => n.id === applied.value.nature)?.name ??
            t('academic.directory.nature'),
          clear: () => set({ nature: undefined }),
        },
      ]
    : []),
  ...(applied.value.category
    ? [
        {
          key: 'category',
          label:
            facets.value.categories.find((f) => f.id === applied.value.category)?.name ??
            info.value?.categories.find((c) => c.id === applied.value.category)?.name ??
            t('browse.category'),
          clear: () => set({ category: undefined }),
        },
      ]
    : []),
  ...(applied.value.department
    ? [
        {
          key: 'department',
          label: departmentName(applied.value.department) || t('browse.department'),
          clear: () => set({ department: undefined }),
        },
      ]
    : []),
  ...(applied.value.teacher
    ? [
        {
          key: 'teacher',
          label: t('academic.directory.taughtBy', {
            name: teacherFilter.value?.name || t('common.unknown'),
          }),
          clear: () => set({ teacher: undefined }),
        },
      ]
    : []),
  ...(applied.value.q
    ? [
        {
          key: 'q',
          label: `“${applied.value.q}”`,
          clear: () => {
            text.value = ''
            set({ q: undefined })
          },
        },
      ]
    : []),
])

// The grouped view lists every department of the current result. Each department reads its own
// rows, so the header counts and "show all" always cover the whole department.
const PREVIEW = 5
// One switch for every department card. Each card applies it when it reaches the screen, so
// expanding everything only reads the departments the reader actually scrolls to.
const bulk = ref<{ expanded: boolean; turn: number }>({ expanded: false, turn: 0 })
const setAll = (expanded: boolean) => {
  bulk.value = { expanded, turn: bulk.value.turn + 1 }
}
const groups = computed(() => facets.value.departments.filter((f) => f.count > 0))
watch(slug, () => {
  clearTimeout(typing)
  text.value = applied.value.q
  quick.value = undefined
})
function open(row: Schema['CourseItem'] | Schema['TeacherItem']) {
  quick.value = {
    id: row.short_code,
    name: row.name,
    note: ['course_code' in row ? row.course_code : row.title, departmentName(row.department_id ?? '')]
      .filter(Boolean)
      .join(' · '),
  }
}
// Departments are laid out as a masonry: as many columns as fit, each card placed in the
// column that is shortest so far by its expected collapsed height. Columns stay fixed after
// placement, so expanding a card only moves the cards below it in the same column.
const masonry = ref<HTMLElement>()
const columnCount = ref(1)
const columnWidth = 26 * 16
let widths: ResizeObserver | undefined
watch(masonry, (element) => {
  widths?.disconnect()
  if (!element || typeof ResizeObserver === 'undefined') return
  const measure = () => {
    columnCount.value = Math.max(1, Math.floor((element.clientWidth + 14) / (columnWidth + 14)))
  }
  measure()
  widths = new ResizeObserver(measure)
  widths.observe(element)
})
onBeforeUnmount(() => widths?.disconnect())
const columns = computed(() => {
  const out = Array.from({ length: columnCount.value }, () => ({
    height: 0,
    items: [] as typeof groups.value,
  }))
  for (const group of groups.value) {
    const rows = Math.min(group.count, PREVIEW)
    const height = 3 + rows * 3.5 + (group.count > PREVIEW ? 2.5 : 0)
    const target = out.reduce((low, column) => (column.height < low.height ? column : low))
    target.items.push(group)
    target.height += height
  }
  return out.map((column) => column.items)
})
</script>

<template>
  <div class="stack list-page">
    <PageHeader
      :title="t(kind === 'course' ? 'nav.courses' : 'nav.teachers')"
      :eyebrow="school?.name"
      :description="
        status === 'ready' || courseRows.length + teacherRows.length
          ? t(kind === 'course' ? 'browse.totalCourses' : 'browse.totalTeachers', {
              p0: format.number(count),
            })
          : ''
      "
    >
      <template #actions>
        <SchoolPicker v-if="school" :school="school" :options="schools.data.value ?? []" />
      </template>
    </PageHeader>
    <div class="stack-sm toolbar">
      <ChipScroller
        v-if="kind === 'course' && categories.length"
        :label="t('browse.courseCategory')"
        :active="applied.category"
      >
        <button
          class="d-chip"
          type="button"
          :aria-pressed="!applied.category"
          @click="set({ category: undefined })"
        >
          {{ t('browse.all') }}
          <span class="num">{{ format.number(facets.facetTotal) }}</span>
        </button>
        <button
          v-for="tab in categories"
          :key="tab.id"
          class="d-chip"
          type="button"
          :aria-pressed="applied.category === tab.id"
          @click="set({ category: tab.id })"
        >
          <span class="d-chip-dot" :style="{ '--hue': hue(tab.id) }" aria-hidden="true" />
          {{ tab.name }}
          <span class="num">{{ format.number(tab.count) }}</span>
        </button>
      </ChipScroller>
      <div class="row filters">
        <SearchField
          v-model="text" maxlength="128"
          :aria-label="t(kind === 'course' ? 'browse.searchCourses' : 'browse.searchTeachers')"
          :placeholder="t(kind === 'course' ? 'browse.searchCourseHint' : 'browse.searchTeacherName')"
        />
        <AppSelect
          :model-value="applied.campus"
          class="select mini"
          :aria-label="t('catalog.campus')"
          @update:model-value="(value) => set({ campus: value })"
        >
          <option value="">{{ t('catalog.allCampuses') }}</option>
          <option v-for="item in info?.campuses" :key="item.slug" :value="item.slug">
            {{ item.name }}
          </option>
        </AppSelect>
        <AppSelect
          :model-value="applied.department"
          class="select mini"
          :aria-label="t('browse.offeringDepartment')"
          @update:model-value="(value: string) => set({ department: value || undefined })"
        >
          <option value="">
            {{ t('browse.allDepartments') }}
          </option>
          <option v-for="d in departments" :key="d.id" :value="d.id">
            {{ d.name }}
          </option>
        </AppSelect>
        <AppSelect
          :model-value="applied.sort"
          class="select mini"
          :aria-label="t('browse.sort')"
          @update:model-value="(value: string) => set({ sort: value === 'name' ? undefined : value })"
        >
          <option v-if="has('reviews')" value="reviews">{{ t('browse.mostReviews') }}</option>
          <option v-if="has('reviews')" value="recommend">{{ t('browse.mostRecommended') }}</option>
          <option value="recent">{{ t('catalog.byRecent') }}</option>
          <option v-if="kind === 'course'" value="code">{{ t('catalog.byCode') }}</option>
          <option value="name">
            {{ t('browse.byName') }}
          </option>
        </AppSelect>
        <div v-if="kind === 'course'" class="d-seg view" role="group" :aria-label="t('browse.listMode')">
          <button class="btn" type="button" :aria-pressed="!grouped" @click="grouped = false">
            {{ t('browse.all') }}
          </button>
          <button class="btn" type="button" :aria-pressed="grouped" @click="grouped = true">
            {{ t('browse.byDepartment') }}
          </button>
        </div>
      </div>
      <FilterBar :items="activeFilters" @clear-all="clear" />
      <div
        v-if="kind === 'course' && grouped && groups.some(group => group.count > PREVIEW)"
        class="bulk"
        role="group"
        :aria-label="t('browse.groupDisplay')"
      >
        <button class="btn btn-sm" type="button" @click="setAll(true)">
          <ChevronsUpDown aria-hidden="true" />
          {{ t('browse.expandAllGroups') }}
        </button>
        <button class="btn btn-sm" type="button" @click="setAll(false)">
          <ChevronsDownUp aria-hidden="true" />
          {{ t('browse.collapseAllGroups') }}
        </button>
      </div>
      <span class="visually-hidden" aria-live="polite">
        {{
          status === 'ready'
            ? t(kind === 'course' ? 'browse.totalCourses' : 'browse.totalTeachers', {
                p0: format.number(count),
              })
            : ''
        }}
      </span>
    </div>

    <PagedState
      :status="status"
      :error="failure?.cancellation.value ? 'forbidden' : errorCode(failure?.error.value)"
      :count="courseRows.length + teacherRows.length"
      :next="grouped && kind === 'course' ? '' : (pages.at(-1)?.next_cursor ?? '')"
      :appending="query.isFetchingNextPage.value"
      :append-error="failure === query && query.isFetchNextPageError.value"
      :retry-label="
        t(kind === 'course' ? 'academic.directory.reloadCourses' : 'academic.directory.reloadTeachers')
      "
      :empty-text="
        t(
          activeFilters.length
            ? kind === 'course'
              ? 'browse.noMatchCourses'
              : 'browse.noMatchTeachers'
            : 'academic.directory.empty',
        )
      "
      :total="count"
      :filtered="activeFilters.length > 0"
      @retry="retryDirectory"
      @more="query.fetchNextPage()"
    >
      <ul
        v-if="kind === 'teacher'"
        :key="listKey"
        class="rows d-list-in"
        :class="{ stale: query.isRefetching.value }"
        :aria-busy="query.isRefetching.value || undefined"
      >
        <li v-for="row in teacherRows" :key="row.id">
          <div class="row-item teacher-row">
            <TeacherDirectoryAvatar
              :id="row.id"
              class="teacher-face"
              :name="row.name"
              :url="row.homepage_photo_url || row.avatar_url"
            />
            <div class="row-main">
              <RouterLink class="row-title" :to="{ path: teacherPath(row), query: { school: slug } }">
                {{ row.name }}
              </RouterLink>
              <p class="row-meta">
                <span class="wrap">{{ departmentName(row.department_id ?? '') }}</span>
                <span>{{ row.title }}</span>
                <span v-if="has('reviews')">
                  {{
                    row.review_count
                      ? t('browse.reviewCount', { p0: format.number(row.review_count) })
                      : t('browse.noReviews')
                  }}
                </span>
              </p>
            </div>
            <div class="row-end">
              <FavoriteButton kind="teacher" :id="row.id" />
              <RatingLevel
                v-if="has('reviews') && recommendationLevel[row.recommendation]"
                :level="recommendationLevel[row.recommendation]"
              />
              <button
                class="btn btn-sm btn-icon btn-quiet desk"
                type="button"
                :aria-label="t('browse.quickViewItem', { p0: row.name })"
                @click="open(row)"
              >
                <Eye aria-hidden="true" />
              </button>
              <RowMore
                phone-only
                :label="t('browse.moreActionsFor', { p0: row.name })"
                :items="[{ label: t('browse.quickView'), icon: Eye, action: () => open(row) }]"
              />
            </div>
          </div>
        </li>
      </ul>
      <div
        v-else-if="grouped && info"
        :key="listKey"
        ref="masonry"
        class="masonry d-list-in"
        :class="{ stale: query.isRefetching.value }"
        :aria-busy="query.isRefetching.value || undefined"
      >
        <div v-for="(column, index) in columns" :key="index" class="masonry-column">
          <DirectoryGroup
            v-for="group in column"
            :key="group.id"
            v-slot="{ rows }"
            :name="group.name || t('catalog.unassigned')"
            :hue="hue(group.id)"
            :count="group.count"
            :summary="t('browse.totalCourses', { p0: format.number(group.count) })"
            :preview="PREVIEW"
            :bulk="bulk"
            :school="info.slug"
            :filters="{ ...filters, department_id: group.id }"
            :initial="courseRows.filter((row) => row.department_id === group.id)"
          >
            <DirectoryCourseRows :rows="rows" :info="info" compact @open="open" />
          </DirectoryGroup>
        </div>
      </div>
      <div
        v-else
        :key="listKey"
        class="sections d-list-in"
        :class="{ stale: query.isRefetching.value }"
        :aria-busy="query.isRefetching.value || undefined"
      >
        <section class="card flush">
          <DirectoryCourseRows v-if="info" :rows="courseRows" :info="info" @open="open" />
        </section>
      </div>
    </PagedState>
    <QuickView
      :id="quick?.id"
      :kind="kind"
      :name="quick?.name"
      :note="quick?.note"
      @close="quick = undefined"
    />
  </div>
</template>
<style scoped>
.list-page { gap: 1rem; }
/* The filter area stays visible on desktop. On phones it would cover too much of the list. */
@media (min-width: 761px) { .toolbar { position: sticky; inset-block-start: var(--nav-height); z-index: 30; margin-inline: -.5rem; padding: .5rem; background: var(--bg); } }
.filters { gap: .5rem; }
.mini { width: auto; min-height: 42px; padding-block: .375rem; border-radius: var(--pill); background-color: var(--surface); box-shadow: var(--shadow-card); font-size: .9375rem; flex: 1 1 8rem; }
@media (min-width: 761px) { .mini { flex: 0 1 11rem; } }
.num { margin-inline-start: .125rem; opacity: .6; font-size: .8125rem; font-variant-numeric: tabular-nums; }
.view { flex: none; margin-inline-start: auto; }
.view .btn { width: auto; padding-inline: .75rem; font-size: .8125rem; }
.teacher-face { width: 36px; height: 36px; font-size: .875rem; }
/* Phones put quick view in the row menu. */
@media (max-width: 760px) {
  .teacher-row .desk { display: none; }
}
/* Rows of the previous result stay while the next one loads, dimmed so they read as not current. */
.stale { opacity: .5; pointer-events: none; transition: opacity .2s .15s; }
.sections { display: grid; gap: .875rem; }
.bulk { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: .375rem; }
/* On phones the toolbar scrolls away, so the switch floats above the list instead. */
@media (max-width: 760px) {
  /* Keep the actions above the tab bar, bounded by the list so the footer stays usable. */
  .toolbar { display: contents; }
  .bulk { order: 1; position: sticky; inset-block-end: calc(var(--tab-height, 0px) + var(--safe-bottom) + .75rem); inset-inline: 0; z-index: 30; justify-content: center; pointer-events: none; }
  .bulk .btn { pointer-events: auto; background: var(--glass-strong); box-shadow: var(--shadow-float); -webkit-backdrop-filter: var(--glass-filter); backdrop-filter: var(--glass-filter); }
}
.masonry { display: flex; align-items: flex-start; gap: .875rem; }
.masonry-column { display: grid; flex: 1 1 0; gap: .875rem; min-width: 0; }
.flush { min-width: 0; padding: 0; overflow: hidden; container-type: inline-size; }
</style>
