<script setup lang="ts">
import AttachmentPreviewModal from '../../shared/ui/AttachmentPreviewModal.vue'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Descriptions, DescriptionsItem, Tag } from 'ant-design-vue'
import { useFormat } from '@stuhelper/vue-core'
import { stateColor } from '../../shared/ui/state-color'
import type { AdminEntry, Schema } from './api'
import { diffText } from './textDiff'

const props = defineProps<{
  spec?: Schema['KindSpec']
  entry?: AdminEntry
  task?: Schema['TaskDetail']
}>()
const showDiff = defineModel<boolean>('showDiff', { required: true })
const { t, te } = useI18n()
const attachment = ref<{ url: string; name: string }>()
function fieldLabel(key: string) {
  const path = `page.moderation.fields.${props.task?.module}.${key}`
  return te(path) ? t(path) : key
}
const format = useFormat()
const dimensions = ['recommendation', 'quality', 'difficulty', 'workload', 'grading'] as const
const append = computed(() => props.spec?.proposal_mode === 'append')
const proposed = computed(
  () =>
    props.task?.preview.proposed_body ?? (props.spec?.proposal_mode === 'replace' ? '' : undefined),
)
const proposedSegments = computed(() => {
  const body =
    props.entry?.body ?? props.task?.preview.original_body ?? props.task?.preview.body ?? ''
  if (proposed.value === undefined) return []
  return diffText(body, append.value ? body + '\n' + proposed.value : proposed.value)
})
</script>

<template>
  <Descriptions v-if="entry" :column="{ xs: 1, sm: 2 }" size="small" bordered>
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

  <section v-if="entry" class="rounded border border-border p-4">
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
  <section v-else-if="task" class="rounded border border-border p-4">
    <h3 v-if="task.preview.title" class="mb-2 text-base font-semibold">
      {{ task.preview.title }}
    </h3>
    <p class="whitespace-pre-wrap break-words">
      {{ task.preview.original_body ?? task.preview.body }}
    </p>
  </section>

  <template v-if="task">
    <div v-for="field in task.preview.fields" :key="field.key" class="break-words">
      <strong>{{ fieldLabel(field.key) }}</strong> {{ field.value }}
    </div>
    <div
      v-for="file in task.preview.attachments"
      :key="file.preview_url ?? file.filename"
      class="break-words"
    >
      <Button
        v-if="file.preview_url"
        type="link"
        @click="attachment = { url: file.preview_url, name: file.filename }"
        >{{ file.filename }}</Button
      >
      <span v-else>{{ file.filename }}</span> · {{ file.mime_type }} ·
      {{ format.bytes(file.size_bytes) }}
    </div>
    <AttachmentPreviewModal v-if="attachment" v-bind="attachment" @close="attachment = undefined" />
  </template>
  <section v-if="proposed !== undefined" class="rounded border border-border p-4">
    <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
      <h4 class="text-sm font-semibold">
        {{ t(append ? 'page.moderation.appendForReview' : 'page.moderation.proposedEdit') }}
      </h4>
      <Button size="small" html-type="button" @click="showDiff = !showDiff">
        {{ t(showDiff ? 'page.moderation.showPlain' : 'page.moderation.showDiff') }}
      </Button>
    </div>
    <p v-if="showDiff" class="whitespace-pre-wrap break-words text-sm">
      <template v-for="(segment, index) in proposedSegments" :key="index">
        <del
          v-if="segment.kind === 'removed'"
          class="bg-red-500/15 text-red-700 line-through dark:text-red-300"
          >{{ segment.text }}</del
        >
        <ins
          v-else-if="segment.kind === 'added'"
          class="bg-emerald-500/15 text-emerald-700 underline dark:text-emerald-300"
          >{{ segment.text }}</ins
        >
        <span v-else>{{ segment.text }}</span>
      </template>
    </p>
    <p v-else class="whitespace-pre-wrap break-words text-sm">
      {{ proposed }}
    </p>
  </section>

  <Alert v-if="task" type="info" :message="t(`page.moderation.taskKind.${task.content_kind}`)">
    <template #description>
      <p v-if="task.reason" class="whitespace-pre-wrap break-words">
        {{ task.reason }}
      </p>
      <p>
        {{ t('page.moderation.category') }}:
        {{
          task.category
            ? t(`page.moderation.categories.${task.category}`)
            : t('page.moderation.uncategorized')
        }}
      </p>
      <code>{{ task.ticket_no }}</code>
      <p>
        {{ t('page.common.status') }}:
        {{ t(`page.moderation.taskState.${task.state}`) }}
      </p>
      <p v-if="task.decision_action">
        {{ t(`page.moderation.actions.${task.decision_action}`) }}
        <template v-if="task.decision_reason && task.decision_reason !== task.decision_action">
          · {{ t('page.moderation.decisionNote', { reason: task.decision_reason }) }}
        </template>
      </p>
    </template>
  </Alert>
</template>
