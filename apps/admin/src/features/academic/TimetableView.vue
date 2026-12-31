<script setup lang="ts">
import { computed, reactive, ref, toRaw, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Card,
  Empty,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Table,
  Tabs,
  TabPane,
  Tag,
} from 'ant-design-vue'
import {
  errorCode,
  useErrorText,
  useRuntime,
  useSchoolScope,
  useScopedMutation,
  useScopedQuery,
  useScopedPages,
} from '@stuhelper/vue-core'
import { isConflict, retryPages } from '../../shared/editing'
import {
  assignments,
  isMonday,
  maxPeriods,
  scheduleCorrection,
  scheduleInputs,
  scheduleRow,
  syncScheduleFromStructured,
  syncScheduleFromText,
  type ScheduleRow,
} from './timetable'
import CatalogObjectSelect from './CatalogObjectSelect.vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { filterFields } from '../../shared/scope'
import { useAdminTerms, useCatalogAccess, useStructure, sections, type Schema } from './api'

const { t, locale } = useI18n()
const errorText = useErrorText()
const { client, principal } = useRuntime()
const school = useSchoolScope()
const { manages, allows } = useCatalogAccess()
const canManage = computed(() => manages())

const activeTab = ref<'timetable' | 'offerings'>('timetable')
const termsQuery = useAdminTerms()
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

// --- Tab 1: Timetable ---
const timetableQuery = useScopedQuery(
  'admin-timetable',
  async (api) => {
    if (!school.value || !selectedTermId.value) return null
    return (
      await api().GET('/api/v1/admin/schools/{school}/terms/{term_id}/timetable', {
        params: { path: { school: school.value, term_id: selectedTermId.value } },
      })
    ).data!
  },
  () => [school.value, selectedTermId.value],
)

const form = reactive({
  week_one_start: '',
  timezone: 'Asia/Shanghai',
  periods: [] as { start: string; end: string }[],
  reason: '',
})
const saveSuccess = ref('')
const saveError = ref('')

const timezoneOptions = computed(() => {
  const base = ['Asia/Shanghai', 'UTC', 'Asia/Tokyo', 'America/New_York', 'Europe/London']
  const supported =
    typeof Intl !== 'undefined' && 'supportedValuesOf' in Intl
      ? (Intl as unknown as { supportedValuesOf: (k: string) => string[] }).supportedValuesOf(
          'timeZone',
        )
      : []
  return [...new Set([form.timezone, ...base, ...supported])].filter(Boolean).map((tz) => ({
    value: tz,
    text: tz.replaceAll('_', ' '),
  }))
})

function syncTimetableForm(data?: Schema['Timetable'] | null) {
  form.week_one_start = data?.week_one_start ?? ''
  form.timezone = data?.timezone || 'Asia/Shanghai'
  form.periods = (data?.periods ?? []).map((p) => ({ start: p.start, end: p.end }))
  form.reason = ''
}

watch(
  [school, selectedTermId],
  () => {
    saveSuccess.value = saveError.value = ''
    syncTimetableForm()
  },
  { flush: 'sync' },
)

watch(
  () => [form.week_one_start, form.timezone, form.periods.map((p) => `${p.start}-${p.end}`).join(',')],
  () => {
    saveSuccess.value = ''
  },
)

watch(
  () => timetableQuery.data.value,
  (val) => {
    if (!val || (val.term_id && val.term_id !== selectedTermId.value)) return
    syncTimetableForm(val)
  },
  { immediate: true },
)

const minutes = (v: string) => Number(v.slice(0, 2)) * 60 + Number(v.slice(3, 5))
const clockRe = /^([01]\d|2[0-3]):[0-5]\d$/
const validationProblem = computed(() => {
  if (!isMonday(form.week_one_start)) {
    return 'notMonday'
  }
  try {
    new Intl.DateTimeFormat('en', { timeZone: form.timezone })
  } catch {
    return 'timezone'
  }
  if (!form.periods.length || form.periods.length > maxPeriods) return 'noPeriods'
  let last = -1
  for (const p of form.periods) {
    if (!clockRe.test(p.start) || !clockRe.test(p.end) || minutes(p.end) <= minutes(p.start)) {
      return 'periodTime'
    }
    if (minutes(p.start) < last) return 'periodOrder'
    last = minutes(p.end)
  }
  return ''
})

function addPeriod() {
  if (!selectedTermId.value || form.periods.length >= maxPeriods) return
  const prev = form.periods.at(-1)
  const startMin = prev ? Math.min(minutes(prev.end) + 10, 23 * 60) : 8 * 60
  const fmt = (m: number) =>
    `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`
  form.periods.push({ start: fmt(startMin), end: fmt(Math.min(startMin + 45, 23 * 60 + 59)) })
}
function removePeriod(idx: number) {
  form.periods.splice(idx, 1)
}

