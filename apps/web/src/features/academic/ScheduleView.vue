<script setup lang="ts">
import NextClassDay from './NextClassDay.vue'
import {
  CalendarDays,
  ChevronLeft,
  ChevronRight,
  Download,
  List,
  Plus,
  Trash2,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { errorCode, useFormat, useRuntime, useScopedQuery } from '@stuhelper/vue-core'
import AppSelect from '../../shared/ui/AppSelect.vue'
import AsyncState from '../../shared/ui/AsyncState.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { askConfirm } from '../../shared/ui/confirm'
import MeLayout from '../account/MeLayout.vue'
import { useActiveSchool } from './api'
import { coursePath } from './paths'
import ScheduleWeekView from './ScheduleWeekView.vue'
import {
  computeWeekDates,
  currentTermWeek,
  downloadScheduleIcs,
  flattenLessons,
  maxScheduleWeek,
  useCourseOfferings,
  useEnrollmentMutations,
  useMySchedule,
  useSchoolTerms,
  type ScheduleItem,
} from './scheduleApi'

const { t } = useI18n()
const format = useFormat()
const { http } = useRuntime()
const { school, schools } = useActiveSchool()
const selectedSchool = ref('')
watch(
  () => school.value?.slug,
  (slug) => {
    if (slug && !selectedSchool.value) selectedSchool.value = slug
  },
  { immediate: true },
)

const termsQuery = useSchoolTerms(() => selectedSchool.value || undefined)
const terms = computed(() => termsQuery.data.value ?? [])
const selectedTermId = ref('')
watch(
  terms,
  (list) => {
    if (!list.length) {
      selectedTermId.value = ''
      return
    }
    if (!list.some((item) => item.id === selectedTermId.value)) {
      selectedTermId.value = list[0]!.id
    }
  },
  { immediate: true },
)

const scheduleQuery = useMySchedule(
  () => selectedSchool.value || undefined,
  () => selectedTermId.value || undefined,
)
const items = computed(() => scheduleQuery.data.value?.items ?? [])
const timetable = computed(() => scheduleQuery.data.value?.timetable)
const lessons = computed(() => flattenLessons(items.value))
const maxWeek = computed(() => maxScheduleWeek(lessons.value))
const currentWeekInfo = computed(() =>
  currentTermWeek(timetable.value?.week_one_start, maxWeek.value),
)
const week = ref(1)
watch(
  [selectedTermId, () => timetable.value?.week_one_start],
  () => {
    week.value = currentWeekInfo.value.week
  },
  { immediate: true },
)
const dates = computed(() => computeWeekDates(timetable.value?.week_one_start, week.value))
const today = computed(() =>
  week.value === currentWeekInfo.value.week ? currentWeekInfo.value.today : undefined,
)
const viewMode = ref<'grid' | 'list'>('grid')

const unscheduledItems = computed(() =>
  items.value.filter(
    (item) =>
      !item.meetings.length ||
      item.meetings.some((m) => !m.weekday || !m.start_period || !m.end_period || !m.weeks.length),
  ),
)

const { add, remove } = useEnrollmentMutations()
const exporting = ref(false)
const actionError = ref('')
const actionSuccess = ref('')

async function onExportIcs() {
  if (!selectedTermId.value || exporting.value) return
  exporting.value = true
  actionError.value = ''
  actionSuccess.value = ''
  try {
    await downloadScheduleIcs(http, selectedTermId.value)
    actionSuccess.value = t('schedule.exported')
  } catch (err) {
    actionError.value = errorCode(err)
  } finally {
    exporting.value = false
  }
}

async function onDrop(item: ScheduleItem) {
  if (item.enrollment.source !== 'manual') return
  const ok = await askConfirm(t('schedule.dropConfirm', { name: item.course_name }))
  if (!ok) return
  actionError.value = ''
  actionSuccess.value = ''
  try {
    await remove.mutateAsync(item.enrollment.id)
    actionSuccess.value = t('academic.offerings.removed')
  } catch (err) {
    actionError.value = errorCode(err)
  }
}

// Add manual enrollment dialog
const addOpen = ref(false)
const searchQ = ref('')
const pickedCourse = ref<{ id: string; short_code: string; name: string }>()
const pickedClassId = ref('')
const courseSearch = useScopedQuery(
  'schedule-course-search',
  async (api) => {
    if (!addOpen.value || !selectedSchool.value) return []
    const { data } = await api().GET('/api/v1/schools/{school}/courses', {
      params: {
        path: { school: selectedSchool.value },
        query: { q: searchQ.value.trim() || undefined, limit: 15 },
      },
    })
    return data?.items ?? []
  },
  () => [addOpen.value, selectedSchool.value, searchQ.value.trim()],
)
const pickedOfferings = useCourseOfferings(
  () => (addOpen.value ? selectedSchool.value : undefined),
  () => pickedCourse.value?.short_code,
  () => selectedTermId.value || undefined,
)
const availableClasses = computed(() =>
  (pickedOfferings.data.value ?? []).flatMap((off) => off.classes),
)
function openAddDialog() {
  pickedCourse.value = undefined
  pickedClassId.value = ''
  searchQ.value = ''
  actionError.value = ''
  addOpen.value = true
}
async function confirmAdd() {
  if (!pickedCourse.value || !selectedSchool.value || !selectedTermId.value) return
  actionError.value = ''
  actionSuccess.value = ''
  const cls = availableClasses.value.find((c) => c.id === pickedClassId.value)
  try {
    await add.mutateAsync({
      school: selectedSchool.value,
      term_id: selectedTermId.value,
      course_id: pickedCourse.value.id,
      class_id: cls?.id,
      teacher_ids: cls?.teachers.map((item) => item.id),
    })
    addOpen.value = false
    actionSuccess.value = t('academic.offerings.added')
  } catch (err) {
    actionError.value = errorCode(err)
  }
}

const status = computed(() => {
  if (termsQuery.error.value || scheduleQuery.error.value) return 'error'
  if (termsQuery.isPending.value || (selectedTermId.value && scheduleQuery.isPending.value)) {
    return 'loading'
  }
  return 'ready'
})
const loadErr = computed(() => errorCode(termsQuery.error.value ?? scheduleQuery.error.value))
</script>

<template>
  <MeLayout :title="t('schedule.title')" :description="t('schedule.description')">
    <template #actions>
      <button
        type="button"
        class="btn btn-primary"
        :disabled="!selectedSchool || !selectedTermId"
        @click="openAddDialog"
      >
        <Plus aria-hidden="true" />
        {{ t('schedule.addCourse') }}
      </button>
      <button
        type="button"
        class="btn"
        :disabled="!selectedTermId || exporting"
        @click="onExportIcs"
      >
        <Download aria-hidden="true" />
        {{ t('schedule.exportIcs') }}
      </button>
    </template>

    <NextClassDay v-if="selectedSchool" :school="selectedSchool" />
    <div class="schedule-controls card">
      <div class="controls-row">
        <AppSelect
          v-if="(schools.data.value?.length ?? 0) > 1"
          :model-value="selectedSchool"
          :aria-label="t('catalog.school')"
          @update:model-value="selectedSchool = $event"
        >
          <option v-for="s in schools.data.value ?? []" :key="s.slug" :value="s.slug">
            {{ s.name }}
          </option>
        </AppSelect>

        <AppSelect
          v-if="terms.length"
          :model-value="selectedTermId"
          :aria-label="t('schedule.term')"
          @update:model-value="selectedTermId = $event"
        >
          <option v-for="term in terms" :key="term.id" :value="term.id">
            {{ term.name }}
          </option>
        </AppSelect>

        <div class="week-stepper">
          <button
            type="button"
            class="btn btn-sm btn-icon"
            :aria-label="t('schedule.prevWeek')"
            :disabled="week <= 1"
            @click="week = Math.max(1, week - 1)"
          >
            <ChevronLeft aria-hidden="true" />
          </button>
          <span class="week-label">{{ t('schedule.week', { week: format.number(week) }) }}</span>
          <button
            type="button"
            class="btn btn-sm btn-icon"
            :aria-label="t('schedule.nextWeek')"
            :disabled="week >= maxWeek"
            @click="week = Math.min(maxWeek, week + 1)"
          >
            <ChevronRight aria-hidden="true" />
          </button>
          <button
            v-if="week !== currentWeekInfo.week"
            type="button"
            class="btn btn-sm btn-ghost"
            @click="week = currentWeekInfo.week"
          >
            {{ t('schedule.currentWeek') }}
          </button>
        </div>

        <div class="view-toggle" role="group">
          <button
            type="button"
            class="btn btn-sm"
            :class="{ 'btn-primary': viewMode === 'grid' }"
            :aria-pressed="viewMode === 'grid'"
            @click="viewMode = 'grid'"
          >
            <CalendarDays aria-hidden="true" />
            {{ t('schedule.viewGrid') }}
          </button>
          <button
            type="button"
            class="btn btn-sm"
            :class="{ 'btn-primary': viewMode === 'list' }"
            :aria-pressed="viewMode === 'list'"
            @click="viewMode = 'list'"
          >
            <List aria-hidden="true" />
            {{ t('schedule.viewList') }}
          </button>
        </div>
      </div>
    </div>

    <MutationNotice
      :busy="add.isPending.value || remove.isPending.value || exporting"
      :error="actionError"
      :uncertain="false"
      :success="actionSuccess"
    />

    <p v-if="status === 'ready' && selectedTermId && !timetable" class="notice notice-warning">
      {{ t('schedule.noTimetable') }}
    </p>

    <AsyncState
      :status="status"
      :error="loadErr"
      @retry="scheduleQuery.refetch()"
    >
      <EmptyState
        v-if="!items.length"
        :text="t('schedule.title')"
        :hint="t('schedule.empty')"
      />

      <template v-else-if="viewMode === 'grid'">
        <ScheduleWeekView
          :lessons="lessons"
          :timetable="timetable"
          :week="week"
          :dates="dates"
          :today="today"
        />

        <section v-if="unscheduledItems.length" class="card stack-sm">
          <h3>{{ t('schedule.unscheduled') }}</h3>
          <ul class="enrollment-list">
            <li v-for="item in unscheduledItems" :key="item.enrollment.id" class="enrollment-row">
              <div class="enrollment-info">
                <RouterLink class="enrollment-title" :to="coursePath(item.course_short_code)">
                  {{ item.course_name }}
                </RouterLink>
                <span v-if="item.class_name" class="subtle">{{ item.class_name }}</span>
                <span
                  v-for="m in item.meetings"
                  :key="m.id"
                  class="small muted"
                >
                  {{ m.time_text }} {{ m.location }}
                </span>
              </div>
              <div class="enrollment-actions">
                <StatusTag :tone="item.enrollment.source === 'synced' ? 'info' : 'neutral'">
                  {{ t(`schedule.source.${item.enrollment.source}`) }}
                </StatusTag>
                <button
                  v-if="item.enrollment.source === 'manual'"
                  type="button"
                  class="btn btn-sm btn-ghost"
                  @click="onDrop(item)"
                >
                  <Trash2 aria-hidden="true" />
                  {{ t('schedule.drop') }}
                </button>
              </div>
            </li>
          </ul>
        </section>
      </template>

      <section v-else class="card stack-sm">
        <ul class="enrollment-list">
          <li v-for="item in items" :key="item.enrollment.id" class="enrollment-row">
            <div class="enrollment-info">
              <div class="enrollment-head">
                <RouterLink class="enrollment-title" :to="coursePath(item.course_short_code)">
                  {{ item.course_name }}
                </RouterLink>
                <span v-if="item.course_code" class="subtle mono">{{ item.course_code }}</span>
                <span v-if="item.class_name" class="subtle">{{ item.class_name }}</span>
              </div>
              <p v-if="item.enrollment.teachers.length" class="small muted">
                {{ item.enrollment.teachers.map((x) => x.name).join(' · ') }}
              </p>
              <ul v-if="item.meetings.length" class="meeting-list">
                <li v-for="m in item.meetings" :key="m.id" class="small">
                  <span>
                    {{
                      m.time_text ||
                        (m.start_period && m.end_period
                          ? t('schedule.periodsRange', { start: m.start_period, end: m.end_period })
                          : '')
                    }}
                  </span>
                  <span v-if="m.location" class="muted"> · {{ m.location }}</span>
                </li>
              </ul>
            </div>
            <div class="enrollment-actions">
              <StatusTag :tone="item.enrollment.source === 'synced' ? 'info' : 'neutral'">
                {{ t(`schedule.source.${item.enrollment.source}`) }}
              </StatusTag>
              <button
                v-if="item.enrollment.source === 'manual'"
                type="button"
                class="btn btn-sm btn-ghost"
                @click="onDrop(item)"
              >
                <Trash2 aria-hidden="true" />
                {{ t('schedule.drop') }}
              </button>
            </div>
          </li>
        </ul>
      </section>
    </AsyncState>

    <SheetDialog :open="addOpen" :title="t('schedule.addTitle')" wide @close="addOpen = false">
      <div class="stack">
        <input
          v-model="searchQ"
          type="search"
          class="input"
          :placeholder="t('schedule.searchCourse')"
          :aria-label="t('schedule.searchCourse')"
        />

        <ul class="pick-list">
          <li v-for="c in courseSearch.data.value ?? []" :key="c.id">
            <button
              type="button"
              class="pick-item"
              :aria-pressed="pickedCourse?.id === c.id"
              @click="
                pickedCourse = { id: c.id, short_code: c.short_code, name: c.name };
                pickedClassId = ''
              "
            >
              <strong>{{ c.name }}</strong>
              <span class="subtle">{{ c.course_code }}</span>
            </button>
          </li>
        </ul>

        <div v-if="pickedCourse" class="stack-sm">
          <span class="field-label">{{ t('schedule.pickClass') }}</span>
          <AppSelect
            :model-value="pickedClassId"
            :aria-label="t('schedule.pickClass')"
            @update:model-value="pickedClassId = $event"
          >
            <option value="">{{ t('schedule.noClass') }}</option>
            <option v-for="cls in availableClasses" :key="cls.id" :value="cls.id">
              {{ cls.name }}{{ cls.class_code ? ` (${cls.class_code})` : '' }}
            </option>
          </AppSelect>
        </div>

        <MutationNotice :busy="add.isPending.value" :error="actionError" :uncertain="false" />

        <div class="form-actions">
          <button type="button" class="btn" @click="addOpen = false">
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            class="btn btn-primary"
            :disabled="!pickedCourse || add.isPending.value"
            @click="confirmAdd"
          >
            {{ t('schedule.enroll') }}
          </button>
        </div>
      </div>
    </SheetDialog>
  </MeLayout>
</template>

<style scoped>
.schedule-controls { padding: .75rem 1rem; }
.controls-row { display: flex; flex-wrap: wrap; align-items: center; gap: .625rem; }
.week-stepper { display: inline-flex; align-items: center; gap: .375rem; }
.week-label { min-width: 5.5rem; text-align: center; font-weight: 600; font-size: .875rem; }
.view-toggle { display: inline-flex; gap: .375rem; margin-inline-start: auto; }
.enrollment-list { display: grid; gap: .625rem; margin: 0; padding: 0; list-style: none; }
.enrollment-row { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: .75rem; padding: .625rem .75rem; border: 1px solid var(--separator); border-radius: var(--radius-sm); }
.enrollment-info { display: grid; gap: .25rem; min-width: 0; flex: 1 1 14rem; }
.enrollment-head { display: flex; flex-wrap: wrap; align-items: center; gap: .5rem; }
.enrollment-title { font-weight: 600; color: var(--label); }
.enrollment-actions { display: flex; align-items: center; gap: .5rem; }
.meeting-list { margin: 0; padding: 0; list-style: none; display: grid; gap: .125rem; }
.pick-list { display: grid; gap: .375rem; max-height: 15rem; overflow-y: auto; margin: 0; padding: 0; list-style: none; }
.pick-item { display: flex; align-items: center; justify-content: space-between; width: 100%; padding: .5rem .75rem; border: 1px solid var(--separator); border-radius: var(--radius-sm); background: var(--surface); color: var(--label); text-align: start; cursor: pointer; }
.pick-item[aria-pressed="true"] { border-color: var(--accent); background: var(--accent-soft); }
</style>
