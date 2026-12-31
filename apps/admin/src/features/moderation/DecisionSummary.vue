<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { moderationCase, wikiSectionName } from '@stuhelper/client-core'
import { Alert, Button } from 'ant-design-vue'
import { useFormat } from '@stuhelper/vue-core'
import { useDirectModeration } from './api'
import { useDecisionLabels } from './decisionLabels'
import type { AdminEntry, Schema } from './api'
import TextDiffView from '@stuhelper/vue-core/diff'
import WikiTaskImage from './WikiTaskImage.vue'

const props = defineProps<{
  spec?: Schema['KindSpec']
  entry?: AdminEntry
  task?: Schema['TaskDetail']
}>()
const showDiff = defineModel<boolean>('showDiff', { required: true })
const { t, te, locale } = useI18n()
const { actionLabel } = useDecisionLabels()
const emit = defineEmits<{ preview: [file: { url: string; name: string }] }>()
const details = computed(() =>
  props.task
    ? moderationCase(
        props.task,
        'page.moderation',
        (key) => (te(key) ? t(key) : undefined),
        wikiSectionName(props.task.preview.section, locale.value),
      )
    : undefined,
)
const format = useFormat()
function attachmentName(file: Schema['Attachment'], index: number) {
  return props.task?.module === 'community' && file.mime_type.startsWith('image/')
    ? t('policies.image') + ' ' + (index + 1) : file.filename
}
const adapter = useDirectModeration()
const append = computed(() => props.spec?.proposal_mode === 'append')
const proposed = computed(
  () =>
    props.task?.preview.proposed_body ?? (props.spec?.proposal_mode === 'replace' ? '' : undefined),
)
const baseline = computed(() => props.entry?.body ?? props.task?.preview.original_body ??
  (props.task?.module === 'wiki' ? '' : props.task?.preview.body ?? ''))
</script>

<template>
  <component v-if="entry" :is="adapter.summary" :entry="entry" />
  <section v-else-if="task" class="rounded border border-border p-4">
    <h3 v-if="task.preview.title" class="mb-2 text-base font-semibold">
      {{ task.preview.title }}
    </h3>
    <p class="whitespace-pre-wrap break-words">
      {{ task.module === 'wiki' ? task.preview.body : task.preview.original_body ?? task.preview.body }}
    </p>
  </section>

  <template v-if="task">
    <div v-for="field in details?.fields" :key="field.key" class="whitespace-pre-wrap break-words">
      <strong>{{ field.label }}</strong> {{ field.value }}
    </div>
    <div
      v-for="(file, index) in task.preview.attachments"
      :key="file.preview_url ?? file.filename"
      class="break-words"
    >
      <WikiTaskImage v-if="task.content_kind === 'wiki_submit' && task.state === 'waiting' && file.preview_url"
        :key="task.id" :url="file.preview_url" :school="task.school" :task="task.id" :name="file.filename" />
      <Button
        v-else-if="file.preview_url && task.module !== 'wiki'"
        type="link"
        @click="emit('preview', { url: file.preview_url, name: attachmentName(file, index) })"
        >{{ attachmentName(file, index) }}</Button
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
    <TextDiffView v-if="showDiff" :before="baseline" :after="append ? baseline + '\n' + proposed : proposed" />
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
    {{ t('page.moderation.action') }} · {{ actionLabel(task.decision_action, task.content_kind) }}
    <template v-if="task.decision_reason && task.decision_reason !== task.decision_action">
      · {{ t('page.moderation.decisionNote', { reason: task.decision_reason }) }}
    </template>
  </p>
</template>
