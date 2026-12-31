<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, useFormat, useRuntime } from '@stuhelper/vue-core'
import AsyncState from '../../shared/ui/AsyncState.vue'
import { dimensions, useReviewSummary, type Schema, type Kind } from './api'
import RatingBands from './RatingBands.vue'
import { ratingLevel, dimensionNames } from './ratings/levels'
import RatingLevel from './ratings/RatingLevel.vue'
import RatingRadar from './ratings/RatingRadar.vue'
import RatingDistribution from './ratings/RatingDistribution.vue'
import RatingTrend from './ratings/RatingTrend.vue'
import { useRatingText } from './presentation'
import { assessmentMethods } from './assessment'

const props = defineProps<{
  kind: Kind
  schoolId: string
  targetId: string
  name: string
  quick?: boolean
}>()
const { t } = useI18n()
const { sessionEpoch } = useRuntime()
const format = useFormat()
const ratingText = useRatingText('browse')
const summary = useReviewSummary(
  () => props.schoolId,
  props.kind,
  () => props.targetId,
)
const syncedSummary = shallowRef<typeof summary.data.value>()
watch(
  [sessionEpoch, () => props.schoolId, () => props.kind, () => props.targetId],
  () => {
    syncedSummary.value = undefined
  },
  { flush: 'sync' },
)
watch(
  [summary.data, summary.isError],
  ([value, errored]) => {
    if (errored) syncedSummary.value = undefined
    else if (value !== undefined) syncedSummary.value = value
  },
  { immediate: true },
)
const summaryData = computed(() =>
  summary.data.value ?? (summary.isError.value ? undefined : syncedSummary.value),
)
const reviewCount = computed(() =>
  (props.kind === 'teacher' ? summaryData.value?.rated_count : summaryData.value?.review_count) ??
  0,
)
const reviewCountLabel = computed(() =>
  t('academic.stats.reviews', { count: format.value.number(reviewCount.value) }),
)
const recommendation = computed(
  () => ratingLevel(summaryData.value),
)
function bands(stats: Schema['ReviewSummary'] | Schema['ReviewTrend']) {
  return dimensions.map((dim) => ({
    level:
      dim === 'recommendation' && 'recommendation' in stats
        ? recommendation.value
        : recommendation.value
          ? Math.round(stats.averages[dim])
          : 0,
    samples: 'rated_count' in stats ? stats.rated_count : stats.review_count,
    average: stats.averages[dim],
  }))
}
const levels = computed(() =>
  summaryData.value ? bands(summaryData.value).map((item) => item.level) : [],
)
const terms = computed(
  () =>
    summaryData.value?.terms.map((term) => ({
      id: term.term_id,
      name: term.term_name,
      samples: term.review_count,
      dimensions: bands(term),
      rated: !!recommendation.value,
      level: recommendation.value ? Math.round(term.averages.recommendation) : 0,
    })) ?? [],
)
const methods = computed(() =>
  Object.entries(summaryData.value?.assessment_methods ?? {}).map(([method, count]) => ({
    method,
    count,
  })),
)
const weights = computed(() => {
  const buckets = summaryData.value?.distribution.recommendation ?? []
  return buckets.map((count) => (20 * count) / Math.max(1, ...buckets))
})
</script>

