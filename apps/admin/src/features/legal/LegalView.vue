<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Card,
  Drawer,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Space,
  Switch,
  Table,
  TabPane,
  Tabs,
  Tag,
  TypographyText,
} from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import {
  errorCode,
  useErrorText,
  useFormat,
  useRuntime,
  useScopedMutation,
  useScopedQuery,
} from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { isConflict } from '../../shared/editing'
import { stateColor } from '../../shared/ui/state-color'

type Schema = components['schemas']
type LocaleContent = Schema['LocaleContent']
type LegalPreview = Schema['LegalPreviewResult']
type Version = Schema['AdminLegalVersionDetail']

const ALL_LOCALES = [
  'zh-CN',
  'en-US',
  'fr-FR',
  'ru-RU',
  'ja-JP',
  'ko-KR',
  'es-ES',
  'ar-EG',
] as const

const { t, te } = useI18n()
function documentTitle(slug: string) {
  const key = 'legal.documents.' + slug
  return te(key) ? t(key) : ''
}
function documentLabel(slug: string) {
  return [documentTitle(slug), slug].filter(Boolean).join(' · ')
}
const todayDate = () => new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai' }).format(new Date())
function isInEffect(v: { status?: string; effective_date?: string }) {
  return v.status === 'published' && (!v.effective_date || v.effective_date <= todayDate())
}

const format = useFormat()
const errorText = useErrorText()
const { client, sessionEpoch, principal } = useRuntime()

const activeTab = ref('documents')

const docsQuery = useScopedQuery(
  'admin-legal-docs',
  async (api) => (await api().GET('/api/v1/admin/legal/documents')).data!,
)
const varsQuery = useScopedQuery(
  'admin-legal-vars',
  async (api) => (await api().GET('/api/v1/admin/legal/variables')).data!,
)

// Create draft modal
const createOpen = ref(false)
const createSlug = ref('terms')
const createVersion = ref('')
const createEffectiveDate = ref('')
const createRequireReread = ref(false)
const createReason = ref('')
const createDoc = computed(() => docsQuery.data.value?.find((d) => d.slug === createSlug.value))

function openCreate() {
  createDraft.reset()
  createReason.value = createVersion.value = createEffectiveDate.value = ''
  createRequireReread.value = false
  createOpen.value = true
}

const createDraft = useScopedMutation<{
  slug: string
  version: string
  effective_date?: string
  require_reread: boolean
  reason?: string
}>(async (http, input, key) => {
  const epoch = sessionEpoch.value
  const { data } = await http.api().POST('/api/v1/admin/legal/documents/{slug}/versions', {
    params: { path: { slug: input.slug }, header: { 'Idempotency-Key': key } },
    body: {
      version: input.version,
      effective_date: input.effective_date || undefined,
      require_reread: input.require_reread,
      translations: {},
      reason: input.reason,
    },
  })
  await client.invalidateQueries({ queryKey: ['admin-legal-docs', epoch] })
  createOpen.value = false
  createVersion.value = ''
  createReason.value = ''
  if (data) selected.value = { slug: data.slug, version: data.version }
})

// Version detail / editor drawer
const selected = ref<{ slug: string; version: string }>()
const selectedDoc = computed(() =>
  docsQuery.data.value?.find((d) => d.slug === selected.value?.slug),
)
const detailQuery = useScopedQuery(
  'admin-legal-detail',
  async (api) => {
    if (!selected.value) return null
    return (
      await api().GET('/api/v1/admin/legal/documents/{slug}/versions/{version}', {
        params: { path: selected.value },
      })
    ).data!
  },
  () => (selected.value ? `${selected.value.slug}:${selected.value.version}` : ''),
)

const editLocale = ref<string>('zh-CN')
const editEffectiveDate = ref('')
const editRequireReread = ref(false)
const editReason = ref('')
const editTranslations = reactive<Record<string, { title: string; markdown: string }>>({})
const previewResult = ref<LegalPreview>()
const conflictPending = ref(false)

