<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Scale, Trash2, X } from 'lucide-vue-next'
import { useAccess } from '../account/access'
import { askConfirm } from '../../shared/ui/confirm'
import { ratingLevel, dimensionNames } from '../academic/ratings/levels'
import { useCapabilities, useScopedMutation, errorCode, useFormat, useRuntime, useScopedQuery, useDebouncedValue } from '@stuhelper/vue-core'
import { usePageFilters, withFilters } from '../../shared/pageFilters'
import { useActiveSchool } from '../../shared/school'
import AppSelect from '../../shared/ui/AppSelect.vue'
import SearchField from '../../shared/ui/SearchField.vue'
import TabBar from '../../shared/ui/TabBar.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import { subjectPath } from '../academic/paths'
import RadarChart, { type RadarSeries } from './RadarChart.vue'
import { useCompareStore, useRecentCourses, type CompareEntry } from './state'

const { t } = useI18n()
const format = useFormat()
const { has } = useCapabilities()
const canRead = computed(() => has('reviews'))
const { client, sessionEpoch } = useRuntime()
const { recent: localRecent } = useAccess()
const clearRecent = useScopedMutation(async (http) => {
  const epoch = sessionEpoch.value
  await http.api().DELETE('/api/v1/me/recent-courses')
  if (epoch !== sessionEpoch.value) return
  localRecent.value = localRecent.value.filter((item) => item.kind !== 'course')
  await client.invalidateQueries({ queryKey: ['recent-courses', epoch] })
})
async function confirmClear() {
  if (await askConfirm(t('compare.clearRecentConfirm'))) clearRecent.mutate()
}
const compare = useCompareStore()
const { school, schools, profile } = useActiveSchool()
const slug = computed(() => school.value?.slug)
const schoolFailure = computed(() => [schools, profile].find((query) => query.error.value))
const recent = useRecentCourses(() => slug.value ?? '')
const page = usePageFilters(['kind', 'term'] as const)
const initialKind = compare.entries.value[0]?.kind ?? 'course'
const kind = computed<CompareEntry['kind']>({
  get: () => {
    const value = page.values.value.kind
    return value === 'teacher' || value === 'course' ? value : initialKind
  },
  set: (value) => page.replace({ kind: value, term: undefined }),
})
watch(kind, (value) => compare.selectKind(value), { immediate: true })
const entries = computed(() => compare.byKind(kind.value))
const tabs = computed(() => (['course', 'teacher'] as const).map((value) => ({
  value,
  label: t(value === 'course' ? 'nav.courses' : 'nav.teachers') +
    ' (' + format.value.number(compare.byKind(value).length) + ')',
})))
const searchLabel = computed(() =>
  t(kind.value === 'course' ? 'browse.searchCourseHint' : 'browse.searchTeacherName'),
)
const picker = ref('')
watch([kind, slug], () => { picker.value = '' }, { flush: 'sync' })
const search = useDebouncedValue(() => picker.value.trim(), {
  resetOn: () => [kind.value, slug.value],
})
const matches = useScopedQuery(
  'compare-picker',
  async (api) => {
    const school = slug.value
    const target = kind.value
    if (!school || !search.value) return []
    const params = { path: { school }, query: { q: search.value, limit: 8 } }
    const { data } = target === 'course'
      ? await api().GET('/api/v1/schools/{school}/courses', { params })
      : await api().GET('/api/v1/schools/{school}/teachers', { params })
    return data!.items.map(({ id, short_code, name, ...item }) => ({
      id, short_code, name, kind: target, school,
      detail: 'course_code' in item ? item.course_code : item.title,
    }))
  },
  () => [kind.value, slug.value, search.value],
)
const searching = computed(() => picker.value.trim() !== search.value || matches.isFetching.value)
function add({ kind, school, short_code, id, name }: CompareEntry) {
  if (compare.toggle({ kind, school, short_code, id, name })) picker.value = ''
}

const summaryQuery = useScopedQuery(
  'compare-summaries',
  async (api) => {
    const items = entries.value
    if (!items.length || !canRead.value) return []
    return Promise.all(
      items.map(async (item) => {
        const res = await api().GET('/api/v1/schools/{school}/reviews/summary', {
          params: {
            path: { school: item.school },
            query: { target_kind: item.kind, target_id: item.id },
          },
        })
        return { item, summary: res.data }
      }),
    )
  },
  () => canRead.value && entries.value.map((e) => `${e.kind}:${e.school}:${e.id}`).join('|'),
)

