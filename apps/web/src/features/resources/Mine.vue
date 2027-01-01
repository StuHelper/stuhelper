<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRuntime, useScopedMutation, useScopedPages, errorCode } from '@stuhelper/vue-core'
import { useRoute } from 'vue-router'
import { canEditResource } from './author'
import type { Schema } from '../../shared/school'
import MeLayout from '../account/MeLayout.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import ConfirmDialog from '../../shared/ui/ConfirmDialog.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import './resources.css'

const { t } = useI18n()
const route = useRoute()
const { activeSchool } = useRuntime()
const school = computed(() => String(route.query.school || activeSchool.value || ''))
const { data, error, refetch, isPending, isFetchNextPageError, isFetchingNextPage, fetchNextPage } = useScopedPages<
  Schema['ResourcesPage']
>({
  name: 'my-resources',
  args: () => null,
  load: async (api, cursor) =>
    (await api().GET('/api/v1/me/resources', { params: { query: { cursor } } })).data!,
})
const rows = computed(() => data.value?.pages.flatMap((p) => p.items) ?? [])
type WithdrawMode = 'submission' | 'edit' | 'publication' | 'publicationWithDraft'
type Action = {
  item: Pick<Schema['Resource'], 'id' | 'revision'>
  title: string
  action: 'appeal' | 'delete' | 'withdraw'
  withdrawMode?: WithdrawMode
  rejectedEdit?: boolean
}
function withdrawModeOf(r: Schema['Resource']): WithdrawMode {
  if (r.state === 'pending') return 'submission'
  if (r.version.state === 'pending') return 'edit'
  if (r.version.state === 'draft') return 'publicationWithDraft'
  return 'publication'
}
function withdrawButtonLabel(r: Schema['Resource']) {
  const mode = withdrawModeOf(r)
  if (mode === 'edit') return t('resources.withdrawEdit')
  if (mode === 'publicationWithDraft') return t('resources.withdrawWithDraft')
  if (mode === 'publication') return t('resources.withdrawPublication')
  return t('resources.withdraw')
}
const target = ref<Action>()
const reason = ref('')
function open(item: Schema['Resource'], action: Action['action']) {
  change.reset()
  reason.value = ''
  target.value = {
    item: { id: item.id, revision: item.revision },
    title: item.version.title,
    action,
    ...(action === 'withdraw'
      ? {
          withdrawMode: withdrawModeOf(item),
          rejectedEdit: item.state === 'published' && item.version.state === 'rejected',
        }
      : {}),
  }
}
const confirmTitle = computed(() => {
  const current = target.value
  if (!current) return ''
  if (current.action === 'delete') return t('resources.confirmDelete')
  if (current.withdrawMode === 'submission') return t('resources.confirmWithdrawSubmission')
  if (current.withdrawMode === 'edit') return t('resources.confirmWithdrawEdit')
  if (current.withdrawMode === 'publicationWithDraft')
    return t('resources.confirmWithdrawWithDraft')
  return t('resources.confirmWithdraw')
})
const confirmMessage = computed(() => {
  const current = target.value
  if (!current) return ''
  if (current.action === 'delete') return current.title
  if (current.withdrawMode === 'submission')
    return t('resources.confirmWithdrawSubmissionDetail', { title: current.title })
  if (current.withdrawMode === 'edit')
    return t('resources.confirmWithdrawEditDetail', { title: current.title })
  if (current.withdrawMode === 'publicationWithDraft')
    return t('resources.confirmWithdrawWithDraftDetail', { title: current.title })
  if (current.rejectedEdit) return t('resources.confirmWithdrawRejectedEditDetail')
  return t('resources.confirmWithdrawDetail', { title: current.title })
})
const receipt = ref('')
watch(useRuntime().sessionEpoch, () => { receipt.value = '' }, { flush: 'sync' })
const change = useScopedMutation<Action & { reason?: string }>(
  async (http, { item, action, reason }, key) => {
    const signal = http.binarySignal
    const params = { path: { id: item.id }, header: { 'Idempotency-Key': key } }
    const body = { expected_revision: item.revision }
    if (action === 'appeal') {
      const { data } = await http.api().POST('/api/v1/resources/{id}/requests', {
        params,
        body: { kind: 'appeal', reason: reason! },
      })
      signal.throwIfAborted()
      receipt.value = data?.task_id ?? ''
    } else if (action === 'delete')
      await http.api().DELETE('/api/v1/resources/{id}', { params, body })
    else await http.api().POST('/api/v1/resources/{id}/withdraw', { params, body })
    signal.throwIfAborted()
    target.value = undefined
    await refetch()
  },
)
function confirm() {
  if (target.value && !change.isPending.value)
    change.mutate({ ...target.value, reason: reason.value.trim() || undefined })
}
</script>
<template>
  <MeLayout :title="t('resources.mine')">
    <template #actions>
      <RouterLink class="btn btn-primary" :to="{ path: '/resources/new', query: { school: school || undefined } }">
        {{ t('resources.new') }}
      </RouterLink>
    </template>
    <div class="resources">
      <p v-if="receipt" class="notice notice-success" role="status">{{ t('resources.receipt') }} <bdi>{{ receipt }}</bdi></p>
      <PagedState
        :status="error ? 'error' : isPending ? 'loading' : 'ready'"
        :error="errorCode(error)"
        :count="rows.length"
        :next="data?.pages.at(-1)?.next_cursor ?? ''"
        :appending="isFetchingNextPage"
        :append-error="isFetchNextPageError"
        @retry="refetch()"
        @more="fetchNextPage()"
      >
        <article v-for="r in rows" :key="r.id" class="card stack">
          <h2>{{ r.version.title }}</h2>
          <div class="line">
            {{ r.course_name }}
            <StatusTag
              :tone="
                r.version.state === 'published' ? 'success' : r.version.state === 'pending' ? 'warning' : 'neutral'
              "
            >
              {{
                t(
                  'resources.' +
                    r.version.state,
                )
              }}
            </StatusTag>
            · {{ r.version.version_no }}
          </div>
          <p v-if="r.version.decision_reason">{{ r.version.decision_reason }}</p>
          <div class="line">
            <RouterLink
              v-if="r.state === 'published'"
              class="btn"
              :to="{ path: '/resources/' + r.short_code, query: { school: r.school } }"
              >{{ t('resources.title') }}</RouterLink
            >
            <RouterLink
              v-if="canEditResource(r)"
              class="btn"
              :to="{ path: '/resources/' + r.short_code + '/edit', query: { school: r.school } }"
              >{{ t('resources.edit') }}</RouterLink
            >
            <button
              v-if="['pending', 'published'].includes(r.state)"
              class="btn"
              :disabled="change.isPending.value"
              @click="open(r, 'withdraw')"
            >
              {{ withdrawButtonLabel(r) }}
            </button>
            <button
              v-if="r.state === 'draft'"
              class="btn btn-danger"
              :disabled="change.isPending.value"
              @click="open(r, 'delete')"
            >
              {{ t('resources.delete') }}
            </button>
            <button
              v-if="['hidden', 'removed'].includes(r.state)"
              class="btn"
              @click="open(r, 'appeal')"
            >
              {{ t('resources.appeal') }}
            </button>
          </div>
        </article>
      </PagedState>
      <ConfirmDialog
        :open="!!target && target.action !== 'appeal'"
        :danger="target?.withdrawMode !== 'edit'"
        :title="confirmTitle"
        :message="confirmMessage"
        :busy="change.isPending.value"
        :error="change.error.value ? errorCode(change.error.value) : ''"
        @cancel="target = undefined"
        @confirm="confirm"
      />
      <SheetDialog
        :open="target?.action === 'appeal'"
        :title="t('resources.appeal')"
        @close="!change.isPending.value && (target = undefined)"
      >
        <form class="stack" @submit.prevent="confirm">
          <label class="field"
            >{{ t('resources.reason')
            }}<textarea v-model="reason" class="textarea" required maxlength="500" />
          </label>
          <ErrorNotice
            v-if="change.error.value"
            :code="errorCode(change.error.value)"
            :retryable="false"
          />
          <div class="form-actions">
            <button class="btn btn-primary" :disabled="!reason.trim() || change.isPending.value">
              {{ t('common.submit') }}
            </button>
            <button
              type="button"
              class="btn"
              :disabled="change.isPending.value"
              @click="target = undefined"
            >
              {{ t('common.cancel') }}
            </button>
          </div>
        </form>
      </SheetDialog>
    </div>
  </MeLayout>
</template>
