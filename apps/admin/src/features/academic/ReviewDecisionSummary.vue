<script setup lang="ts">
import { ref, watch } from 'vue'
import { useInvalidateModeration } from '../../shared/moderationCache'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { useI18n } from 'vue-i18n'
import { Button, Input, Alert, Descriptions, DescriptionsItem, TabPane, Tabs, Tag } from 'ant-design-vue'
import { useScopedMutation, useErrorText, useRuntime, useFormat, useScopedQuery } from '@stuhelper/vue-core'
import type { components } from '@stuhelper/client-core'
import { stateColor } from '../../shared/ui/state-color'

const props = defineProps<{ entry: components['schemas']['Review'] }>()
const { t } = useI18n()
const format = useFormat()
const dimensions = ['recommendation', 'quality', 'difficulty', 'workload', 'grading'] as const
const historyQuery = useScopedQuery(
  'admin-review-edit-history',
  async (api) =>
    (
      await api().GET('/api/v1/admin/reviews/{id}/history', {
        params: { path: { id: props.entry.id } },
      })
    ).data!,
  () => [props.entry.id, props.entry.revision],
)
type Reassign = components['schemas']['ReassignInputBody']
const edit = ref<{ target: string; term?: string; teachers: string; reason: string; revision: number }>()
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
  if (!value || (!principal.value?.is_super_admin && !value.reason.trim())) return
  reassign.mutate({ id: props.entry.id, body: {
    expected_revision: value.revision, target_id: value.target.trim(), reason: value.reason.trim(),
    ...(props.entry.kind === 'course' ? {
      term_id: value.term?.trim(), teacher_ids: value.teachers.split(/[\s,]+/).filter(Boolean),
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
      {{ !entry.signed ? t('page.moderation.anonymous') : t('page.moderation.signed') }}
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
    <Button v-if="!edit" @click="edit = { target: entry.target_id, term: entry.term_id, teachers: (entry.teacher_ids ?? []).join(', '), revision: entry.revision, reason: '' }">
      {{ t('page.moderation.changeOrigin.reassign') }}
    </Button>
    <form v-else class="grid gap-2" @submit.prevent="submit">
      <label>{{ t('reassign.target') }}<Input v-model:value="edit.target" required /></label>
      <template v-if="entry.kind === 'course'">
        <label>{{ t('reassign.term') }}<Input v-model:value="edit.term" required /></label>
        <label>{{ t('reassign.teachers') }}<Input v-model:value="edit.teachers" /></label>
      </template>
      <ReasonInput v-model="edit.reason" />
      <Alert v-if="reassign.error.value" type="error" :message="errorText(reassign.error.value)" />
      <Button html-type="submit" type="primary" :disabled="!principal?.is_super_admin && !edit.reason.trim()" :loading="reassign.isPending.value">{{ t('page.common.save') }}</Button>
      <Button :disabled="reassign.isPending.value" @click="edit = undefined">{{ t('common.cancel') }}</Button>
    </form>
  </div>
  <Tabs default-active-key="current" size="small">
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
      <Alert v-if="historyQuery.error.value" type="error" :message="errorText(historyQuery.error.value)" />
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