const detail = computed(() => detailQuery.data.value ?? undefined)
const isDraft = computed(() => detail.value?.status === 'draft')
const needsReason = computed(() => !principal.value?.is_super_admin && !editReason.value.trim())
const draftDirty = computed(() => {
  const cur = detail.value
  if (!cur || cur.status !== 'draft') return false
  if (editEffectiveDate.value.trim() !== (cur.effective_date ?? '')) return true
  if (!selectedDoc.value?.requires_consent && editRequireReread.value !== cur.require_reread) {
    return true
  }
  return ALL_LOCALES.some((loc) => {
    const savedLoc = cur.translations?.[loc]
    const editLoc = editTranslations[loc]
    return (
      (editLoc?.title ?? '').trim() !== (savedLoc?.title ?? '') ||
      (editLoc?.markdown ?? '') !== (savedLoc?.markdown ?? '')
    )
  })
})

function loadVersion(val: Version) {
  conflictPending.value = false
  previewResult.value = undefined
  editEffectiveDate.value = val.effective_date ?? ''
  editRequireReread.value = val.require_reread
  for (const loc of ALL_LOCALES) {
    const entry = val.translations?.[loc]
    editTranslations[loc] = { title: entry?.title ?? '', markdown: entry?.markdown ?? '' }
  }
}

watch(draftDirty, (dirty) => {
  if (dirty) previewResult.value = undefined
})

watch(
  selected,
  () => {
    conflictPending.value = false
    previewResult.value = undefined
    editLocale.value = 'zh-CN'
    editReason.value = ''
    write.reset()
    previewDraft.reset()
  },
  { flush: 'sync' },
)
watch(
  detail,
  (val) => {
    if (
      !conflictPending.value &&
      val &&
      val.slug === selected.value?.slug &&
      val.version === selected.value.version
    ) {
      loadVersion(val)
    }
  },
  { immediate: true },
)

async function reloadLatest() {
  conflictPending.value = false
  write.reset()
  previewDraft.reset()
  previewResult.value = undefined
  const [res] = await Promise.all([detailQuery.refetch(), docsQuery.refetch()])
  const latest = res.data
  if (latest && latest.slug === selected.value?.slug && latest.version === selected.value.version) {
    loadVersion(latest)
  }
}

function formatIssue(issue: LegalPreview['issues'][number]) {
  const loc = issue.locale || '*'
  switch (issue.code) {
    case 'missing_effective_date':
      return t('legal.issues.missingEffectiveDate')
    case 'missing_locale_content':
      return t('legal.issues.missingLocaleContent', { locale: loc })
    case 'raw_html_forbidden':
      return t('legal.issues.rawHtmlForbidden', { locale: loc })
    case 'unsafe_url_scheme':
      return t('legal.issues.unsafeUrlScheme', { locale: loc })
    case 'unknown_variable': {
      const name = /"([^"]+)"/.exec(issue.message)?.[1]
      return name
        ? t('legal.issues.unknownVariable', { locale: loc, name })
        : t('legal.issues.unknownVariableGeneric', { locale: loc })
    }
    default:
      return issue.locale ? `${issue.locale} · ${issue.message}` : issue.message
  }
}

const previewDraft = useScopedMutation<{ slug: string; version: string }, LegalPreview>(
  async (http, { slug, version }) =>
    (
      await http.api().POST('/api/v1/admin/legal/documents/{slug}/versions/{version}/preview', {
        params: { path: { slug, version } },
      })
    ).data!,
)

function preview() {
  const cur = detail.value
  if (
    !cur ||
    !isDraft.value ||
    draftDirty.value ||
    conflictPending.value ||
    write.isPending.value ||
    previewDraft.isPending.value
  )
    return
  write.reset()
  previewResult.value = undefined
  previewDraft.mutate(
    { slug: cur.slug, version: cur.version },
    {
      onSuccess(data) {
        if (
          !draftDirty.value &&
          selected.value?.slug === data.slug &&
          selected.value.version === data.version
        ) {
          previewResult.value = data
        }
      },
      onError(error) {
        if (isConflict(error)) {
          conflictPending.value = true
          void docsQuery.refetch()
        }
      },
    },
  )
}

type VersionAction = 'save' | 'archive' | 'delete' | 'publish'
type Write = { slug: string; version: string; revision: number; reason?: string } & (
  | {
      action: 'save'
      effective_date: string
      require_reread: boolean
      translations: Record<string, LocaleContent>
    }
  | { action: 'publish'; publication_digest: string }
  | { action: 'archive' | 'delete' }
)

