<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { moderationCase } from '@stuhelper/client-core'
import { Alert, Button } from 'ant-design-vue'
import { useFormat } from '@stuhelper/vue-core'
import { useDirectModeration } from './api'
import type { AdminEntry, Schema } from './api'
import { diffText } from './textDiff'

const props = defineProps<{
  spec?: Schema['KindSpec']
  entry?: AdminEntry
  task?: Schema['TaskDetail']
}>()
const showDiff = defineModel<boolean>('showDiff', { required: true })
const { t, te } = useI18n()
const emit = defineEmits<{ preview: [file: { url: string; name: string }] }>()
const details = computed(() =>
  props.task
    ? moderationCase(props.task, 'page.moderation', (key) => (te(key) ? t(key) : undefined))
    : undefined,
)
const format = useFormat()
const adapter = useDirectModeration()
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
  <component v-if="entry" :is="adapter.summary" :entry="entry" />
  <section v-else-if="task" class="rounded border border-border p-4">
    <h3 v-if="task.preview.title" class="mb-2 text-base font-semibold">
      {{ task.preview.title }}
    </h3>
    <p class="whitespace-pre-wrap break-words">
      {{ task.preview.original_body ?? task.preview.body }}
    </p>
  </section>

  <template v-if="task">
    <div v-for="field in details?.fields" :key="field.key" class="whitespace-pre-wrap break-words">
      <strong>{{ field.label }}</strong> {{ field.value }}
    </div>
    <div
      v-for="file in task.preview.attachments"
      :key="file.preview_url ?? file.filename"
      class="break-words"
    >
      <Button
        v-if="file.preview_url"
        type="link"
        @click="emit('preview', { url: file.preview_url, name: file.filename })"
        >{{ file.filename }}</Button
      >
      <span v-else>{{ file.filename }}</span> · {{ file.mime_type }} ·
      {{ format.bytes(file.size_bytes) }}
    </div>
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

  <Alert v-if="task && details" type="info" :message="details.taskKind + ' · ' + details.module">
    <template #description>
      <div class="grid gap-1 break-words">
        <p v-if="details.scope">
          {{ t('page.moderation.scope') }} · <bdi>{{ details.scope }}</bdi>
        </p>
        <p>
          {{ t('page.moderation.ticketNo') }} · <code>{{ details.ticketNo }}</code>
        </p>
        <p v-if="details.targetCode">
          {{ t('page.moderation.targetCode') }} · <code>{{ details.targetCode }}</code>
        </p>
        <p v-if="details.originalCategory">
          {{ t('page.moderation.originalCategory') }} · {{ details.originalCategory }}
        </p>
        <p v-if="task.reason" class="whitespace-pre-wrap">
          {{ t('page.moderation.submissionNote') }} · {{ task.reason }}
        </p>
        <p>{{ t('page.common.status') }} · {{ t(`page.moderation.taskState.${task.state}`) }}</p>
      </div>
    </template>
  </Alert>
  <p v-if="task?.decision_action" class="whitespace-pre-wrap break-words">
    {{ t('page.moderation.action') }} · {{ t(`page.moderation.actions.${task.decision_action}`) }}
    <template v-if="task.decision_reason && task.decision_reason !== task.decision_action">
      · {{ t('page.moderation.decisionNote', { reason: task.decision_reason }) }}
    </template>
  </p>
</template>
