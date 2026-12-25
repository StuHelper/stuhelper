<script setup lang="ts">
import { CalendarPlus, Check, Trash2 } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, useFormat } from '@stuhelper/vue-core'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import {
  useCourseOfferings,
  useEnrollmentMutations,
  useMyEnrollments,
  type CourseClass,
  type TermOffering,
} from './scheduleApi'

const props = defineProps<{
  school: string
  courseId: string
  shortCode: string
}>()
const { t } = useI18n()
const format = useFormat()

const offeringsQuery = useCourseOfferings(
  () => props.school,
  () => props.shortCode,
)
const enrollmentsQuery = useMyEnrollments(() => props.school)
const { add, remove } = useEnrollmentMutations()
const notice = ref('')
const failure = ref('')

const offerings = computed(() => offeringsQuery.data.value ?? [])
const enrollmentByTerm = computed(() => {
  const map = new Map<string, NonNullable<typeof enrollmentsQuery.data.value>[number]>()
  for (const e of enrollmentsQuery.data.value ?? []) {
    if (e.course_id === props.courseId) {
      map.set(e.term_id, e)
    }
  }
  return map
})

async function enroll(offering: TermOffering, cls?: CourseClass) {
  notice.value = ''
  failure.value = ''
  try {
    await add.mutateAsync({
      school: props.school,
      term_id: offering.term_id,
      course_id: props.courseId,
      class_id: cls?.id,
      teacher_ids: cls?.teachers.map((item) => item.id),
    })
    notice.value = t('academic.offerings.added')
  } catch (err) {
    failure.value = errorCode(err)
  }
}

async function drop(enrollmentId: string) {
  notice.value = ''
  failure.value = ''
  try {
    await remove.mutateAsync(enrollmentId)
    notice.value = t('academic.offerings.removed')
  } catch (err) {
    failure.value = errorCode(err)
  }
}
</script>

<template>
  <section v-if="offerings.length" class="card stack offerings-panel">
    <div class="offerings-head">
      <h2>{{ t('academic.offerings.title') }}</h2>
      <RouterLink class="btn btn-sm" to="/me/schedule">
        {{ t('schedule.title') }}
      </RouterLink>
    </div>

    <MutationNotice
      :busy="add.isPending.value || remove.isPending.value"
      :error="failure"
      :uncertain="false"
      :success="notice"
    />

    <div v-for="off in offerings" :key="off.id" class="offering-term stack-sm">
      <div class="offering-term-head">
        <strong>{{ off.term_name }}</strong>
        <template v-if="enrollmentByTerm.get(off.term_id)">
          <StatusTag tone="success">
            <Check aria-hidden="true" class="inline-icon" />
            {{ t('academic.offerings.inSchedule') }}
          </StatusTag>
          <button
            v-if="enrollmentByTerm.get(off.term_id)?.source === 'manual'"
            type="button"
            class="btn btn-sm btn-ghost"
            :disabled="remove.isPending.value"
            @click="drop(enrollmentByTerm.get(off.term_id)!.id)"
          >
            <Trash2 aria-hidden="true" />
            {{ t('academic.offerings.removeFromSchedule') }}
          </button>
        </template>
        <button
          v-else-if="!off.classes.length"
          type="button"
          class="btn btn-sm btn-primary"
          :disabled="add.isPending.value"
          @click="enroll(off)"
        >
          <CalendarPlus aria-hidden="true" />
          {{ t('academic.offerings.addToSchedule') }}
        </button>
      </div>

      <ul v-if="off.classes.length" class="class-list">
        <li v-for="cls in off.classes" :key="cls.id" class="class-item">
          <div class="class-main">
            <div class="class-title">
              <b>{{ cls.name }}</b>
              <span v-if="cls.class_code" class="subtle">
                {{ t('academic.offerings.classCode', { code: cls.class_code }) }}
              </span>
              <span v-if="cls.campus_name" class="subtle">{{ cls.campus_name }}</span>
              <span v-if="cls.capacity != null" class="subtle">
                {{ t('academic.offerings.capacity', { count: format.number(cls.capacity) }) }}
              </span>
            </div>
            <p v-if="cls.teachers.length" class="small muted">
              {{ cls.teachers.map((x) => x.name).join(' · ') }}
            </p>
            <ul v-if="cls.schedules.length" class="schedule-lines">
              <li v-for="sc in cls.schedules" :key="sc.id" class="small">
                <span>{{ sc.time_text || (sc.start_period && sc.end_period ? t('schedule.periodsRange', { start: sc.start_period, end: sc.end_period }) : '') }}</span>
                <span v-if="sc.location" class="muted"> · {{ sc.location }}</span>
              </li>
            </ul>
          </div>
          <div class="class-action">
            <StatusTag
              v-if="enrollmentByTerm.get(off.term_id)?.class_id === cls.id"
              tone="success"
            >
              {{ t('academic.offerings.inSchedule') }}
            </StatusTag>
            <button
              v-else-if="!enrollmentByTerm.get(off.term_id)"
              type="button"
              class="btn btn-sm btn-primary"
              :disabled="add.isPending.value"
              @click="enroll(off, cls)"
            >
              <CalendarPlus aria-hidden="true" />
              {{ t('academic.offerings.addToSchedule') }}
            </button>
          </div>
        </li>
      </ul>
    </div>
  </section>
</template>

<style scoped>
.offerings-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: .5rem; }
.offering-term-head { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
.class-list { display: grid; gap: .5rem; margin: 0; padding: 0; list-style: none; }
.class-item { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: .75rem; padding: .625rem .75rem; border: 1px solid var(--separator); border-radius: var(--radius-sm); }
.class-main { display: grid; gap: .25rem; min-width: 0; flex: 1 1 14rem; }
.class-title { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
.schedule-lines { margin: 0; padding: 0; list-style: none; display: grid; gap: .125rem; }
.inline-icon { width: 14px; height: 14px; vertical-align: -2px; }
</style>
