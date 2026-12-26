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
import { stateColor } from '../../shared/ui/state-color'

type Schema = components['schemas']
type LocaleContent = Schema['LocaleContent']
type LegalPreview = Schema['LegalPreviewResult']

const ALL_LOCALES = ['zh-CN', 'en-US', 'fr-FR', 'ru-RU', 'ja-JP', 'ko-KR', 'es-ES', 'ar-EG'] as const

const { t, te } = useI18n()
function documentTitle(slug: string) {
  const key = 'legal.documents.' + slug
  return te(key) ? t(key) : ''
}
function documentLabel(slug: string) {
  return [documentTitle(slug), slug].filter(Boolean).join(' · ')
}
const format = useFormat()
const errorText = useErrorText()
const { client, sessionEpoch, principal } = useRuntime()

const activeTab = ref('documents')

const docsQuery = useScopedQuery('admin-legal-docs', async (api) =>
  (await api().GET('/api/v1/admin/legal/documents')).data!,
)
const varsQuery = useScopedQuery('admin-legal-vars', async (api) =>
  (await api().GET('/api/v1/admin/legal/variables')).data!,
)

// Create draft modal
const createOpen = ref(false)
const createSlug = ref('terms')
const createVersion = ref('')
const createEffectiveDate = ref('')
const createRequireReread = ref(false)
const createReason = ref('')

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

watch(
  () => detailQuery.data.value,
  (val) => {
    previewResult.value = undefined
    if (!val) return
    editEffectiveDate.value = val.effective_date ?? ''
    editRequireReread.value = val.require_reread
    for (const loc of ALL_LOCALES) {
      const existing = val.translations?.[loc]
      editTranslations[loc] = {
        title: existing?.title ?? '',
        markdown: existing?.markdown ?? '',
      }
    }
  },
  { immediate: true },
)

const isDraft = computed(() => detailQuery.data.value?.status === 'draft')

const saveDraft = useScopedMutation<void>(async (http) => {
  const cur = detailQuery.data.value
  if (!cur) return
  const epoch = sessionEpoch.value
  const translations: Record<string, LocaleContent> = {}
  for (const loc of ALL_LOCALES) {
    const entry = editTranslations[loc]
    if (entry && (entry.title.trim() || entry.markdown.trim())) {
      translations[loc] = { title: entry.title.trim(), markdown: entry.markdown }
    }
  }
  await http.api().PUT('/api/v1/admin/legal/documents/{slug}/versions/{version}', {
    params: { path: { slug: cur.slug, version: cur.version } },
    body: {
      expected_revision: cur.revision,
      effective_date: editEffectiveDate.value.trim() || undefined,
      require_reread: editRequireReread.value,
      translations,
      reason: editReason.value.trim() || undefined,
    },
  })
  previewResult.value = undefined
  await Promise.all([
    client.invalidateQueries({ queryKey: ['admin-legal-detail', epoch] }),
    client.invalidateQueries({ queryKey: ['admin-legal-docs', epoch] }),
  ])
})

const previewDraft = useScopedMutation<void, LegalPreview>(async (http) => {
  const cur = detailQuery.data.value
  if (!cur) throw new Error('missing version')
  const { data } = await http
    .api()
    .POST('/api/v1/admin/legal/documents/{slug}/versions/{version}/preview', {
      params: { path: { slug: cur.slug, version: cur.version } },
    })
  previewResult.value = data!
  return data!
})

const publishDraft = useScopedMutation<void>(async (http) => {
  const cur = detailQuery.data.value
  const prev = previewResult.value
  if (!cur || !prev) return
  const epoch = sessionEpoch.value
  await http.api().POST('/api/v1/admin/legal/documents/{slug}/versions/{version}/publish', {
    params: { path: { slug: cur.slug, version: cur.version } },
    body: {
      expected_revision: cur.revision,
      publication_digest: prev.publication_digest,
      reason: editReason.value.trim() || undefined,
    },
  })
  previewResult.value = undefined
  await Promise.all([
    client.invalidateQueries({ queryKey: ['admin-legal-detail', epoch] }),
    client.invalidateQueries({ queryKey: ['admin-legal-docs', epoch] }),
  ])
})

const archiveVersion = useScopedMutation<void>(async (http) => {
  const cur = detailQuery.data.value
  if (!cur) return
  const epoch = sessionEpoch.value
  await http.api().POST('/api/v1/admin/legal/documents/{slug}/versions/{version}/archive', {
    params: { path: { slug: cur.slug, version: cur.version } },
    body: {
      expected_revision: cur.revision,
      reason: editReason.value.trim() || undefined,
    },
  })
  await Promise.all([
    client.invalidateQueries({ queryKey: ['admin-legal-detail', epoch] }),
    client.invalidateQueries({ queryKey: ['admin-legal-docs', epoch] }),
  ])
})

