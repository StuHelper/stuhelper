<script setup lang="ts">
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
const { t } = useI18n()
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
const phoneLead = (row: DirectoryItem, compact: boolean) => {
  const second = compact
    ? row.credits === null
      ? category(row)?.name
      : t('academic.subject.credits', { credits: format.value.number(row.credits) })
    : department(row)
  return [row.course_code, second].filter(Boolean).join(' · ')
}
</script>

<template>
  <div v-if="!compact" class="line head" aria-hidden="true">
    <span>{{ t('nav.courses') }}</span>
    <span class="dept">{{ t('browse.department') }}</span>
    <span>{{ t('browse.category') }}</span>
    <span />
  </div>
  <ul>
    <li v-for="r in rows" :key="r.id" class="line" :class="{ compact }">
      <span class="main">
        <RouterLink class="name truncate" :to="coursePath(r)">{{ r.name }}</RouterLink>
        <span class="subtle truncate">{{ sub(r) }}</span>
        <span class="subtle phone">
          <span class="truncate">{{ phoneLead(r, compact) }}</span>
        </span>
      </span>
      <template v-if="!compact">
        <span class="cell small truncate dept">{{ department(r) ?? '' }}</span>
        <span class="cell">
          <RouterLink
            v-if="category(r)"
            :to="coursePath(r)"
            :tabindex="-1"
            class="tag tag-hue"
            :style="{ '--hue': hue(r.category_id ?? '') }"
            :title="category(r)?.name"
          >
            {{ category(r)?.name }}
          </RouterLink>
        </span>
      </template>
      <span class="ops">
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
.line { position: relative; display: grid; align-items: center; gap: .75rem; min-height: 44px; padding: .25rem 1rem; grid-template-columns: minmax(0, 1fr) 12rem 9rem 3rem; }
.line.compact { grid-template-columns: minmax(0, 1fr) 3rem; }
li.line + li.line { border-block-start: .5px solid var(--separator); }
li.line:hover { background: var(--accent-soft); }
.head { min-height: 34px; padding-block: .25rem; border-block-end: .5px solid var(--separator); color: var(--label-3); font-size: .8125rem; }
.main { display: grid; min-width: 0; line-height: 1.3; }
.name { color: var(--label); font-size: .9375rem; font-weight: 550; }
.name::after { content: ""; position: absolute; inset: 0; }
.name:hover { color: var(--accent); text-decoration: none; }
.main .subtle { font-size: .75rem; }
.phone { display: none; }
/* Desktop rows keep two lines (name, then code · credits) at about 44–48px, beside the scan columns. */
li.line { min-height: 48px; padding-block: .25rem; }
.cell { min-width: 0; color: var(--label-2); font-variant-numeric: tabular-nums; }
/* A category stays on one line; a name longer than the column is cut with its full text in the tooltip. */
.cell .tag { position: relative; display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
/* Drop the department column first in a narrow card. */
@media (min-width: 761px) {
  @container (max-width: 50rem) {
    .line:not(.compact) { grid-template-columns: minmax(0, 1fr) 9rem 3rem; }
    .dept { display: none; }
  }
}
.ops { position: relative; z-index: 1; display: flex; justify-content: flex-end; gap: .125rem; }
/* With a mouse the row actions appear on hover or keyboard focus. The quick view stays faintly visible so it can be found. */
@media (hover: hover) {
  .ops .btn { opacity: 0; transition: opacity .15s, background-color .2s, color .2s; }
  .ops .btn.peek { opacity: .7; }
  li.line:hover .ops .btn, li.line:focus-within .ops .btn, .ops .btn[aria-pressed="true"] { opacity: 1; }
}
@media (max-width: 760px) {
  .line, .line.compact { grid-template-columns: minmax(0, 1fr) auto; }
  .head, .cell { display: none; }
  .phone { display: flex; align-items: center; gap: .5rem; min-width: 0; }
  .main > .subtle.truncate:not(.phone) { display: none; }
  .name { white-space: normal; }
  .line { padding: .5rem .875rem; }
  .ops .btn { opacity: 1; }
  .ops .desk { display: none; }
}
</style>
