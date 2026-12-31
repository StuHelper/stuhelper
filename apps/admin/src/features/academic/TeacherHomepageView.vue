<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import {
  Alert,
  Button,
  Card,
  Checkbox,
  CheckboxGroup,
  Col,
  Empty,
  Input,
  InputNumber,
  Modal,
  Row,
  Select,
  Space,
  Statistic,
  Switch,
  Table,
  Tabs,
  TabPane,
  Tag,
} from 'ant-design-vue'
import {
  errorCode,
  useErrorText,
  useFormat,
  useRuntime,
  useSchoolScope,
  useScopedMutation,
  useScopedQuery,
  useScopedPages,
  useDebouncedValue,
} from '@stuhelper/vue-core'
import { useIntervalFn } from '@vueuse/core'
import { isConflict, retryPages } from '../../shared/editing'
import { useCatalogAccess } from './api'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { covers, schoolScope } from '../../shared/scope'
import type { Schema } from './api'

type FieldKey = Schema['HomepageFieldSelector']['field']
type FixedFieldKey = Exclude<FieldKey, 'fields' | 'sections'>

const fixedFieldKeys: readonly FixedFieldKey[] = [
  'name',
  'position',
  'education',
  'degree',
  'discipline',
  'biography',
  'research',
  'email',
  'phone',
  'office_location',
  'hire_date',
  'supervisors',
  'photo',
]

const allFieldKeys: readonly FieldKey[] = [...fixedFieldKeys, 'fields', 'sections']

function isDynamicField(field: FieldKey): field is 'fields' | 'sections' {
  return field === 'fields' || field === 'sections'
}

function normalizeLabelKey(label: string) {
  return label
    .normalize('NFKC')
    .trim()
    .replace(/[:：]+$/, '')
    .replace(/\s+/g, ' ')
    .toLowerCase()
}

interface CtrlRuleDraft {
  field: FieldKey
  label: string
  hidden: boolean
  text: string
  structuredOverride?: Schema['HomepageFieldOverride']
}

function supportsTextOverride(rule: Pick<CtrlRuleDraft, 'field' | 'label' | 'structuredOverride'>) {
  if (rule.structuredOverride) return false
  if (rule.field === 'photo' || rule.field === 'supervisors') return false
  if (isDynamicField(rule.field)) return rule.label.trim().length > 0
  return true
}

function onRuleFieldChange(rule: CtrlRuleDraft) {
  rule.structuredOverride = undefined
  if (!isDynamicField(rule.field)) {
    rule.label = ''
  }
  if (!supportsTextOverride(rule)) {
    rule.hidden = true
    rule.text = ''
  }
}

function onRuleLabelChange(rule: CtrlRuleDraft) {
  if (!supportsTextOverride(rule) && !rule.structuredOverride) {
    rule.hidden = true
    rule.text = ''
  }
}

const { t } = useI18n()
const route = useRoute()
const format = useFormat()
const errorText = useErrorText()
const { principal, http, client } = useRuntime()
const school = useSchoolScope()

function allows(permission: string) {
  const scope = { ...schoolScope(school.value), campus: '*', module: 'teacher_homepage' }
  return (
    !!principal.value?.is_super_admin ||
    !!principal.value?.grants.some((g) => g.permission === permission && covers(g, scope))
  )
}
const canManage = computed(() => allows('teacher_homepage.manage'))
const canRefresh = computed(() => allows('teacher_homepage.refresh'))

const activeTab = ref<'sites' | 'matches' | 'controls' | 'runs'>(
  route.path.endsWith('/matching') ? 'matches' : 'sites',
)
watch(
  () => route.path,
  (path) => {
    if (path.endsWith('/matching')) activeTab.value = 'matches'
  },
)

// --- Shared teacher options ---
const decideModalOpen = ref(false)
const decideTarget = ref<Schema['TeacherHomepageMatchItem'] | null>(null)
const decideAction = ref<'bind' | 'reject' | 'revoke'>('bind')
const { allows: canReadCatalog } = useCatalogAccess()
const teacherText = ref('')
const teacherKeyword = useDebouncedValue(() => teacherText.value.trim().slice(0, 128), {
  resetOn: () => [school.value, activeTab.value],
})
const teachersQuery = useScopedPages<Schema['TeachersPage']>({
  name: 'admin-thp-teachers',
  args: () => [school.value, teacherKeyword.value, canReadCatalog('catalog.read')],
  enabled: () =>
    !!school.value &&
    (activeTab.value === 'controls' || (decideModalOpen.value && decideAction.value === 'bind')),
  load: async (api, cursor) => {
    const params = {
      path: { school: school.value },
      query: { q: teacherKeyword.value || undefined, cursor, limit: 100 },
    }
    if (canReadCatalog('catalog.read'))
      return (
        await api().GET('/api/v1/admin/schools/{school}/teachers', {
          params: { ...params, query: { ...params.query, status: 'active' } },
        })
      ).data!
    return (await api().GET('/api/v1/schools/{school}/teachers', { params })).data!
  },
})
const selectedTeachers = ref<Schema['TeacherRef'][]>([])
const teacherOptions = computed(() => {
  const rows = new Map<string, Schema['TeacherRef']>()
  for (const item of [
    ...selectedTeachers.value,
    ...(decideModalOpen.value ? (decideTarget.value?.candidates ?? []) : []),
    ...(teachersQuery.data.value?.pages.flatMap((p) => p.items) ?? []),
  ])
    rows.set(item.id, item)
  return [...rows.values()].map((item) => ({
    value: item.id,
    label: item.name + ' (' + item.short_code + ')',
  }))
})

// --- Tab 1: Sites & Allowlist ---
const sitesQuery = useScopedQuery(
  'admin-thp-sites',
  async (api) => {
    if (!school.value || !['sites', 'runs'].includes(activeTab.value)) return null
    return (
      await api().GET('/api/v1/admin/schools/{school}/teacher-homepage/sites', {
        params: { path: { school: school.value } },
      })
    ).data!
  },
  () => [school.value, ['sites', 'runs'].includes(activeTab.value)],
)
const allowlistQuery = useScopedQuery(
  'admin-thp-allowlist',
  async (api) => {
    if (!school.value || activeTab.value !== 'sites') return null
    return (
      await api().GET('/api/v1/admin/schools/{school}/teacher-homepage/allowlist', {
        params: { path: { school: school.value } },
      })
    ).data!
  },
  () => [school.value, activeTab.value === 'sites'],
)

const siteModalOpen = ref(false)
const editingSite = ref<Schema['TeacherHomepageSite'] | null>(null)
const siteForm = reactive({
  code: '',
  name: '',
  base_url: '',
  adapter_key: '',
  enabled: true,
  schedule_enabled: false,
  schedule_days: '1,15',
  schedule_start_minute: 180,
  schedule_window_minutes: 60,
  schedule_timezone: 'Asia/Shanghai',
  reason: '',
})
const siteNotice = ref('')
const siteError = ref('')