// The public summaries contain actual per-term averages and sample sizes.
const terms = computed(() => {
  const options = new Map<string, string>()
  for (const row of summaryQuery.data.value ?? [])
    for (const term of row.summary?.terms ?? []) options.set(term.term_id, term.term_name)
  return options
})
const term = computed(() => terms.value.has(page.values.value.term) ? page.values.value.term : '')
const summaries = computed(() =>
  (summaryQuery.data.value ?? []).map(({ item, summary }) => ({
    item,
    rated: !!ratingLevel(summary),
    summary: term.value ? summary?.terms.find((trend) => trend.term_id === term.value) : summary,
  })),
)

const axes = computed<[string, string, string, string, string]>(() => [
  t('academic.dimensions.recommendation'),
  t('academic.dimensions.quality'),
  t('academic.dimensions.difficulty'),
  t('academic.dimensions.workload'),
  t('academic.dimensions.grading'),
])

const rows = computed(() => entries.value.map((item) => {
  const row = summaries.value.find((entry) => entry.item.id === item.id)
  const count = row?.summary && ('rated_count' in row.summary ? row.summary.rated_count : row.summary.review_count)
  const averages = row?.rated && count ? row.summary?.averages : undefined
  return { item, count, averages }
}))
const series = computed<RadarSeries[]>(() =>
  rows.value.flatMap(({ item, averages }) =>
    averages ? [{
      id: item.id, label: item.name,
      values: [averages.recommendation, averages.quality, averages.difficulty, averages.workload, averages.grading],
    }] : [],
  ),
)
</script>