const write = useScopedMutation<Write, Version | undefined>(async (http, input) => {
  const { slug, version, revision, reason } = input
  const params = { path: { slug, version } }
  const body = { expected_revision: revision, reason }
  switch (input.action) {
    case 'save':
      return (
        await http.api().PUT('/api/v1/admin/legal/documents/{slug}/versions/{version}', {
          params,
          body: {
            ...body,
            effective_date: input.effective_date,
            require_reread: input.require_reread,
            translations: input.translations,
          },
        })
      ).data
    case 'publish':
      return (
        await http.api().POST('/api/v1/admin/legal/documents/{slug}/versions/{version}/publish', {
          params,
          body: { ...body, publication_digest: input.publication_digest },
        })
      ).data
    case 'archive':
      return (
        await http.api().POST('/api/v1/admin/legal/documents/{slug}/versions/{version}/archive', {
          params,
          body,
        })
      ).data
    case 'delete':
      await http
        .api()
        .DELETE('/api/v1/admin/legal/documents/{slug}/versions/{version}', {
          params,
          body: { reason },
        })
  }
})

function submit(action: VersionAction) {
  const cur = detail.value
  if (
    !cur ||
    write.isPending.value ||
    previewDraft.isPending.value ||
    needsReason.value ||
    (action === 'archive' ? cur.status !== 'published' : !isDraft.value)
  )
    return
  const base = {
    slug: cur.slug,
    version: cur.version,
    revision: cur.revision,
    reason: editReason.value.trim() || undefined,
  }
  let request: Write
  if (action === 'save') {
    const translations: Record<string, LocaleContent> = {}
    for (const loc of ALL_LOCALES) {
      const entry = editTranslations[loc]!
      if (entry.title || entry.markdown || cur.translations[loc]) {
        translations[loc] = { title: entry.title.trim(), markdown: entry.markdown }
      }
    }
    request = {
      ...base,
      action,
      translations,
      effective_date: editEffectiveDate.value.trim(),
      require_reread: selectedDoc.value?.requires_consent ? false : editRequireReread.value,
    }
  } else if (action === 'publish') {
    if (draftDirty.value || !previewResult.value?.ready_to_publish) return
    request = { ...base, action, publication_digest: previewResult.value.publication_digest }
  } else {
    request = { ...base, action }
  }
  previewResult.value = undefined
  previewDraft.reset()
  write.mutate(request, {
    onError(error) {
      if (isConflict(error)) {
        conflictPending.value = true
        void docsQuery.refetch()
      }
    },
    onSuccess(saved) {
      conflictPending.value = false
      void docsQuery.refetch()
      if (selected.value?.slug !== cur.slug || selected.value.version !== cur.version) return
      editReason.value = ''
      if (action === 'delete') {
        selected.value = undefined
      } else if (saved) {
        loadVersion(saved)
        client.setQueryData(detailQuery.queryKey.value, saved)
      }
    },
  })
}

function fillAllLocalesFromCurrent() {
  const src = editTranslations[editLocale.value]
  if (!src || (!src.title && !src.markdown)) return
  for (const loc of ALL_LOCALES) {
    if (!editTranslations[loc]?.title && !editTranslations[loc]?.markdown) {
      editTranslations[loc] = { ...src }
    }
  }
}

// Variables CRUD
const varModalOpen = ref(false)
const varMode = ref<'create' | 'edit'>('create')
const varKey = ref('')
const varDesc = ref('')
const varVal = ref('')
const varRev = ref(0)
const varReason = ref('')

type VariableWrite = {
  key: string
  value: string
  description: string
  reason?: string
  revision?: number
}
const saveVar = useScopedMutation<VariableWrite>(async (http, input) => {
  const epoch = sessionEpoch.value
  const { key, value, description, reason, revision } = input
  if (revision == null) {
    await http
      .api()
      .POST('/api/v1/admin/legal/variables', { body: { key, description, value, reason } })
  } else {
    await http.api().PUT('/api/v1/admin/legal/variables/{key}', {
      params: { path: { key } },
      body: { expected_revision: revision, description, value, reason },
    })
  }
  await client.invalidateQueries({ queryKey: ['admin-legal-vars', epoch] })
})
function submitVariable() {
  if (saveVar.isPending.value) return
  saveVar.mutate(
    {
      key: varKey.value.trim(),
      description: varDesc.value.trim(),
      value: varVal.value,
      reason: varReason.value.trim() || undefined,
      revision: varMode.value === 'create' ? undefined : varRev.value,
    },
    {
      onSuccess() {
        varModalOpen.value = false
      },
      onError(error) {
        if (isConflict(error)) void varsQuery.refetch()
      },
    },
  )
}

