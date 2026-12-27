<script setup lang="ts">
import { defineAsyncComponent, computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRuntime, useScopedMutation, useScopedQuery, useErrorText } from '@stuhelper/vue-core'
import { HttpError, wikiGroup, VIOLATION_CATEGORIES, type components } from '@stuhelper/client-core'
import AppSelect from '../../shared/ui/AppSelect.vue'
import ConfirmDialog from '../../shared/ui/ConfirmDialog.vue'
import SideDrawer from '../../shared/ui/SideDrawer.vue'
import { useToast } from '../../shared/ui/toast'
import {
  directActions,
  moderate,
  type access,
  type Action,
  type Command,
  type Module,
  type Target,
} from './quick'

const props = defineProps<{ module: Module; target: Target; rights: ReturnType<typeof access> }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { principal, client, sessionEpoch, denialEpoch } = useRuntime()
const toast = useToast()
const errorText = useErrorText()
const reason = ref('')
const category = ref('')
const selected = ref('')
const action = ref<Action>()
const confirmReveal = ref(false)
const author = shallowRef<components['schemas']['RevealReviewAuthorRow']>()
let active = true
const scope = computed(() => ({
  school: props.target.school,
  campus: props.target.campus || undefined,
  module: props.module,
  group_id: props.module === 'wiki' ? wikiGroup(props.target.section_id) : undefined,
}))
const governance = computed(() => '/admin/wiki?' + new URLSearchParams({
  school: props.target.school,
  ...(props.target.short_code ? { code: props.target.short_code } : {}),
}))
const triage = computed(
  () =>
    '/admin/moderation/triage?' +
    new URLSearchParams({
      school: props.target.school,
      module: props.module,
      ...(scope.value.group_id ? { group_id: scope.value.group_id } : {}),
      ...(props.target.campus ? { campus: props.target.campus } : {}),
    }),
)
const { data, error, isFetching, refetch } = useScopedQuery(
  'quick-moderation',
  async (api) => {
    if (!props.rights.decide) return null
    const [page, summary] = await Promise.all([
      api().GET('/api/v1/admin/moderation/tasks', {
        params: { query: { ...scope.value, target_id: props.target.id, state: 'waiting' } },
      }),
      api().GET('/api/v1/admin/moderation/summary', { params: { query: scope.value } }),
    ])
    return { items: page.data!.items, kinds: summary.data!.kinds }
  },
  () => [scope.value, props.target.id, props.rights.decide],
  { recoverAfterDenial: () => false },
)
const task = computed(() => data.value?.items.find((item) => item.id === selected.value))
const spec = computed(() => data.value?.kinds.find((k) => k.kind === task.value?.content_kind))
const TextDiffView = defineAsyncComponent(() => import('@stuhelper/vue-core/diff'))
const wikiTask = useScopedQuery('quick-wiki-task', async api => {
  if (task.value?.module !== 'wiki') return null
  return (await api().GET('/api/v1/admin/moderation/tasks/{id}', { params: { path: { id: task.value.id } } })).data!
}, () => [scope.value, task.value?.id, task.value?.revision])
const actions = computed(() =>
  task.value?.module === 'wiki' && wikiTask.data.value?.revision !== task.value.revision ? [] : selected.value
    ? (spec.value?.actions ?? [])
    : props.rights.direct
      ? directActions(props.module, props.target)
      : [],
)
const needsReason = computed(() => !principal.value?.is_super_admin && !reason.value.trim())
const needsCategory = computed(() => {
  if (spec.value?.kind === 'wiki_submit' && action.value === 'approve') return false
  if (task.value?.module === 'wiki' && action.value === 'reject') return false
  if (selected.value && spec.value?.quick_approve && action.value === spec.value.quick_approve)
    return false
  return (
    (selected.value || props.module !== 'community') &&
    (['hide', 'reject', 'remove', 'archive'].includes(action.value ?? '') ||
      (action.value === 'approve' && !!task.value))
  )
})
watch(selected, () => {
  action.value = undefined
  category.value = ''
})
watch(action, () => {
  category.value = ''
})
const mutation = useScopedMutation<Command | 'reveal'>(async (http, input, key) => {
  if (input === 'reveal') {
    if (!props.rights.reveal) return
    const result = await http.revealAuthor(props.rights.reveal, reason.value)
    if (active) author.value = result
    return
  }
  await moderate(http, props.module, props.target, input, key)
  if (active) toast(t('quick.saved'))
  refreshContent()
})
const busy = mutation.isPending
const canSubmit = computed(
  () =>
    !busy.value &&
    !needsReason.value &&
    !!action.value &&
    actions.value.includes(action.value) &&
    (!needsCategory.value || VIOLATION_CATEGORIES.some((c) => c === category.value)),
)
function clear() {
  active = false
  author.value = undefined
  reason.value = ''
  confirmReveal.value = false
  mutation.reset()
}
function close() {
  if (busy.value) return
  dismiss()
}
function dismiss() {
  clear()
  emit('close')
}
onBeforeUnmount(clear)
watch([sessionEpoch, denialEpoch], dismiss, { flush: 'sync' })
function reveal() {
  if (needsReason.value || busy.value) return
  confirmReveal.value = false
  mutation.mutate('reveal')
}
function refreshContent() {
  const prefix = {
    reviews: 'review',
    community: 'community',
    resources: 'resource',
    groups: 'group',
    wiki: 'wiki',
  }[props.module]
  void client.invalidateQueries({
    predicate: (q) =>
      String(q.queryKey[0]).startsWith(prefix) ||
      (props.module === 'community' && q.queryKey[0] === 'my-posts'),
  })
}
function submit() {
  if (!canSubmit.value || !action.value) return
  const item = task.value ?? props.target
  mutation.mutate(
    {
      id: item.id,
      revision: item.revision,
      task: !!task.value,
      action: action.value,
      reason: reason.value.trim() || undefined,
      category: category.value || undefined,
    },
    {
      onSuccess: dismiss,
      onError(err) {
        if (err instanceof HttpError && err.status === 409) {
          action.value = undefined
          void refetch()
          refreshContent()
        }
      },
    },
  )
}
</script>
<template>
  <SideDrawer open :closable="!busy" :mask-closable="!busy" :keyboard="!busy" :title="t('quick.title')" @close="close">
    <form class="stack quick-form" @submit.prevent="submit">
      <button
        v-if="rights.direct && module !== 'wiki'"
        type="button"
        class="btn"
        :disabled="busy" :aria-pressed="!selected"
        @click="selected = ''"
      >
        {{ t('quick.direct') }}
      </button>
      <a v-if="module === 'wiki' && rights.direct" :href="governance">{{ t('wiki.title') }}</a>
      <template v-if="rights.decide">
        <p v-if="isFetching">{{ t('common.loading') }}</p>
        <p v-else-if="error" role="alert">
          {{ errorText(error) }}
          <button type="button" class="btn" @click="refetch()">{{ t('common.retry') }}</button>
        </p>
        <p v-else-if="!data?.items.length" class="muted">{{ t('quick.none') }}</p>
        <button
          v-for="row in data?.items"
          :key="row.id"
          type="button"
          class="btn"
          :disabled="busy" :aria-pressed="selected === row.id"
          @click="selected = row.id"
        >
          {{ row.module === 'wiki' ? t('quick.taskKind.' + row.content_kind) : t('quick.task') }} · <bdi>{{ row.ticket_no }}</bdi>
        </button>
        <div v-if="wikiTask.data.value" class="stack">
          <p v-if="target.section_name">{{ t('quick.scope') }} · {{ target.section_name }}</p>
          <strong>{{ wikiTask.data.value.preview.title }}</strong>
          <p>{{ wikiTask.data.value.preview.body }}</p>
          <TextDiffView v-if="task?.content_kind === 'wiki_submit'" :before="wikiTask.data.value.preview.original_body ?? ''" :after="wikiTask.data.value.preview.proposed_body ?? ''" />
        </div>
        <p v-if="wikiTask.error.value" role="alert">{{ errorText(wikiTask.error.value) }}</p>
        <p v-if="task?.reason"  dir="auto">{{ task.reason }}</p>
        <a :href="triage">{{ t('quick.triage') }}</a>
      </template>
      <label v-if="actions.length" class="field">
        <span class="field-label">{{ t('quick.action') }}</span>
        <AppSelect v-model="action" :disabled="busy" :aria-label="t('quick.action')">
          <option value="">{{ t('common.choose') }}</option>
          <option v-for="value in actions" :key="value" :value="value">
            {{ t('quick.' + value) }}
          </option>
        </AppSelect>
      </label>
      <label v-if="needsCategory" class="field">
        <span class="field-label">{{ t('quick.category') }}</span>
        <AppSelect v-model="category" :disabled="busy" required :aria-label="t('quick.category')">
          <option value="">{{ t('common.choose') }}</option>
          <option v-for="code in VIOLATION_CATEGORIES" :key="code" :value="code">
            {{ t('violation.categories.' + code + '.name') }}
          </option>
        </AppSelect>
      </label>
      <label v-if="actions.length || rights.reveal" class="field">
        <span class="field-label"
          >{{ t('quick.reason') }} {{ principal?.is_super_admin ? '' : '*' }}</span
        >
        <textarea
          v-model="reason"
          maxlength="500"
          class="input"
          :disabled="busy"
          :required="!principal?.is_super_admin"
        />
      </label>
      <template v-if="rights.reveal">
        <button
          v-if="!author"
          type="button"
          class="btn"
          :disabled="busy || needsReason"
          @click="confirmReveal = true"
        >
          {{ t('quick.reveal') }}
        </button>
        <p v-else>
          <bdi>{{ author.display_name }}</bdi> <bdi dir="ltr">@{{ author.username }}</bdi>
        </p>
      </template>
      <p v-if="mutation.error.value" role="alert">{{ errorText(mutation.error.value) }}</p>
      <button v-if="actions.length" type="submit" class="btn btn-primary" :disabled="!canSubmit">
        {{ t('common.confirm') }}
      </button>
    </form>
    <ConfirmDialog
      :open="confirmReveal"
      :title="t('quick.reveal')"
      :message="t('quick.audit')"
      @cancel="confirmReveal = false"
      @confirm="reveal"
    />
  </SideDrawer>
</template>
<style scoped>
.quick-form {
  min-inline-size: 0;
  overflow-wrap: anywhere;
}
.quick-form .btn {
  max-inline-size: 100%;
  white-space: normal;
  block-size: auto;
  min-block-size: 2.75rem;
  flex-wrap: wrap;
}
.quick-form [aria-pressed='true'] {
  color: var(--accent);
  border-color: currentColor;
}
</style>
