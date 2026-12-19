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
const entries = computed(() =>
  props.rows.map((course) => ({
    course,
    department: props.info.departments.find((d) => d.id === course.department_id)?.name,
    category: props.info.categories.find((c) => c.id === course.category_id),
    teachers: course.teachers.map((teacher) => teacher.name).join(' · '),
    subtitle: [
      course.course_code,
      course.credits === null
        ? t('catalog.creditsUnknown')
        : t('catalog.credits', { credits: n(course.credits) }),
    ]
      .filter(Boolean)
      .join(' · '),
  })),
)
</script>
<template>
  <div :class="compact ? 'compact' : 'card flush'">
    <div v-if="!compact" class="line head" aria-hidden="true">
      <span
        v-for="label in ['course', 'department', 'category', 'instructors', 'shortCode']"
        :key="label"
        >{{ t('catalog.' + label) }}</span
      >
    </div>
    <ul>
      <li v-for="{ course, category, teachers, department, subtitle } in entries" :key="course.id">
        <RouterLink class="line" :to="'/courses/' + course.short_code">
          <span class="group-body">
            <strong>{{ course.name }}</strong>
            <span class="subtle">{{ subtitle }}</span>
            <span class="subtle phone">{{
              [compact ? '' : department, category?.name, teachers].filter(Boolean).join(' · ')
            }}</span>
          </span>
          <span class="cell">{{ department }}</span>
          <span class="cell"
            ><span v-if="category" class="catalog-badge" :style="{ '--hue': hue(category.id) }">{{
              category.name
            }}</span></span
          >
          <span class="cell">{{ teachers }}</span>
          <bdi class="mono subtle">{{ course.short_code }}</bdi>
        </RouterLink>
      </li>
    </ul>
  </div>
</template>
<style scoped>
.line {
  display: grid;
  align-items: center;
  gap: 0.75rem;
  min-height: 52px;
  padding: 0.5rem 1rem;
  grid-template-columns: minmax(0, 2fr) minmax(0, 1.2fr) minmax(0, 1fr) minmax(0, 1.3fr) 6rem;
  color: var(--label);
  font-size: 0.9375rem;
  overflow-wrap: anywhere;
}
.line strong {
  font-weight: 550;
}
.line:hover:not(.head) {
  background: var(--accent-soft);
  text-decoration: none;
}
.line:hover:not(.head) strong {
  color: var(--accent);
}
.head {
  min-height: 34px;
  border-block-end: 0.5px solid var(--separator);
  color: var(--label-3);
  font-size: 0.8125rem;
}
li + li .line {
  border-block-start: 0.5px solid var(--separator);
}
.cell {
  color: var(--label-2);
  font-size: 0.875rem;
}
.catalog-badge {
  display: inline-block;
  background: color-mix(in srgb, var(--hue) 15%, transparent);
  color: color-mix(in srgb, var(--hue) 50%, var(--label));
}
.phone {
  display: none;
}
.compact .line {
  grid-template-columns: minmax(0, 1fr) auto;
}
.compact .cell {
  display: none;
}
.compact .phone {
  display: block;
}
@media (max-width: 760px) {
  .line {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .head,
  .cell {
    display: none;
  }
  .phone {
    display: block;
  }
}
</style>
