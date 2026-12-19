<script setup lang="ts">
import { BookX, UserX } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import EmptyState from '../../shared/ui/EmptyState.vue'
import { useCapabilities } from '@stuhelper/vue-core'

// A missing course or teacher is an ordinary empty result, not a fault: a neutral page with the
// way back to the directory and, as a secondary step, search. Network and service errors keep
// the red ErrorNotice with its retry button.
const props = defineProps<{ kind: 'course' | 'teacher' }>()
const { t } = useI18n()
// Search is an optional module; with it switched off the page offers only the directory (CAP-01).
const available = useCapabilities()
const directory = props.kind === 'course' ? '/courses' : '/teachers'
</script>

<template>
  <EmptyState
    class="subject-missing"
    heading
    :icon="kind === 'course' ? BookX : UserX"
    :text="t(kind === 'course' ? 'academic.subject.courseMissing' : 'academic.subject.teacherMissing')"
    :hint="t('academic.subject.missingHint')"
  >
    <div class="row">
      <RouterLink class="btn btn-primary" :to="directory">
        {{
          t(
            directory === '/courses'
              ? 'academic.subject.browseCourses'
              : 'academic.subject.browseTeachers',
          )
        }}
      </RouterLink>
      <RouterLink v-if="available.has('search')" class="btn" to="/search">
        {{ t('common.search') }}
      </RouterLink>
    </div>
  </EmptyState>
</template>
<style scoped>
.subject-missing { padding-block: 3rem; }
.subject-missing :deep(.empty) { color: var(--label); font-size: 1.0625rem; font-weight: 600; }
.subject-missing .row { justify-content: center; margin-block-start: .375rem; }
</style>
