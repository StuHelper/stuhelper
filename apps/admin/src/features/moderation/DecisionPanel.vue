<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Form, FormItem, Modal, Select, Space } from 'ant-design-vue'
import { errorCode, errorKey, useRuntime, useScopedMutation } from '@stuhelper/vue-core'
import { covers } from '../../shared/scope'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { stopExpandedSelectEscape } from '../../shared/ui/popupEscape'
import DecisionSummary from './DecisionSummary.vue'
import DecisionHistory from './DecisionHistory.vue'
import { violationCategories } from './violationCategories'
import { decide, revealAuthor, useDecisionDetail, type Decision, type Schema } from './api'

const props = defineProps<{ id: string; queue: boolean; blocked: boolean }>()
const emit = defineEmits<{ decided: [message: string]; pending: [busy: boolean, dirty: boolean] }>()
const { t } = useI18n()
const { principal, client } = useRuntime()
const { data, error, refetch } = useDecisionDetail(props.id, props.queue)
const applied = shallowRef<typeof data.value>()
watch(
  data,
  () => {
    applied.value = undefined
  },
  { flush: 'sync' },
)
const entry = computed(() => data.value && (applied.value ?? data.value).entry)
const task = computed(() => data.value && (applied.value ?? data.value).task)
const previewTitle = computed(
  () => entry.value?.title || task.value?.preview.title || t('page.moderation.detailTitle'),
)
const previewBody = computed(
  () =>
    task.value?.preview.proposed_body || task.value?.preview.body || entry.value?.body || '',
)
const action = ref<Decision['action']>()
const reason = ref('')
const category = ref<string>()
const categoryOptions = computed(() =>
  violationCategories.map((value) => ({ value, label: t(`page.moderation.categories.${value}`) })),
)
const showDiff = ref(true)
const previewZoomOpen = ref(false)
const revealOpen = ref(false)
const revealReason = ref('')
const author = shallowRef<Schema['RevealReviewAuthorRow']>()
const decisionForm = useTemplateRef('decisionForm')
const required = computed(() => !principal.value?.is_super_admin)
const canReveal = computed(() => {
  const r = entry.value
  if (!r || r.signed) return false
  const scope = { school: r.school, campus: r.campus || '*', module: 'reviews', group_id: '*' }
  return (
    principal.value?.is_super_admin ||
    principal.value?.grants.some((g) => g.permission === 'reviews.author.read' && covers(g, scope))
  )
})
// The result belongs only to the open dialog, never to the normal query or mutation cache.
const reveal = useScopedMutation<void>(async (http) => {
  const id = entry.value!.id
  const result = await revealAuthor(http, id, revealReason.value)
  if (revealOpen.value && canReveal.value && entry.value?.id === id) author.value = result
})
function closeReveal() {
  revealOpen.value = false
  author.value = undefined
  revealReason.value = ''
  reveal.reset()
}
watch(
  canReveal,
  (allowed) => {
    if (!allowed) closeReveal()
  },
  { flush: 'sync' },
)
function submitReveal() {
  if (!canReveal.value || reveal.isPending.value || (required.value && !revealReason.value.trim()))
    return
  reveal.mutate()
}

