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
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { errorCode, useFormat, useRuntime, useScopedQuery } from '@stuhelper/vue-core'
import { useNow } from '../../shared/composables/clock'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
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
const { school, schools, profile } = useActiveSchool()
const route = useRoute()
const router = useRouter()
const selectedSchool = computed(() => school.value?.slug ?? '')
const now = useNow()

const termsQuery = useSchoolTerms(() => selectedSchool.value || undefined)
const terms = computed(() => termsQuery.data.value ?? [])
const selectedTermId = computed(() =>
  terms.value.find((term) => term.id === route.query.term)?.id ?? terms.value[0]?.id ?? '',
)
function setSchedule(changes: { school?: string; term?: string; week?: number; view?: string }) {
  void router.replace({ query: { ...route.query, ...changes }, hash: route.hash })
}

const scheduleQuery = useMySchedule(
  () => selectedSchool.value || undefined,
  () => selectedTermId.value || undefined,
)
const items = computed(() => scheduleQuery.data.value?.items ?? [])
const timetable = computed(() => scheduleQuery.data.value?.timetable)
const lessons = computed(() => flattenLessons(items.value))
const maxWeek = computed(() => maxScheduleWeek(lessons.value))
const currentWeekInfo = computed(() =>
  currentTermWeek(timetable.value?.week_one_start, maxWeek.value, timetable.value?.timezone, now.value),
)
const week = computed(() => {
  const value = Number(route.query.week)
  return Number.isInteger(value) && value > 0 && value <= maxWeek.value
    ? value
    : currentWeekInfo.value.week
})
const viewMode = computed(() => route.query.view === 'list' ? 'list' : 'grid')
watch([selectedTermId, week, viewMode, scheduleQuery.data], ([term, week, view, schedule]) => {
  if (!schedule || !term || route.path !== '/me/schedule') return
  const q = route.query
  if (q.term !== term || q.week !== String(week) || q.view !== view) setSchedule({ term, week, view })
}, { immediate: true, flush: 'post' })
const dates = computed(() => computeWeekDates(timetable.value?.week_one_start, week.value))
const today = computed(() =>
  week.value === currentWeekInfo.value.week ? currentWeekInfo.value.today : undefined,
)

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
  if (!selectedTermId.value || !timetable.value || exporting.value) return
  const termId = selectedTermId.value
  exporting.value = true
  actionError.value = ''
  actionSuccess.value = ''
  try {
    await downloadScheduleIcs(http, termId)
    if (selectedTermId.value !== termId) return
    actionSuccess.value = t('schedule.exported')
  } catch (err) {
    if (selectedTermId.value === termId) actionError.value = errorCode(err)
  } finally {
    if (selectedTermId.value === termId) exporting.value = false
  }
}