function openAddSite() {
  siteError.value = ''
  saveSiteMut.reset()
  editingSite.value = null
  siteForm.code = ''
  siteForm.name = ''
  siteForm.base_url = ''
  siteForm.adapter_key = sitesQuery.data.value?.available_adapters[0] ?? ''
  siteForm.enabled = true
  siteForm.schedule_enabled = false
  siteForm.schedule_days = '1,15'
  siteForm.schedule_start_minute = 180
  siteForm.schedule_window_minutes = 60
  siteForm.schedule_timezone = 'Asia/Shanghai'
  siteForm.reason = ''
  siteModalOpen.value = true
}

function openEditSite(row: Schema['TeacherHomepageSite']) {
  siteError.value = ''
  saveSiteMut.reset()
  editingSite.value = row
  siteForm.code = row.code
  siteForm.name = row.name
  siteForm.base_url = row.base_url
  siteForm.adapter_key = row.adapter_key
  siteForm.enabled = row.enabled
  siteForm.schedule_enabled = row.schedule_enabled
  siteForm.schedule_days = row.schedule_days.join(',')
  siteForm.schedule_start_minute = row.schedule_start_minute
  siteForm.schedule_window_minutes = row.schedule_window_minutes
  siteForm.schedule_timezone = row.schedule_timezone
  siteForm.reason = ''
  siteModalOpen.value = true
}

const saveSiteMut = useScopedMutation<
  { school: string } & (
    | { edit: true; id: string; body: Schema['UpdateAdminTeacherHomepageSiteRequest'] }
    | { edit: false; body: Schema['CreateAdminTeacherHomepageSiteRequest'] }
  )
>(async (http, input, key) => {
  const { school } = input
  if (input.edit)
    await http.api().PATCH('/api/v1/admin/schools/{school}/teacher-homepage/sites/{id}', {
      params: { path: { school, id: input.id } },
      body: input.body,
    })
  else
    await http.api().POST('/api/v1/admin/schools/{school}/teacher-homepage/sites', {
      params: { path: { school }, header: { 'Idempotency-Key': key } },
      body: input.body,
    })
  await client.invalidateQueries({ queryKey: ['admin-thp-sites'] })
})

async function onSaveSite() {
  if (saveSiteMut.isPending.value)
    return
  const days = [
    ...new Set(
      siteForm.schedule_days
        .split(',')
        .map((s) => Number(s.trim()))
        .filter((n) => Number.isInteger(n) && n >= 1 && n <= 28),
    ),
  ].sort((a, b) => a - b)
  const body = {
    name: siteForm.name.trim(),
    base_url: siteForm.base_url.trim(),
    adapter_key: siteForm.adapter_key.trim(),
    enabled: siteForm.enabled,
    schedule_enabled: siteForm.schedule_enabled,
    schedule_days: days,
    schedule_start_minute: siteForm.schedule_start_minute,
    schedule_window_minutes: siteForm.schedule_window_minutes,
    schedule_timezone: siteForm.schedule_timezone.trim(),
    reason: siteForm.reason.trim() || undefined,
  }
  siteNotice.value = ''
  siteError.value = ''
  try {
    const item = editingSite.value
    await saveSiteMut.mutateAsync(
      item
        ? {
            school: school.value,
            edit: true,
            id: item.id,
            body: { ...body, expected_revision: item.revision },
          }
        : { school: school.value, edit: false, body: { ...body, code: siteForm.code.trim() } },
    )
    if (item !== editingSite.value) return
    siteModalOpen.value = false
    siteNotice.value = t('page.teacherHomepage.sites.saved')
  } catch (err) {
    siteError.value = errorText(err)
    if (isConflict(err)) void sitesQuery.refetch()
  }
}

const alForm = reactive({
  domainsText: '',
  fieldsCustomized: false,
  scalarFields: [] as FixedFieldKey[],
  extraLabelsText: '',
  sectionLabelsText: '',
  excludedText: '',
  reason: '',
})
const alNotice = ref('')
const alError = ref('')
watch(
  () => allowlistQuery.data.value,
  (val) => {
    if (!val) return
    alForm.domainsText = val.allowed_domains.join('\n')
    alForm.fieldsCustomized = val.fields_customized
    const scalarSet = new Set<FixedFieldKey>()
    const extraLabels: string[] = []
    const sectionLabels: string[] = []
    const seenExtra = new Set<string>()
    const seenSection = new Set<string>()
    for (const f of val.allowed_fields) {
      if (f.field === 'fields') {
        const label = (f.label ?? '').trim()
        const key = normalizeLabelKey(label)
        if (label && !seenExtra.has(key)) {
          seenExtra.add(key)
          extraLabels.push(label)
        }
      } else if (f.field === 'sections') {
        const label = (f.label ?? '').trim()
        const key = normalizeLabelKey(label)
        if (label && !seenSection.has(key)) {
          seenSection.add(key)
          sectionLabels.push(label)
        }
      } else {
        scalarSet.add(f.field)
      }
    }
    alForm.scalarFields = [...scalarSet]
    alForm.extraLabelsText = extraLabels.join('\n')
    alForm.sectionLabelsText = sectionLabels.join('\n')
    alForm.excludedText = val.excluded_photo_sha256s.join('\n')
  },
  { immediate: true },
)

function buildAllowedFields(): Schema['HomepageFieldSelector'][] {
  const out: Schema['HomepageFieldSelector'][] = []
  const seen = new Set<string>()
  for (const field of alForm.scalarFields) {
    if (!seen.has(field)) {
      seen.add(field)
      out.push({ field })
    }
  }
  for (const [field, text] of [
    ['fields', alForm.extraLabelsText],
    ['sections', alForm.sectionLabelsText],
  ] as const) {
    for (const raw of text.split('\n')) {
      const label = raw.trim()
      if (!label) continue
      const key = `${field}:${normalizeLabelKey(label)}`
      if (seen.has(key)) continue
      seen.add(key)
      out.push({ field, label })
    }
  }
  return out
}

