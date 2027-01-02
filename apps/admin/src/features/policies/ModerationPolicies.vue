<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Input, Select, Space, Tag } from 'ant-design-vue'
import { hasGrant, useErrorText, useRuntime, useSchoolScope, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import type { components } from '@stuhelper/client-core'
import { useAdminSchools } from '../academic/api'
import RatingPresentation from './RatingPresentation.vue'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

type Schema = components['schemas']
type Entry = Schema['ContentPolicyEntry']
type Collection = 'rules' | 'terms'
type Change = { scope: string; collection: Collection; id?: string; revision?: number; remove: boolean; value: Schema['ModerationPolicyValue'] }
const { t } = useI18n()
const errorText = useErrorText()
const { principal, sessionEpoch, denialEpoch } = useRuntime()
const school = useSchoolScope()
const scope = computed(() => school.value || '*')
const { data: schools } = useAdminSchools()
const schoolName = computed(() => schools.value?.find((item) => item.slug === school.value)?.name)
const allowed = computed(() => hasGrant(principal.value, 'moderation.configure', { school: scope.value }))
// Publication kinds accepted by PolicyModule. Queue metadata also includes reports and appeals.
const kinds = computed(() => ['review', 'mentor', 'review_reply', 'review_append', 'community_post',
  'community_comment', 'group_submit', 'resource', ...(scope.value === '*' ? ['profile_nickname'] : [])])
const ratings = ref(false)
const collection = ref<Collection>('rules')
const list = useScopedQuery('moderation-policies', async (api) => {
  if (!allowed.value) return []
  const params = { path: { school_scope: scope.value } }
  const result = collection.value === 'rules'
    ? await api().GET('/api/v1/admin/moderation/policies/{school_scope}/rules', { params })
    : await api().GET('/api/v1/admin/moderation/policies/{school_scope}/terms', { params })
  return result.data ?? []
}, () => [scope.value, collection.value, allowed.value])
const editing = ref<Entry>()
const removing = ref(false)
const kind = ref('review')
const action = ref<Entry['action']>('refer')
const mode = ref<Entry['match_mode']>('contains')
const term = ref('')
const reason = ref('')
const change = useScopedMutation<Change>(async (http, input, key) => {
  const header = { 'Idempotency-Key': key }
  const school_scope = input.scope
  const rules = input.collection === 'rules'
  if (!input.id) {
    const options = { params: { path: { school_scope }, header }, body: input.value }
    if (rules) await http.api().POST('/api/v1/admin/moderation/policies/{school_scope}/rules', options)
    else await http.api().POST('/api/v1/admin/moderation/policies/{school_scope}/terms', options)
    return
  }
  const params = { path: { school_scope, id: input.id }, header }
  const expected_revision = input.revision!
  if (input.remove) {
    const body = { expected_revision, reason: input.value.reason }
    if (rules) await http.api().DELETE('/api/v1/admin/moderation/policies/{school_scope}/rules/{id}', { params, body })
    else await http.api().DELETE('/api/v1/admin/moderation/policies/{school_scope}/terms/{id}', { params, body })
  } else {
    const body = { ...input.value, expected_revision }
    if (rules) await http.api().PUT('/api/v1/admin/moderation/policies/{school_scope}/rules/{id}', { params, body })
    else await http.api().PUT('/api/v1/admin/moderation/policies/{school_scope}/terms/{id}', { params, body })
  }
})
function edit(entry?: Entry, remove = false) {
  editing.value = entry
  removing.value = remove
  kind.value = entry?.content_kind ?? 'review'
  action.value = entry?.action ?? 'refer'
  mode.value = entry?.match_mode ?? 'contains'
  term.value = entry?.term ?? ''
  reason.value = ''
  change.reset()
}
function save() {
  if (!allowed.value || (!principal.value?.is_super_admin && !reason.value.trim()) || change.isPending.value) return
  change.mutate({
    scope: scope.value, collection: collection.value, id: editing.value?.id,
    revision: editing.value?.revision, remove: removing.value,
    value: { content_kind: kind.value, action: action.value, reason: reason.value.trim() || undefined,
      ...(collection.value === 'terms' ? { term: term.value.trim(), match_mode: mode.value } : {}) },
  }, { onSuccess() { edit(); preview.reset(); void list.refetch() } })
}
const sample = ref<Schema['PreviewModerationPolicyRequest']>({ content_kind: 'review', title: '', body: '' })
const preview = useScopedMutation<{ school_scope: string; body: Schema['PreviewModerationPolicyRequest'] }, Schema['ContentPolicyDecision']>(
  async (http, { school_scope, body }) => (await http.api().POST('/api/v1/admin/moderation/policies/{school_scope}/preview', {
    params: { path: { school_scope } }, body,
  })).data!,
)
watch(sample, () => preview.reset(), { deep: true })
watch([scope, sessionEpoch, denialEpoch, allowed], () => {
  edit()
  sample.value = { content_kind: 'review', title: '', body: '' }
  preview.reset()
})
watch(collection, () => edit())
const options = (items: string[]) => items.map((value) => ({ value, label: t('screening.' + value) }))
</script>

<template>
  <AdminPage :title="t('screening.title')" :description="t('screening.intro')">
    <Alert v-if="!allowed" type="warning" :message="t('catalog.chooseSchool')" />
    <div v-else class="grid gap-4">
      <Card class="wrap-heading">
        <template #title>
          <template v-if="scope === '*'">{{ t('screening.global') }}</template>
          <template v-else>
            <div>{{ schoolName || t('scope.school') }}</div>
            <code class="block text-xs font-normal text-muted-foreground">{{ scope }}</code>
          </template>
        </template>
        <Space wrap>
          <Button :disabled="change.isPending.value" v-for="key in (['rules','terms'] as const)" :key="key"
            :type="!ratings && collection === key ? 'primary' : 'default'" @click="ratings = false; collection = key">{{ t('screening.' + key) }}</Button>
          <Button :type="ratings ? 'primary' : 'default'" @click="ratings = true">{{ t('moderation.ratingTexts.title') }}</Button>
        </Space>
        <RatingPresentation v-if="ratings" :key="scope" :scope="scope" />
        <template v-else>
        <Alert v-if="list.error.value" type="error" :message="errorText(list.error.value)" />
        <p v-else-if="list.data.value?.length === 0" class="mt-4">{{ t('page.common.empty') }}</p>
        <div v-for="row in list.data.value" :key="row.id" class="my-2 flex flex-wrap items-center gap-2 border-b py-2">
          <strong>{{ t('screening.' + row.content_kind) }}</strong>
          <span v-if="row.term" class="break-all">{{ row.term }} · {{ t('screening.' + row.match_mode) }}</span>
          <Tag>{{ t('screening.' + row.action) }}</Tag>
          <Button :disabled="change.isPending.value" @click="edit(row)">{{ t('page.common.edit') }}</Button>
          <Button danger :disabled="change.isPending.value" @click="edit(row, true)">{{ t('page.common.delete') }}</Button>
        </div>
        <form data-testid="rule-form" class="mt-4 grid gap-3" @submit.prevent="save">
          <strong>{{ removing ? t('screening.confirmDelete') : editing ? t('page.common.edit') : t('screening.create') }}</strong>
          <Space wrap>
            <Select v-model:value="kind" class="w-44" :disabled="removing" :options="options(['*', ...kinds])" />
            <template v-if="collection === 'terms'">
              <Input v-model:value="term" required :maxlength="100" :disabled="removing" :placeholder="t('screening.terms')" />
              <Select v-model:value="mode" class="w-32" :disabled="removing" :options="options(['contains','exact'])" />
            </template>
            <Select v-model:value="action" class="min-w-[180px] w-56" :disabled="removing"
              :options="options(collection === 'terms' ? ['refer','reject'] : ['allow','refer','reject'])" />
          </Space>
          <ReasonInput v-model="reason" />
          <Alert v-if="change.error.value" type="error" :message="errorText(change.error.value)" />
          <Space>
            <Button html-type="submit" type="primary" :danger="removing" :loading="change.isPending.value"
              :disabled="(!principal?.is_super_admin && !reason.trim()) || (collection === 'terms' && !term.trim())">
              {{ t(removing ? 'page.common.delete' : 'page.common.save') }}
            </Button>
            <Button v-if="editing" :disabled="change.isPending.value" @click="edit()">{{ t('common.cancel') }}</Button>
          </Space>
        </form>
        </template>
      </Card>
      <Card v-if="!ratings" :title="t('screening.preview')">
        <form data-testid="policy-preview" class="grid gap-3" @submit.prevent="preview.mutate({ school_scope: scope, body: { ...sample } })">
          <Select v-model:value="sample.content_kind" :options="options(kinds)" />
          <Input v-model:value="sample.title" :maxlength="500" :placeholder="t('screening.subject')" />
          <Input.TextArea v-model:value="sample.body" :maxlength="20000" :placeholder="t('screening.body')" />
          <Button html-type="submit" :loading="preview.isPending.value">{{ t('screening.preview') }}</Button>
          <Alert v-if="preview.error.value" type="error" :message="errorText(preview.error.value)" />
          <output v-if="preview.data.value">
            {{ t('screening.' + preview.data.value.action) }} · {{ t('screening.' + preview.data.value.reason) }}
            <span v-if="preview.data.value.rule">{{ preview.data.value.rule.school }} · {{ t('screening.' + preview.data.value.rule.content_kind) }}</span>
            <Tag v-for="hit in preview.data.value.matches" :key="hit.id">{{ hit.school }} · {{ hit.term }}</Tag>
          </output>
        </form>
      </Card>
    </div>
  </AdminPage>
</template>