async function onDrop(item: ScheduleItem) {
  if (item.enrollment.source !== 'manual') return
  const termId = selectedTermId.value
  const ok = await askConfirm(t('schedule.dropConfirm', { name: item.course_name }))
  if (!ok || selectedTermId.value !== termId) return
  actionError.value = ''
  actionSuccess.value = ''
  try {
    await remove.mutateAsync(item.enrollment.id)
    if (selectedTermId.value !== termId) return
    actionSuccess.value = t('academic.offerings.removed')
  } catch (err) {
    if (selectedTermId.value === termId) actionError.value = errorCode(err)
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
watch([selectedSchool, selectedTermId], () => {
  exporting.value = false
  addOpen.value = false
  searchQ.value = actionSuccess.value = actionError.value = ''
  pickedCourse.value = undefined
  pickedClassId.value = ''
}, { flush: 'sync' })
watch(searchQ, () => {
  pickedCourse.value = undefined
  pickedClassId.value = ''
  actionError.value = ''
}, { flush: 'sync' })
const canAdd = computed(
  () =>
    !!pickedCourse.value &&
    !add.isPending.value &&
    !pickedOfferings.isFetching.value &&
    !pickedOfferings.error.value,
)
function openAddDialog() {
  pickedCourse.value = undefined
  pickedClassId.value = ''
  searchQ.value = ''
  actionError.value = ''
  addOpen.value = true
}
async function confirmAdd() {
  if (!canAdd.value || !pickedCourse.value || !selectedSchool.value || !selectedTermId.value) return
  const school = selectedSchool.value
  const termId = selectedTermId.value
  actionError.value = ''
  actionSuccess.value = ''
  const cls = availableClasses.value.find((c) => c.id === pickedClassId.value)
  try {
    await add.mutateAsync({
      school,
      term_id: termId,
      course_id: pickedCourse.value.id,
      class_id: cls?.id,
      teacher_ids: cls?.teachers.map((item) => item.id),
    })
    if (selectedSchool.value !== school || selectedTermId.value !== termId) return
    addOpen.value = false
    actionSuccess.value = t('academic.offerings.added')
  } catch (err) {
    if (selectedSchool.value === school && selectedTermId.value === termId)
      actionError.value = errorCode(err)
  }
}

const failed = computed(() => [schools, profile, termsQuery, scheduleQuery].find((query) => query.error.value))
const status = computed(() => {
  if (failed.value) return 'error'
  if (schools.isPending.value || (!selectedSchool.value && profile.isPending.value) || termsQuery.isPending.value || (selectedTermId.value && scheduleQuery.isPending.value)) {
    return 'loading'
  }
  return 'ready'
})
const loadErr = computed(() => errorCode(failed.value?.error.value))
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
        :disabled="!selectedTermId || !timetable || exporting"
        @click="onExportIcs"
      >
        <Download aria-hidden="true" />
        {{ t('schedule.exportIcs') }}
      </button>
    </template>

    <NextClassDay v-if="selectedSchool" :school="selectedSchool" />
    <div class="schedule-controls card">
      <div class="controls-row">
        <AppSelect class="select"
          v-if="(schools.data.value?.length ?? 0) > 1"
          :model-value="selectedSchool"
          :aria-label="t('catalog.school')"
          @update:model-value="setSchedule({ school: $event, term: undefined, week: undefined })"
        >
          <option v-for="s in schools.data.value ?? []" :key="s.slug" :value="s.slug">
            {{ s.name }}
          </option>
        </AppSelect>

        <AppSelect class="select"
          v-if="terms.length"
          :model-value="selectedTermId"
          :aria-label="t('schedule.term')"
          @update:model-value="setSchedule({ term: $event, week: undefined })"
        >
          <option v-for="term in terms" :key="term.id" :value="term.id">
            {{ term.name }}
          </option>
        </AppSelect>

        <div v-if="status === 'ready' && selectedTermId && viewMode === 'grid'" class="week-stepper">
          <button
            type="button"
            class="btn btn-sm btn-icon"
            :aria-label="t('schedule.prevWeek')"
            :disabled="week <= 1"
            @click="setSchedule({ week: week - 1 })"
          >
            <ChevronLeft aria-hidden="true" />
          </button>
          <span class="week-label">{{ t('schedule.week', { week: format.number(week) }) }}</span>
          <button
            type="button"
            class="btn btn-sm btn-icon"
            :aria-label="t('schedule.nextWeek')"
            :disabled="week >= maxWeek"
            @click="setSchedule({ week: week + 1 })"
          >
            <ChevronRight aria-hidden="true" />
          </button>
          <button
            v-if="week !== currentWeekInfo.week"
            type="button"
            class="btn btn-sm btn-ghost"
            @click="setSchedule({ week: currentWeekInfo.week })"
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
            @click="setSchedule({ view: 'grid' })"
          >
            <CalendarDays aria-hidden="true" />
            {{ t('schedule.viewGrid') }}
          </button>
          <button
            type="button"
            class="btn btn-sm"
            :class="{ 'btn-primary': viewMode === 'list' }"
            :aria-pressed="viewMode === 'list'"
            @click="setSchedule({ view: 'list' })"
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
      @retry="failed?.refetch()"
    >
      <EmptyState v-if="!selectedSchool" :text="t('browse.noSchool')" />
      <EmptyState v-else-if="!terms.length" :text="t('academic.editor.noTerms')" />
      <EmptyState
        v-else-if="!items.length"
        :text="t('schedule.title')"
        :hint="t('schedule.empty')"
      />

      <template v-else-if="viewMode === 'grid'">
        <ScheduleWeekView
          :school="selectedSchool"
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
                <RouterLink class="enrollment-title" :to="{ path: coursePath(item.course_short_code), query: { school: selectedSchool } }">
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
        <h3>{{ t('schedule.allTerm') }}</h3>
        <ul class="enrollment-list">
          <li v-for="item in items" :key="item.enrollment.id" class="enrollment-row">
            <div class="enrollment-info">
              <div class="enrollment-head">
                <RouterLink class="enrollment-title" :to="{ path: coursePath(item.course_short_code), query: { school: selectedSchool } }">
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
          type="search" maxlength="128" :disabled="add.isPending.value"
          class="input"
          :placeholder="t('schedule.searchCourse')"
          :aria-label="t('schedule.searchCourse')"
        />

        <ErrorNotice v-if="courseSearch.error.value" :code="errorCode(courseSearch.error.value)" @retry="courseSearch.refetch()" />
        <p v-else-if="courseSearch.isFetching.value" role="status">{{ t('common.loading') }}</p>
        <p v-else-if="!courseSearch.data.value?.length" role="status">{{ t('search.noMatch') }}</p>
        <ul v-else class="pick-list">
          <li v-for="c in courseSearch.data.value ?? []" :key="c.id">
            <button
              type="button"
              class="pick-item" :disabled="add.isPending.value"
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
          <ErrorNotice v-if="pickedOfferings.error.value" :code="errorCode(pickedOfferings.error.value)" @retry="pickedOfferings.refetch()" />
          <span class="field-label">{{ t('schedule.pickClass') }}</span>
          <AppSelect class="select"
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
            :disabled="!canAdd"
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
.schedule-controls :deep(.select) { width: auto; max-width: 100%; }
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