const excludedHashes = computed(() => [
  ...new Set(
    alForm.excludedText
      .split(/\s+/)
      .filter(Boolean)
      .map((s) => s.toLowerCase()),
  ),
])
const invalidHashes = computed(
  () =>
    excludedHashes.value.length > 200 ||
    excludedHashes.value.some((hash) => !/^[0-9a-f]{64}$/.test(hash)),
)
const saveAllowlistMut = useScopedMutation<{
  school: string
  body: Schema['PutAdminTeacherHomepageAllowlistRequest']
}>(async (http, { school, body }, key) => {
  await http.api().PUT('/api/v1/admin/schools/{school}/teacher-homepage/allowlist', {
    params: { path: { school }, header: { 'Idempotency-Key': key } },
    body,
  })
  await client.invalidateQueries({ queryKey: ['admin-thp-allowlist'] })
})
async function onSaveAllowlist() {
  if (!allowlistQuery.data.value || allowlistQuery.error.value || invalidHashes.value) return
  alNotice.value = ''
  alError.value = ''
  try {
    await saveAllowlistMut.mutateAsync({
      school: school.value,
      body: {
        expected_revision: allowlistQuery.data.value.revision,
        allowed_domains: alForm.domainsText
          .split('\n')
          .map((s) => s.trim())
          .filter(Boolean),
        fields_customized: alForm.fieldsCustomized,
        ...(alForm.fieldsCustomized ? { allowed_fields: buildAllowedFields() } : {}),
        excluded_photo_sha256s: excludedHashes.value,
        reason: alForm.reason.trim() || undefined,
      },
    })
    alForm.reason = ''
    alNotice.value = t('page.teacherHomepage.allowlist.saved')
  } catch (err) {
    alError.value = errorText(err)
  }
}

// --- Tab 2: Match Queue ---
const matchStatus = ref<'pending' | 'decided' | 'all'>('pending')
const matchQ = ref('')
const matchKeyword = useDebouncedValue(() => matchQ.value.trim(), {
  resetOn: () => [school.value, matchStatus.value],
})
const matchesQuery = useScopedPages({
  name: 'admin-thp-matches',
  args: () => [school.value, matchStatus.value, matchKeyword.value],
  enabled: () => !!school.value && activeTab.value === 'matches',
  load: async (api, cursor) =>
    (
      await api().GET('/api/v1/admin/schools/{school}/teacher-homepage/matches', {
        params: {
          path: { school: school.value },
          query: {
            status: matchStatus.value,
            q: matchKeyword.value || undefined,
            limit: 50,
            cursor,
          },
        },
      })
    ).data!,
})
const matches = computed(() => matchesQuery.data.value?.pages.flatMap((page) => page.items) ?? [])
const decideTeacherId = ref('')
const decideReason = ref('')
const matchNotice = ref('')
const matchError = ref('')

function openDecide(
  item: Schema['TeacherHomepageMatchItem'],
  action: 'bind' | 'reject' | 'revoke',
  presetTeacherId?: string,
) {
  matchError.value = teacherText.value = ''
  decideMut.reset()
  decideTarget.value = item
  decideAction.value = action
  decideTeacherId.value = presetTeacherId ?? item.candidates[0]?.id ?? ''
  decideReason.value = ''
  decideModalOpen.value = true
}

const decideMut = useScopedMutation<
  { school: string; profile_id: string; body: Schema['DecideAdminTeacherHomepageMatchRequest'] },
  Schema['MatchDecisionSummary']
>(async (http, { school, profile_id, body }, key) => {
  const { data } = await http
    .api()
    .PUT('/api/v1/admin/schools/{school}/teacher-homepage/matches/{profile_id}/decision', {
      params: { path: { school, profile_id }, header: { 'Idempotency-Key': key } },
      body,
    })
  await client.invalidateQueries({ queryKey: ['admin-thp-matches'] })
  await client.invalidateQueries({ queryKey: ['admin-overview'] })
  return data!
})

async function onConfirmDecision() {
  if (decideMut.isPending.value) return
  matchNotice.value = ''
  matchError.value = ''
  try {
    const item = decideTarget.value
    if (!item) return
    await decideMut.mutateAsync({
      school: school.value,
      profile_id: item.id,
      body: {
        expected_revision: item.decision?.revision ?? 0,
        action: decideAction.value,
        teacher_id: decideAction.value === 'bind' ? decideTeacherId.value : undefined,
        reason: decideReason.value.trim() || undefined,
      },
    })
    if (item !== decideTarget.value) return
    decideModalOpen.value = false
    matchNotice.value = t('page.teacherHomepage.matches.decided')
  } catch (err) {
    matchError.value = errorText(err)
    if (isConflict(err)) void matchesQuery.refetch()
  }
}

// --- Tab 3: Teacher Controls ---
const selectedTeacherId = ref('')
const controlsQuery = useScopedQuery(
  'admin-thp-controls',
  async (api) => {
    if (!school.value || !selectedTeacherId.value || activeTab.value !== 'controls') return null
    return (
      await api().GET('/api/v1/admin/schools/{school}/teachers/{teacher_id}/homepage-controls', {
        params: { path: { school: school.value, teacher_id: selectedTeacherId.value } },
      })
    ).data!
  },
  () => [school.value, selectedTeacherId.value, activeTab.value === 'controls'],
)

const ctrlForm = reactive({
  page_visibility: 'visible' as 'visible' | 'hidden' | 'stopped',
  independent: false,
  rules: [] as CtrlRuleDraft[],
  override_photo_asset_id: '',
  clear_override_photo: false,
  reason: '',
})
const ctrlUploading = ref(false)
const ctrlNotice = ref('')
const ctrlError = ref('')

watch(
  () => controlsQuery.data.value,
  (val) => {
    if (!val || val.teacher_id !== selectedTeacherId.value) return
    ctrlForm.page_visibility = val.controls.page_visibility
    ctrlForm.independent = val.controls.independent
    ctrlForm.rules = val.controls.rules.map((r) => {
      const ov = r.override
      const hasStructured =
        !!ov &&
        (ov.supervisors !== undefined || ov.fields !== undefined || ov.sections !== undefined)
      return {
        field: r.field.field,
        label: r.field.label ?? '',
        hidden: r.hidden,
        text: ov?.text ?? '',
        structuredOverride: hasStructured
          ? (JSON.parse(JSON.stringify(ov)) as Schema['HomepageFieldOverride'])
          : undefined,
      }
    })
    ctrlForm.override_photo_asset_id = val.controls.override_photo_asset_id ?? ''
    ctrlForm.clear_override_photo = false
  },
  { immediate: true },
)

