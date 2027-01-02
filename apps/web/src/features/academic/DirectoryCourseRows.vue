<script setup lang="ts">
import FavoriteButton from '../favorites/FavoriteButton.vue'
import RatingLevel from './ratings/RatingLevel.vue'
import { recommendationLevel } from './ratings/levels'
import { useCapabilities } from '@stuhelper/vue-core'
import { coursePath } from './paths'
import { hue } from '../../shared/hue'
import { Eye } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useFormat } from '@stuhelper/vue-core'
import RowMore from '../../shared/ui/RowMore.vue'
import type { Schema } from './api'

type DirectoryItem = Schema['CourseItem']
const props = defineProps<{
  rows: readonly DirectoryItem[]
  info: Schema['Structure']
  compact?: boolean
}>()
const emit = defineEmits<{ open: [row: DirectoryItem] }>()
const { has } = useCapabilities()
const { t, locale } = useI18n()
const format = useFormat()
const department = (row: DirectoryItem) =>
  props.info.departments.find((d) => d.id === row.department_id)?.name
const category = (row: DirectoryItem) => props.info.categories.find((c) => c.id === row.category_id)
const sub = (row: DirectoryItem) => {
  return [
    row.course_code,
    row.credits === null
      ? ''
      : t('academic.subject.credits', { credits: format.value.number(row.credits) }),
  ]
    .filter(Boolean)
    .join(' · ')
}
const categoryName = (row: DirectoryItem) => {
  const cat = category(row)
  return cat?.localized_names?.[locale.value] || cat?.name
}
const phoneLead = (row: DirectoryItem, compact: boolean) => {
  const second =
    row.credits == null
      ? compact
        ? categoryName(row)
        : ''
      : t('academic.subject.credits', { credits: format.value.number(row.credits) })
  return [row.course_code, second].filter(Boolean).join(' · ')
}
const level = (row: DirectoryItem) => recommendationLevel[row.recommendation]
const dash = '—'
const reviewText = (n: number) =>
  n ? t('browse.reviewCount', { p0: format.value.number(n) }) : t('browse.noReviews')
</script>

<template>
  <div v-if="!compact" class="line head" :class="{ plain: !has('reviews') }" aria-hidden="true">
    <span>{{ t('nav.courses') }}</span>
    <span class="dept">{{ t('browse.department') }}</span>
    <span>{{ t('browse.category') }}</span>
    <span v-if="has('reviews')">{{ t('browse.recommendation') }}</span>
    <span v-if="has('reviews')">{{ t('browse.reviews') }}</span>
    <span />
  </div>
  <ul>
    <li v-for="r in rows" :key="r.id" class="line" :class="{ compact, plain: !has('reviews') }">
      <span class="main">
        <RouterLink class="name truncate" :to="{ path: coursePath(r), query: { school: info.slug } }">{{ r.localized_names?.[locale] || r.name }}</RouterLink>
        <span class="subtle truncate">{{ sub(r) }}</span>
        <span class="subtle phone">
          <span class="phone-lead">{{ phoneLead(r, compact) }}</span>
          <template v-if="has('reviews')">
            <span class="count">{{ reviewText(r.review_count) }}</span>
            <RatingLevel v-if="level(r)" :level="level(r)" />
          </template>
        </span>
        <span v-if="!compact && department(r)" class="subtle phone-dept">{{ department(r) }}</span>
      </span>
      <template v-if="!compact">
        <span class="cell small truncate dept">{{ department(r) ?? '' }}</span>
        <span class="cell">
          <RouterLink
            v-if="category(r) && !category(r)?.filter_hidden"
            :to="{ path: coursePath(r), query: { school: info.slug } }"
            :tabindex="-1"
            class="tag tag-hue"
            :style="{ '--hue': hue(r.category_id ?? '') }"
            :title="categoryName(r)"
          >
            {{ categoryName(r) }}
          </RouterLink>
          <span v-else-if="category(r)" class="tag">{{ categoryName(r) }}</span>
        </span>
      </template>
      <template v-if="has('reviews')">
        <span class="cell rec" :class="{ none: !level(r) }">
          <RatingLevel v-if="level(r)" :level="level(r)" />
          <template v-else>{{ dash }}</template>
        </span>
        <span v-if="!compact" class="cell small" :class="{ none: !r.review_count }">
          {{ r.review_count ? format.number(r.review_count) : dash }}
        </span>
      </template>
      <span class="ops">
        <FavoriteButton kind="course" :id="r.id" />
        <button
          class="btn btn-sm btn-icon btn-quiet desk peek"
          type="button"
          :aria-label="t('browse.quickViewItem', { p0: r.name })"
          @click="emit('open', r)"
        >
          <Eye aria-hidden="true" />
        </button>
        <RowMore
          phone-only
          :label="t('browse.moreActionsFor', { p0: r.name })"
          :items="[{ label: t('browse.quickView'), icon: Eye, action: () => emit('open', r) }]"
        />
      </span>
    </li>
  </ul>