type TermPath = { school: string; term_id: string }
const termPath = (): TermPath => ({ school: school.value, term_id: selectedTermId.value })
const putTimetable = useScopedMutation<
  { path: TermPath; body: Schema['PutTimetableBody'] },
  Schema['Timetable']
>(
  async (http, { path, body }, key) =>
    (
      await http.api().PUT('/api/v1/admin/schools/{school}/terms/{term_id}/timetable', {
        params: { path, header: { 'Idempotency-Key': key } },
        body,
      })
    ).data!,
  {
    retryIdentity: () =>
      JSON.stringify([
        school.value,
        selectedTermId.value,
        form.week_one_start,
        form.timezone,
        form.periods,
        form.reason,
      ]),
  },
)
const canSave = computed(
  () =>
    !!school.value &&
    !!selectedTermId.value &&
    canManage.value &&
    !validationProblem.value &&
    !!timetableQuery.data.value &&
    !termsQuery.error.value &&
    (!!principal.value?.is_super_admin || !!form.reason.trim()),
)
async function onSaveTimetable() {
  if (!canSave.value || putTimetable.isPending.value) return
  saveSuccess.value = saveError.value = ''
  const targetTerm = selectedTermId.value
  try {
    await putTimetable.mutateAsync({
      path: termPath(),
      body: {
        expected_revision: timetableQuery.data.value?.revision ?? 0,
        week_one_start: form.week_one_start.trim(),
        timezone: form.timezone.trim(),
        reason: form.reason.trim() || undefined,
        periods: form.periods.map((p, index) => ({
          number: index + 1,
          start: p.start.trim(),
          end: p.end.trim(),
        })),
      },
    })
    await client.invalidateQueries({ queryKey: ['admin-timetable'] })
    if (selectedTermId.value === targetTerm) {
      form.reason = ''
      saveSuccess.value = t('page.timetable.saved')
    }
  } catch (err) {
    if (selectedTermId.value !== targetTerm) return
    saveError.value = errorText(err)
    if (isConflict(err)) void timetableQuery.refetch()
  }
}

// --- Tab 2: Term Offerings & Classes ---
const offeringsQuery = useScopedPages({
  name: 'admin-term-offerings',
  enabled: () => !!school.value && !!selectedTermId.value,
  args: () => [school.value, selectedTermId.value],
  load: async (api, cursor) =>
    (
      await api().GET('/api/v1/admin/schools/{school}/terms/{term_id}/offerings', {
        params: {
          path: { school: school.value, term_id: selectedTermId.value },
          query: { limit: 100, cursor },
        },
      })
    ).data!,
})
const offerings = computed(() => offeringsQuery.data.value?.pages.flatMap((p) => p.items) ?? [])

type Edit = { school: string; id: string } & (
  | { kind: 'offering'; body: Schema['UpdateTermCourseBody'] }
  | { kind: 'class'; body: Schema['UpdateCourseClassBody'] }
)
const draft = ref<Edit>()
const structure = useStructure()
const [siteKey] = filterFields
const siteId = `${siteKey}_id` as const
const choices = (key: Exclude<keyof typeof sections, 'term'>) =>
  structure.data.value?.[sections[key]].map((s) => ({ value: s.id, label: s.name })) ?? []
const classifications = [
  { key: 'department_id', section: 'department' },
  { key: 'category_id', section: 'category' },
  { key: 'nature_id', section: 'nature' },
] as const
function editOffering(row: Schema['TermOffering']) {
  const { id, revision, external_ref, department_id, category_id, nature_id, status } = row
  draft.value = {
    school: school.value,
    id,
    kind: 'offering',
    body: {
      expected_revision: revision,
      external_ref,
      department_id,
      category_id,
      nature_id,
      status,
    },
  }
}
function editClass(row: Schema['CourseClass']) {
  const { id, revision, name, external_ref, class_code, capacity, status } = row
  draft.value = {
    school: school.value,
    id,
    kind: 'class',
    body: {
      expected_revision: revision,
      name,
      external_ref,
      class_code,
      capacity,
      status,
      [siteId]: row[siteId],
    },
  }
}
const patch = useScopedMutation<Edit>(async (http, input) => {
  const params = { path: { school: input.school, id: input.id } }
  if (input.kind === 'class') {
    await http
      .api()
      .PATCH('/api/v1/admin/schools/{school}/classes/{id}', { params, body: input.body })
  } else {
    await http
      .api()
      .PATCH('/api/v1/admin/schools/{school}/offerings/{id}', { params, body: input.body })
  }
  await client.invalidateQueries({ queryKey: ['admin-term-offerings'] })
})
function saveEdit() {
  const current = draft.value
  if (
    !current ||
    patch.isPending.value ||
    !canManage.value ||
    (!principal.value?.is_super_admin && !current.body.reason?.trim())
  )
    return
  patch.mutate(structuredClone(toRaw(current)), {
    onSuccess() {
      draft.value = undefined
    },
    onError(err) {
      if (isConflict(err)) void offeringsQuery.refetch()
    },
  })
}
watch([school, selectedTermId, canManage], () => {
  draft.value = undefined
})
watch(draft, () => {
  patch.reset()
})

