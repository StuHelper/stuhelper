<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useCategoryLabel } from './violationCategories'
import { Alert, Button } from 'ant-design-vue'
import { useFormat } from '@stuhelper/vue-core'
import { useDirectModeration } from './api'
import type { AdminEntry, Schema } from './api'
import TextDiffView from '@stuhelper/vue-core/diff'
import WikiTaskImage from './WikiTaskImage.vue'

const props = defineProps<{
  spec?: Schema['KindSpec']
  entry?: AdminEntry
  task?: Schema['TaskDetail']
}>()
const showDiff = defineModel<boolean>('showDiff', { required: true })
const { t, te } = useI18n()
const emit = defineEmits<{ preview: [file: { url: string; name: string }] }>()
function fieldLabel(key: string) {
  const path = `page.moderation.fields.${props.task?.module}.${key}`
  return te(path) ? t(path) : key
}
const categoryLabel = useCategoryLabel()
const format = useFormat()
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
    <div v-for="field in task.preview.fields" :key="field.key" class="break-words">
      <strong>{{ fieldLabel(field.key) }}</strong> {{ field.value }}
    </div>
    <div
      v-for="file in task.preview.attachments"
      :key="file.preview_url ?? file.filename"
      class="break-words"
    >
      <WikiTaskImage v-if="task.content_kind === 'wiki_submit' && task.state === 'waiting' && file.preview_url"
        :key="task.id" :url="file.preview_url" :school="task.school" :task="task.id" :name="file.filename" />
      <Button
        v-else-if="file.preview_url && task.module !== 'wiki'"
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
    <TextDiffView v-if="showDiff" :before="baseline" :after="append ? baseline + '\n' + proposed : proposed" />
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
            ? categoryLabel(task.category)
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
