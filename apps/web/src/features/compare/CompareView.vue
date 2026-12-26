<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Scale, Trash2, X } from 'lucide-vue-next'
import { useAccess } from '../account/access'
import { askConfirm } from '../../shared/ui/confirm'
import { useScopedMutation, errorCode, useFormat, useRuntime, useScopedQuery } from '@stuhelper/vue-core'
import EmptyState from '../../shared/ui/EmptyState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import { subjectPath } from '../academic/paths'
import RadarChart, { type RadarSeries } from './RadarChart.vue'
import { useCompareStore, useRecentCourses } from './state'

const { t } = useI18n()
const format = useFormat()
const { activeSchool, client, sessionEpoch } = useRuntime()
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
const recent = useRecentCourses(() => activeSchool.value)

const summaryQuery = useScopedQuery(
  'compare-summaries',
  async (api) => {
    const items = compare.entries.value
    if (!items.length) return []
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
  () => compare.entries.value.map((e) => `${e.kind}:${e.school}:${e.id}`).join('|'),
)

const axes = computed<[string, string, string, string, string]>(() => [
  t('academic.dimensions.recommendation'),
  t('academic.dimensions.quality'),
  t('academic.dimensions.difficulty'),
  t('academic.dimensions.workload'),
  t('academic.dimensions.grading'),
])

const series = computed<RadarSeries[]>(() =>
  (summaryQuery.data.value ?? []).map(({ item, summary }) => {
    const avg = summary?.averages as Record<string, number | undefined> | undefined
    return {
      id: item.id,
      label: item.name,
      values: [
        avg?.recommendation ?? 0,
        avg?.quality ?? 0,
        avg?.difficulty ?? 0,
        avg?.workload ?? 0,
        avg?.grading ?? 0,
      ],
    }
  }),
)
</script>

<template>
  <div class="compare-page stack-lg appear">
    <PageHeader :title="t('compare.title')" :description="t('compare.description')">
      <template #actions>
        <button
          v-if="compare.entries.value.length"
          class="btn btn-sm"
          type="button"
          @click="compare.clear()"
        >
          <Trash2 :size="14" aria-hidden="true" />
          {{ t('compare.clear') }}
        </button>
      </template>
    </PageHeader>

    <section v-if="!compare.entries.value.length" class="card">
      <EmptyState :icon="Scale" :text="t('compare.empty')" />
    </section>

    <template v-else>
      <ErrorNotice
        v-if="summaryQuery.error.value"
        :code="errorCode(summaryQuery.error.value)"
        @retry="summaryQuery.refetch()"
      />
      <section class="card stack">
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
                <th v-for="entry in compare.entries.value" :key="entry.id">
                  <div class="row-between">
                    <RouterLink :to="subjectPath(entry.kind, entry.short_code)">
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
            <tbody>
              <tr>
                <th>{{ t('compare.sampleCount') }}</th>
                <td v-for="row in summaryQuery.data.value ?? []" :key="row.item.id">
                  {{ format.number(row.summary?.review_count ?? 0) }}
                </td>
              </tr>
              <tr v-for="(axis, idx) in axes" :key="axis">
                <th>{{ axis }}</th>
                <td v-for="s in series" :key="s.id">
                  {{ s.values[idx] ? s.values[idx]!.toFixed(2) : '—' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>

    <section v-if="recent.data.value?.length" class="section stack-sm">
      <div class="row-between">
        <h2 class="d-title">{{ t('compare.recentCourses') }}</h2>
        <button class="btn btn-sm" :disabled="clearRecent.isPending.value" @click="confirmClear">
          {{ t('compare.clearRecent') }}
        </button>
      </div>
      <ErrorNotice v-if="clearRecent.error.value" :code="errorCode(clearRecent.error.value)" :retryable="false" />
      <ul class="group">
        <li v-for="course in recent.data.value" :key="course.course_id" class="group-row">
          <RouterLink class="group-body" :to="`/courses/${course.short_code}`">
            <span class="group-title">{{ course.name }}</span>
            <span class="group-detail">
              {{ [course.course_code, course.department].filter(Boolean).join(' · ') }}
            </span>
          </RouterLink>
          <button
            class="btn btn-sm"
            type="button"
            :aria-pressed="compare.has('course', course.short_code)"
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
</template>

<style scoped>
.table-wrap { overflow-x: auto; }
.compare-table { width: 100%; border-collapse: collapse; font-size: 0.875rem; }
.compare-table th,
.compare-table td { padding: 0.625rem 0.75rem; border-block-end: 0.5px solid var(--separator); text-align: start; }
</style>
