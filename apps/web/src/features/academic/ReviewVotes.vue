<script setup lang="ts">
import { ref } from 'vue'
import { ThumbsDown, ThumbsUp } from 'lucide-vue-next'
import type { Review } from './api'
import { useI18n } from 'vue-i18n'
import { useFormat } from '@stuhelper/vue-core'

const props = defineProps<{ review: Pick<Review, 'my_vote' | 'upvotes' | 'downvotes'>; score: number; locked: boolean }>()
const emit = defineEmits<{ vote: [value: -1 | 0 | 1] }>()
const { t } = useI18n()
const format = useFormat()
const popped = ref<1 | -1 | 0>(0)
function vote(value: 1 | -1) {
  popped.value = props.review.my_vote === value ? 0 : value
  emit('vote', popped.value)
}
</script>

<template>
  <div
    class="vote-pill"
    role="group"
    :aria-label="t('academic.review.votes')"
  >
    <button
      class="vote up"
      type="button"
      :aria-pressed="review.my_vote === 1"
      :aria-label="t('academic.review.upvote', { count: format.number(review.upvotes) })"
      :title="t('academic.review.upvote', { count: format.number(review.upvotes) })"
      :disabled="locked"
      :data-pop="popped === 1 || undefined"
      @click="vote(1)"
      @animationend="popped = 0"
    >
      <ThumbsUp aria-hidden="true" /><span class="vote-count">{{ format.number(review.upvotes) }}</span>
    </button>
    <span
      class="vote-score"
      :class="score > 0 ? 'positive' : score < 0 ? 'negative' : 'zero'"
      :aria-label="t('academic.review.score', { count: format.number(score) })"
    >{{ format.number(score) }}</span>
    <button
      class="vote down"
      type="button"
      :aria-pressed="review.my_vote === -1"
      :aria-label="t('academic.review.downvote', { count: format.number(review.downvotes) })"
      :title="t('academic.review.downvote', { count: format.number(review.downvotes) })"
      :disabled="locked"
      :data-pop="popped === -1 || undefined"
      @click="vote(-1)"
      @animationend="popped = 0"
    >
      <ThumbsDown aria-hidden="true" /><span class="vote-count">{{ format.number(review.downvotes) }}</span>
    </button>
  </div>
</template>

<style scoped>
.vote-pill { display: inline-flex; align-items: center; gap: .375rem; margin-inline-start: auto; }
/* Each outlined button shows a count. The active button and icon fill in. */
.vote { --vote: var(--success); position: relative; display: inline-flex; align-items: center; gap: .3125rem; height: 28px; padding-inline: .5rem; border: 1.5px solid color-mix(in srgb, var(--vote) 70%, transparent); border-radius: 6px; background: transparent; color: var(--vote); font: inherit; font-size: .8125rem; font-weight: 600; font-variant-numeric: tabular-nums; cursor: pointer; transition: background-color .15s, color .15s, border-color .15s; }
.vote.down { --vote: var(--danger); }
.vote svg { width: 15px; height: 15px; }
.vote:hover:not(:disabled) { border-color: var(--vote); background: color-mix(in srgb, var(--vote) 12%, transparent); }
.vote:focus-visible { outline: 3px solid color-mix(in srgb, var(--accent-fill) 55%, transparent); outline-offset: 1px; }
/* In dark mode the selected fill is the bright green or red, so the label turns dark to keep 4.5:1. */
.vote[aria-pressed="true"] { border-color: var(--vote); background: var(--vote); color: light-dark(#fff, #161617); }
.vote[aria-pressed="true"]:hover:not(:disabled) { background: color-mix(in srgb, var(--vote) 88%, #000); }
.vote[aria-pressed="true"] svg { fill: currentColor; stroke-width: 1.75; }
.vote:disabled { opacity: .5; cursor: default; }
.vote-count { min-width: 1ch; }
.vote-score { min-width: 2ch; color: var(--label); font-size: .875rem; line-height: 1; font-weight: 700; font-variant-numeric: tabular-nums; text-align: center; }
.vote-score.zero { color: var(--label-3); }
.vote-score.positive { color: var(--success); }
.vote-score.negative { color: var(--danger); }
@media (max-width: 600px) {
  .vote { height: 28px; padding-inline: .4375rem; }
}
@media (pointer: coarse) {
  .vote-pill { gap: .5rem; }
  .vote { height: auto; min-block-size: 40px; padding-inline: .625rem; border-radius: 10px; }
}
</style>