let upload: AbortController | undefined
let controlsGeneration = 0
const photoURL = ref('')
function cancelUpload() {
  upload?.abort()
  upload = undefined
  ctrlUploading.value = false
  if (photoURL.value) URL.revokeObjectURL(photoURL.value)
  photoURL.value = ''
}
function clearOverridePhoto() {
  cancelUpload()
  ctrlForm.override_photo_asset_id = ''
  ctrlForm.clear_override_photo = true
}
onBeforeUnmount(cancelUpload)
watch(
  [school, selectedTeacherId],
  () => {
    controlsGeneration++
    cancelUpload()
    ctrlForm.reason = ctrlForm.override_photo_asset_id = ctrlNotice.value = ctrlError.value = ''
    ctrlForm.clear_override_photo = false
  },
  { flush: 'sync' },
)
watch([selectedTeacherId, decideTeacherId], (ids) => {
  selectedTeachers.value = [
    ...selectedTeachers.value,
    ...(teachersQuery.data.value?.pages.flatMap((p) => p.items) ?? []),
  ].filter(
    (item, index, all) => ids.includes(item.id) && all.findIndex((x) => x.id === item.id) === index,
  )
  teacherText.value = ''
})
watch(school, () => {
  selectedTeacherId.value = decideTeacherId.value = triggerSiteId.value = ''
  selectedTeachers.value = []
  decideTarget.value = null
  siteModalOpen.value = decideModalOpen.value = false
  alForm.reason = triggerReason.value = matchError.value = runError.value = ''
  alNotice.value = matchNotice.value = siteNotice.value = runNotice.value = ''
})
async function onUploadOverridePhoto(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (
    !file ||
    !school.value ||
    !selectedTeacherId.value ||
    saveControlsMut.isPending.value ||
    controlsQuery.data.value?.teacher_id !== selectedTeacherId.value
  )
    return
  cancelUpload()
  const controller = new AbortController()
  upload = controller
  const target = controlsGeneration
  ctrlError.value = ''
  ctrlUploading.value = true
  try {
    const key = crypto.randomUUID()
    const { data: created } = await http.api().POST('/api/v1/media/uploads', {
      params: { query: { school: school.value }, header: { 'Idempotency-Key': key } },
      body: {
        purpose: 'teacher_homepage_image',
        filename: file.name,
        declared_size: file.size,
      },
      signal: controller.signal,
    })
    if (controller.signal.aborted) return
    const uploaded = created!.asset_id
      ? created!
      : await http.upload({
          id: created!.id,
          file,
          offset: created!.uploaded_bytes,
          signal: controller.signal,
          progress: () => {},
        })
    if (
      upload === controller &&
      !controller.signal.aborted &&
      target === controlsGeneration &&
      uploaded.asset_id
    ) {
      if (URL.createObjectURL && ['image/jpeg', 'image/png'].includes(file.type))
        photoURL.value = URL.createObjectURL(file)
      ctrlForm.override_photo_asset_id = uploaded.asset_id
      ctrlForm.clear_override_photo = false
    }
  } catch (err) {
    if (upload === controller) ctrlError.value = errorText(err)
  } finally {
    if (upload === controller) ctrlUploading.value = false
  }
}

const saveControlsMut = useScopedMutation<{
  school: string
  teacher_id: string
  body: Schema['PutAdminTeacherHomepageControlsRequest']
}>(async (http, { school, teacher_id, body }, key) => {
  await http.api().PUT('/api/v1/admin/schools/{school}/teachers/{teacher_id}/homepage-controls', {
    params: { path: { school, teacher_id }, header: { 'Idempotency-Key': key } },
    body,
  })
  await client.invalidateQueries({ queryKey: ['admin-thp-controls'] })
})
async function onSaveControls() {
  if (
    ctrlUploading.value ||
    saveControlsMut.isPending.value ||
    !selectedTeacherId.value ||
    controlsQuery.data.value?.teacher_id !== selectedTeacherId.value
  )
    return
  const target = controlsGeneration
  ctrlNotice.value = ctrlError.value = ''
  try {
    const rules: Schema['HomepageFieldRule'][] = ctrlForm.rules.map((r) => {
      const label = isDynamicField(r.field) ? r.label.trim() : ''
      const selector: Schema['HomepageFieldSelector'] = label
        ? { field: r.field, label }
        : { field: r.field }
      let override: Schema['HomepageFieldOverride'] | undefined
      if (!r.hidden) {
        if (r.structuredOverride) {
          override = r.structuredOverride
        } else if (supportsTextOverride(r) && r.text.trim()) {
          override = { text: r.text.trim() }
        }
      }
      return {
        field: selector,
        hidden: r.hidden,
        ...(override ? { override } : {}),
      }
    })
    const currentPhotoId = controlsQuery.data.value?.controls.override_photo_asset_id ?? ''
    const overridePhotoAssetId = ctrlForm.clear_override_photo
      ? ''
      : ctrlForm.override_photo_asset_id && ctrlForm.override_photo_asset_id !== currentPhotoId
        ? ctrlForm.override_photo_asset_id
        : undefined
    await saveControlsMut.mutateAsync({
      school: school.value,
      teacher_id: selectedTeacherId.value,
      body: {
        expected_revision: controlsQuery.data.value.controls.revision,
        page_visibility: ctrlForm.page_visibility,
        independent: ctrlForm.independent,
        rules,
        override_photo_asset_id: overridePhotoAssetId,
        reason: ctrlForm.reason.trim() || undefined,
      },
    })
    if (target !== controlsGeneration) return
    cancelUpload()
    ctrlForm.clear_override_photo = false
    ctrlForm.reason = ''
    ctrlNotice.value = t('page.teacherHomepage.controls.saved')
  } catch (err) {
    if (target === controlsGeneration) ctrlError.value = errorText(err)
  }
}

// --- Tab 4: Refresh Runs ---
const runsQuery = useScopedQuery(
  'admin-thp-runs',
  async (api) => {
    if (!school.value || activeTab.value !== 'runs') return null
    return (
      await api().GET('/api/v1/admin/schools/{school}/teacher-homepage/refresh-runs', {
        params: { path: { school: school.value }, query: { limit: 30 } },
      })
    ).data!
  },
  () => [school.value, activeTab.value === 'runs'],
)
const refreshing = computed(
  () =>
    activeTab.value === 'runs' &&
    !!runsQuery.data.value?.items.some(
      (run) => run.status === 'queued' || run.status === 'running',
    ),
)
const poll = useIntervalFn(
  () => {
    if (!runsQuery.isFetching.value && !document.hidden) void runsQuery.refetch()
  },
  5000,
  { immediate: false },
)
watch(
  refreshing,
  (busy, previous) => {
    if (busy) poll.resume()
    else {
      poll.pause()
      if (previous && activeTab.value === 'runs')
        void client.invalidateQueries({ queryKey: ['admin-thp-matches'] })
    }
  },
  { immediate: true },
)
const triggerMode = ref<'incremental' | 'full'>('incremental')
const triggerSiteId = ref('')
const triggerReason = ref('')
const runNotice = ref('')
const runError = ref('')

const triggerMut = useScopedMutation<
  { school: string; body: Schema['TriggerAdminTeacherHomepageRefreshRequest'] },
  Schema['TeacherHomepageRefreshRun']