const deleteVarTarget = ref<Schema['LegalVariable']>()
const deleteVarReason = ref('')

const deleteVar = useScopedMutation<{ key: string; reason?: string }>(async (http, input) => {
  const epoch = sessionEpoch.value
  await http.api().DELETE('/api/v1/admin/legal/variables/{key}', {
    params: { path: { key: input.key } },
    body: { reason: input.reason },
  })
  deleteVarTarget.value = undefined
  deleteVarReason.value = ''
  await client.invalidateQueries({ queryKey: ['admin-legal-vars', epoch] })
})

function removeVariable() {
  const item = deleteVarTarget.value
  if (
    !item ||
    deleteVar.isPending.value ||
    (!principal.value?.is_super_admin && !deleteVarReason.value.trim())
  )
    return
  deleteVar.mutate(
    {
      key: item.key,
      reason: deleteVarReason.value.trim() || undefined,
    },
    {
      onError(error) {
        if (isConflict(error)) void varsQuery.refetch()
      },
    },
  )
}

const versionColumns = computed(() => [
  { dataIndex: 'version', title: t('legal.version') },
  { key: 'status', title: t('page.common.status') },
  { dataIndex: 'effective_date', title: t('legal.effectiveDate') },
  { key: 'published', title: t('legal.publishedAt') },
  { key: 'actions', title: t('page.common.operation'), width: 144, fixed: 'right' as const },
])

const varColumns = computed(() => [
  { dataIndex: 'key', title: t('legal.varKey') },
  { dataIndex: 'value', title: t('legal.varValue') },
  { dataIndex: 'description', title: t('legal.varDesc') },
  { key: 'actions', title: t('page.common.operation'), width: 156, fixed: 'right' as const },
])
</script>

