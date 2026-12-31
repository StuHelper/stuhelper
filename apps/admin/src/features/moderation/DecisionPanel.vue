<script setup lang="ts">
import AttachmentPreviewModal from '../../shared/ui/AttachmentPreviewModal.vue'
import AuthorReveal from '../../shared/ui/AuthorReveal.vue'
import { useInvalidateModeration } from '../../shared/moderationCache'
import { computed, onBeforeUnmount, ref, watch, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Form, FormItem, Modal, Select, Space } from 'ant-design-vue'
import { errorCode, useErrorText, useRuntime, useScopedMutation } from '@stuhelper/vue-core'
import { covers } from '../../shared/scope'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { stopExpandedSelectEscape } from '../../shared/ui/popupEscape'
import DecisionSummary from './DecisionSummary.vue'
import DecisionHistory from './DecisionHistory.vue'
import { useDecisionLabels } from './decisionLabels'
import { violationCategories } from './violationCategories'
import { useDirectModeration, decide, useDecisionDetail, type Decision, type Schema } from './api'

const props = defineProps<{
  kinds: Schema['KindSpec'][]
  id: string
  queue: boolean
  blocked: boolean
}>()
const emit = defineEmits<{
  reloaded: []
  decided: [message: string]
  pending: [busy: boolean, dirty: boolean]
}>()
const { t } = useI18n()
const { actionLabel, actionHint } = useDecisionLabels()
const { principal, client } = useRuntime()
const adapter = useDirectModeration()
const invalidate = useInvalidateModeration()
const { data, error, queryKey } = useDecisionDetail(props.id, props.queue)
const entry = computed(() => data.value?.entry)
const task = computed(() => data.value?.task)
const previewTitle = computed(
  () => entry.value?.title || task.value?.preview.title || t('page.moderation.detailTitle'),
)
const previewBody = computed(
  () => task.value?.preview.proposed_body || task.value?.preview.body || entry.value?.body || '',
)
const action = ref<Decision['action']>()
const reason = ref('')
const category = ref<string>()
const categoryOptions = computed(() =>
  violationCategories.map((value) => ({ value, label: t(`page.moderation.categories.${value}`) })),
)
const showDiff = ref(true)
const zoom = ref(false)
const attachment = ref<{ url: string; name: string }>()
const openedPath = ref('')
const revealOpen = computed(() => !!openedPath.value)
const revealBusy = ref(false)
const revealDirty = ref(false)
const preview = useTemplateRef('preview')
const previewZoomOpen = computed(() => zoom.value || !!attachment.value)
const decisionForm = useTemplateRef('decisionForm')
const required = computed(() => !principal.value?.is_super_admin)
const revealPath = computed(() => {
  const item = props.queue ? task.value : entry.value
  if (!item || item.id !== props.id) return undefined
  const path = 'preview' in item ? item.preview.author_reveal_path : adapter.reveal(item)
  const permission =
    'preview' in item ? item.preview.author_reveal_permission : adapter.revealPermission
  if (!path || !permission) return undefined
  const scope = {
    school: item.school,
    campus: item.campus || '*',
    module: 'module' in item ? item.module : adapter.module,
    group_id: 'preview' in item ? item.group_id : '*',
  }
  if (
    principal.value?.is_super_admin ||
    principal.value?.grants.some((g) => g.permission === permission && covers(g, scope))
  )
    return path
  return undefined
})
function closeReveal() {
  openedPath.value = ''
  revealBusy.value = revealDirty.value = false
}
watch(() => props.id, closeReveal, { flush: 'sync' })