>(async (http, { school, body }, key) => {
  const { data } = await http
    .api()
    .POST('/api/v1/admin/schools/{school}/teacher-homepage/refresh-runs', {
      params: { path: { school }, header: { 'Idempotency-Key': key } },
      body,
    })
  await client.invalidateQueries({ queryKey: ['admin-thp-runs'] })
  return data!
})
async function onTriggerRefresh() {
  runNotice.value = ''
  runError.value = ''
  try {
    await triggerMut.mutateAsync({
      school: school.value,
      body: {
        mode: triggerMode.value,
        site_id: triggerSiteId.value || undefined,
        reason: triggerReason.value.trim() || undefined,
      },
    })
    triggerReason.value = ''
    runNotice.value = t('page.teacherHomepage.runs.queued')
  } catch (err) {
    runError.value = errorText(err)
  }
}

const siteColumns = computed(() => [
  { key: 'code', title: t('page.teacherHomepage.sites.code') },
  { key: 'name', title: t('page.teacherHomepage.sites.name') },
  { key: 'base_url', title: t('page.teacherHomepage.sites.baseUrl') },
  { key: 'adapter_key', title: t('page.teacherHomepage.sites.adapterKey') },
  { key: 'enabled', title: t('page.common.status') },
  { key: 'actions', title: t('common.actions'), width: 104, fixed: 'right' as const },
])

const matchColumns = computed(() => [
  { key: 'source', title: t('page.teacherHomepage.matches.source') },
  { key: 'reason', title: t('page.teacherHomepage.matches.reason') },
  { key: 'candidates', title: t('page.teacherHomepage.matches.candidates') },
  { key: 'decision', title: t('page.teacherHomepage.matches.decision') },
  { key: 'actions', title: t('common.actions'), width: 200, fixed: 'right' as const },
])

const runColumns = computed(() => [
  { key: 'status', title: t('page.teacherHomepage.runs.status') },
  { key: 'mode', title: t('page.teacherHomepage.runs.triggerType') },
  { key: 'counts', title: t('page.teacherHomepage.runs.matched') },
  { key: 'duration', title: t('page.teacherHomepage.runs.duration') },
  { key: 'failure_reason', title: t('page.teacherHomepage.runs.failureReason') },
  { key: 'requested_at', title: t('page.common.updatedAt') },
])
</script>

