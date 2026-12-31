<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { dimensions, type Band } from './api'
import { useRatingText } from './presentation'
import RatingIcon from './RatingIcon.vue'

const props = withDefaults(defineProps<{ bands: Band[]; schoolId?: string; samples?: boolean; compact?: boolean; inline?: boolean; bars?: boolean; mini?: boolean; showCourses?: boolean }>(), { schoolId: undefined, samples: true, compact: false, bars: false, mini: false, showCourses: false })
const { t, n } = useI18n()
const text = useRatingText()
// The meter takes the colour of the verdict. Difficulty and workload are not good or bad,
// so they share one neutral tone, as their icons do.
const meterTones = ['var(--danger)', 'var(--warning)', 'var(--c-gray)', 'var(--success)', 'var(--success)']
function fill(band: Band) {
  const ratio = ((band.average ?? band.level) - 1) / 4
  return 6 + Math.max(0, Math.min(1, ratio)) * 94
}
const meter = (index: number) => (['difficulty', 'workload'].includes(dimensions[index] ?? '') ? 'var(--c-indigo)' : meterTones[(props.bands[index]?.level ?? 1) - 1])
</script>

<template>
  <p v-if="!bands.some((band) => band.level)" class="subtle">{{ t('academic.ratings.insufficient') }}</p>
  <dl
    v-else
    class="bands"
    :class="{ compact, inline, bars, mini }"
  >
    <div
      v-for="(name, index) in dimensions"
      :key="name"
      class="band"
      :title="(bars || mini) && (bands[index]?.level ?? 0) > 0 ? text(index, bands[index]?.level ?? 0) : undefined"
    >
      <dt>{{ text(index, 0) }}</dt>
      <dd>
        <template v-if="(bands[index]?.level ?? 0) > 0">
          <span
            class="band-value"
            :title="text(index, bands[index]?.level ?? 0)"
          >
            <RatingIcon
              :dimension="index"
              :level="bands[index]?.level ?? 0"
            />
            <span class="band-word">{{ text(index, bands[index]?.level ?? 0) }}</span>
          </span>
          <span
            v-if="!bars && !mini"
            class="band-meter"
            :style="{ '--meter': meter(index) }"
            aria-hidden="true"
          >
            <i
              v-for="level in 5"
              :key="level"
              :class="{ on: level <= (bands[index]?.level ?? 0) }"
            />
          </span>
        </template>
        <span
          v-else
          class="muted"
        >{{ t('academic.ratings.insufficient') }}</span>
        <span
          v-if="(bars || mini) && bands[index]?.level"
          class="band-bar"
          :style="{ '--meter': meter(index) }"
          aria-hidden="true"
        >
          <i :style="{ inlineSize: `${fill(bands[index])}%` }" />
        </span>
        <small v-if="bars && bands[index]?.level && bands[index]?.average != null" class="subtle">
          {{ t('academic.ratings.summary', { count: n(bands[index].samples), average: n(bands[index].average, { maximumFractionDigits: 2 }) }) }}
        </small>
        <small
          v-else-if="samples"
          class="subtle"
        >{{ showCourses ? t('academic.ratings.samples', { samples: n(bands[index]?.samples ?? 0), courses: n(bands[index]?.courses ?? 0) }) : t('academic.ratings.samplesOnly', { samples: n(bands[index]?.samples ?? 0) }) }}</small>
      </dd>
    </div>
  </dl>
</template>

