<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { hue, type Schema } from './catalog'

const props = defineProps<{
  rows: Schema['CourseItem'][]
  info: Schema['Structure']
  compact?: boolean
}>()
const { t, n } = useI18n()
const dash = '\u2014'
const entries = computed(() =>
  props.rows.map((course) => {
    const department = props.info.departments.find((d) => d.id === course.department_id)?.name
    const category = props.info.categories.find((c) => c.id === course.category_id)
    const creditsText =
      course.credits === null ? '' : t('catalog.credits', { credits: n(course.credits) })
    const second = props.compact ? creditsText || category?.name : department
    return {
      course,
      department,
      category,
      teachers: course.teachers.map((teacher) => teacher.name).join(' \u00b7 '),
      subtitle: [course.course_code, creditsText].filter(Boolean).join(' \u00b7 '),
      phoneLead: [course.course_code, second].filter(Boolean).join(' \u00b7 '),
    }
  }),
)
</script>
<template>
  <div :class="compact ? 'compact' : 'card flush'">
    <div v-if="!compact" class="line head" aria-hidden="true">
      <span
        v-for="label in ['course', 'department', 'category', 'instructors']"
        :key="label"
        :class="{ dept: label === 'department' }"
        >{{ t('catalog.' + label) }}</span
      >
    </div>
    <ul>
      <li
        v-for="{ course, category, teachers, department, subtitle, phoneLead } in entries"
        :key="course.id"
      >
        <RouterLink class="line" :class="{ compact }" :to="'/courses/' + course.short_code">
          <span class="main">
            <strong class="name truncate">{{ course.name }}</strong>
            <span v-if="subtitle" class="subtle truncate">{{ subtitle }}</span>
            <span v-if="phoneLead" class="subtle phone"
              ><span class="truncate">{{ phoneLead }}</span></span
            >
          </span>
          <template v-if="!compact">
            <span class="cell small truncate dept" :class="{ none: !department }">{{
              department || dash
            }}</span>
            <span class="cell"
              ><span
                v-if="category"
                class="tag tag-hue"
                :style="{ '--hue': hue(category.id) }"
                :title="category.name"
                >{{ category.name }}</span
              ></span
            >
            <span class="cell small truncate" :class="{ none: !teachers }">{{
              teachers || dash
            }}</span>
          </template>
        </RouterLink>
      </li>
    </ul>
  </div>
</template>
<style scoped>
.line {
  position: relative;
  display: grid;
  align-items: center;
  gap: 0.75rem;
  min-height: 48px;
  padding: 0.25rem 1rem;
  grid-template-columns: minmax(0, 1fr) 12rem 9rem 10rem;
  color: var(--label);
  font-size: 0.9375rem;
}
.line.compact {
  grid-template-columns: minmax(0, 1fr);
}
li + li .line {
  border-block-start: 0.5px solid var(--separator);
}
.line:hover:not(.head) {
  background: var(--accent-soft);
  text-decoration: none;
}
.line:hover:not(.head) .name {
  color: var(--accent);
}
.head {
  min-height: 34px;
  padding-block: 0.25rem;
  border-block-end: 0.5px solid var(--separator);
  color: var(--label-3);
  font-size: 0.8125rem;
}
.main {
  display: grid;
  min-width: 0;
  line-height: 1.3;
}
.name {
  color: var(--label);
  font-size: 0.9375rem;
  font-weight: 550;
}
.main .subtle {
  font-size: 0.75rem;
}
.cell {
  min-width: 0;
  color: var(--label-2);
  font-variant-numeric: tabular-nums;
}
.cell.none {
  color: var(--label-3);
}
.cell .tag {
  display: inline-block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.phone {
  display: none;
}
@media (min-width: 761px) {
  @container (max-width: 48rem) {
    .line:not(.compact) {
      grid-template-columns: minmax(0, 1fr) 9rem 9rem;
    }
    .dept {
      display: none;
    }
  }
}
@media (max-width: 760px) {
  .line,
  .line.compact {
    grid-template-columns: minmax(0, 1fr);
    padding: 0.5rem 0.875rem;
  }
  .head,
  .cell {
    display: none;
  }
  .main > .subtle.truncate:not(.phone) {
    display: none;
  }
  .phone {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 0;
  }
  .name {
    white-space: normal;
  }
}
</style>
