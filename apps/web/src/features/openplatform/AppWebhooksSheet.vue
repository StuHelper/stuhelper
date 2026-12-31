<script setup lang="ts">
import { computed, ref, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, Send, Trash2 } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useFormat } from '@stuhelper/vue-core'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import { askConfirm } from '../../shared/ui/confirm'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import { useToast } from '../../shared/ui/toast'
import OneTimeSecretBox from './OneTimeSecretBox.vue'
import {
  useAppWebhookDeliveries,
  useAppWebhooks,
  useWebhookAction,
  webhookEvents,
  type OAuthApp,
  type OAuthWebhook,
  type WebhookActionInput,
  type WebhookActionResult,
} from './api'

const props = defineProps<{ app: OAuthApp }>()
const emit = defineEmits<{ close: [] }>()
const { t, te } = useI18n()
const toast = useToast()
const format = useFormat()

const webhooksQuery = useAppWebhooks(() => props.app.id)
const action = useWebhookAction()
const uncertain = computed(
  () => Boolean(action.error.value) && isUncertainMutation(action.error.value),
)
const busyOrUncertain = computed(() => action.isPending.value || uncertain.value)

const revealedSecret = ref<{ label: string; value: string } | null>(null)
const replayNotice = ref(false)
const selectedWebhookId = ref('')
const form = ref({
  url: '',
  description: '',
  events: ['webhook.test', 'oauth.grant.revoked'] as string[],
})

const deliveriesQuery = useAppWebhookDeliveries(
  () => props.app.id,
  () => selectedWebhookId.value,
)
const deliveries = computed(() => deliveriesQuery.data.value?.pages.flatMap((p) => p.items) ?? [])
const deliveriesNext = computed(() => {
  const pages = deliveriesQuery.data.value?.pages
  return pages?.[pages.length - 1]?.next_cursor ?? ''
})
const deliveriesStatus = computed(() => {
  if (deliveriesQuery.error.value) return 'error' as const
  if (deliveriesQuery.isPending.value) return 'loading' as const
  return 'ready' as const
})
const hasInFlightDeliveries = computed(() =>
  deliveries.value.some((d) => d.status === 'pending' || d.status === 'retrying'),
)

watchEffect((onCleanup) => {
  if (!selectedWebhookId.value || !hasInFlightDeliveries.value) return
  let polls = 0
  const timer = setInterval(() => {
    if (++polls > 10) {
      clearInterval(timer)
      return
    }
    void deliveriesQuery.refetch()
  }, 3000)
  onCleanup(() => clearInterval(timer))
})

function toggleEvent(ev: string) {
  const idx = form.value.events.indexOf(ev)
  if (idx >= 0) form.value.events.splice(idx, 1)
  else form.value.events.push(ev)
}

function handleSecret(wh: OAuthWebhook, toastKey: string) {
  toast(t(toastKey))
  if (wh.signing_secret) {
    replayNotice.value = false
    revealedSecret.value = { label: wh.url, value: wh.signing_secret }
  } else {
    revealedSecret.value = null
    replayNotice.value = true
    toast(t('openPlatform.webhooks.secretReplayHint'))
  }
}

function onActionSuccess(res: WebhookActionResult) {
  switch (res.kind) {
    case 'create':
      form.value = { url: '', description: '', events: ['webhook.test', 'oauth.grant.revoked'] }
      handleSecret(res.webhook, 'openPlatform.webhooks.created')
      break
    case 'rotate':
      handleSecret(res.webhook, 'openPlatform.webhooks.secretRotated')
      break
    case 'toggle':
      toast(t('openPlatform.webhooks.saved'))
      break
    case 'test':
      selectedWebhookId.value = res.webhookId
      toast(t('openPlatform.webhooks.testQueued'))
      break
    case 'delete':
      revealedSecret.value = null
      replayNotice.value = false
      toast(t('openPlatform.webhooks.deleted'))
      break
  }
}

function run(input: WebhookActionInput) {
  if (busyOrUncertain.value) return
  if (input.kind === 'delete' && selectedWebhookId.value === input.webhookId) {
    selectedWebhookId.value = ''
  }
  action.mutate(input, { onSuccess: onActionSuccess })
}

