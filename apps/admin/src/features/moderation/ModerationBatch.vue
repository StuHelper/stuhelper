<script setup lang="ts">
import { useInvalidateModeration } from '../../shared/moderationCache'
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Card,
  Form,
  FormItem,
  List,
  ListItem,
  Select,
  Space,
  Tag,
} from 'ant-design-vue'
import {
  useFormat,
  useRuntime,
  useScopedMutation,
  useErrorText,
  errorKey,
} from '@stuhelper/vue-core'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { useDecisionLabels } from './decisionLabels'
import { applyBatch, type Decision, type ModerationScope, type Schema, type Task } from './api'

const props = defineProps<{
  kinds: Schema['KindSpec'][]
  tasks: Task[]
  scope: ModerationScope
  blocked: boolean
}>()
const chosen = defineModel<string[]>('chosen', { required: true })
const emit = defineEmits<{ changed: []; pending: [busy: boolean] }>()
const { t } = useI18n()
const { actionLabel } = useDecisionLabels()
const format = useFormat()
const { principal } = useRuntime()
const invalidate = useInvalidateModeration()
const reason = ref('')
const batchAction = ref<Decision['action']>()
const selected = computed(() => props.tasks.filter((task) => chosen.value.includes(task.id)))
const actions = computed(() => {
  if (selected.value.some(row => row.module === 'wiki') &&
    selected.value.some(row => row.content_kind !== 'wiki_submit')) return []
  const allowed = selected.value.map(
    (task) => props.kinds.find((k) => k.kind === task.content_kind)?.batch_actions ?? [],
  )
  return (allowed[0] ?? []).filter((action) => (selected.value[0]?.module !== 'wiki' || action === 'reject') && allowed.every((group) => group.includes(action)))
})
const actionOptions = computed(() => actions.value.map((value) => ({
  value,
  label: [...new Set(selected.value.map((task) => actionLabel(value, task.content_kind)))].join(' / '),
})))
type Outcome = {
  id: string
  ticket: string
  kind: string
  action: Decision['action']
  state: string
  target?: string
}
const completed = shallowRef<Outcome[]>()
const preview = shallowRef<Schema['BatchInputBody']>()
const batchRows = computed(() => {
  if (completed.value) return completed.value
  const action = preview.value?.action
  if (!action) return
  return selected.value.map((task) => ({
    id: task.id,
    ticket: task.ticket_no,
    kind: task.content_kind,
    action,
    state: 'ready',
  }))
})
const batch = useScopedMutation<Schema['BatchInputBody']>(async (http, body, key) => {
  const targets = selected.value
  const result = await applyBatch(http, props.scope, body, key)
  // The server locks in target order, so pair the receipts by task ID.
  const receipts = new Map(result.map((item) => [item.id, item]))
  chosen.value = []
  reason.value = ''
  preview.value = undefined
  completed.value = targets.map((task) => {
    const receipt = receipts.get(task.id)
    return {
      id: task.id,
      ticket: task.ticket_no,
      kind: task.content_kind,
      action: body.action,
      state: receipt?.state ?? 'conflict',
      target: receipt?.target_state,
    }
  })
  await invalidate()
  emit('changed')
})
const busy = computed(() => props.blocked || batch.isPending.value)
const staleConflict = computed(() => errorKey(batch.error.value) === 'error.conflict')
watch(() => JSON.stringify([props.scope, chosen.value]), () => {
  preview.value = undefined
  reason.value = ''
  batchAction.value = undefined
  if (!batch.isPending.value) completed.value = undefined
}, { flush: 'sync' })
watch(batch.isPending, (value) => emit('pending', value))
watch(
  [chosen, batchAction, reason, actions],
  () => {
    preview.value = undefined
    if (chosen.value.length) completed.value = undefined
    if (!batch.isPending.value) batch.reset()
    if (batchAction.value && !actions.value.includes(batchAction.value)) batchAction.value = undefined
  },
  { flush: 'sync', immediate: true },
)
function prepare() {
  if (
    busy.value ||
    !batchAction.value ||
    !actions.value.includes(batchAction.value) ||
    !chosen.value.length ||
    selected.value.length !== chosen.value.length ||
    selected.value.some((task) => task.state !== 'waiting') ||
    (!principal.value?.is_super_admin && !reason.value.trim())
  )
    return
  preview.value = {
    action: batchAction.value,
    reason: reason.value.trim() || undefined,
    items: selected.value.map(({ id, revision }) => ({ id, expected_revision: revision })),
  }
}
async function reloadBatch() {
  preview.value = undefined
  batch.reset()
  await invalidate()
  emit('changed')
}
function cancel() {
  chosen.value = []
  completed.value = undefined
  reason.value = ''
}
const errorText = useErrorText()
</script>
<template>
  <Card
    v-if="chosen.length > 0 || completed"
    :bordered="false"
    :title="t('page.moderation.batchTitle')"
    data-testid="moderation-batch"
  >
    <template v-if="chosen.length">
      <p class="text-muted-foreground mb-4 text-sm">
        {{ t('page.moderation.batchHint', { count: format.number(chosen.length) }) }}
      </p>
      <Form layout="vertical" @submit.prevent="prepare">
        <FormItem :label="t('page.moderation.action')" html-for="moderationview-field-5">
          <Select
            id="moderationview-field-5"
            v-model:value="batchAction"
            :disabled="busy || !actions.length"
            :placeholder="t('page.common.choose')"
            :options="actionOptions"
          />
        </FormItem>
        <ReasonInput v-model="reason" />
        <Button class="my-3" :disabled="busy || !batchAction" html-type="submit">{{
          t('page.moderation.previewBatch')
        }}</Button>
      </Form>
    </template>
    <Alert
      v-if="batch.error.value"
      type="error"
      show-icon
      :message="errorText(batch.error.value)"
    />
    <List v-if="batchRows" size="small" bordered class="mb-4" :data-source="batchRows">
      <template #renderItem="{ item }">
        <ListItem>
          <div class="flex w-full min-w-0 flex-wrap items-center gap-2">
            <div class="w-full min-w-0 break-words md:w-auto md:min-w-36 md:flex-1">
              <span class="font-mono text-xs">{{ item.ticket }}</span>
              · {{ t(`page.moderation.taskKind.${item.kind}`) }}
            </div>
            <Tag class="max-w-full whitespace-normal!">{{
              actionLabel(item.action, item.kind)
            }}</Tag>
            <Tag
              :color="batch.error.value ? 'red' : item.state === 'ready' ? 'blue' : 'green'"
              class="max-w-full whitespace-normal"
            >
              {{
                batch.error.value
                  ? errorText(batch.error.value)
                  : t(`page.moderation.batchState.${item.state}`)
              }}
            </Tag>
            <Tag v-if="item.target">{{
              t(item.kind.startsWith('wiki_') ? `wiki.state.${item.target}` : `page.moderation.state.${item.target}`)
            }}</Tag>
          </div>
        </ListItem>
      </template>
    </List>
    <Space class="mt-4" wrap>
      <Button
        v-if="preview"
        type="primary"
        :loading="batch.isPending.value"
        :disabled="busy || staleConflict"
        @click="batch.mutate(preview)"
      >
        {{ t('page.moderation.applyBatch') }}
      </Button>
      <Button v-if="staleConflict" :disabled="busy" @click="reloadBatch">
        {{ t('page.common.retry') }}
      </Button>
      <Button :disabled="busy" @click="cancel">{{ t('page.common.cancel') }}</Button>
    </Space>
  </Card>
</template>