<template>
  <AdminPage :title="t('legal.title')" :description="t('legal.description')">
    <Tabs v-model:activeKey="activeTab">
      <TabPane key="documents" :tab="t('legal.documentsTab')">
        <div class="mb-3 flex flex-wrap items-center gap-2">
          <Button type="primary" data-testid="legal-new-draft-btn" @click="openCreate">
            {{ t('legal.createDraft') }}
          </Button>
        </div>
        <LoadState
          :status="docsQuery.error.value ? 'error' : docsQuery.data.value ? 'ready' : 'loading'"
          :error="docsQuery.error.value ? errorCode(docsQuery.error.value) : ''"
          @retry="docsQuery.refetch()"
        >
          <div v-if="docsQuery.data.value" class="flex flex-col gap-4">
            <Card
              v-for="doc in docsQuery.data.value"
              :key="doc.slug"
              size="small"
              class="wrap-heading"
            >
              <template #title>
                <div class="flex flex-wrap items-baseline gap-x-2">
                  <span v-if="documentTitle(doc.slug)">{{ documentTitle(doc.slug) }}</span>
                  <code class="text-xs font-normal text-muted-foreground">{{ doc.slug }}</code>
                </div>
              </template>
              <template #extra>
                <Space>
                  <Tag v-if="doc.requires_consent" color="blue">{{
                    t('legal.requiresConsent')
                  }}</Tag>
                  <Tag v-if="doc.requires_reading" color="orange">{{
                    t('legal.requiresReading')
                  }}</Tag>
                </Space>
              </template>
              <Table
                :columns="versionColumns"
                :scroll="{ x: 'max-content' }"
                :data-source="doc.versions"
                row-key="id"
                :pagination="false"
                size="small"
              >
                <template #bodyCell="{ column, record }">
                  <Space v-if="column.key === 'status'" :size="4" wrap>
                    <Tag :color="stateColor(record.status)">
                      {{ t('legal.status.' + record.status) }}
                    </Tag>
                    <Tag v-if="isInEffect(record)" color="green">
                      {{ t('legal.status.inEffect') }}
                    </Tag>
                  </Space>
                  <template v-else-if="column.key === 'published'">
                    {{ record.published_at ? format.dateTime(record.published_at) : '—' }}
                  </template>
                  <Button
                    v-else-if="column.key === 'actions'"
                    class="h-auto! whitespace-nowrap!"
                    type="link"
                    size="small"
                    @click="selected = { slug: doc.slug, version: record.version }"
                  >
                    {{
                      record.status === 'draft' ? t('legal.editDraft') : t('legal.inspectVersion')
                    }}
                  </Button>
                </template>
              </Table>
            </Card>
          </div>
        </LoadState>
      </TabPane>

      <TabPane key="variables" :tab="t('legal.variablesTab')">
        <div class="mb-3 flex flex-wrap items-center gap-2">
          <Button
            type="primary"
            @click="
              () => {
                varMode = 'create'
                varKey = ''
                varDesc = ''
                varVal = ''
                varRev = 0
                varReason = ''
                saveVar.reset()
                varModalOpen = true
              }
            "
          >
            {{ t('legal.addVariable') }}
          </Button>
        </div>
        <LoadState
          :status="varsQuery.error.value ? 'error' : varsQuery.data.value ? 'ready' : 'loading'"
          :error="varsQuery.error.value ? errorCode(varsQuery.error.value) : ''"
          @retry="varsQuery.refetch()"
        >
          <Table
            :columns="varColumns"
            :scroll="{ x: 'max-content' }"
            :data-source="varsQuery.data.value ?? []"
            row-key="key"
            :pagination="false"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <Space v-if="column.key === 'actions'">
                <Button
                  type="link"
                  size="small"
                  @click="
                    () => {
                      varMode = 'edit'
                      varKey = record.key
                      varDesc = record.description
                      varVal = record.value
                      varRev = record.revision
                      varReason = ''
                      saveVar.reset()
                      varModalOpen = true
                    }
                  "
                >
                  {{ t('page.common.edit') }}
                </Button>
                <Button
                  danger
                  type="link"
                  size="small"
                  :data-testid="`legal-delete-var-btn-${record.key}`"
                  @click="
                    () => {
                      deleteVarTarget = record as Schema['LegalVariable']
                      deleteVarReason = ''
                      deleteVar.reset()
                    }
                  "
                >
                  {{ t('page.common.delete') }}
                </Button>
              </Space>
            </template>
          </Table>
        </LoadState>
      </TabPane>
    </Tabs>

    <Modal
      :open="createOpen"
      :title="t('legal.createDraft')"
      :confirm-loading="createDraft.isPending.value"
      @ok="
        createDraft.mutate({
          slug: createSlug,
          version: createVersion.trim(),
          effective_date: createEffectiveDate.trim() || undefined,
          require_reread: createDoc?.requires_consent ? false : createRequireReread,
          reason: createReason.trim() || undefined,
        })
      "
      @cancel="!createDraft.isPending.value && (createOpen = false)"
    >
      <Form layout="vertical">
        <FormItem :label="t('legal.document')">
          <Select
            v-model:value="createSlug"
            data-testid="legal-draft-slug"
            :options="
              (docsQuery.data.value ?? []).map((d) => ({
                value: d.slug,
                label: documentLabel(d.slug),
              }))
            "
          />
        </FormItem>
        <FormItem :label="t('legal.version')">
          <Input
            v-model:value="createVersion"
            data-testid="legal-draft-version"
            placeholder="v2026-02"
          />
        </FormItem>
        <FormItem :label="t('legal.effectiveDate')">
          <Input v-model:value="createEffectiveDate" placeholder="2026-03-01" />
        </FormItem>
        <Alert
          v-if="createDoc?.requires_consent"
          type="info"
          class="mb-3"
          data-testid="legal-consent-reaccept-hint"
          :message="t('legal.consentAutoReaccept')"
        />
        <FormItem v-else :label="t('legal.requireReread')">
          <Switch v-model:checked="createRequireReread" data-testid="legal-create-reread" />
        </FormItem>
        <ReasonInput v-model="createReason" />
        <Alert
          v-if="createDraft.error.value"
          type="error"
          :message="errorText(createDraft.error.value)"
        />
      </Form>
    </Modal>

    <Drawer
      :open="!!selected"
      :title="selected ? `${documentLabel(selected.slug)} · ${selected.version}` : ''"
      :width="760"
      @close="!write.isPending.value && (selected = undefined)"
    >
      <LoadState
        :status="detailQuery.error.value ? 'error' : detailQuery.data.value ? 'ready' : 'loading'"
        :error="detailQuery.error.value ? errorCode(detailQuery.error.value) : ''"
        @retry="detailQuery.refetch()"
      >
        <div v-if="detail" class="flex min-w-0 flex-col gap-4">
          <Space wrap>
            <Tag :color="stateColor(detail.status)">
              {{ t('legal.status.' + detail.status) }}
            </Tag>
            <Tag v-if="isInEffect(detail)" color="green">
              {{ t('legal.status.inEffect') }}
            </Tag>
            <code v-if="detail.publication_digest">
              {{ detail.publication_digest.slice(0, 16) }}
            </code>
          </Space>

          <Form layout="vertical">
            <Space wrap>
              <FormItem :label="t('legal.effectiveDate')">
                <Input
                  v-model:value="editEffectiveDate"
                  :disabled="!isDraft || write.isPending.value"
                  placeholder="2026-03-01"
                />
              </FormItem>
              <FormItem v-if="!selectedDoc?.requires_consent" :label="t('legal.requireReread')">
                <Switch
                  v-model:checked="editRequireReread"
                  data-testid="legal-edit-reread"
                  :disabled="!isDraft || write.isPending.value"
                />
              </FormItem>
            </Space>
            <Alert
              v-if="selectedDoc?.requires_consent"
              type="info"
              class="mb-3"
              data-testid="legal-drawer-consent-reaccept-hint"
              :message="t('legal.consentAutoReaccept')"
            />

            <Tabs v-model:activeKey="editLocale" size="small">
              <TabPane v-for="loc in ALL_LOCALES" :key="loc" :tab="loc">
                <FormItem :label="t('legal.localeTitle')">
                  <Input
                    :dir="loc === 'ar-EG' ? 'rtl' : 'ltr'"
                    v-model:value="editTranslations[loc]!.title"
                    :disabled="!isDraft || write.isPending.value"
                    :data-testid="`legal-title-${loc}`"
                  />
                </FormItem>
                <FormItem :label="t('legal.localeMarkdown')">
                  <Input.TextArea
                    :dir="loc === 'ar-EG' ? 'rtl' : 'ltr'"
                    v-model:value="editTranslations[loc]!.markdown"
                    :rows="8"
                    :disabled="!isDraft || write.isPending.value"
                    :data-testid="`legal-md-${loc}`"
                  />
                </FormItem>
              </TabPane>
            </Tabs>

            <ReasonInput v-model="editReason" />
          </Form>

          <Alert
            v-if="conflictPending"
            type="warning"
            show-icon
            data-testid="legal-conflict-banner"
            :message="t('legal.conflictKept')"
          >
            <template #action>
              <Button
                size="small"
                data-testid="legal-reload-latest"
                :loading="detailQuery.isFetching.value"
                @click="reloadLatest"
              >
                {{ t('legal.loadLatest') }}
              </Button>
            </template>
          </Alert>
          <Alert
            v-else-if="write.error.value || previewDraft.error.value"
            type="error"
            :message="errorText(write.error.value ?? previewDraft.error.value)"
          />
          <p v-if="isDraft && draftDirty && !conflictPending" class="m-0 text-sm text-muted-foreground" data-testid="legal-save-before-preview">
            {{ t('legal.saveBeforePreview') }}
          </p>

          <Space v-if="isDraft" wrap>
            <Button
              type="default"
              data-testid="legal-fill-locales-btn"
              :disabled="write.isPending.value"
              @click="fillAllLocalesFromCurrent"
            >
              {{ t('legal.fillMissingLocales') }}
            </Button>
            <Button
              type="primary"
              data-testid="legal-save-draft-btn"
              :loading="write.isPending.value"
              :disabled="write.isPending.value || previewDraft.isPending.value || needsReason"
              @click="submit('save')"
            >
              {{ t('page.common.save') }}
            </Button>
            <Button
              data-testid="legal-preview-btn"
              :loading="previewDraft.isPending.value"
              :disabled="draftDirty || conflictPending || write.isPending.value || previewDraft.isPending.value"
              @click="preview"
            >
              {{ t('legal.previewAndValidate') }}
            </Button>
            <Button
              v-if="previewResult?.ready_to_publish && !draftDirty"
              type="primary"
              danger
              data-testid="legal-publish-btn"
              :loading="write.isPending.value"
              :disabled="write.isPending.value || needsReason"
              @click="submit('publish')"
            >
              {{ t('legal.publishAtomic') }}
            </Button>
            <Button
              danger
              data-testid="legal-delete-draft-btn"
              :loading="write.isPending.value"
              :disabled="write.isPending.value || needsReason"
              @click="submit('delete')"
            >
              {{ t('page.common.delete') }}
            </Button>
          </Space>

          <Space v-else-if="detail.status === 'published'">
            <Button
              danger
              :loading="write.isPending.value"
              :disabled="write.isPending.value || needsReason"
              @click="submit('archive')"
            >
              {{ t('legal.archiveAction') }}
            </Button>
          </Space>

          <Card v-if="previewResult" size="small" :title="t('legal.previewResult')">
            <div class="flex flex-col gap-2">
              <div>
                <strong>{{ t('legal.digest') }}:</strong>
                <TypographyText
                  class="block min-w-0 [overflow-wrap:anywhere]"
                  dir="ltr"
                  :copyable="{ text: previewResult.publication_digest }"
                  >{{ previewResult.publication_digest }}</TypographyText
                >
              </div>
              <Alert
                v-if="!previewResult.ready_to_publish"
                type="warning"
                :message="t('legal.validationIssues')"
              >
                <template #description>
                  <ul class="m-0 list-disc ps-4">
                    <li v-for="(issue, idx) in previewResult.issues" :key="idx">
                      {{ formatIssue(issue) }}
                    </li>
                  </ul>
                </template>
              </Alert>
              <Alert v-else type="success" :message="t('legal.readyToPublish')" />
              <div
                v-if="previewResult.translations[editLocale]?.html"
                :dir="editLocale === 'ar-EG' ? 'rtl' : 'ltr'"
                class="rounded border border-border p-3 [overflow-wrap:anywhere]"
                v-html="previewResult.translations[editLocale]!.html"
              />
            </div>
          </Card>
        </div>
      </LoadState>
    </Drawer>

    <Modal
      :open="varModalOpen"
      :title="varMode === 'create' ? t('legal.addVariable') : t('legal.editVariable')"
      :confirm-loading="saveVar.isPending.value"
      @ok="submitVariable"
      @cancel="!saveVar.isPending.value && (varModalOpen = false)"
    >
      <Form layout="vertical">
        <FormItem :label="t('legal.varKey')">
          <Input
            v-model:value="varKey"
            :disabled="varMode === 'edit'"
            placeholder="support_email"
          />
        </FormItem>
        <FormItem :label="t('legal.varValue')">
          <Input v-model:value="varVal" />
        </FormItem>
        <FormItem :label="t('legal.varDesc')">
          <Input v-model:value="varDesc" />
        </FormItem>
        <ReasonInput v-model="varReason" />
        <Alert v-if="saveVar.error.value" type="error" :message="errorText(saveVar.error.value)" />
      </Form>
    </Modal>

    <Modal
      :open="!!deleteVarTarget"
      :title="t('legal.deleteVariable')"
      :confirm-loading="deleteVar.isPending.value"
      :ok-button-props="{
        danger: true,
        disabled: !principal?.is_super_admin && !deleteVarReason.trim(),
      }"
      @ok="removeVariable"
      @cancel="!deleteVar.isPending.value && (deleteVarTarget = undefined)"
    >
      <Form layout="vertical">
        <p class="m-0 mb-3">
          <code>{{ deleteVarTarget?.key }}</code>
        </p>
        <ReasonInput v-model="deleteVarReason" />
        <Alert
          v-if="deleteVar.error.value"
          type="error"
          :message="errorText(deleteVar.error.value)"
        />
      </Form>
    </Modal>
  </AdminPage>
</template>