<template>
  <div class="compare-page stack-lg appear">
    <PageHeader :title="t('compare.title')" :description="t('compare.description')">
      <template #actions>
        <label class="range row small">
          {{ t('compare.range') }}
          <AppSelect
            class="select"
            :model-value="term"
            :aria-label="t('compare.range')"
            @update:model-value="page.replace({ term: $event })"
          >
            <option value="">{{ t('compare.rangeAll') }}</option>
            <option v-for="[id, name] in terms" :key="id" :value="id">{{ name }}</option>
          </AppSelect>
        </label>
        <button
          v-if="entries.length"
          class="btn btn-sm"
          type="button"
          @click="compare.clear(kind)"
        >
          <Trash2 :size="14" aria-hidden="true" />
          {{ t('compare.clear') }}
        </button>
      </template>
    </PageHeader>

    <TabBar v-model="kind" :tabs="tabs" :label="t('compare.title')" id-prefix="compare-kind" />
    <div id="compare-kind-panel" role="tabpanel" :aria-labelledby="`compare-kind-tab-${kind}`" class="stack-lg">
      <section class="card stack picker">
        <SearchField
          v-model="picker"
          :aria-label="searchLabel"
          :placeholder="searchLabel"
          :disabled="!slug"
          maxlength="128"
        />
        <ErrorNotice
          v-if="schoolFailure"
          :code="errorCode(schoolFailure.error.value)"
          @retry="schoolFailure.refetch()"
        />
        <p v-else-if="!slug && !schools.isPending.value && !profile.isPending.value" class="muted">
          {{ t('browse.noSchool') }}
        </p>
        <template v-else-if="picker.trim()">
          <p v-if="searching" class="muted" role="status">{{ t('common.loading') }}</p>
          <ErrorNotice
            v-else-if="matches.error.value"
            :code="errorCode(matches.error.value)"
            @retry="matches.refetch()"
          />
          <ul v-else-if="matches.data.value?.length" class="group">
            <li v-for="row in matches.data.value" :key="row.id" class="group-row">
              <span class="group-body">
                <bdi class="group-title">{{ row.name }}</bdi>
                <bdi class="group-detail">{{ row.detail }}</bdi>
              </span>
              <button
                class="btn btn-sm"
                type="button"
                :aria-pressed="compare.has(kind, row.short_code)"
                :disabled="entries.length >= compare.max && !compare.has(kind, row.short_code)"
                @click="add(row)"
              >
                {{ t(compare.has(kind, row.short_code) ? 'compare.added' : 'compare.add') }}
              </button>
            </li>
          </ul>
          <p v-else class="muted" role="status">{{ t('search.noMatch') }}</p>
        </template>
      </section>

      <section v-if="!entries.length" class="card">
        <EmptyState :icon="Scale" :text="t('compare.empty')" :hint="t('compare.emptyHint')" heading>
          <RouterLink
            class="btn btn-sm"
            :to="withFilters(kind === 'course' ? '/courses' : '/teachers', { school: slug })"
          >
            {{ t(kind === 'course' ? 'compare.browseCourses' : 'compare.browseTeachers') }}
          </RouterLink>
        </EmptyState>
      </section>

      <template v-else>
        <ErrorNotice
          v-if="summaryQuery.error.value"
          :code="errorCode(summaryQuery.error.value)"
          @retry="summaryQuery.refetch()"
        />
        <div class="comparison">
        <section v-if="series.length" class="card stack">
          <h2 class="d-title">{{ t('compare.radarTitle') }}</h2>
          <RadarChart :axes="axes" :series="series" />
        </section>

        <section class="card stack">
          <h2 class="d-title">{{ t('compare.tableTitle') }}</h2>
          <div class="table-wrap">
            <table class="compare-table">
              <thead>
                <tr>
                  <th>{{ t('compare.dimension') }}</th>
                  <th v-for="entry in entries" :key="entry.id">
                    <div class="row-between">
                      <RouterLink :to="withFilters(subjectPath(entry.kind, entry.short_code), { school: entry.school })">
                        <bdi>{{ entry.name }}</bdi>
                      </RouterLink>
                      <button
                        type="button"
                        class="btn btn-icon btn-quiet"
                        :aria-label="t('common.remove')"
                        @click="compare.remove(entry.kind, entry.short_code)"
                      >
                        <X :size="14" />
                      </button>
                    </div>
                  </th>
                </tr>
              </thead>
              <tbody v-if="canRead">
                <tr>
                  <th>{{ t('compare.sampleCount') }}</th>
                  <td v-for="row in rows" :key="row.item.id">
                    {{ row.count == null ? '—' : format.number(row.count) }}
                  </td>
                </tr>
                <tr v-for="(axis, idx) in axes" :key="axis">
                  <th>{{ axis }}</th>
                  <td v-for="row in rows" :key="row.item.id">
                    {{ row.averages?.[dimensionNames[idx]!] != null ? $n(row.averages[dimensionNames[idx]!]!, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) : row.count ? t('browse.levelNone') : '—' }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        </div>
      </template>

      <section v-if="kind === 'course' && recent.data.value?.length" class="section stack-sm">
        <div class="row-between">
          <h2 class="d-title">{{ t('compare.recentCourses') }}</h2>
          <button class="btn btn-sm" :disabled="clearRecent.isPending.value" @click="confirmClear">
            {{ t('compare.clearRecent') }}
          </button>
        </div>
        <ErrorNotice v-if="clearRecent.error.value" :code="errorCode(clearRecent.error.value)" :retryable="false" />
        <ul class="group">
          <li v-for="course in recent.data.value" :key="course.course_id" class="group-row">
            <RouterLink class="group-body" :to="withFilters(subjectPath('course', course.short_code), { school: course.school })">
              <span class="group-title">{{ course.name }}</span>
              <span class="group-detail">
                {{ [course.course_code, course.department].filter(Boolean).join(' · ') }}
              </span>
            </RouterLink>
            <button
              class="btn btn-sm"
              type="button"
              :aria-pressed="compare.has('course', course.short_code)"
              :disabled="entries.length >= compare.max && !compare.has('course', course.short_code)"
              @click="
                compare.toggle({
                  kind: 'course',
                  school: course.school,
                  short_code: course.short_code,
                  id: course.course_id,
                  name: course.name,
                })
              "
            >
              {{
                compare.has('course', course.short_code)
                  ? t('compare.added')
                  : t('compare.add')
              }}
            </button>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>

<style scoped>
.compare-page, [role="tabpanel"] { min-width: 0; grid-template-columns: minmax(0, 1fr); }
.range .select { width: auto; max-width: min(100%, 16rem); }
.picker { padding: .875rem; }
.table-wrap { min-width: 0; overflow-x: auto; container-type: inline-size; }
.compare-table { width: 100%; border-collapse: collapse; font-size: 0.875rem; }
.compare-table th,
.compare-table td { padding: 0.625rem 0.75rem; border-block-end: 0.5px solid var(--separator); text-align: start; }
.comparison { display: grid; min-width: 0; gap: 1rem; }
.comparison > * { min-width: 0; }
.compare-table :is(td, th) { min-inline-size: 8rem; overflow-wrap: anywhere; }
.compare-table th:first-child { position: sticky; inset-inline-start: 0; background: var(--surface); min-inline-size: 6rem; max-inline-size: 8rem; z-index: 1; }
@container (max-width: 17rem) {
  .compare-table th:first-child { position: static; }
  .compare-table :is(th, td) { padding-inline: .5rem; }
}
.compare-page .group-row { flex-wrap: wrap; gap: .5rem; }
.compare-page .group-body { flex: 1 1 10rem; overflow-wrap: anywhere; }
.compare-page .group-row .btn { max-inline-size: 100%; margin-inline-start: auto; white-space: normal; }
@media (min-width: 1100px) {
  .comparison:has(> :nth-child(2)) { grid-template-columns: minmax(17rem, 1fr) minmax(0, 2fr); align-items: start; }
}
</style>