const offeringMessage = ref('')
const offeringError = ref('')

// Create Offering Modal
const createOffOpen = ref(false)
const newOffCourseId = ref('')
const newOffReason = ref('')
const createOfferingMut = useScopedMutation<{
  path: TermPath
  body: Schema['CreateTermCourseBody']
}>(async (http, { path, body }, key) => {
  await http.api().POST('/api/v1/admin/schools/{school}/terms/{term_id}/offerings', {
    params: { path, header: { 'Idempotency-Key': key } },
    body,
  })
})
async function onCreateOffering() {
  if (
    !newOffCourseId.value ||
    !selectedTermId.value ||
    createOfferingMut.isPending.value ||
    (!principal.value?.is_super_admin && !newOffReason.value.trim())
  )
    return
  offeringError.value = ''
  offeringMessage.value = ''
  const targetTerm = selectedTermId.value
  try {
    await createOfferingMut.mutateAsync({
      path: termPath(),
      body: {
        course_id: newOffCourseId.value,
        status: 'active',
        reason: newOffReason.value.trim() || undefined,
      },
    })
    await client.invalidateQueries({ queryKey: ['admin-term-offerings'] })
    if (selectedTermId.value !== targetTerm) return
    createOffOpen.value = false
    newOffCourseId.value = ''
    newOffReason.value = ''
    offeringMessage.value = t('page.timetable.offerings.created')
  } catch (err) {
    if (selectedTermId.value === targetTerm) offeringError.value = errorText(err)
  }
}

// Create Class Modal
const createClsOpen = ref(false)
const clsOfferingId = ref('')
const clsForm = reactive({
  class_code: '',
  name: '',
  capacity: undefined as number | undefined,
  teacher_ids: [] as string[],
  schedules: [{ time_text: '', location: '' }],
  reason: '',
})
function openCreateClass(offeringId: string) {
  clsOfferingId.value = offeringId
  clsForm.class_code = ''
  clsForm.name = ''
  clsForm.capacity = undefined
  clsForm.teacher_ids = []
  clsForm.schedules = [{ time_text: '', location: '' }]
  clsForm.reason = ''
  createClsOpen.value = true
}
const createClassMut = useScopedMutation<{
  path: { school: string; offering_id: string }
  body: Schema['CreateCourseClassBody']
}>(async (http, { path, body }, key) => {
  await http.api().POST('/api/v1/admin/schools/{school}/offerings/{offering_id}/classes', {
    params: { path, header: { 'Idempotency-Key': key } },
    body,
  })
})
async function onCreateClass() {
  if (
    !clsForm.name.trim() ||
    !selectedTermId.value ||
    createClassMut.isPending.value ||
    (!principal.value?.is_super_admin && !clsForm.reason.trim())
  )
    return
  const newSchedules = scheduleInputs(clsForm.schedules)
  if (!newSchedules) {
    offeringError.value = t('error.schedule_incomplete')
    return
  }
  offeringError.value = ''
  offeringMessage.value = ''
  const targetTerm = selectedTermId.value
  try {
    await createClassMut.mutateAsync({
      path: { school: school.value, offering_id: clsOfferingId.value },
      body: {
        class_code: clsForm.class_code.trim() || undefined,
        name: clsForm.name.trim(),
        capacity: clsForm.capacity,
        status: 'active',
        assignments: assignments(clsForm.teacher_ids, {}),
        schedules: newSchedules,
        reason: clsForm.reason.trim() || undefined,
      },
    })
    await client.invalidateQueries({ queryKey: ['admin-term-offerings'] })
    if (selectedTermId.value !== targetTerm) return
    createClsOpen.value = false
    offeringMessage.value = t('page.timetable.offerings.classCreated')
  } catch (err) {
    if (selectedTermId.value === targetTerm) offeringError.value = errorText(err)
  }
}

