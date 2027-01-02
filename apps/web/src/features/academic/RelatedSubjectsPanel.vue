<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useFormat } from '@stuhelper/vue-core'
import EmptyState from '../../shared/ui/EmptyState.vue'
import { subjectPath } from './paths'
import type { Kind, Schema } from './api'

defineProps<{ kind: Kind; items: (Schema['Course'] | Schema['Teacher'])[] }>()
const { t, locale } = useI18n()
const format = useFormat()
</script>

<template>
  <EmptyState
    v-if="!items.length"
    :text="t(kind === 'course' ? 'academic.subject.noTeachers' : 'academic.subject.noCourses')"
  />
  <ul v-else class="grid related teacher-compare-grid">
    <li v-for="item in items" :key="item.id" class="card stack-sm teacher-compare-card">
      <div v-if="kind === 'course'" class="row teacher-compare-head">
        <RouterLink class="card-title" :to="subjectPath('teacher', item)">
          {{ item.name }}
        </RouterLink>
        <span v-if="'title' in item" class="small muted">{{ item.title }}</span>
      </div>
      <template v-else>
        <RouterLink class="card-title" :to="subjectPath('course', item)">
          {{ ('localized_names' in item && item.localized_names?.[locale]) || item.name }}
        </RouterLink>
        <span v-if="'credits' in item" class="small muted">
          {{
            item.credits === null
              ? t('academic.subject.creditsUnknown')
              : t('academic.subject.credits', { credits: format.number(item.credits) })
          }}
        </span>
      </template>
    </li>
  </ul>
</template>
<style scoped>
.related { list-style: none; }
.teacher-compare-head { justify-content: space-between; align-items: center; gap: .5rem; }
</style>