<template>
  <AdminPage
    :title="t('page.teacherHomepage.title')"
    :description="t('page.teacherHomepage.intro')"
  >
    <Empty v-if="!school" :description="t('catalog.chooseSchool')" />
    <Tabs v-else v-model:activeKey="activeTab">
      <TabPane key="sites" :tab="t('page.teacherHomepage.tabs.sites')">
        <div class="flex flex-col gap-4">
          <Card size="small" :title="t('page.teacherHomepage.sites.title')">
            <template #extra>
              <Button v-if="canManage" type="primary" size="small" @click="openAddSite">
                {{ t('page.teacherHomepage.sites.add') }}
              </Button>
            </template>
            <Alert v-if="siteNotice" type="success" show-icon class="mb-3" :message="siteNotice" />
            <Alert v-if="siteError" type="error" show-icon class="mb-3" :message="siteError" />
            <LoadState
              :status="
                sitesQuery.error.value ? 'error' : sitesQuery.data.value ? 'ready' : 'loading'
              "
              :error="sitesQuery.error.value ? errorCode(sitesQuery.error.value) : ''"
              @retry="sitesQuery.refetch()"
            >
              <Table
                :columns="siteColumns"
                :scroll="{ x: 'max-content' }"
                :data-source="sitesQuery.data.value?.items ?? []"
                row-key="id"
                :pagination="false"
                size="small"
              >
                <template #bodyCell="{ column, record }">
                  <template v-if="column.key === 'code'">{{ record.code }}</template>
                  <template v-else-if="column.key === 'name'">{{ record.name }}</template>
                  <div
                    v-else-if="column.key === 'base_url'"
                    class="max-w-80 [overflow-wrap:anywhere]"
                  >
                    {{ record.base_url }}
                  </div>
                  <template v-else-if="column.key === 'adapter_key'">
                    <code>{{ record.adapter_key || '-' }}</code>
                  </template>
                  <template v-else-if="column.key === 'enabled'">
                    <Tag :color="record.enabled ? 'green' : 'default'">
                      {{ record.enabled ? t('overview.enabled') : t('overview.disabled') }}
                    </Tag>
                  </template>
                  <template v-else-if="column.key === 'actions'">
                    <Button
                      v-if="canManage"
                      size="small"
                      @click="openEditSite(record as Schema['TeacherHomepageSite'])"
                    >
                      {{ t('page.common.edit') }}
                    </Button>
                  </template>
                </template>
              </Table>
            </LoadState>
          </Card>

          <LoadState
            :status="
              allowlistQuery.error.value ? 'error' : allowlistQuery.data.value ? 'ready' : 'loading'
            "
            :error="errorCode(allowlistQuery.error.value)"
            @retry="allowlistQuery.refetch()"
          >
            <Card size="small" :title="t('page.teacherHomepage.allowlist.title')">
              <div class="flex flex-col gap-3">
                <Alert v-if="alNotice" type="success" show-icon :message="alNotice" />
                <Alert v-if="alError" type="error" show-icon :message="alError" />
                <label class="grid gap-1 text-sm">
                  <span>{{ t('page.teacherHomepage.allowlist.domains') }}</span>
                  <Input.TextArea
                    v-model:value="alForm.domainsText"
                    :rows="3"
                    :disabled="!canManage"
                    placeholder="faculty.example.edu"
                  />
                </label>
                <div class="grid gap-2 text-sm">
                  <div class="flex flex-wrap items-center gap-2">
                    <span>{{ t('page.teacherHomepage.allowlist.fields') }}</span>
                    <Switch
                      v-model:checked="alForm.fieldsCustomized"
                      data-testid="allowlist-fields-customized"
                      :disabled="!canManage"
                    />
                    <span class="text-xs text-muted-foreground">
                      {{ t('page.teacherHomepage.allowlist.fieldsCustomized') }}
                    </span>
                  </div>
                  <span class="text-xs text-muted-foreground">
                    {{ t('page.teacherHomepage.allowlist.fieldsDefaultHint') }}
                  </span>
                  <CheckboxGroup
                    v-model:value="alForm.scalarFields"
                    :disabled="!canManage || !alForm.fieldsCustomized"
                    :options="
                      fixedFieldKeys.map((k) => ({
                        value: k,
                        label: t(`page.teacherHomepage.fields.${k}`),
                      }))
                    "
                  />
                  <div class="grid gap-2 md:grid-cols-2">
                    <label class="grid gap-1 text-xs">
                      <span>{{ t('page.teacherHomepage.allowlist.extraLabels') }}</span>
                      <Input.TextArea
                        v-model:value="alForm.extraLabelsText"
                        data-testid="allowlist-extra-labels"
                        :rows="3"
                        :disabled="!canManage || !alForm.fieldsCustomized"
                      />
                    </label>
                    <label class="grid gap-1 text-xs">
                      <span>{{ t('page.teacherHomepage.allowlist.sectionLabels') }}</span>
                      <Input.TextArea
                        v-model:value="alForm.sectionLabelsText"
                        data-testid="allowlist-section-labels"
                        :rows="3"
                        :disabled="!canManage || !alForm.fieldsCustomized"
                      />
                    </label>
                  </div>
                </div>
                <label class="grid gap-1 text-sm">
                  <span>{{ t('page.teacherHomepage.allowlist.excludedPhotos') }}</span>
                  <Input.TextArea
                    v-model:value="alForm.excludedText"
                    data-testid="excluded-photos"
                    :rows="2"
                    :disabled="!canManage"
                  />
                </label>
                <Alert
                  v-if="alForm.excludedText"
                  :type="invalidHashes ? 'error' : 'warning'"
                  :message="
                    t(invalidHashes ? 'photo.invalid' : 'photo.detach', {
                      count: excludedHashes.length,
                    })
                  "
                />
                <ReasonInput v-if="canManage" v-model="alForm.reason" />
                <div>
                  <Button
                    v-if="canManage"
                    type="primary"
                    :disabled="invalidHashes"
                    :loading="saveAllowlistMut.isPending.value"
                    @click="onSaveAllowlist"
                  >
                    {{ t('page.teacherHomepage.allowlist.save') }}
                  </Button>
                </div>
              </div>
            </Card>
          </LoadState>
        </div>
      </TabPane>

      <TabPane key="matches" :tab="t('page.teacherHomepage.tabs.matches')">
        <div class="flex flex-col gap-3">
          <Space wrap>
            <Select
              v-model:value="matchStatus"
              style="min-width: 140px"
              :options="[
                { value: 'pending', label: t('page.teacherHomepage.matches.statusPending') },
                { value: 'decided', label: t('page.teacherHomepage.matches.statusDecided') },
                { value: 'all', label: t('page.teacherHomepage.matches.statusAll') },
              ]"
            />
            <Input
              v-model:value="matchQ"
              :maxlength="128"
              :placeholder="t('page.common.keyword')"
              style="width: 220px"
            />
          </Space>
          <Alert v-if="matchNotice" type="success" show-icon :message="matchNotice" />
          <Alert v-if="matchError" type="error" show-icon :message="matchError" />
          <LoadState
            :status="
              matchesQuery.error.value
                ? 'error'
                : matchesQuery.isPending.value
                  ? 'loading'
                  : 'ready'
            "
            :error="matchesQuery.error.value ? errorCode(matchesQuery.error.value) : ''"
            retain-rows
            :empty="!matches.length"
            :empty-text="t('page.teacherHomepage.matches.empty')"
            @retry="retryPages(matchesQuery)"
          >
            <Table
              :columns="matchColumns"
              :scroll="{ x: 'max-content' }"
              :data-source="matches"
              row-key="id"
              :pagination="false"
              size="small"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'source'">
                  <div class="font-medium">{{ record.name }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ [record.unit, record.position].filter(Boolean).join(' · ') }}
                  </div>
                  <div class="max-w-72 text-xs text-muted-foreground [overflow-wrap:anywhere]">
                    {{ record.source_url }}
                  </div>
                </template>
                <template v-else-if="column.key === 'reason'">
                  <Tag>{{ record.match_reason || 'auto' }}</Tag>
                </template>
                <template v-else-if="column.key === 'candidates'">
                  <div class="flex max-w-80 flex-wrap gap-1">
                    <Tag v-for="c in record.candidates" :key="c.id" color="blue">
                      {{ c.name }} ({{ c.short_code }})
                    </Tag>
                  </div>
                </template>
                <template v-else-if="column.key === 'decision'">
                  <Tag v-if="record.decision" color="green">
                    {{ record.decision.action }}
                    {{ record.decision.teacher_name ? `→ ${record.decision.teacher_name}` : '' }}
                  </Tag>
                  <span v-else class="text-muted-foreground">-</span>
                </template>
                <template v-else-if="column.key === 'actions'">
                  <div
                    v-if="canManage"
                    class="grid max-w-44 grid-cols-1 gap-1 [&_button]:h-auto! [&_button]:whitespace-normal!"
                  >
                    <Button
                      size="small"
                      type="primary"
                      @click="openDecide(record as Schema['TeacherHomepageMatchItem'], 'bind')"
                    >
                      {{ t('page.teacherHomepage.matches.bind') }}
                    </Button>
                    <Button
                      size="small"
                      @click="openDecide(record as Schema['TeacherHomepageMatchItem'], 'reject')"
                    >
                      {{ t('page.teacherHomepage.matches.reject') }}
                    </Button>
                    <Button
                      v-if="record.decision"
                      size="small"
                      danger
                      @click="openDecide(record as Schema['TeacherHomepageMatchItem'], 'revoke')"
                    >
                      {{ t('page.teacherHomepage.matches.revoke') }}
                    </Button>
                  </div>
                </template>
              </template>
            </Table>
            <Button
              v-if="matchesQuery.hasNextPage.value"
              :loading="matchesQuery.isFetching.value"
              @click="matchesQuery.fetchNextPage()"
              >{{ t('page.common.loadMore') }}</Button
            >
          </LoadState>
        </div>
      </TabPane>

      <TabPane key="controls" :tab="t('page.teacherHomepage.tabs.controls')">
        <div class="flex flex-col gap-3">
          <Select
            v-model:value="selectedTeacherId"
            data-testid="controls-teacher-select"
            show-search
            style="max-width: 360px"
            :placeholder="t('page.teacherHomepage.controls.selectTeacher')"
            :filter-option="false"
            :loading="teachersQuery.isFetching.value"
            :options="teacherOptions"
            @search="teacherText = $event"
          />
          <Button v-if="teachersQuery.error.value" danger @click="retryPages(teachersQuery)"
            >{{ errorText(teachersQuery.error.value) }} · {{ t('page.common.retry') }}</Button
          >
          <Button
            v-else-if="teachersQuery.hasNextPage.value"
            @click="teachersQuery.fetchNextPage()"
            >{{ t('page.common.loadMore') }}</Button
          >
          <LoadState
            v-if="selectedTeacherId"
            :status="
              controlsQuery.error.value ? 'error' : controlsQuery.data.value ? 'ready' : 'loading'
            "
            :error="controlsQuery.error.value ? errorCode(controlsQuery.error.value) : ''"
            @retry="controlsQuery.refetch()"
          >
            <Card
              v-if="controlsQuery.data.value"
              size="small"
              :title="controlsQuery.data.value.teacher_name"
            >
              <div class="flex flex-col gap-3">
                <Alert v-if="ctrlNotice" type="success" show-icon :message="ctrlNotice" />
                <Alert v-if="ctrlError" type="error" show-icon :message="ctrlError" />

                <div class="rounded border p-2 text-sm">
                  <strong>{{ t('page.teacherHomepage.controls.sourceSummary') }}</strong>
                  <div v-if="controlsQuery.data.value.source" class="mt-1 text-muted-foreground">
                    {{ controlsQuery.data.value.source.name }} ·
                    {{ controlsQuery.data.value.source.position }} ·
                    {{ controlsQuery.data.value.source.source_url }}
                  </div>
                  <div v-else class="mt-1 text-muted-foreground">
                    {{ t('page.teacherHomepage.controls.noSource') }}
                  </div>
                </div>

                <label class="grid gap-1 text-sm" style="max-width: 280px">
                  <span>{{ t('page.teacherHomepage.controls.visibility') }}</span>
                  <Select
                    v-model:value="ctrlForm.page_visibility"
                    :disabled="!canManage"
                    :options="[
                      {
                        value: 'visible',
                        label: t('page.teacherHomepage.controls.visibilityOptions.visible'),
                      },
                      {
                        value: 'hidden',
                        label: t('page.teacherHomepage.controls.visibilityOptions.hidden'),
                      },
                      {
                        value: 'stopped',
                        label: t('page.teacherHomepage.controls.visibilityOptions.stopped'),
                      },
                    ]"
                  />
                </label>

                <div class="grid gap-1 text-sm">
                  <div class="flex flex-wrap items-center gap-2">
                    <span>{{ t('page.teacherHomepage.controls.independent') }}</span>
                    <Switch
                      v-model:checked="ctrlForm.independent"
                      data-testid="controls-independent-switch"
                      :disabled="!canManage"
                    />
                  </div>
                  <span class="text-xs text-muted-foreground">
                    {{ t('page.teacherHomepage.controls.independentHint') }}
                  </span>
                </div>

                <div class="flex flex-col gap-2">
                  <div class="flex items-center justify-between">
                    <strong>{{ t('page.teacherHomepage.controls.rules') }}</strong>
                    <Button
                      v-if="canManage"
                      size="small"
                      @click="
                        ctrlForm.rules.push({
                          field: 'biography',
                          label: '',
                          hidden: true,
                          text: '',
                        })
                      "
                    >
                      {{ t('page.teacherHomepage.controls.addRule') }}
                    </Button>
                  </div>
                  <div
                    v-for="(rule, idx) in ctrlForm.rules"
                    :key="idx"
                    class="flex flex-wrap items-center gap-2"
                  >
                    <Select
                      v-model:value="rule.field"
                      data-testid="controls-rule-field"
                      style="width: 160px"
                      :disabled="!canManage"
                      :options="
                        allFieldKeys.map((k) => ({
                          value: k,
                          label: t(`page.teacherHomepage.fields.${k}`),
                        }))
                      "
                      @change="onRuleFieldChange(rule)"
                    />
                    <Input
                      v-if="isDynamicField(rule.field) && !rule.structuredOverride"
                      v-model:value="rule.label"
                      data-testid="controls-rule-label"
                      style="max-width: 180px"
                      :disabled="!canManage"
                      :placeholder="t('page.teacherHomepage.controls.label')"
                      @change="onRuleLabelChange(rule)"
                    />
                    <Checkbox
                      v-model:checked="rule.hidden"
                      :disabled="
                        !canManage || (!supportsTextOverride(rule) && !rule.structuredOverride)
                      "
                    >
                      {{ t('page.teacherHomepage.controls.hidden') }}
                    </Checkbox>
                    <Tag v-if="!rule.hidden && rule.structuredOverride" color="blue">
                      {{ t('page.teacherHomepage.controls.structuredRulePreserved') }}
                    </Tag>
                    <Input
                      v-else-if="!rule.hidden && supportsTextOverride(rule)"
                      v-model:value="rule.text"
                      style="max-width: 260px"
                      :disabled="!canManage"
                      :placeholder="t('page.teacherHomepage.controls.overrideText')"
                    />
                    <Button
                      v-if="canManage"
                      size="small"
                      danger
                      @click="ctrlForm.rules.splice(idx, 1)"
                    >
                      {{ t('page.common.delete') }}
                    </Button>
                  </div>
                </div>

                <div class="flex flex-wrap items-center gap-2">
                  <strong>{{ t('page.teacherHomepage.controls.overridePhoto') }}:</strong>
                  <label
                    v-if="canManage"
                    class="ant-btn ant-btn-sm inline-flex cursor-pointer items-center"
                  >
                    {{ t('page.teacherHomepage.controls.uploadPhoto') }}
                    <input
                      type="file"
                      data-testid="controls-override-photo-input"
                      accept="image/jpeg,image/png"
                      class="hidden"
                      :disabled="ctrlUploading || saveControlsMut.isPending.value"
                      @change="onUploadOverridePhoto"
                    />
                  </label>
                  <Button
                    v-if="canManage && (ctrlUploading || ctrlForm.override_photo_asset_id)"
                    size="small"
                    danger
                    @click="clearOverridePhoto"
                  >
                    {{ t('page.teacherHomepage.controls.clearPhoto') }}
                  </Button>
                  <img
                    v-if="photoURL"
                    :src="photoURL"
                    class="size-20 object-contain"
                    :alt="selectedTeacherId"
                  />
                  <span
                    v-if="ctrlForm.override_photo_asset_id"
                    class="text-xs text-muted-foreground"
                  >
                    {{
                      t('page.teacherHomepage.controls.photoReady', {
                        id: ctrlForm.override_photo_asset_id,
                      })
                    }}
                  </span>
                </div>

                <ReasonInput v-if="canManage" v-model="ctrlForm.reason" />

                <div>
                  <Button
                    v-if="canManage"
                    type="primary"
                    :loading="saveControlsMut.isPending.value || ctrlUploading"
                    @click="onSaveControls"
                  >
                    {{ t('page.teacherHomepage.controls.save') }}
                  </Button>
                </div>
              </div>
            </Card>
          </LoadState>
        </div>
      </TabPane>

      <TabPane key="runs" :tab="t('page.teacherHomepage.tabs.runs')">
        <Button class="mb-2" :loading="runsQuery.isFetching.value" @click="runsQuery.refetch()">{{
          t('page.common.refresh')
        }}</Button>
        <LoadState
          :status="runsQuery.error.value ? 'error' : runsQuery.data.value ? 'ready' : 'loading'"
          :error="runsQuery.error.value ? errorCode(runsQuery.error.value) : ''"
          @retry="runsQuery.refetch()"
        >
          <div v-if="runsQuery.data.value" class="flex flex-col gap-4">
            <Row :gutter="[16, 16]">
              <Col :xs="12" :sm="8">
                <Card size="small">
                  <Statistic
                    :title="t('page.teacherHomepage.runs.matched')"
                    :value="runsQuery.data.value.matched_count"
                  />
                </Card>
              </Col>
              <Col :xs="12" :sm="8">
                <Card size="small">
                  <Statistic
                    :title="t('page.teacherHomepage.runs.unmatched')"
                    :value="runsQuery.data.value.unmatched_count"
                  />
                </Card>
              </Col>
            </Row>

            <Card v-if="canRefresh" size="small">
              <div class="flex flex-col gap-3">
                <Alert v-if="runNotice" type="success" show-icon :message="runNotice" />
                <Alert v-if="runError" type="error" show-icon :message="runError" />
                <Space wrap>
                  <Select
                    v-model:value="triggerMode"
                    style="width: 150px"
                    :options="[
                      {
                        value: 'incremental',
                        label: t('page.teacherHomepage.runs.modeIncremental'),
                      },
                      { value: 'full', label: t('page.teacherHomepage.runs.modeFull') },
                    ]"
                  />
                  <Select
                    v-model:value="triggerSiteId"
                    style="min-width: 200px"
                    :options="[
                      { value: '', label: t('page.teacherHomepage.runs.allSites') },
                      ...(sitesQuery.data.value?.items ?? []).map((s) => ({
                        value: s.id,
                        label: `${s.name} (${s.code})`,
                      })),
                    ]"
                  />
                  <Button
                    type="primary"
                    :loading="triggerMut.isPending.value"
                    @click="onTriggerRefresh"
                  >
                    {{ t('page.teacherHomepage.runs.trigger') }}
                  </Button>
                </Space>
                <ReasonInput v-model="triggerReason" />
              </div>
            </Card>

            <Table
              :columns="runColumns"
              :scroll="{ x: 'max-content' }"
              :data-source="runsQuery.data.value.items"
              row-key="id"
              :pagination="false"
              size="small"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'status'">
                  <Tag
                    :color="
                      record.status === 'succeeded'
                        ? 'green'
                        : record.status === 'failed' || record.status === 'timed_out'
                          ? 'red'
                          : 'blue'
                    "
                  >
                    {{ record.status }}
                  </Tag>
                </template>
                <template v-else-if="column.key === 'mode'">
                  {{ record.mode }} / {{ record.trigger }}
                </template>
                <template v-else-if="column.key === 'counts'">
                  {{ record.matched_count }} / {{ record.unmatched_count }}
                </template>
                <template v-else-if="column.key === 'duration'">
                  {{ record.duration_ms }}
                </template>
                <template v-else-if="column.key === 'failure_reason'">
                  <code>{{ record.failure_reason || '-' }}</code>
                </template>
                <template v-else-if="column.key === 'requested_at'">
                  {{ format.dateTime(record.requested_at) }}
                </template>
              </template>
            </Table>
          </div>
        </LoadState>
      </TabPane>
    </Tabs>

    <Modal
      v-model:open="siteModalOpen"
      :title="
        editingSite ? t('page.teacherHomepage.sites.edit') : t('page.teacherHomepage.sites.add')
      "
      :closable="!saveSiteMut.isPending.value"
      :keyboard="!saveSiteMut.isPending.value"
      :mask-closable="!saveSiteMut.isPending.value"
      :confirm-loading="saveSiteMut.isPending.value"
      @ok="onSaveSite"
    >
      <div class="flex flex-col gap-3">
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.teacherHomepage.sites.code') }}</span>
          <Input
            v-model:value="siteForm.code"
            :disabled="!!editingSite"
            placeholder="main-faculty"
          />
        </label>
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.teacherHomepage.sites.name') }}</span>
          <Input v-model:value="siteForm.name" />
        </label>
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.teacherHomepage.sites.baseUrl') }}</span>
          <Input v-model:value="siteForm.base_url" placeholder="https://faculty.example.edu/" />
        </label>
        <label class="grid gap-1 text-sm">
          <span>{{ t('page.teacherHomepage.sites.adapterKey') }}</span>
          <Input v-model:value="siteForm.adapter_key" />
        </label>
        <Space>
          <span>{{ t('page.teacherHomepage.sites.enabled') }}</span>
          <Switch v-model:checked="siteForm.enabled" />
          <span>{{ t('page.teacherHomepage.sites.scheduleEnabled') }}</span>
          <Switch v-model:checked="siteForm.schedule_enabled" />
        </Space>
        <template v-if="siteForm.schedule_enabled">
          <label class="grid gap-1 text-sm">
            <span>{{ t('page.teacherHomepage.sites.scheduleDays') }}</span>
            <Input v-model:value="siteForm.schedule_days" />
          </label>
          <div class="grid grid-cols-2 gap-2">
            <label class="grid gap-1 text-sm">
              <span>{{ t('page.teacherHomepage.sites.scheduleStart') }}</span>
              <InputNumber v-model:value="siteForm.schedule_start_minute" :min="0" :max="1439" />
            </label>
            <label class="grid gap-1 text-sm">
              <span>{{ t('page.teacherHomepage.sites.scheduleWindow') }}</span>
              <InputNumber v-model:value="siteForm.schedule_window_minutes" :min="5" :max="120" />
            </label>
          </div>
          <label class="grid gap-1 text-sm">
            <span>{{ t('page.teacherHomepage.sites.scheduleTimezone') }}</span>
            <Input v-model:value="siteForm.schedule_timezone" />
          </label>
        </template>
        <Alert v-if="siteError" type="error" :message="siteError" />
        <ReasonInput v-model="siteForm.reason" />
      </div>
    </Modal>

    <Modal
      v-model:open="decideModalOpen"
      :title="t(`page.teacherHomepage.matches.${decideAction}`)"
      :closable="!decideMut.isPending.value"
      :keyboard="!decideMut.isPending.value"
      :mask-closable="!decideMut.isPending.value"
      :confirm-loading="decideMut.isPending.value"
      @ok="onConfirmDecision"
    >
      <div class="flex flex-col gap-3">
        <label v-if="decideAction === 'bind'" class="grid gap-1 text-sm">
          <span>{{ t('page.teacherHomepage.matches.selectTeacher') }}</span>
          <Select
            v-model:value="decideTeacherId"
            show-search
            :filter-option="false"
            :loading="teachersQuery.isFetching.value"
            :options="teacherOptions"
            @search="teacherText = $event"
          />
          <Button v-if="teachersQuery.error.value" danger @click="retryPages(teachersQuery)"
            >{{ errorText(teachersQuery.error.value) }} · {{ t('page.common.retry') }}</Button
          >
          <Button
            v-else-if="teachersQuery.hasNextPage.value"
            @click="teachersQuery.fetchNextPage()"
            >{{ t('page.common.loadMore') }}</Button
          >
        </label>
        <Alert v-if="matchError" type="error" :message="matchError" />
        <ReasonInput v-model="decideReason" />
      </div>
    </Modal>
  </AdminPage>
</template>