<template>
  <!-- One card: the five overall ratings as bars, then a grid of terms
       with the same five bars each. The page stays short. -->
  <section class="card stats">
    <header v-if="!quick" class="stats-head">
      <h2>{{ t(kind === 'course' ? 'academic.stats.title' : 'academic.subject.teacherCourseReviews') }}</h2>
      <span v-if="reviewCount" class="count" :title="reviewCountLabel" :aria-label="reviewCountLabel">
        {{ format.number(reviewCount) }}
      </span>
    </header>
    <p v-if="!quick && kind === 'course'" class="subtle scope">{{ t('academic.stats.courseScope') }}</p>
    <AsyncState
      skeleton="bands"
      :status="summary.isError.value ? 'error' : !summaryData && summary.isPending.value ? 'loading' : 'ready'"
      :error="errorCode(summary.error.value)"
      @retry="summary.refetch()"
    >
      <template v-if="summaryData">
        <!-- The verdict in words first; the charts below give the shape and the trend. -->
        <section v-if="quick && recommendation" class="card verdict appear" :aria-label="ratingText(0, 0)">
          <div class="verdict-main">
            <span class="subtle">{{ ratingText(0, 0) }}</span>
            <RatingLevel class="verdict-level" :level="recommendation" />
            <span class="subtle">
              {{ t('browse.totalReviews', { p0: format.number(reviewCount) }) }}
            </span>
          </div>
          <dl class="verdict-dims">
            <div v-for="(dimension, index) in dimensionNames.slice(1)" :key="dimension">
              <dt>{{ ratingText(index + 1, 0) }}</dt>
              <dd>
                <RatingLevel :level="levels[index + 1] ?? 0" :dim="dimension" />
              </dd>
            </div>
          </dl>
        </section>
        <RatingBands
          v-else-if="recommendation"
          bars
          :bands="bands(summaryData)"
          :school-id="schoolId"
          :samples="false"
        />

        <section v-if="!quick && kind === 'course' && methods.length" class="stats-block">
          <h3>{{ t('academic.assessment.allTerms') }}</h3>
          <dl class="facts">
            <div v-for="{ method, count } in methods" :key="method">
              <dt>
                {{
                  assessmentMethods.some((key) => key === method)
                    ? t(`academic.assessment.methods.${method}`)
                    : method
                }}
              </dt>
              <dd>{{ format.number(count) }}</dd>
            </div>
          </dl>
        </section>

        <div v-if="recommendation" class="charts">
          <RatingRadar :series="[{ name, values: levels }]" />
          <section class="stack-sm">
            <h3 class="d-title">
              {{ t('browse.recommendationDist') }}
            </h3>
            <RatingDistribution :weights="weights" :samples="summaryData.rated_count" :level="recommendation" />
          </section>
          <section v-if="terms.length" class="stack-sm">
            <h3 class="d-title">
              {{ t('browse.trendByTerm') }}
            </h3>
            <RatingTrend :terms="terms" />
          </section>
        </div>
        <p v-else class="subtle">{{ t(reviewCount ? 'academic.stats.fewData' : 'browse.noReviews') }}</p>
        <section v-if="!quick && recommendation && terms.length" class="stats-block">
          <h3>
            {{ t('academic.stats.byTerm') }}
            <span class="subtle">
              {{ t('academic.stats.termsWithData', { count: format.number(terms.length) }) }}
            </span>
          </h3>
          <ul class="term-grid">
            <li v-for="term in terms" :key="term.id" class="term" :class="{ sparse: !term.rated }">
              <span class="term-name">{{ term.name }}</span>
              <span
                class="count"
                :title="t('academic.stats.reviews', { count: format.number(term.samples) })"
                :aria-label="t('academic.stats.reviews', { count: format.number(term.samples) })"
              >
                {{ format.number(term.samples) }}
              </span>
              <RatingBands
                v-if="term.rated"
                class="term-bands"
                mini
                :bands="term.dimensions"
                :school-id="schoolId"
                :samples="false"
              />
              <span v-else class="term-value muted">{{ t('academic.stats.fewData') }}</span>
            </li>
          </ul>
        </section>
      </template>
    </AsyncState>
  </section>
</template>
<style scoped>
.stats { display: grid; gap: .875rem; container-type: inline-size; }
.stats-head { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem .75rem; }
.stats-head h2 { font-size: 1.125rem; }
/* Separate sample counts use neutral pills and tabular numerals. */
.count { display: inline-grid; place-items: center; min-width: 1.5rem; padding: 0 .4375rem; border-radius: var(--pill); background: var(--fill); color: var(--label-2); font-size: .75rem; font-weight: 600; line-height: 1.25rem; font-variant-numeric: tabular-nums; }
.verdict { display: grid; gap: .875rem; grid-template-columns: minmax(0, 11rem) minmax(0, 1fr); align-items: center; }
.verdict-main { display: grid; gap: .25rem; justify-items: start; }
.verdict-level { font-size: 1.375rem; font-weight: 680; white-space: normal; }
.verdict-level :deep(svg) { width: 1.5rem; height: 1.5rem; }
.verdict-dims { display: grid; gap: .5rem .875rem; grid-template-columns: repeat(2, minmax(0, 1fr)); padding-inline-start: .875rem; border-inline-start: .5px solid var(--separator); }
.verdict-dims dt { color: var(--label-3); font-size: .75rem; }
.verdict-dims :deep(.d-level) { white-space: normal; }
@media (max-width: 420px) {
  .verdict { grid-template-columns: minmax(0, 1fr); }
  .verdict-dims { padding-inline-start: 0; padding-block-start: .75rem; border-inline-start: 0; border-block-start: .5px solid var(--separator); }
}
.charts { display: grid; gap: 1rem; grid-template-columns: repeat(auto-fit,minmax(min(100%,17rem),1fr)); align-items: center; }
.charts > * { min-width: 0; }
.scope { margin: -.5rem 0 0; font-size: .75rem; }
.stats-block { display: grid; gap: .5rem; padding-block-start: .875rem; border-block-start: .5px solid var(--separator); }
.stats-block h3 { display: flex; flex-wrap: wrap; align-items: baseline; gap: .25rem .625rem; font-size: .875rem; font-weight: 600; }
.stats-block h3 .subtle { font-size: .75rem; font-weight: 400; }
/* Each term shows its name, sample count and five bands. */
/* The grid fits two cards at 375px. Narrow cards put bars below the labels. */
.term-grid { display: grid; gap: .375rem; grid-template-columns: repeat(auto-fit, minmax(min(100%, 9rem), 1fr)); max-inline-size: 44rem; margin: 0; padding: 0; list-style: none; }
.term-grid:has(> li:nth-child(5)) { max-inline-size: none; }
.term { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-content: start; align-items: center; gap: .375rem .5rem; padding: .5rem .625rem; border-radius: var(--radius-sm); background: var(--fill); }
.term-name { font-size: .8125rem; font-weight: 600; }
.term .count { background: var(--surface); }
.term-bands, .term-value { grid-column: 1 / -1; }
.term-value { font-size: .75rem; }
.term.sparse .term-name { color: var(--label-2); }
</style>