const deleteDraft = useScopedMutation<{ slug: string; version: string; reason?: string }>(
  async (http, input) => {
    const epoch = sessionEpoch.value
    await http.api().DELETE('/api/v1/admin/legal/documents/{slug}/versions/{version}', {
      params: { path: { slug: input.slug, version: input.version } },
      body: { reason: input.reason },
    })
    selected.value = undefined
    await client.invalidateQueries({ queryKey: ['admin-legal-docs', epoch] })
  },
)

function fillAllLocalesFromCurrent() {
  const src = editTranslations[editLocale.value]
  if (!src) return
  for (const loc of ALL_LOCALES) {
    if (!editTranslations[loc]?.title) {
      editTranslations[loc] = { title: src.title, markdown: src.markdown }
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

const saveVar = useScopedMutation<void>(async (http) => {
  const epoch = sessionEpoch.value
  if (varMode.value === 'create') {
    await http.api().POST('/api/v1/admin/legal/variables', {
      body: {
        key: varKey.value.trim(),
        description: varDesc.value.trim(),
        value: varVal.value,
        reason: varReason.value.trim() || undefined,
      },
    })
  } else {
    await http.api().PUT('/api/v1/admin/legal/variables/{key}', {
      params: { path: { key: varKey.value } },
      body: {
        expected_revision: varRev.value,
        description: varDesc.value.trim(),
        value: varVal.value,
        reason: varReason.value.trim() || undefined,
      },
    })
  }
  varModalOpen.value = false
  await client.invalidateQueries({ queryKey: ['admin-legal-vars', epoch] })
})

const deleteVarTarget = ref('')
const deleteVarReason = ref('')

const deleteVar = useScopedMutation<{ key: string; reason?: string }>(async (http, input) => {
  const epoch = sessionEpoch.value
  await http.api().DELETE('/api/v1/admin/legal/variables/{key}', {
    params: { path: { key: input.key } },
    body: { reason: input.reason },
  })
  deleteVarTarget.value = ''
  deleteVarReason.value = ''
  await client.invalidateQueries({ queryKey: ['admin-legal-vars', epoch] })
})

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
          <Button type="primary" data-testid="legal-new-draft-btn" @click="createOpen = true">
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
                  <Tag v-if="doc.requires_consent" color="blue">{{ t('legal.requiresConsent') }}</Tag>
                  <Tag v-if="doc.requires_reading" color="orange">{{ t('legal.requiresReading') }}</Tag>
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
                  <Tag v-if="column.key === 'status'" :color="stateColor(record.status)">
                    {{ t('legal.status.' + record.status) }}
                  </Tag>
                  <template v-else-if="column.key === 'published'">
                    {{ record.published_at ? format.dateTime(record.published_at) : '—' }}
                  </template>
                  <Button
                    v-else-if="column.key === 'actions'"
                    class="h-auto! max-w-28 whitespace-normal!"
                    type="link"
                    size="small"
                    @click="selected = { slug: doc.slug, version: record.version }"
                  >
                    {{ record.status === 'draft' ? t('legal.editDraft') : t('legal.inspectVersion') }}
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
                      deleteVarTarget = record.key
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
          require_reread: createRequireReread,
          reason: createReason.trim() || undefined,
        })
      "
      @cancel="createOpen = false"
    >
      <Form layout="vertical">
        <FormItem :label="t('legal.document')">
          <Select
            v-model:value="createSlug"
            data-testid="legal-draft-slug"
            :options="
              (docsQuery.data.value ?? []).map((d) => ({ value: d.slug, label: documentLabel(d.slug) }))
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
        <FormItem :label="t('legal.requireReread')">
          <Switch v-model:checked="createRequireReread" />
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
      @close="selected = undefined"
    >
      <LoadState
        :status="detailQuery.error.value ? 'error' : detailQuery.data.value ? 'ready' : 'loading'"
        :error="detailQuery.error.value ? errorCode(detailQuery.error.value) : ''"
        @retry="detailQuery.refetch()"
      >
        <div v-if="detailQuery.data.value" class="flex flex-col gap-4">
          <Space wrap>
            <Tag :color="stateColor(detailQuery.data.value.status)">
              {{ t('legal.status.' + detailQuery.data.value.status) }}
            </Tag>
            <code v-if="detailQuery.data.value.publication_digest">
              {{ detailQuery.data.value.publication_digest.slice(0, 16) }}
            </code>
          </Space>

          <Form layout="vertical">
            <Space wrap>
              <FormItem :label="t('legal.effectiveDate')">
                <Input
                  v-model:value="editEffectiveDate"
                  :disabled="!isDraft"
                  placeholder="2026-03-01"
                />
              </FormItem>
              <FormItem :label="t('legal.requireReread')">
                <Switch v-model:checked="editRequireReread" :disabled="!isDraft" />
              </FormItem>
            </Space>

            <Tabs v-model:activeKey="editLocale" size="small">
              <TabPane v-for="loc in ALL_LOCALES" :key="loc" :tab="loc">
                <FormItem :label="t('legal.localeTitle')">
                  <Input
                    v-model:value="editTranslations[loc]!.title"
                    :disabled="!isDraft"
                    :data-testid="`legal-title-${loc}`"
                  />
                </FormItem>
                <FormItem :label="t('legal.localeMarkdown')">
                  <Input.TextArea
                    v-model:value="editTranslations[loc]!.markdown"
                    :rows="8"
                    :disabled="!isDraft"
                    :data-testid="`legal-md-${loc}`"
                  />
                </FormItem>
              </TabPane>
            </Tabs>

            <ReasonInput v-model="editReason" />
          </Form>

          <Alert
            v-if="
              saveDraft.error.value ||
              previewDraft.error.value ||
              publishDraft.error.value ||
              archiveVersion.error.value ||
              deleteDraft.error.value
            "
            type="error"
            :message="
              errorText(
                saveDraft.error.value ??
                  previewDraft.error.value ??
                  publishDraft.error.value ??
                  archiveVersion.error.value ??
                  deleteDraft.error.value,
              )
            "
          />

          <Space v-if="isDraft" wrap>
            <Button
              type="default"
              data-testid="legal-fill-locales-btn"
              @click="fillAllLocalesFromCurrent"
            >
              {{ t('legal.fillMissingLocales') }}
            </Button>
            <Button
              type="primary"
              data-testid="legal-save-draft-btn"
              :loading="saveDraft.isPending.value"
              :disabled="!principal?.is_super_admin && !editReason.trim()"
              @click="saveDraft.mutate()"
            >
              {{ t('page.common.save') }}
            </Button>
            <Button
              data-testid="legal-preview-btn"
              :loading="previewDraft.isPending.value"
              @click="previewDraft.mutate()"
            >
              {{ t('legal.previewAndValidate') }}
            </Button>
            <Button
              v-if="previewResult?.ready_to_publish"
              type="primary"
              danger
              data-testid="legal-publish-btn"
              :loading="publishDraft.isPending.value"
              :disabled="!principal?.is_super_admin && !editReason.trim()"
              @click="publishDraft.mutate()"
            >
              {{ t('legal.publishAtomic') }}
            </Button>
            <Button
              danger
              data-testid="legal-delete-draft-btn"
              :loading="deleteDraft.isPending.value"
              :disabled="!principal?.is_super_admin && !editReason.trim()"
              @click="
                detailQuery.data.value &&
                deleteDraft.mutate({
                  slug: detailQuery.data.value.slug,
                  version: detailQuery.data.value.version,
                  reason: editReason.trim() || undefined,
                })
              "
            >
              {{ t('page.common.delete') }}
            </Button>
          </Space>

          <Space v-else-if="detailQuery.data.value.status === 'published'">
            <Button
              danger
              :loading="archiveVersion.isPending.value"
              :disabled="!principal?.is_super_admin && !editReason.trim()"
              @click="archiveVersion.mutate()"
            >
              {{ t('legal.archiveAction') }}
            </Button>
          </Space>

          <Card v-if="previewResult" size="small" :title="t('legal.previewResult')">
            <div class="flex flex-col gap-2">
              <div>
                <strong>{{ t('legal.digest') }}:</strong>
                <code class="ms-2">{{ previewResult.publication_digest }}</code>
              </div>
              <Alert
                v-if="!previewResult.ready_to_publish"
                type="warning"
                :message="t('legal.validationIssues')"
                :description="
                  previewResult.issues.map((i) => `[${i.locale || '*'}] ${i.message}`).join('\n')
                "
              />
              <Alert v-else type="success" :message="t('legal.readyToPublish')" />
              <div
                v-if="previewResult.translations[editLocale]?.html"
                class="rounded border border-border p-3"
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
      @ok="saveVar.mutate()"
      @cancel="varModalOpen = false"
    >
      <Form layout="vertical">
        <FormItem :label="t('legal.varKey')">
          <Input v-model:value="varKey" :disabled="varMode === 'edit'" placeholder="support_email" />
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
      :ok-button-props="{ danger: true, disabled: !principal?.is_super_admin && !deleteVarReason.trim() }"
      @ok="
        deleteVarTarget &&
        deleteVar.mutate({
          key: deleteVarTarget,
          reason: deleteVarReason.trim() || undefined,
        })
      "
      @cancel="deleteVarTarget = ''"
    >
      <Form layout="vertical">
        <p class="m-0 mb-3"><code>{{ deleteVarTarget }}</code></p>
        <ReasonInput v-model="deleteVarReason" />
        <Alert v-if="deleteVar.error.value" type="error" :message="errorText(deleteVar.error.value)" />
      </Form>
    </Modal>
  </AdminPage>
</template>