function submitCreate() {
  if (!form.value.events.length) return
  run({
    kind: 'create',
    appId: props.app.id,
    body: {
      url: form.value.url.trim(),
      description: form.value.description.trim() || undefined,
      events: [...form.value.events],
    },
  })
}

function retry() {
  const vars = action.variables.value
  if (vars && !action.isPending.value) action.mutate(vars, { onSuccess: onActionSuccess })
}

async function close() {
  if (action.isPending.value) return
  if (uncertain.value && !(await askConfirm(t('common.leaveUncertain')))) return
  emit('close')
}

function deliveryTone(status: string) {
  if (status === 'delivered') return 'success' as const
  if (status === 'failed') return 'danger' as const
  return 'warning' as const
}
</script>

<template>
  <SheetDialog
    open
    :title="`${t('openPlatform.webhooks.title')} · ${app.name}`"
    wide
    @close="close"
  >
    <div class="op-stack">
      <OneTimeSecretBox
        :title="t('openPlatform.webhooks.oneTimeSecretTitle')"
        :secret="revealedSecret"
        :replay-notice="replayNotice"
        :replay-hint="t('openPlatform.webhooks.secretReplayHint')"
        test-id="one-time-webhook-secret"
        @dismiss-secret="revealedSecret = null"
        @dismiss-replay="replayNotice = false"
      />

      <p
        v-if="action.variables.value?.kind === 'create' && errorCode(action.error.value) === 'invalid'"
        class="notice notice-error"
        role="alert"
      >
        {{ t('openPlatform.webhooks.invalidUrl') }}
      </p>
      <MutationNotice
        v-else
        :busy="action.isPending.value"
        :error="action.error.value ? errorCode(action.error.value) : ''"
        :uncertain="uncertain"
        @retry="retry"
      />

      <form class="op-form-stack" @submit.prevent="submitCreate">
        <fieldset class="op-form-stack" :disabled="busyOrUncertain">
          <label class="field">
            <span>{{ t('openPlatform.webhooks.url') }}</span>
            <input
              v-model="form.url"
              class="input"
              type="url" dir="ltr"
              required
              maxlength="512"
              placeholder="https://hooks.example.org/stuhelper"
            />
          </label>
          <label class="field">
            <span>{{ t('openPlatform.webhooks.purpose') }}</span>
            <input v-model="form.description" class="input" type="text" maxlength="200" />
          </label>
          <fieldset class="field">
            <legend>{{ t('openPlatform.webhooks.events') }}</legend>
            <div class="op-check-list">
              <label v-for="ev in webhookEvents" :key="ev" class="op-check-row">
                <input
                  type="checkbox"
                  :checked="form.events.includes(ev)"
                  @change="toggleEvent(ev)"
                />
                <span>{{ t('openPlatform.webhookEvents.' + ev) }}</span>
              </label>
            </div>
          </fieldset>
        </fieldset>
        <button
          class="btn btn-primary"
          type="submit"
          :disabled="busyOrUncertain || !form.events.length"
        >
          {{ t('openPlatform.webhooks.add') }}
        </button>
      </form>

      <ErrorNotice
        v-if="webhooksQuery.error.value"
        :code="errorCode(webhooksQuery.error.value)"
        @retry="webhooksQuery.refetch()"
      />

      <div v-if="webhooksQuery.data.value?.length" class="op-stack">
        <article v-for="wh in webhooksQuery.data.value" :key="wh.id" class="card op-card">
          <div class="op-card-head">
            <code dir="ltr">{{ wh.url }}</code>
            <StatusTag :tone="wh.enabled ? 'success' : 'neutral'">
              {{
                wh.enabled ? t('openPlatform.webhooks.enabled') : t('openPlatform.webhooks.disabled')
              }}
            </StatusTag>
          </div>
          <p v-if="wh.description" class="m-0 muted">{{ wh.description }}</p>
          <div class="op-meta">
            <span v-for="ev in wh.events" :key="ev" class="tag">
              {{ t('openPlatform.webhookEvents.' + ev) }}
            </span>
          </div>
          <div class="op-actions">
            <button
              class="btn btn-sm"
              type="button"
              :disabled="busyOrUncertain"
              @click="
                run({
                  kind: 'toggle',
                  appId: app.id,
                  webhookId: wh.id,
                  body: { expected_revision: wh.revision, enabled: !wh.enabled },
                })
              "
            >
              {{
                wh.enabled ? t('openPlatform.webhooks.disable') : t('openPlatform.webhooks.enable')
              }}
            </button>
            <button
              class="btn btn-sm"
              type="button"
              :disabled="busyOrUncertain"
              @click="run({ kind: 'rotate', appId: app.id, webhookId: wh.id })"
            >
              <RefreshCw aria-hidden="true" :size="14" />
              {{ t('openPlatform.developers.rotateSecret') }}
            </button>
            <button
              v-if="wh.enabled && app.state === 'active'"
              class="btn btn-sm"
              type="button"
              :disabled="busyOrUncertain"
              @click="run({ kind: 'test', appId: app.id, webhookId: wh.id })"
            >
              <Send aria-hidden="true" :size="14" />
              {{ t('openPlatform.webhooks.sendTest') }}
            </button>
            <button
              class="btn btn-sm"
              type="button"
              :disabled="busyOrUncertain"
              @click="selectedWebhookId = wh.id"
            >
              {{ t('openPlatform.webhooks.deliveries') }}
            </button>
            <button
              class="btn btn-sm btn-danger"
              type="button"
              :disabled="busyOrUncertain"
              @click="run({ kind: 'delete', appId: app.id, webhookId: wh.id })"
            >
              <Trash2 aria-hidden="true" :size="14" />
              {{ t('openPlatform.webhooks.delete') }}
            </button>
          </div>
        </article>
      </div>
      <EmptyState v-else-if="!webhooksQuery.isPending.value && !webhooksQuery.error.value" :text="t('openPlatform.webhooks.empty')" />

      <section v-if="selectedWebhookId" class="op-stack">
        <div class="op-card-head">
          <h3 class="m-0">{{ t('openPlatform.webhooks.deliveries') }}</h3>
          <button
            class="btn btn-sm"
            type="button"
            :disabled="deliveriesQuery.isFetching.value"
            @click="deliveriesQuery.refetch()"
          >
            <RefreshCw aria-hidden="true" :size="14" />
            {{ t('common.refresh') }}
          </button>
        </div>
        <PagedState
          :status="deliveriesStatus"
          :error="deliveriesQuery.error.value ? errorCode(deliveriesQuery.error.value) : ''"
          :count="deliveries.length"
          :next="deliveriesNext"
          :appending="deliveriesQuery.isFetchingNextPage.value"
          :append-error="deliveriesQuery.isFetchNextPageError.value"
          :empty-text="t('openPlatform.webhooks.emptyDeliveries')"
          @retry="deliveriesQuery.refetch()"
          @more="deliveriesQuery.fetchNextPage()"
        >
          <div class="op-stack">
            <div v-for="d in deliveries" :key="d.id" class="card op-card">
              <div class="op-card-head">
                <span>{{ t('openPlatform.webhookEvents.' + d.event_type) }}</span>
                <StatusTag :tone="deliveryTone(d.status)">
                  {{ t('openPlatform.deliveryStates.' + d.status) }}
                </StatusTag>
              </div>
              <div class="op-meta muted">
                <span>{{ t('openPlatform.webhooks.attempts', { count: d.attempt_count }) }}</span>
                <span v-if="d.http_status">HTTP {{ d.http_status }}</span>
                <span v-if="d.error_code">
                  {{ te('openPlatform.deliveryErrors.' + d.error_code)
                    ? t('openPlatform.deliveryErrors.' + d.error_code)
                    : t('common.unknown') }}
                </span>
                <span>{{ format.dateTime(d.created_at) }}</span>
              </div>
            </div>
          </div>
        </PagedState>
      </section>
    </div>
  </SheetDialog>
</template>