</template>
<style scoped>
.line { position: relative; display: grid; align-items: center; gap: .75rem; min-height: 44px; padding: .25rem 1rem; grid-template-columns: minmax(0, 1fr) 12rem 9rem 7.5rem 3.5rem 5.25rem; }
.line.compact { grid-template-columns: minmax(0, 1fr) auto 5.25rem; }
.line.plain { grid-template-columns: minmax(0, 1fr) 12rem 9rem 5.25rem; }
.line.compact.plain { grid-template-columns: minmax(0, 1fr) 5.25rem; }
li.line + li.line { border-block-start: .5px solid var(--separator); }
li.line:hover { background: var(--accent-soft); }
.head { min-height: 34px; padding-block: .25rem; border-block-end: .5px solid var(--separator); color: var(--label-3); font-size: .8125rem; }
.main { display: grid; min-width: 0; line-height: 1.3; }
.name { color: var(--label); font-size: .9375rem; font-weight: 550; }
.name::after { content: ""; position: absolute; inset: 0; }
.name:hover { color: var(--accent); text-decoration: none; }
.main .subtle { font-size: .75rem; }
.phone, .phone-dept { display: none; }
/* Desktop rows keep two lines (name, then code · credits) at about 44–48px, beside the scan columns. */
li.line { min-height: 48px; padding-block: .25rem; }
.cell { min-width: 0; color: var(--label-2); font-variant-numeric: tabular-nums; }
.cell.none { color: var(--label-3); }
/* A category stays on one line; a name longer than the column is cut with its full text in the tooltip. */
.cell .tag { position: relative; display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.rec { display: flex; align-items: center; }
/* A narrow card drops the department column first; the name and the rating matter more. Phones have their own layout below. */
@media (min-width: 761px) {
  @container (max-width: 50rem) {
    .line:not(.compact) { grid-template-columns: minmax(0, 1fr) 9rem 7.5rem 3.5rem 5.25rem; }
    .line.plain:not(.compact) { grid-template-columns: minmax(0, 1fr) 9rem 5.25rem; }
    .dept { display: none; }
  }
  @container (max-width: 24rem) { .line.compact .rec { display: none; } }
}
.ops { position: relative; z-index: 1; display: flex; justify-content: flex-end; gap: .125rem; }
/* With a mouse the row actions appear on hover or keyboard focus. The quick view stays faintly visible so it can be found. */
@media (hover: hover) {
  .ops .btn { opacity: 0; transition: opacity .15s, background-color .2s, color .2s; }
  .ops .btn.peek { opacity: .7; }
  li.line:hover .ops .btn, li.line:focus-within .ops .btn, .ops .btn[aria-pressed="true"] { opacity: 1; }
}
@media (max-width: 760px) {
  .line, .line.compact, .line.plain, .line.compact.plain { grid-template-columns: minmax(0, 1fr) auto; }
  .head, .cell, .line.compact .rec { display: none; }
  .phone { display: flex; flex-wrap: wrap; align-items: center; gap: .125rem .375rem; min-width: 0; }
  .phone-lead { white-space: normal; }
  .phone-dept { display: block; white-space: normal; overflow-wrap: anywhere; }
  .main > .subtle.truncate:not(.phone) { display: none; }
  .phone :deep(.d-level) { flex: none; font-size: .75rem; }
  .phone .count { flex: none; }
  .phone .count::before { content: "·" / ""; margin-inline-end: .375rem; }
  .name { white-space: normal; }
  .line { padding: .5rem .875rem; }
  .ops .btn { opacity: 1; }
  .ops .desk { display: none; }
}
</style>