const assignOpen = ref(false)
const schedOpen = ref(false)
const editing = ref<Schema['CourseClass']>()
const teacherNames = ref<Record<string, string>>({})
const editTeacherIds = ref<string[]>([])
const roles = ref<Record<string, Schema['ClassTeacher']['role']>>({})
const editReason = ref('')
const editSchedules = ref<ScheduleRow[]>([])
const corrections = computed(() => editSchedules.value.map(scheduleCorrection))
const schedules = computed(() => scheduleInputs(editSchedules.value))
const roleTitle = (role: string) =>
  t(
    role === 'assistant'
      ? 'page.timetable.offerings.roleAssistant'
      : 'page.timetable.offerings.roleInstructor',
  )
const weekday = (day: number) => formatDay.value.format(new Date(Date.UTC(2024, 0, day)))
const formatDay = computed(
  () => new Intl.DateTimeFormat(locale.value, { weekday: 'long', timeZone: 'UTC' }),
)
function openCollection(cls: Schema['CourseClass'], kind: 'assignments' | 'schedules') {
  editing.value = cls
  editReason.value = offeringError.value = offeringMessage.value = ''
  replace.reset()
  if (kind === 'assignments') {
    teacherNames.value = {}
    editTeacherIds.value = cls.teachers.map((x) => x.id)
    roles.value = Object.fromEntries(cls.teachers.map((x) => [x.id, x.role]))
    assignOpen.value = true
  } else {
    editSchedules.value = cls.schedules.length ? cls.schedules.map(scheduleRow) : [{}]
    schedOpen.value = true
  }
}
type Replacement = { school: string; id: string } & (
  | { kind: 'assignments'; body: Schema['ReplaceAdminClassAssignmentsRequest'] }
  | { kind: 'schedules'; body: Schema['ReplaceAdminClassSchedulesRequest'] }
)
const replace = useScopedMutation<Replacement, Schema['CourseClass']>(async (http, input) => {
  const params = { path: { school: input.school, id: input.id } }
  if (input.kind === 'assignments') {
    return (
      await http
        .api()
        .PUT('/api/v1/admin/schools/{school}/classes/{id}/assignments', { params, body: input.body })
    ).data!
  }
  return (
    await http
      .api()
      .PUT('/api/v1/admin/schools/{school}/classes/{id}/schedules', { params, body: input.body })
  ).data!
})
const replacementBlocked = computed(
  () =>
    !canManage.value ||
    !editing.value ||
    replace.isPending.value ||
    (!principal.value?.is_super_admin && !editReason.value.trim()) ||
    (schedOpen.value && !schedules.value),
)
async function saveCollection(kind: Replacement['kind']) {
  const cls = editing.value
  if (replacementBlocked.value || !cls) return
  const body = { expected_revision: cls.revision, reason: editReason.value.trim() || undefined }
  const request: Replacement =
    kind === 'assignments'
      ? {
          school: school.value,
          id: cls.id,
          kind,
          body: { ...body, assignments: assignments(editTeacherIds.value, roles.value) },
        }
      : {
          school: school.value,
          id: cls.id,
          kind,
          body: { ...body, schedules: schedules.value! },
        }
  offeringError.value = offeringMessage.value = ''
  try {
    await replace.mutateAsync(request)
    await client.invalidateQueries({ queryKey: ['admin-term-offerings'] })
    if (editing.value === cls) {
      assignOpen.value = schedOpen.value = false
      offeringMessage.value = t('page.timetable.offerings.saved')
    }
  } catch (error) {
    if (editing.value === cls) offeringError.value = errorText(error)
    if (isConflict(error)) void offeringsQuery.refetch()
  }
}
watch([school, selectedTermId, canManage], () => {
  editing.value = undefined
  assignOpen.value = schedOpen.value = createOffOpen.value = createClsOpen.value = false
  newOffCourseId.value = newOffReason.value = offeringMessage.value = offeringError.value = ''
})
watch([createOffOpen, createClsOpen], () => {
  offeringError.value = ''
})

const periodColumns = computed(() => [
  { key: 'number', title: t('page.timetable.periodNumber'), width: 80 },
  { key: 'start', title: t('page.timetable.start') },
  { key: 'end', title: t('page.timetable.end') },
  { key: 'actions', title: t('common.actions'), width: 100 },
])
</script>