const actions = computed<Decision['action'][]>(() => {
  const current = entry.value
  if (current?.state === 'withdrawn') return []
  if (task.value)
    return task.value.state === 'waiting'
      ? [
          'approve',
          'reject',
          ...(task.value.content_kind === 'review_append'
            ? []
            : ['hide' as const, 'remove' as const]),
        ]
      : []
  if (!current) return []
  const values: Decision['action'][] = []
  if (current.state === 'pending' || current.state === 'flagged') values.push('approve', 'reject')
  if (current.state === 'published') {
    values.push('hide')
    if (current.kind !== 'reply') values.push(current.featured ? 'unfeature' : 'feature')
  }
  if (current.state === 'hidden' || current.state === 'removed') values.push('restore')
  if (current.state !== 'removed') values.push('remove')
  return values
})
const initialCategory = computed(() => task.value?.category || undefined)
watch(
  initialCategory,
  (value) => {
    category.value = value
  },
  { immediate: true },
)
const dirty = computed(
  () =>
    !!action.value ||
    !!reason.value ||
    category.value !== initialCategory.value ||
    !!revealReason.value,
)
const deciding = useScopedMutation<Decision>(async (http, body, key) => {
  const receipt = await decide(http, props.id, props.queue, body, key)
  const expectedTarget = entry.value?.id ?? task.value?.target_id
  if (!expectedTarget || expectedTarget !== receipt.target_id) return
  const current = {
    entry: entry.value && { ...entry.value },
    task: task.value && { ...task.value },
  }
  // Task revisions and target revisions are independent. Chain direct actions on the target.
  if (current.entry) {
    current.entry.revision = receipt.target_revision
    current.entry.state = receipt.target_state as Schema['Review']['state']
    if (body.action === 'feature' || body.action === 'unfeature')
      current.entry.featured = body.action === 'feature'
  }
  if (current.task) {
    current.task.state = 'decided'
    current.task.revision = receipt.revision
    current.task.decision_action = body.action
    current.task.decision_reason = body.reason ?? ''
    if (body.action === 'approve' && current.task.preview.proposed_body && current.entry)
      current.entry.body = current.task.preview.proposed_body
  }
  applied.value = current
  reason.value = ''
  action.value = undefined
  category.value = initialCategory.value

  if (current.entry) await client.invalidateQueries({ queryKey: ['admin-decision-history'] })
})
const saving = computed(() => deciding.isPending.value || reveal.isPending.value)
const busy = computed(() => saving.value || props.blocked)
watch([saving, dirty], () => emit('pending', saving.value, dirty.value), { immediate: true })
onBeforeUnmount(() => {
  closeReveal()
  emit('pending', false, false)
})
const canSubmit = computed(
  () =>
    action.value &&
    actions.value.includes(action.value) &&
    (!required.value || !!reason.value.trim()),
)
async function reload() {
  const result = await refetch()
  if (!result.error) deciding.reset()
}
function submit() {
  const expectedRevision = task.value?.revision ?? entry.value?.revision
  if (busy.value || !canSubmit.value || !expectedRevision || !action.value) return
  deciding.mutate(
    {
      action: action.value,
      category: category.value,
      reason: reason.value.trim() || undefined,
      expected_revision: expectedRevision,
    },
    { onSuccess: () => emit('decided', t('page.moderation.decisionApplied')) },
  )
}
function quickApprove() {
  if (busy.value || (!entry.value && !task.value) || task.value?.content_kind === 'review_delete_request') return
  // On reports, the original quick approval dismisses the report and leaves the review visible.
  const preferred = task.value?.content_kind === 'review_report' ? 'reject' : 'approve'
  if (!actions.value.includes(preferred)) return
  action.value = preferred
  if (!canSubmit.value)
    decisionForm.value?.querySelector<HTMLInputElement>('input[name="reason"]')?.focus()
  else submit()
}
function focusReject(hide = false) {
  if (busy.value || (!entry.value && !task.value)) return
  const preferred =
    hide || task.value?.content_kind === 'review_report' || !actions.value.includes('reject')
      ? 'hide'
      : 'reject'
  if (!actions.value.includes(preferred)) return
  action.value = preferred
  decisionForm.value?.querySelector<HTMLInputElement>('#decisionpanel-field-category')?.focus()
}
function togglePreviewZoom() {
  if (entry.value || task.value) previewZoomOpen.value = !previewZoomOpen.value
}
function dismissModal() {
  if (previewZoomOpen.value) previewZoomOpen.value = false
  if (revealOpen.value && !reveal.isPending.value) closeReveal()
}
defineExpose({
  quickApprove,
  focusReject,
  togglePreviewZoom,
  dismissModal,
  revealOpen,
  previewZoomOpen,
})
</script>

