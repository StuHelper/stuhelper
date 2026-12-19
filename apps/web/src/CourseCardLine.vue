<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { hue } from './catalog'

const props = defineProps<{
  name: string
  code?: string
  credits?: number | null
  department?: string
  categoryId?: string
  category?: string
}>()
const { t, n } = useI18n()
const facts = computed(() =>
  [
    props.code,
    props.credits == null ? '' : t('catalog.credits', { credits: n(props.credits) }),
    props.department,
  ]
    .filter(Boolean)
    .join(' \u00b7 '),
)
</script>
<template>
  <span class="course-card">
    <span class="course-card-top">
      <strong class="truncate">{{ name }}</strong>
      <span
        v-if="category"
        class="tag tag-hue course-card-tag"
        :style="{ '--hue': hue(categoryId || category) }"
        >{{ category }}</span
      >
    </span>
    <span v-if="facts" class="course-card-facts subtle small">
      <span class="truncate">{{ facts }}</span>
    </span>
  </span>
</template>
<style scoped>
.course-card {
  display: grid;
  flex: 1;
  gap: 0.125rem;
  min-width: 0;
  text-align: start;
}
.course-card-top,
.course-card-facts {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  min-width: 0;
}
.course-card-tag {
  flex: none;
}
</style>