<template>
  <AdminPage :title="t('page.timetable.title')" :description="t('page.timetable.intro')">
    <Empty v-if="!school" :description="t('catalog.chooseSchool')" />
    <LoadState
      v-else
      :status="termsQuery.error.value ? 'error' : termsQuery.data.value ? 'ready' : 'loading'"
      :error="errorCode(termsQuery.error.value)"
      @retry="termsQuery.refetch()"
    >
      <Empty
        v-if="!selectedTermId"
        data-testid="no-term"
        :description="t('catalog.term') + ' · ' + t('page.common.empty')"
      >
        <RouterLink v-if="allows('catalog.read')" :to="{ path: '/schools', query: { school, tab: 'terms' } }">
          {{ t('catalog.schools') }} · {{ t('catalog.create', { kind: t('catalog.term') }) }}
        </RouterLink>
      </Empty>
      <div v-else class="flex flex-col gap-4">
        <Space wrap>
          <span>{{ t('page.timetable.term') }}:</span>
          <Select
            v-model:value="selectedTermId"
            style="min-width: 220px"
            :options="terms.map((item) => ({ value: item.id, label: item.name }))"
          />
        </Space>

        <Tabs v-model:activeKey="activeTab">
          <TabPane key="timetable" :tab="t('page.timetable.tabTimetable')">
            <LoadState
              :status="
                timetableQuery.error.value
                  ? 'error'
                  : timetableQuery.isPending.value
                    ? 'loading'
                    : 'ready'
              "
              :error="timetableQuery.error.value ? errorCode(timetableQuery.error.value) : ''"
              @retry="timetableQuery.refetch()"
            >
              <Card size="small">
                <div class="flex flex-col gap-3">
                  <Alert v-if="saveSuccess" type="success" show-icon :message="saveSuccess" />
                  <Alert v-if="saveError" type="error" show-icon :message="saveError" />

                  <div class="grid gap-3 md:grid-cols-2">
                    <label class="grid gap-1 text-sm">
                      <span>{{ t('page.timetable.weekOneStart') }}</span>
                      <Input
                        v-model:value="form.week_one_start"
                        data-testid="timetable-week-one"
                        placeholder="2026-03-02"
                        :disabled="!canManage"
                      />
                    </label>
                    <label class="grid gap-1 text-sm">
                      <span>{{ t('page.timetable.timezone') }}</span>
                      <Select
                        v-model:value="form.timezone"
                        show-search
                        :disabled="!canManage"
                        :options="timezoneOptions.map((o) => ({ value: o.value, label: o.text }))"
                      />
                    </label>
                  </div>

                  <div class="flex items-center justify-between">
                    <strong>{{ t('page.timetable.periods') }}</strong>
                    <Button
                      v-if="canManage"
                      size="small"
                      :disabled="form.periods.length >= maxPeriods"
                      @click="addPeriod"
                    >
                      {{ t('page.timetable.addPeriod') }} ({{ form.periods.length }}/{{
                        maxPeriods
                      }})
                    </Button>
                  </div>

                  <Table
                    :columns="periodColumns"
                    :scroll="{ x: 460 }"
                    :data-source="form.periods.map((p, idx) => ({ ...p, idx }))"
                    row-key="idx"
                    :pagination="false"
                    size="small"
                  >
                    <template #bodyCell="{ column, record }">
                      <template v-if="column.key === 'number'">
                        {{ record.idx + 1 }}
                      </template>
                      <template v-else-if="column.key === 'start'">
                        <Input
                          v-model:value="form.periods[record.idx]!.start"
                          placeholder="08:00"
                          :disabled="!canManage"
                        />
                      </template>
                      <template v-else-if="column.key === 'end'">
                        <Input
                          v-model:value="form.periods[record.idx]!.end"
                          placeholder="08:45"
                          :disabled="!canManage"
                        />
                      </template>
                      <template v-else-if="column.key === 'actions'">
                        <Button
                          v-if="canManage"
                          size="small"
                          danger
                          @click="removePeriod(record.idx)"
                        >
                          {{ t('page.timetable.removePeriod') }}
                        </Button>
                      </template>
                    </template>
                  </Table>

                  <Alert
                    v-if="validationProblem"
                    type="info"
                    show-icon
                    :message="t(`page.timetable.errors.${validationProblem}`)"
                  />

                  <ReasonInput v-if="canManage" v-model="form.reason" />

                  <div>
                    <Button
                      v-if="canManage"
                      type="primary"
                      :loading="putTimetable.isPending.value"
                      :disabled="!canSave"
                      @click="onSaveTimetable"
                    >
                      {{ t('page.timetable.save') }}
                    </Button>
                  </div>
                </div>
              </Card>
            </LoadState>
          </TabPane>

          <TabPane key="offerings" :tab="t('page.timetable.tabOfferings')">
            <div class="flex flex-col gap-3">
              <div class="flex items-center justify-between">
                <Space>
                  <Button
                    v-if="canManage"
                    type="primary"
                    :disabled="!selectedTermId || !structure.data.value"
                    @click="createOffOpen = true"
                  >
                    {{ t('page.timetable.offerings.create') }}
                  </Button>
                </Space>
              </div>

              <Alert v-if="offeringMessage" type="success" show-icon :message="offeringMessage" />
              <Alert v-if="offeringError" type="error" show-icon :message="offeringError" />

              <LoadState
                :status="
                  offeringsQuery.error.value
                    ? 'error'
                    : offeringsQuery.isPending.value
                      ? 'loading'
                      : 'ready'
                "
                :error="offeringsQuery.error.value ? errorCode(offeringsQuery.error.value) : ''"
                retain-rows
                :empty="!offerings.length && !!offeringsQuery.error.value"
                @retry="retryPages(offeringsQuery)"
              >
                <Alert
                  v-if="structure.error.value"
                  type="error"
                  :message="errorText(structure.error.value)"
                />
                <Empty
                  v-if="!offerings.length"
                  :description="t('page.timetable.offerings.empty')"
                />
                <div v-else class="flex flex-col gap-3">
                  <Card
                    v-for="off in offerings"
                    :key="off.id"
                    class="wrap-heading"
                    size="small"
                    :title="`${off.course_name || off.course_id}${off.course_code ? ` (${off.course_code})` : ''}`"
                  >
                    <template #extra>
                      <div class="flex flex-wrap items-center gap-2">
                        <Tag>{{ t('page.timetable.offerings.' + off.status) }}</Tag>
                        <Button v-if="canManage" size="small" @click="editOffering(off)">{{
                          t('page.common.edit')
                        }}</Button>
                        <Button
                          v-if="canManage"
                          size="small"
                          type="primary"
                          @click="openCreateClass(off.id)"
                        >
                          {{ t('page.timetable.offerings.addClass') }}
                        </Button>
                      </div>
                    </template>

                    <div v-if="off.classes.length" class="flex flex-col gap-2">
                      <div
                        v-for="cls in off.classes"
                        :key="cls.id"
                        class="flex flex-wrap items-start justify-between gap-2 rounded border p-2"
                      >
                        <div class="min-w-0 flex flex-col gap-1 [overflow-wrap:anywhere]">
                          <strong>
                            {{ cls.name }}{{ cls.class_code ? ` (${cls.class_code})` : '' }}
                          </strong>
                          <div class="text-xs text-muted-foreground">
                            {{
                              cls.teachers
                                .map((x) => x.name + ' (' + roleTitle(x.role) + ')')
                                .join(' · ') || t('page.common.notProvided')
                            }}
                          </div>
                          <div v-for="sc in cls.schedules" :key="sc.id" class="text-xs">
                            <span v-if="sc.weekday"
                              >{{ weekday(sc.weekday) }} · {{ sc.start_period }}–{{
                                sc.end_period
                              }}
                              · W{{ sc.weeks.join(', ') }}</span
                            >
                            {{ sc.time_text }} {{ sc.location ? `· ${sc.location}` : '' }}
                          </div>
                        </div>
                        <Space v-if="canManage">
                          <Button size="small" @click="editClass(cls)">{{
                            t('page.common.edit')
                          }}</Button>
                          <Button size="small" @click="openCollection(cls, 'assignments')">
                            {{
                              t('catalog.edit', { kind: t('page.timetable.offerings.teachers') })
                            }}
                          </Button>
                          <Button size="small" @click="openCollection(cls, 'schedules')">
                            {{
                              t('catalog.edit', { kind: t('page.timetable.offerings.schedules') })
                            }}
                          </Button>
                        </Space>
                      </div>
                    </div>
                  </Card>
                  <Button
                    data-testid="offerings-next"
                    v-if="offeringsQuery.hasNextPage.value"
                    :loading="offeringsQuery.isFetching.value"
                    @click="offeringsQuery.fetchNextPage()"
                    >{{ t('page.common.nextPage') }}</Button
                  >
                </div>
              </LoadState>
              <Modal
                v-if="draft"
                open
                :title="t('page.common.edit')"
                :confirm-loading="patch.isPending.value"
                :ok-button-props="{
                  disabled: !principal?.is_super_admin && !draft.body.reason?.trim(),
                }"
                @cancel="!patch.isPending.value && (draft = undefined)"
                @ok="saveEdit"
              >
                <div class="grid gap-3">
                  <template v-if="draft.kind === 'class'">
                    <label
                      >{{ t('scope.' + siteKey)
                      }}<Select
                        :value="draft.body[siteId] ?? undefined"
                        @update:value="draft.body[siteId] = ($event as string | undefined) ?? null"
                        class="w-full"
                        :options="choices(siteKey)"
                    /></label>
                    <label
                      >{{ t('page.timetable.offerings.className')
                      }}<Input v-model:value="draft.body.name"
                    /></label>
                    <label
                      >{{ t('page.timetable.offerings.classCode')
                      }}<Input v-model:value="draft.body.class_code"
                    /></label>
                    <label
                      >{{ t('page.timetable.offerings.capacity')
                      }}<InputNumber
                        :value="draft.body.capacity ?? undefined"
                        @update:value="draft.body.capacity = ($event as number | undefined) ?? null"
                        :min="0"
                        :max="10000"
                    /></label>
                  </template>
                  <template v-else>
                    <label v-for="field in classifications" :key="field.key">
                      {{ t('page.timetable.offerings.' + field.key) }}
                      <Select
                        :value="draft.body[field.key] ?? undefined"
                        @update:value="
                          draft.body[field.key] = ($event as string | undefined) ?? null
                        "
                        class="w-full"
                        :options="choices(field.section)"
                      />
                    </label>
                  </template>
                  <label
                    >{{ t('page.timetable.offerings.externalRef')
                    }}<Input v-model:value="draft.body.external_ref"
                  /></label>
                  <Select
                    v-model:value="draft.body.status"
                    :options="
                      ['active', 'inactive'].map((value) => ({
                        value,
                        label: t('page.timetable.offerings.' + value),
                      }))
                    "
                  />
                  <ReasonInput v-model="draft.body.reason" />
                  <Alert
                    v-if="patch.error.value"
                    type="error"
                    :message="errorText(patch.error.value)"
                  />
                </div>
              </Modal>
            </div>
          </TabPane>
        </Tabs>
      </div>
    </LoadState>

    <Modal
      v-model:open="createOffOpen"
      :mask-closable="!createOfferingMut.isPending.value"
      :closable="!createOfferingMut.isPending.value"
      :keyboard="!createOfferingMut.isPending.value"
      :title="t('page.timetable.offerings.create')"
      :confirm-loading="createOfferingMut.isPending.value"
      :ok-button-props="{
        disabled: !newOffCourseId || (!principal?.is_super_admin && !newOffReason.trim()),
      }"
      @ok="onCreateOffering"
    >
      <Alert v-if="offeringError" type="error" :message="offeringError" />
      <div class="flex flex-col gap-3">
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.timetable.offerings.course') }}</span>
          <CatalogObjectSelect
            v-if="structure.data.value"
            v-model="newOffCourseId"
            kind="course"
            data-testid="offering-course-select"
            :structure="structure.data.value"
          />
        </label>
        <ReasonInput v-model="newOffReason" />
      </div>
    </Modal>

    <Modal
      v-model:open="createClsOpen"
      :mask-closable="!createClassMut.isPending.value"
      :closable="!createClassMut.isPending.value"
      :keyboard="!createClassMut.isPending.value"
      :title="t('page.timetable.offerings.addClass')"
      :confirm-loading="createClassMut.isPending.value"
      :ok-button-props="{
        disabled: !clsForm.name.trim() || (!principal?.is_super_admin && !clsForm.reason.trim()),
      }"
      @ok="onCreateClass"
    >
      <Alert v-if="offeringError" type="error" :message="offeringError" />
      <div class="flex flex-col gap-3">
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.timetable.offerings.classCode') }}</span>
          <Input
            v-model:value="clsForm.class_code"
            data-testid="class-code-input"
            placeholder="01"
          />
        </label>
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.timetable.offerings.className') }}</span>
          <Input v-model:value="clsForm.name" data-testid="class-name-input" />
        </label>
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.timetable.offerings.capacity') }}</span>
          <InputNumber v-model:value="clsForm.capacity" :min="0" :max="10000" style="width: 100%" />
        </label>
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.timetable.offerings.teachers') }}</span>
          <CatalogObjectSelect
            v-if="structure.data.value"
            v-model="clsForm.teacher_ids"
            kind="teacher"
            data-testid="class-teachers-select"
            multiple
            :structure="structure.data.value"
          />
        </label>
        <div class="flex flex-col gap-2">
          <div class="flex items-center justify-between">
            <span class="text-sm">{{ t('page.timetable.offerings.schedules') }}</span>
            <Button size="small" @click="clsForm.schedules.push({ time_text: '', location: '' })">
              {{ t('page.timetable.offerings.addSchedule') }}
            </Button>
          </div>
          <div v-for="(row, idx) in clsForm.schedules" :key="idx" class="grid gap-2 sm:grid-cols-2">
            <Input
              v-model:value="row.time_text"
              :placeholder="t('page.timetable.offerings.timeText')"
            />
            <Input
              v-model:value="row.location"
              :placeholder="t('page.timetable.offerings.location')"
            />
          </div>
        </div>
        <ReasonInput v-model="clsForm.reason" />
      </div>
    </Modal>

    <Modal
      :open="assignOpen || schedOpen"
      destroy-on-close
      :title="
        editing?.name +
        ' · ' +
        t(assignOpen ? 'page.timetable.offerings.teachers' : 'page.timetable.offerings.schedules')
      "
      :confirm-loading="replace.isPending.value"
      :ok-button-props="{ disabled: replacementBlocked }"
      @cancel="!replace.isPending.value && (assignOpen = schedOpen = false)"
      @ok="saveCollection(assignOpen ? 'assignments' : 'schedules')"
    >
      <div class="grid gap-3">
        <Alert v-if="offeringError" type="error" :message="offeringError" />
        <template v-if="assignOpen">
          <CatalogObjectSelect
            v-if="structure.data.value"
            v-model="editTeacherIds"
            kind="teacher"
            multiple
            @labels="teacherNames = $event"
            :initial="editing?.teachers"
            :structure="structure.data.value"
          />
          <label
            v-for="id in editTeacherIds"
            :key="id"
            class="flex flex-wrap justify-between gap-2"
          >
            {{
              teacherNames[id] || editing?.teachers.find((teacher) => teacher.id === id)?.name || id
            }}
            <Select
              class="min-w-36"
              :value="roles[id] ?? 'instructor'"
              :options="
                ['instructor', 'assistant'].map((value) => ({ value, label: roleTitle(value) }))
              "
              @update:value="roles[id] = $event as Schema['ClassTeacher']['role']"
            />
          </label>
        </template>
        <template v-else>
          <Button size="small" @click="editSchedules.push({})">{{
            t('page.timetable.offerings.addSchedule')
          }}</Button>
          <div
            v-for="(row, idx) in editSchedules"
            :key="row.id || idx"
            class="grid min-w-0 gap-2 rounded border p-2"
          >
            <Input
              v-model:value="row.time_text"
              :maxlength="256"
              :placeholder="t('page.timetable.offerings.schedules')"
              @change="syncScheduleFromText(row)"
            />
            <Alert
              v-if="corrections[idx]"
              type="warning"
              :message="t('page.timetable.offerings.timeConflict', { schedule: corrections[idx] })"
            >
              <template #action>
                <Button size="small" @click="row.time_text = corrections[idx]">
                  {{ t('page.timetable.offerings.useSchedule') }}
                </Button>
              </template>
            </Alert>
            <Input
              v-model:value="row.location"
              :maxlength="200"
              :placeholder="t('page.timetable.offerings.location')"
            />
            <Select
              v-model:value="row.weekday"
              allow-clear
              :placeholder="t('page.timetable.offerings.schedules')"
              :options="
                Array.from({ length: 7 }, (_, i) => ({ value: i + 1, label: weekday(i + 1) }))
              "
              @change="syncScheduleFromStructured(row)"
            />
            <div class="flex flex-wrap items-center gap-2">
              {{ t('page.timetable.periodNumber') }}
              <InputNumber
                v-model:value="row.start_period"
                :aria-label="t('page.timetable.start')"
                :min="1"
                :max="30"
                @change="syncScheduleFromStructured(row)"
              />
              –
              <InputNumber
                v-model:value="row.end_period"
                :aria-label="t('page.timetable.end')"
                :min="1"
                :max="30"
                @change="syncScheduleFromStructured(row)"
              />
            </div>
            <Select
              v-model:value="row.weeks"
              mode="multiple"
              :max-tag-count="8"
              placeholder="W1 – W60"
              :options="
                Array.from({ length: 60 }, (_, i) => ({ value: i + 1, label: 'W' + (i + 1) }))
              "
              @change="syncScheduleFromStructured(row)"
            />
            <Button danger size="small" @click="editSchedules.splice(idx, 1)">{{
              t('page.common.delete')
            }}</Button>
          </div>
          <Alert
            v-if="!schedules && !corrections.some(Boolean)"
            type="warning"
            :message="t('error.schedule_incomplete')"
          />
        </template>
        <ReasonInput v-model="editReason" />
      </div>
    </Modal>
  </AdminPage>
</template>
