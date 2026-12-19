<script setup lang="ts">
import { toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { dimensions } from './api'
import { useRatingText } from './presentation'
import RatingIcon from './RatingIcon.vue'

// One radio group per dimension. Level 0 means not chosen yet; publishing needs all five.
const props = defineProps<{ schoolId: string; disabled?: boolean }>()
const ratings = defineModel<number[]>({ required: true })
const text = useRatingText(toRef(props, 'schoolId'))
const { t } = useI18n()

function choose(index: number, level: number) {
  const next = ratings.value.slice()
  next[index] = level
  ratings.value = next
}
</script>

<template>
  <!-- Each dimension is one row: the name in a fixed-width column, then five equal segments,
       so the rows line up and the chosen level reads across the whole form. -->
  <div class="rating-input">
    <fieldset
      v-for="(name, index) in dimensions"
      :key="name"
      class="rating-group"
      :disabled="disabled"
    >
      <!-- The group is named after the dimension. A school's level-0 text is the "not enough
           data" wording for summaries, so it cannot serve as the group title. -->
      <legend class="visually-hidden">
        {{ t(`academic.ratings.${name}.label`) }}
      </legend>
      <span
        class="rating-label"
        aria-hidden="true"
      >{{ t(`academic.ratings.${name}.label`) }}</span>
      <div class="rating-options">
        <label
          v-for="level in [1, 2, 3, 4, 5]"
          :key="level"
          class="rating-option"
          :class="{ chosen: ratings[index] === level }"
        >
          <input
            type="radio"
            :name="`rating-${name}`"
            :value="level"
            :checked="ratings[index] === level"
            @change="choose(index, level)"
          >
          <RatingIcon
            :dimension="index"
            :level="level"
            :mono="ratings[index] === level"
          />
          <span class="rating-text">{{ text(index, level) }}</span>
        </label>
      </div>
    </fieldset>
  </div>
</template>

<style scoped>
.rating-input { display: grid; gap: .5rem; container-type: inline-size; }
.rating-group { display: grid; grid-template-columns: 5.5rem minmax(0, 38rem); align-items: center; gap: .75rem; min-width: 0; margin: 0; padding: 0; border: 0; }
.rating-label { color: var(--label); font-size: .875rem; font-weight: 500; }
.rating-options { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 2px; padding: 3px; border-radius: var(--radius-sm); background: var(--fill); }
.rating-option { position: relative; display: flex; align-items: center; justify-content: center; gap: .3125rem; min-width: 0; min-height: 36px; padding: .25rem .375rem; border-radius: calc(var(--radius-sm) - 3px); color: var(--label-2); font-size: .8125rem; text-align: center; cursor: pointer; transition: background-color .2s, color .2s, transform .35s var(--spring); }
.rating-option:hover { background: var(--surface); color: var(--label); }
.rating-option:active { transform: scale(.96); }
.rating-option input { position: absolute; opacity: 0; pointer-events: none; }
.rating-option:focus-within { outline: 3px solid color-mix(in srgb, var(--accent-fill) 55%, transparent); outline-offset: 1px; }
.rating-option.chosen { background: var(--button-fill, var(--accent-fill)); color: var(--on-accent); font-weight: 550; }
.rating-text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
fieldset:disabled .rating-option { opacity: .5; cursor: default; }
/* Narrow forms put the name above the row and the level text under its icon. */
@container (max-width: 34rem) {
  .rating-group { grid-template-columns: minmax(0, 1fr); gap: .375rem; }
  .rating-option { flex-direction: column; gap: .125rem; min-height: 50px; font-size: .6875rem; }
  .rating-option { padding-inline: 3px; }
  /* Long words break where they balance instead of leaving one character alone on the second line. */
  .rating-text { white-space: normal; line-height: 1.2; text-wrap: balance; overflow-wrap: break-word; }
}
/* Five columns no longer fit: three on the first line, two on the second. */
@container (max-width: 17rem) {
  .rating-options { grid-template-columns: repeat(6, minmax(0, 1fr)); }
  .rating-option { grid-column: span 2; }
  .rating-option:nth-child(n + 4) { grid-column: span 3; }
}
@media (pointer: coarse) { .rating-option { min-height: 44px; } }
</style>