<template>
  <div class="flex flex-col gap-4">
    <LoadState
      :status="error ? 'error' : data ? 'ready' : 'loading'"
      :error="error ? errorCode(error) : ''"
      @retry="refetch()"
    >
      <template v-if="entry || task">
        <DecisionSummary v-model:show-diff="showDiff" :entry="entry" :task="task" />
        <Button v-if="canReveal" :disabled="busy" @click="revealOpen = true">{{
          t('page.moderation.reveal')
        }}</Button>
        <div ref="decisionForm">
          <Form v-if="actions.length" layout="vertical" @submit.prevent="submit">
            <FormItem
              :label="t('page.moderation.action')"
              required
              html-for="decisionpanel-field-1"
            >
              <Select
                id="decisionpanel-field-1"
                v-model:value="action"
                :disabled="busy"
                :placeholder="t('page.common.choose')"
                :options="
                  actions.map((value) => ({ value, label: t(`page.moderation.actions.${value}`) }))
                "
                @keydown.esc="stopExpandedSelectEscape"
              />
            </FormItem>
            <p v-if="action" class="text-muted-foreground -mt-2 mb-4 text-sm">
              {{ t(`page.moderation.actionHint.${action}`) }}
            </p>
            <FormItem
              :label="t('page.moderation.category')"
              html-for="decisionpanel-field-category"
            >
              <Select
                id="decisionpanel-field-category"
                v-model:value="category"
                show-search
                option-filter-prop="label"
                allow-clear
                :options="categoryOptions"
                :placeholder="t('page.moderation.uncategorized')"
                :disabled="busy"
                @keydown.esc="stopExpandedSelectEscape"
              />
            </FormItem>
            <ReasonInput v-model="reason" />
            <Alert
              v-if="deciding.error.value"
              type="error"
              show-icon
              :message="t(errorKey(deciding.error.value))"
            />
            <Space class="mt-4" wrap>
              <Button
                type="primary"
                html-type="submit"
                :loading="deciding.isPending.value"
                :disabled="busy || !canSubmit"
              >
                {{ t('page.moderation.applyDecision') }}
              </Button>
              <Button v-if="deciding.error.value" :disabled="busy" @click="reload">
                {{ t('page.common.reloadCompare') }}
              </Button>
            </Space>
          </Form>
        </div>
        <DecisionHistory v-if="entry" :id="entry.id" />
      </template>
    </LoadState>
    <Modal
      v-if="canReveal && revealOpen"
      open
      :title="t('page.moderation.reveal')"
      :footer="null"
      :closable="!reveal.isPending.value"
      :keyboard="!reveal.isPending.value"
      :mask-closable="false"
      @cancel="closeReveal"
    >
      <div v-if="author" class="grid gap-1 text-base">
        <bdi>{{ author.display_name }}</bdi>
        <bdi class="font-mono">@{{ author.username }}</bdi>
      </div>
      <form v-else class="grid gap-4" @submit.prevent="submitReveal">
        <Alert type="warning" show-icon :message="t('page.moderation.revealAudit')" />
        <ReasonInput v-model="revealReason" />
        <Alert v-if="reveal.error.value" type="error" :message="t(errorKey(reveal.error.value))" />
        <Button type="primary" html-type="submit" :loading="reveal.isPending.value">{{
          t('page.moderation.confirmReveal')
        }}</Button>
      </form>
    </Modal>
    <Modal
      v-model:open="previewZoomOpen"
      :footer="null"
      :width="760"
      :title="previewTitle"
    >
      <div
        v-if="entry || task"
        class="max-h-[70vh] overflow-y-auto whitespace-pre-wrap break-words text-sm leading-relaxed"
        data-testid="moderation-preview-modal"
      >
        {{ previewBody }}
      </div>
    </Modal>
  </div>
</template>