const spec = computed(() => props.kinds.find((k) => k.kind === task.value?.content_kind))
const actions = computed<Decision['action'][]>(() => {
  const current = entry.value
  if (task.value)
    return task.value.state === 'waiting'
      ? ((spec.value?.actions ?? []) as Decision['action'][])
      : []
  return current ? adapter.actions(current) : []
})
const dirty = computed(
  () => !!action.value || !!reason.value || !!category.value || revealDirty.value,
)
const revision = computed(() => task.value?.revision ?? entry.value?.revision)
const reloading = ref(false)
const deciding = useScopedMutation<Decision>(async (http, body, key) => {
  const detailKey = queryKey.value
  const receipt = await decide(adapter, http, props.id, props.queue, body, key)
  const direct = !props.queue && receipt.target_id === props.id
  if (direct) {
    await client.cancelQueries({ queryKey: detailKey, exact: true })
    client.setQueryData<typeof data.value>(detailKey, (previous) => {
      if (!previous?.entry || previous.entry.revision > receipt.target_revision) return previous
      const next = {
        ...previous.entry,
        revision: receipt.target_revision,
        state: receipt.target_state,
      }
      if (body.action === 'feature' || body.action === 'unfeature')
        next.featured = body.action === 'feature'
      return { ...previous, entry: next }
    })
  }
  reason.value = ''
  action.value = undefined
  category.value = undefined

  await invalidate(direct)
})
const saving = computed(() => reloading.value || deciding.isPending.value || revealBusy.value)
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
  if (saving.value) return
  reloading.value = true
  try {
    await invalidate()
    if (error.value || !data.value) return
    action.value = category.value = undefined
    if (!actions.value.length) reason.value = ''
    deciding.reset()
    emit('reloaded')
  } finally {
    reloading.value = false
  }
}
function submit() {
  const expectedRevision = revision.value
  if (busy.value || !canSubmit.value || !expectedRevision || !action.value) return
  deciding.mutate(
    {
      action: action.value,
      category: category.value || undefined,
      reason: reason.value.trim() || undefined,
      expected_revision: expectedRevision,
    },
    { onSuccess: () => emit('decided', t('page.moderation.decisionApplied')) },
  )
}
function quickApprove() {
  if (busy.value || (!entry.value && !task.value)) return
  const preferred = (task.value ? spec.value?.quick_approve : 'approve') as Decision['action']
  if (!actions.value.includes(preferred)) return
  action.value = preferred
  if (!canSubmit.value)
    decisionForm.value?.querySelector<HTMLInputElement>('input[name="reason"]')?.focus()
  else submit()
}
function focusReject(hide = false) {
  if (busy.value || (!entry.value && !task.value)) return
  const preferred = (
    task.value
      ? hide
        ? spec.value?.quick_hide
        : spec.value?.quick_reject
      : hide || !actions.value.includes('reject')
        ? 'hide'
        : 'reject'
  ) as Decision['action']
  if (!actions.value.includes(preferred)) return
  action.value = preferred
  decisionForm.value?.querySelector<HTMLInputElement>('#decisionpanel-field-category')?.focus()
}
function togglePreviewZoom() {
  if (entry.value || task.value) zoom.value = !zoom.value
}
function dismissModal() {
  if (zoom.value) zoom.value = false
  else if (attachment.value) preview.value?.close()
  if (revealOpen.value && !revealBusy.value) closeReveal()
}
defineExpose({
  quickApprove,
  focusReject,
  togglePreviewZoom,
  dismissModal,
  revealOpen,
  previewZoomOpen,
})
const errorText = useErrorText()
</script>

<template>
  <div class="flex flex-col gap-4">
    <LoadState
      :status="error ? 'error' : data ? 'ready' : 'loading'"
      :error="error ? errorCode(error) : ''"
      @retry="reload"
    >
      <template v-if="entry || task">
        <DecisionSummary
          @preview="attachment = $event"
          :spec="spec"
          v-model:show-diff="showDiff"
          :entry="entry"
          :task="task"
        />
        <Button v-if="revealPath" :disabled="busy" @click="openedPath = revealPath">{{
          t('page.moderation.reveal')
        }}</Button>
        <AttachmentPreviewModal
          ref="preview"
          v-if="attachment"
          :key="attachment.url"
          v-bind="attachment"
          @close="attachment = undefined"
        />
        <div ref="decisionForm" class="min-w-0">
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
                  actions.map((value) => ({
                    value,
                    label: actionLabel(value, task?.content_kind),
                  }))
                "
                @keydown.esc="stopExpandedSelectEscape"
              />
            </FormItem>
            <p v-if="action" class="text-muted-foreground -mt-2 mb-4 text-sm">
              {{ actionHint(action, task?.content_kind) }}
            </p>
            <FormItem
              :label="t('page.moderation.category') + ' · ' + t('common.optional')"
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
              :message="errorText(deciding.error.value)"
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
                {{ t('page.common.refresh') }}
              </Button>
            </Space>
          </Form>
        </div>
        <DecisionHistory
          v-if="entry"
          :key="entry.revision"
          :id="entry.id"
          :revision="entry.revision"
        />
      </template>
    </LoadState>

    <AuthorReveal
      v-if="revealOpen"
      :path="openedPath"
      @close="closeReveal"
      @pending="
        (busy, dirty) => {
          revealBusy = busy
          revealDirty = dirty
        }
      "
    />
    <Modal v-model:open="zoom" :footer="null" :width="760" :title="previewTitle">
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
