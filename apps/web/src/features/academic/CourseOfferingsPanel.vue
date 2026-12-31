<script setup lang="ts">
import { CalendarPlus, Check, Trash2 } from 'lucide-vue-next'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, useFormat, useRuntime } from '@stuhelper/vue-core'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import { askConfirm } from '../../shared/ui/confirm'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import {
  useCourseOfferings,
  useEnrollmentMutations,
  useMyEnrollments,
  type CourseClass,
  type TermOffering,
  type UserEnrollment,
} from './scheduleApi'

const props = defineProps<{
  school: string
  courseId: string
  shortCode: string
}>()
const { t } = useI18n()
const { sessionEpoch } = useRuntime()
const format = useFormat()

const offeringsQuery = useCourseOfferings(
  () => props.school,
  () => props.shortCode,
)
const enrollmentsQuery = useMyEnrollments(() => props.school)
const syncedOfferings = shallowRef<typeof offeringsQuery.data.value>()
const syncedEnrollments = shallowRef<typeof enrollmentsQuery.data.value>()
watch(
  [sessionEpoch, () => props.school, () => props.courseId, () => props.shortCode],
  () => {
    syncedOfferings.value = undefined
    syncedEnrollments.value = undefined
  },
  { flush: 'sync' },
)
watch(
  [offeringsQuery.data, offeringsQuery.isError],
  ([value, errored]) => {
    if (errored) syncedOfferings.value = undefined
    else if (value !== undefined) syncedOfferings.value = value
  },
  { immediate: true },
)
watch(
  [enrollmentsQuery.data, enrollmentsQuery.isError],
  ([value, errored]) => {
    if (errored) syncedEnrollments.value = undefined
    else if (value !== undefined) syncedEnrollments.value = value
  },
  { immediate: true },
)
const { add, remove } = useEnrollmentMutations()
const notice = ref('')
const failure = ref('')

const offerings = computed(() =>
  offeringsQuery.data.value ?? (offeringsQuery.isError.value ? [] : syncedOfferings.value ?? []),
)
const failed = computed(() => [offeringsQuery, enrollmentsQuery].find((q) => q.error.value))
const enrollmentsData = computed(() =>
  enrollmentsQuery.data.value ?? (enrollmentsQuery.isError.value ? undefined : syncedEnrollments.value),
)
const enrollments = computed(() => (enrollmentsData.value ?? []).filter((e) => e.course_id === props.courseId))
const enrolled = (termId: string, classId?: string) =>
  enrollments.value.filter((e) => e.term_id === termId && (e.class_id || undefined) === classId)
const busy = computed(() => add.isPending.value || remove.isPending.value || !enrollmentsData.value || !!failed.value)

function formatWeeks(weeks: number[]) {
  const sorted = [...new Set(weeks)].sort((a, b) => a - b)
  const ranges: string[] = []
  let i = 0
  while (i < sorted.length) {
    let end = i
    while (end + 1 < sorted.length && sorted[end + 1] === sorted[end]! + 1) end++
    ranges.push(end === i ? String(sorted[i]) : `${sorted[i]}-${sorted[end]}`)
    i = end + 1
  }
  return ranges.join(', ')
}

function scheduleLabel(sc: CourseClass['schedules'][number]) {
  if (sc.weekday && sc.start_period && sc.end_period && sc.weeks?.length) {
    const day = format.value.date(Date.UTC(2024, 0, sc.weekday, 12), { weekday: 'short' })
    const periods = t('schedule.periodsRange', { start: sc.start_period, end: sc.end_period })
    const weeks = t('schedule.weeksLabel', { weeks: formatWeeks(sc.weeks) })
    return [day, periods, weeks].join(' ')
  }
  return (
    sc.time_text ||
    (sc.start_period && sc.end_period
      ? t('schedule.periodsRange', { start: sc.start_period, end: sc.end_period })
      : '')
  )
}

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

async function drop(enrollment: UserEnrollment, cls?: CourseClass) {
  if (busy.value || enrollment.source !== 'manual') return
  const detail = cls?.schedules.map((item) => [scheduleLabel(item), item.location].filter(Boolean).join(' '))
  const name = [enrollment.course_name, enrollment.term_name, cls?.name || t('schedule.noClass'), ...detail ?? []].join(' · ')
  if (!await askConfirm(t('schedule.dropConfirm', { name })) || !enrollments.value.some(e => e.id === enrollment.id)) return
  notice.value = ''
  failure.value = ''
  try {
    await remove.mutateAsync(enrollment.id)
    notice.value = t('academic.offerings.removed')
  } catch (err) {
    failure.value = errorCode(err)
  }
}
</script>

<template>
  <ErrorNotice v-if="failed" :code="errorCode(failed.error.value)" @retry="failed.refetch()" />
  <section v-else-if="offerings.length" class="card stack offerings-panel">
    <div class="offerings-head">
      <h2>{{ t('academic.offerings.title') }}</h2>
      <RouterLink class="btn btn-sm" :to="{ path: '/me/schedule', query: { school } }">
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
        <template v-for="row in enrolled(off.term_id)" :key="row.id">
          <span>{{ t('schedule.noClass') }}</span>
          <StatusTag tone="success">
            <Check aria-hidden="true" class="inline-icon" />
            {{ t('academic.offerings.inSchedule') }}
          </StatusTag>
          <button
            v-if="row.source === 'manual'"
            type="button"
            class="btn btn-sm btn-ghost"
            :disabled="busy"
            @click="drop(row)"
          >
            <Trash2 aria-hidden="true" />
            {{ t('academic.offerings.removeFromSchedule') }}
          </button>
        </template>
        <button
          v-if="!off.classes.length && !enrolled(off.term_id).length"
          type="button"
          class="btn btn-sm btn-primary"
          :disabled="busy"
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
                <span>{{ scheduleLabel(sc) }}</span>
                <span v-if="sc.location" class="muted"> · {{ sc.location }}</span>
              </li>
            </ul>
          </div>
          <div class="class-action">
            <template v-for="row in enrolled(off.term_id, cls.id)" :key="row.id">
              <StatusTag tone="success">{{ t('academic.offerings.inSchedule') }}</StatusTag>
              <button v-if="row.source === 'manual'" type="button" class="btn btn-sm btn-ghost"
                :disabled="busy" @click="drop(row, cls)">
                <Trash2 aria-hidden="true" />
                {{ t('academic.offerings.removeFromSchedule') }}
              </button>
            </template>
            <button
              v-if="!enrolled(off.term_id, cls.id).length"
              type="button"
              class="btn btn-sm btn-primary"
              :disabled="busy"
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
