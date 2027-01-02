<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useInvalidateModeration } from '../../shared/moderationCache'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { useI18n } from 'vue-i18n'
import CatalogObjectSelect from './CatalogObjectSelect.vue'
import { Button, Select, Alert, Descriptions, DescriptionsItem, TabPane, Tabs, Tag } from 'ant-design-vue'
import { useScopedMutation, useErrorText, useRuntime, useFormat, useScopedQuery } from '@stuhelper/vue-core'
import type { components } from '@stuhelper/client-core'
import { stateColor } from '../../shared/ui/state-color'

const props = defineProps<{ entry: components['schemas']['Review'] }>()
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const threadFilterTo = computed(() => {
  const hasContentRoute = router.getRoutes().some((r) => r.path === '/moderation/content')
  const baseQuery = hasContentRoute
    ? {
        school: props.entry.school,
        ...(props.entry.campus ? { campus: props.entry.campus } : {}),
      }
    : { ...route.query }
  return {
    ...(hasContentRoute ? { path: '/moderation/content' } : {}),
    query: {
      ...baseQuery,
      q: undefined,
      state: undefined,
      content_kind: undefined,
      selected: undefined,
      root_id: props.entry.root_id || props.entry.id,
      anonymous_seq: String(props.entry.anonymous_seq),
    },
  }
})
const format = useFormat()
const dimensions = ['recommendation', 'quality', 'difficulty', 'workload', 'grading'] as const
const activeTab = ref('current')
const historyQuery = useScopedQuery(
  'admin-review-edit-history',
  async (api) => activeTab.value !== 'history' ? null : (
      await api().GET('/api/v1/admin/reviews/{id}/history', {
        params: { path: { id: props.entry.id } },
      })
    ).data!,
  () => [props.entry.school, props.entry.id, props.entry.revision, activeTab.value === 'history'],
)
type Reassign = components['schemas']['ReassignInputBody']
const edit = ref<{ target: string; term?: string; teachers: string[]; reason: string; revision: number }>()
const terms = useScopedQuery('review-reassign-terms', async (api) => {
  if (!edit.value || props.entry.kind !== 'course') return []
  return (await api().GET('/api/v1/schools/{school}/terms', {
    params: { path: { school: props.entry.school } },
  })).data ?? []
}, () => [props.entry.school, !!edit.value, props.entry.kind])
const termChoices = computed(() => {
  const options = new Map((terms.data.value ?? []).map(term => [term.id, term.name]))
  if (props.entry.term_id && props.entry.term_name) options.set(props.entry.term_id, props.entry.term_name)
  return [...options].map(([value, label]) => ({ value, label }))
})
const invalid = computed(() => !edit.value?.target || (props.entry.kind === 'course' && !edit.value.term))
const { principal } = useRuntime()
const invalidate = useInvalidateModeration()
const errorText = useErrorText()
const reassign = useScopedMutation<{ id: string; body: Reassign }>(async (http, { id, body }, key) => {
  await http.api().POST('/api/v1/admin/reviews/{id}/reassign', {
    params: { path: { id }, header: { 'Idempotency-Key': key } }, body,
  })
  await invalidate()
})
watch(() => [props.entry.id, props.entry.revision], () => { edit.value = undefined; reassign.reset() })
function submit() {
  const value = edit.value
  if (!value || invalid.value || reassign.isPending.value || (!principal.value?.is_super_admin && !value.reason.trim())) return
  reassign.mutate({ id: props.entry.id, body: {
    expected_revision: value.revision, target_id: value.target.trim(), reason: value.reason.trim(),
    ...(props.entry.kind === 'course' ? {
      term_id: value.term?.trim(), teacher_ids: value.teachers ?? [],
    } : {}),
  } }, { onSuccess() { edit.value = undefined } })
}
</script>
<template>
  <Descriptions :column="{ xs: 1, sm: 2 }" size="small" bordered>
    <DescriptionsItem :label="t('page.moderation.contentKind')">
      {{ t(`page.moderation.kind.${entry.kind}`) }}
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.moderation.target')">
      <span class="break-words">{{ entry.target_name }}</span>
    </DescriptionsItem>
    <DescriptionsItem v-if="entry.term_name" :label="t('page.moderation.term')">
      {{ entry.term_name }}
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.common.status')">
      <Tag :color="stateColor(entry.state)">{{ t(`page.moderation.state.${entry.state}`) }}</Tag>
      <Tag v-if="entry.featured" color="green">
        {{ t('page.moderation.featured') }}
      </Tag>
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.moderation.author')">
      <template v-if="entry.is_anonymous && entry.anonymous_seq != null">
        <bdi>{{ entry.is_root_author ? t('page.moderation.reviewAuthor') : entry.anonymous_label }}</bdi>
        <Tag>{{ t('page.moderation.anonymous') }}</Tag>
        <RouterLink :to="threadFilterTo">
          {{ t('page.moderation.filterThreadAuthor') }}
        </RouterLink>
      </template>
      <template v-else>{{ entry.signed ? t('page.moderation.signed') : t('page.moderation.anonymous') }}</template>
      <bdi v-if="entry.signed && entry.author"> · @{{ entry.author.username }}</bdi>
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.common.revision')">
      {{ format.number(entry.revision) }}
    </DescriptionsItem>
    <DescriptionsItem :label="t('page.moderation.publishedAt')">
      {{ entry.published_at ? format.dateTime(entry.published_at) : t('page.common.notProvided') }}
    </DescriptionsItem>
    <DescriptionsItem v-if="entry.kind === 'course'" :label="t('page.moderation.teacher')">
      {{ entry.teacher_names.join(', ') || t('page.moderation.noTeacher') }}
    </DescriptionsItem>
  </Descriptions>

  <div v-if="entry.kind !== 'reply' && entry.state !== 'deleted'" class="my-3">
    <Button v-if="!edit" @click="edit = { target: entry.target_id, term: entry.term_id, teachers: [...(entry.teacher_ids ?? [])], revision: entry.revision, reason: '' }">
      {{ t('page.moderation.changeOrigin.reassign') }}
    </Button>
    <form v-else class="grid gap-2" @submit.prevent="submit">
      <label>{{ t('page.moderation.target') }}
        <CatalogObjectSelect v-model="edit.target" :kind="entry.kind === 'course' ? 'course' : 'teacher'"
          :review-school="entry.school" :disabled="reassign.isPending.value"
          :initial="[{ id: entry.target_id, name: entry.target_name, short_code: entry.target_short_code }]" />
      </label>
      <template v-if="entry.kind === 'course'">
        <label>{{ t('page.moderation.term') }}
          <Select v-model:value="edit.term" class="w-full" :options="termChoices"
            :loading="terms.isFetching.value" :disabled="reassign.isPending.value" />
        </label>
        <Button v-if="terms.error.value" danger @click="terms.refetch()">{{ errorText(terms.error.value) }} · {{ t('page.common.retry') }}</Button>
        <label>{{ t('page.moderation.teacher') }}
          <CatalogObjectSelect v-model="edit.teachers" kind="teacher" multiple :review-school="entry.school"
            :disabled="reassign.isPending.value"
            :initial="entry.teacher_ids.map((id, index) => ({ id, name: entry.teacher_names[index], short_code: '' }))" />
        </label>
      </template>
      <ReasonInput v-model="edit.reason" />
      <Alert v-if="reassign.error.value" type="error" :message="errorText(reassign.error.value)" />
      <Button html-type="submit" type="primary" :disabled="invalid || (!principal?.is_super_admin && !edit.reason.trim())" :loading="reassign.isPending.value">{{ t('page.common.save') }}</Button>
      <Button :disabled="reassign.isPending.value" @click="edit = undefined">{{ t('common.cancel') }}</Button>
    </form>
  </div>
  <Tabs v-model:active-key="activeTab" size="small">
    <TabPane key="current" :tab="t('page.moderation.currentVersion')">
      <section class="rounded border border-border p-4">
        <h3 v-if="entry.title" class="mb-2 text-base font-semibold">
          {{ entry.title }}
        </h3>
        <p class="whitespace-pre-wrap break-words">{{ entry.body }}</p>
        <div v-if="entry.ratings" class="mt-3 flex flex-wrap gap-2">
          <Tag v-for="name in dimensions" :key="name">
            {{ t(`page.moderation.ratings.${name}.label`) }} ·
            {{
              entry.ratings[name]
                ? t(`page.moderation.ratings.${name}.level${entry.ratings[name]}`)
                : t('page.moderation.unrated')
            }}
          </Tag>
        </div>
      </section>
    </TabPane>
    <TabPane key="history" :tab="t('page.moderation.editHistory')">
      <Alert v-if="historyQuery.error.value" type="error" :message="errorText(historyQuery.error.value)">
        <template #action><Button @click="historyQuery.refetch()">{{ t('page.common.retry') }}</Button></template>
      </Alert>
      <p v-else-if="historyQuery.isPending.value">{{ t('page.common.loading') }}</p>
      <div v-else-if="historyQuery.data.value?.length" class="flex flex-col gap-3">
        <section
          v-for="snap in historyQuery.data.value"
          :key="snap.revision"
          class="rounded border border-border p-3"
          data-testid="review-history-item"
        >
          <div class="mb-1 flex items-center justify-between text-xs text-muted-foreground">
            <span>v{{ snap.revision }} · {{ t(`page.moderation.changeOrigin.${snap.change_origin}`) }}</span>
            <span>{{ format.dateTime(snap.created_at) }}</span>
          </div>
          <p v-if="snap.target_id">
            {{ [t('reassign.target'), snap.target_id, snap.term_id, snap.teacher_ids?.join(', ')].filter(Boolean).join(' · ') }}
          </p>
          <h4 v-if="snap.title" class="mb-1 text-sm font-semibold">{{ snap.title }}</h4>
          <p class="m-0 whitespace-pre-wrap break-words text-sm">{{ snap.body }}</p>
        </section>
      </div>
      <p v-else class="text-sm text-muted-foreground">{{ t('page.moderation.noEditHistory') }}</p>
    </TabPane>
  </Tabs>
</template>
