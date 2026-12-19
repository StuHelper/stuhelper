<script setup lang="ts">
import { useCapabilities } from '@stuhelper/vue-core'
import StatisticsPanel from './StatisticsPanel.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import SideDrawer from '../../shared/ui/SideDrawer.vue'
import { useDetail, type Kind } from './api'
import { subjectPath } from './paths'

const props = defineProps<{ kind: Kind; id?: string; name?: string; note?: string }>()
defineEmits<{ close: [] }>()
const { has } = useCapabilities()
const { t, n } = useI18n()
const { entry, course, teacher, data, related, error, refetch } = useDetail(props.kind, () => props.id)
const biography = computed(() => teacher.value?.bio || course.value?.description)
const subtitle = computed(() => {
  const c = course.value
  if (!data.value) return props.note
  return [
    c?.course_code || teacher.value?.title,
    data.value.department?.name,
    c && c.credits !== null ? t('academic.subject.credits', { credits: n(c.credits) }) : '',
  ]
    .filter(Boolean)
    .join(' · ')
})
</script>

<template>
  <SideDrawer :open="!!id" :title="entry?.name || name || ''" :note="subtitle" @close="$emit('close')">
    <div v-if="error" class="notice notice-error" role="alert">
      <span>{{ t('browse.quickViewUnavailable') }}</span>
      <button class="btn btn-sm" type="button" @click="refetch()">
        {{ t('common.retry') }}
      </button>
    </div>
    <p v-if="biography" class="muted small">
      {{ biography }}
    </p>
    <div v-if="!entry && !error" class="skeleton quick-skeleton" aria-busy="true">
      <span class="visually-hidden">{{ t('common.loading') }}</span>
      <span class="block-tall" aria-hidden="true" />
    </div>
    <StatisticsPanel
      v-if="has('reviews') && entry && data"
      quick
      :kind="kind"
      :name="entry.name"
      :target-id="entry.id"
      :school-id="data.school.slug"
    />
    <section v-if="related?.length" class="stack-sm">
      <h3 class="d-title">
        {{ t(kind === 'course' ? 'browse.instructors' : 'browse.taughtCourses') }}
      </h3>
      <ul class="links">
        <li v-for="p in related" :key="p.id">
          <RouterLink :to="subjectPath(kind === 'course' ? 'teacher' : 'course', p)">
            {{ p.name }}
          </RouterLink>
        </li>
      </ul>
    </section>
    <template #footer>
      <RouterLink v-if="id" class="btn btn-primary" :to="subjectPath(kind, entry ?? id)">
        {{ t('browse.viewDetails') }}
      </RouterLink>
    </template>
  </SideDrawer>
</template>
<style scoped>
.links { display: flex; flex-wrap: wrap; gap: .25rem 1rem; font-size: .9375rem; }
</style>
