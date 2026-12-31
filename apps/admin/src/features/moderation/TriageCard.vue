<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSwipe } from '@vueuse/core'
import { Alert, Button, Drawer, Select, Spin } from 'ant-design-vue'
import { HttpError, VIOLATION_CATEGORIES } from '@stuhelper/client-core'
import { useErrorText, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import { useInvalidateModeration } from '../../shared/moderationCache'
import { covers } from '../../shared/scope'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import AuthorReveal from '../../shared/ui/AuthorReveal.vue'
import AttachmentPreviewModal from '../../shared/ui/AttachmentPreviewModal.vue'
import DecisionSummary from './DecisionSummary.vue'
import { useDecisionLabels } from './decisionLabels'
import type { Decision, Schema } from './api'

const props = defineProps<{ id: string; spec: Schema['KindSpec']; first: boolean; only: boolean }>()
const emit = defineEmits<{ move: [step: number]; reload: [conflict: boolean] }>()
const { t } = useI18n()
const { actionLabel, actionHint } = useDecisionLabels()
const errorText = useErrorText()
const { principal, denialEpoch, sessionEpoch } = useRuntime()
const invalidate = useInvalidateModeration()
const {
  data: task,
  error,
  refetch,
} = useScopedQuery(
  'admin-decision-triage',
  async (api) =>
    (await api().GET('/api/v1/admin/moderation/tasks/{id}', { params: { path: { id: props.id } } }))
      .data!,
  () => props.id,
  { retryOnMount: false },
)
const showDiff = ref(true)
const attachment = ref<{ url: string; name: string }>()
const reveal = ref(false)
watch(sessionEpoch, clear, { flush: 'sync' })
watch(denialEpoch, () => {
  reveal.value = false
  attachment.value = undefined
}, { flush: 'sync' })
const revealPath = computed(() => {
  const item = task.value
  if (!item?.preview.author_reveal_path || !item.preview.author_reveal_permission) return undefined
  const scope = {
    school: item.school,
    campus: item.campus || '*',
    module: item.module,
    group_id: item.group_id,
  }
  if (
    principal.value?.is_super_admin ||
    principal.value?.grants.some(
      (g) => g.permission === item.preview.author_reveal_permission && covers(g, scope),
    )
  )
    return item.preview.author_reveal_path
  return undefined
})
const action = ref<Decision['action']>()
const reason = ref('')
const category = ref<string>()
const destructive = computed(
  () =>
    !(task.value?.content_kind === 'wiki_submit' && action.value === 'approve') &&
    !(task.value?.module === 'wiki' && action.value === 'reject') &&
    action.value !== 'restore' &&
    action.value !== 'feature' &&
    action.value !== 'unfeature' &&
    (!props.spec.quick_approve || action.value !== props.spec.quick_approve),
)
const decision = useScopedMutation<Decision>(async (http, body, key) => {
  await http.api().POST('/api/v1/admin/moderation/tasks/{id}/decisions', {
    params: { path: { id: props.id }, header: { 'Idempotency-Key': key } },
    body,
  })
  emit('reload', false)
  await invalidate()
})
const busy = computed(() => decision.isPending.value)
const canSubmit = computed(
  () =>
    !!action.value &&
    props.spec.actions.includes(action.value) &&
    task.value?.state === 'waiting' &&
    !busy.value &&
    (principal.value?.is_super_admin || !!reason.value.trim()) &&
    (!destructive.value || VIOLATION_CATEGORIES.some((code) => code === category.value)),
)
function close() {
  if (busy.value) return
  clear()
}
function clear() {
  action.value = undefined
  reason.value = ''
  category.value = undefined
  decision.reset()
}
function choose(value: string) {
  if (busy.value || !props.spec.actions.includes(value)) return
  action.value = value as Decision['action']
}
function submit() {
  if (!canSubmit.value || !task.value || !action.value) return
  decision.mutate(
    {
      action: action.value,
      expected_revision: task.value.revision,
      reason: reason.value.trim() || undefined,
      category: category.value,
    },
    {
      onSuccess: clear,
      onError(err) {
        if (err instanceof HttpError && err.status === 409) {
          clear()
          void refetch()
          emit('reload', true)
        }
      },
    },
  )
}
const card = useTemplateRef('card')
const { lengthX, lengthY } = useSwipe(card, {
  threshold: 72,
  onSwipeEnd(event, direction) {
    const dx = Math.abs(lengthX.value)
    if (
      event.type === 'touchcancel' ||
      dx < 72 ||
      dx <= 1.8 * Math.abs(lengthY.value) ||
      busy.value ||
      action.value ||
      reveal.value ||
      attachment.value
    )
      return
    if (direction === 'left' && !props.only) emit('move', 1)
    const positive = props.spec.quick_approve || (props.spec.actions.includes('approve') ? 'approve' : '')
    if (direction === 'right' && positive) choose(positive)
  },
})
</script>

<template>
  <div v-if="error" role="alert">
    {{ errorText(error) }} <Button @click="refetch()">{{ t('page.common.retry') }}</Button>
  </div>
  <Spin v-else-if="!task" />
  <Button v-else-if="task.state !== 'waiting'" @click="emit('reload', true)">{{
    t('page.moderation.triageConflict')
  }}</Button>
  <template v-else>
    <AttachmentPreviewModal v-if="attachment" :key="attachment.url" v-bind="attachment" @close="attachment = undefined" />
    <article ref="card" class="grid min-w-0 gap-3 rounded bg-background p-3" data-testid="triage-card">
      <strong>{{ task.ticket_no }}</strong>
      <DecisionSummary
        v-model:show-diff="showDiff"
        :spec="spec"
        :task="task"
        @preview="attachment = $event"
      />
      <Button v-if="revealPath" @click="reveal = true">{{ t('page.moderation.reveal') }}</Button>
    </article>
    <footer>
      <Button :disabled="first || busy" @click="emit('move', -1)">{{
        t('page.moderation.previous')
      }}</Button>
      <Button :disabled="only || busy" @click="emit('move', 1)">{{
        t('page.moderation.skip')
      }}</Button>
      <template v-if="task.module === 'wiki'">
        <Button
          v-for="value in spec.actions"
          :key="value"
          :danger="value === (spec.kind === 'wiki_report' ? 'hide' : 'reject')"
          :disabled="busy"
          @click="choose(value)"
        >
          {{ actionLabel(value, spec.kind) }}
        </Button>
      </template>
      <template v-else>
        <Button type="primary" :disabled="busy" @click="choose(spec.quick_approve || 'approve')">{{
          actionLabel(spec.quick_approve || 'approve', spec.kind)
        }}</Button>
        <Button danger :disabled="busy" @click="choose(spec.quick_reject)">{{
          spec.quick_approve === 'reject'
            ? actionLabel(spec.quick_reject, spec.kind)
            : t('page.moderation.rejectHide')
        }}</Button>
      </template>
    </footer>

    <AuthorReveal v-if="reveal && revealPath" :path="revealPath" @close="reveal = false" />
  </template>
  <Drawer
    :open="!!action && !error && (!task || task.state === 'waiting')"
    :closable="!busy"
    :mask-closable="!busy"
    :keyboard="!busy"
    placement="bottom"
    height="auto"
    :title="task?.ticket_no"
    @close="close"
  >
    <form v-if="action" class="grid gap-3" @submit.prevent="submit">
      <Select
        v-model:value="action"
        :aria-label="t('page.moderation.action')"
        :disabled="busy"
        :options="
          spec.actions.map((value) => ({ value, label: actionLabel(value, spec.kind) }))
        "
      />
      <Alert
        :type="destructive ? 'warning' : 'info'"
        :message="actionHint(action, spec.kind)"
      />
      <label
        >{{ t('page.moderation.category') }} ·
        {{ t(destructive ? 'common.required' : 'common.optional') }}</label
      >
      <Select
        v-model:value="category"
        allow-clear
        :aria-label="t('page.moderation.category')"
        :disabled="busy"
        :options="
          VIOLATION_CATEGORIES.map((value) => ({
            value,
            label: t('page.moderation.categories.' + value),
          }))
        "
      />
      <ReasonInput v-model="reason" />
      <Alert
        v-if="decision.error.value"
        type="error"
        :message="errorText(decision.error.value)"
      />
      <Button
        html-type="submit"
        type="primary"
        :danger="destructive"
        :loading="busy"
        :disabled="!canSubmit"
        >{{ t('page.moderation.applyDecision') }}</Button
      >
    </form>
  </Drawer>
</template>
<style scoped>
article {
  touch-action: pan-y;
  padding-block-end: 6rem;
}
footer {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 0.375rem;
  position: fixed;
  inset-inline: 0;
  inset-block-end: 0;
  padding: 0.625rem 0.5rem calc(0.625rem + env(safe-area-inset-bottom));
  background: var(--header);
  z-index: 5;
}
footer button {
  height: auto;
  min-block-size: 44px;
  padding-inline: 2px;
  white-space: normal;
  line-height: 1.2;
}
@media (min-width: 768px) {
  footer {
    position: sticky;
  }
}
</style>