<style scoped>
.bands { display: grid; gap: .625rem; grid-template-columns: repeat(2, minmax(0, 1fr)); }
.band:first-child { grid-column: 1 / -1; }
@media (min-width: 720px) { .bands { grid-template-columns: repeat(5, minmax(0, 1fr)); } .band:first-child { grid-column: auto; } }
.band { min-inline-size: 0; overflow-wrap: anywhere; display: grid; gap: .375rem; padding: .875rem 1rem; border-radius: var(--radius); background: var(--surface); box-shadow: var(--shadow-card); }
.band dt { color: var(--label-3); font-size: .8125rem; }
.band dd { display: grid; gap: .375rem; font-weight: 600; }
.band-value { display: flex; align-items: center; gap: .375rem; }
.band-meter { display: grid; grid-template-columns: repeat(5, 1fr); gap: 3px; }
.band-meter i { height: 4px; border-radius: var(--pill); background: var(--fill-strong); transition: background-color .3s; }
.band-meter i.on { background: var(--meter, var(--accent-fill)); }
/* Lit segments fill one after another when the ratings appear. */
.band-meter i.on { transform-origin: left; animation: band-fill .5s var(--ease-out) both; }
[dir="rtl"] .band-meter i.on { transform-origin: right; }
.band-meter i:nth-child(2) { animation-delay: .06s; }
.band-meter i:nth-child(3) { animation-delay: .12s; }
.band-meter i:nth-child(4) { animation-delay: .18s; }
.band-meter i:nth-child(5) { animation-delay: .24s; }
@keyframes band-fill { from { transform: scaleX(0); opacity: .3; } }
.band small { font-weight: 400; }
.compact { gap: .375rem; }
.compact .band { gap: .25rem; padding: .5rem .75rem; background: var(--fill); box-shadow: none; border-radius: var(--radius-sm); }
.compact .band-meter { display: none; }
/* Use full bars on rating cards and mini bars in the term grid. Long labels wrap in their own column. */
.bars { container-type: inline-size; grid-template-columns: minmax(0, 1fr); gap: .625rem; }
.mini { display: grid; gap: .375rem; grid-template-columns: minmax(0, 1fr); container-type: inline-size; }
:is(.bars, .mini) .band, :is(.bars, .mini) .band:first-child { grid-column: auto; display: grid; grid-template-columns: minmax(0, 6rem) minmax(2rem, 1fr) minmax(0, auto); align-items: center; gap: .125rem .625rem; padding: 0; background: none; box-shadow: none; }
:is(.bars, .mini) .band dt { grid-column: 1; grid-row: 1; color: var(--label-2); font-size: .8125rem; line-height: 1.3; overflow-wrap: break-word; }
:is(.bars, .mini) .band dd { display: contents; font-size: .8125rem; font-weight: 400; }
:is(.bars, .mini) .band-value { grid-column: 3; grid-row: 1; color: var(--label); font-size: .8125rem; font-weight: 550; line-height: 1.4; overflow-wrap: anywhere; }
:is(.bars, .mini) .band-value :deep(svg) { display: none; }
:is(.bars, .mini) .band > dd > .muted { grid-column: 3; grid-row: 1; font-size: .8125rem; overflow-wrap: anywhere; }
.band-bar { grid-column: 2; grid-row: 1; display: block; height: 6px; border-radius: var(--pill); background: var(--fill-strong); overflow: hidden; }
.band-bar i { display: block; height: 100%; border-radius: inherit; background: var(--meter, var(--accent-fill)); transform-origin: left; animation: band-fill .5s var(--ease-out) both; }
[dir="rtl"] .band-bar i { transform-origin: right; }
/* Animate changes in bar length. */
.band-bar i { transition: inline-size .35s var(--ease-out), background-color .35s; }
.bars .band, .bars .band:first-child { grid-template-columns: minmax(0, 6rem) minmax(2rem, 1fr) minmax(0, 6rem) minmax(0, 9rem); }
.bars .band small { grid-column: 4; text-align: end; font-size: .8125rem; color: var(--label-2); font-variant-numeric: tabular-nums; }
@container (max-width: 30rem) {
  .bars .band, .bars .band:first-child { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
  .bars .band-value, .bars .band > dd > .muted { grid-column: 2; justify-content: end; text-align: end; }
  .bars .band-bar { grid-column: 1 / -1; grid-row: 2; }
  .bars .band small { grid-column: 1 / -1; grid-row: 3; }
}
.mini .band dt { font-size: .75rem; }
.mini .band-value { font-size: .75rem; line-height: 1.35; }
.mini .band-bar { height: 4px; background: var(--surface); }
/* Narrow cards place each full-width bar below its name and level. */
/* The word sits explicitly in the second column here, so no implicit third column appears. */
@container (max-width: 15rem) {
  .mini .band, .mini .band:first-child { grid-template-columns: repeat(2, minmax(0, 1fr)); row-gap: .1875rem; }
  .mini .band-value, .mini .band > dd > .muted { grid-column: 2; grid-row: 1; }
  .mini .band-bar { grid-column: 1 / -1; grid-row: 2; }
}
/* Inline mode uses five compact labels. */
.inline { display: flex; flex-wrap: wrap; gap: .25rem .875rem; }
.inline .band { display: flex; flex-wrap: wrap; align-items: center; gap: .375rem; padding: 0; background: none; box-shadow: none; }
.inline .band dt { font-size: .75rem; }
.inline .band dd { font-size: .8125rem; font-weight: 550; }
.inline .band-meter { display: none; }
.inline :deep(svg) { width: .9375rem; height: .9375rem; }
/* Wrap whole dimensions on narrow cards so level names stay visible. */
.inline { container-type: inline-size; }
@container (max-width: 30rem) {
  .inline { gap: .25rem .625rem; }
  .inline .band { gap: .1875rem; overflow-wrap: anywhere; }
  .inline .band dt { font-size: .6875rem; }
  .inline .band dd { font-size: .75rem; }
}
</style>
