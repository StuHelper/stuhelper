<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, RefreshCw, Trash2, Webhook } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useRuntime } from '@stuhelper/vue-core'
import MeLayout from '../account/MeLayout.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import { useToast } from '../../shared/ui/toast'
import OneTimeSecretBox from './OneTimeSecretBox.vue'
import AppFormSheet from './AppFormSheet.vue'
import AppNoticesSheet from './AppNoticesSheet.vue'
import AppWebhooksSheet from './AppWebhooksSheet.vue'
import {
  useAppAction,
  useMyDeveloperApps,
  type AppActionInput,
  type AppActionResult,
  type OAuthApp,
} from './api'
import './openplatform.css'

const { t } = useI18n()
const toast = useToast()
const { sessionEpoch, denialEpoch } = useRuntime()

const appsQuery = useMyDeveloperApps()
const apps = computed(() => appsQuery.data.value?.pages.flatMap((p) => p.items) ?? [])
const appsNext = computed(() => {
  const pages = appsQuery.data.value?.pages
  return pages?.[pages.length - 1]?.next_cursor ?? ''
})
const appsStatus = computed(() => {
  if (appsQuery.error.value) return 'error' as const
  if (appsQuery.isPending.value) return 'loading' as const
  return 'ready' as const
})

const appAction = useAppAction()
const actionUncertain = computed(
  () => Boolean(appAction.error.value) && isUncertainMutation(appAction.error.value),
)
const actionLocked = computed(() => appAction.isPending.value || actionUncertain.value)

const formOpen = ref(false)
const editTarget = ref<OAuthApp | null>(null)
const noticesTarget = ref<OAuthApp | null>(null)
const hooksTarget = ref<OAuthApp | null>(null)
const revealedSecret = ref<{ label: string; value: string } | null>(null)
const replayNotice = ref(false)

watch([sessionEpoch, denialEpoch], () => {
  formOpen.value = false
  editTarget.value = null
  hooksTarget.value = null
  noticesTarget.value = null
  revealedSecret.value = null
  replayNotice.value = false
})

function stateTone(state: OAuthApp['state']) {
  if (state === 'active') return 'success' as const
  if (state === 'pending') return 'warning' as const
  if (state === 'suspended' || state === 'revoked') return 'danger' as const
  return 'neutral' as const
}

function showAppSecret(app: OAuthApp) {
  if (app.client_secret) {
    replayNotice.value = false
    revealedSecret.value = { label: `${app.name} (${app.client_id})`, value: app.client_secret }
  } else if (app.client_type === 'confidential') {
    revealedSecret.value = null
    replayNotice.value = true
    toast(t('openPlatform.developers.secretReplayHint'))
  }
}

function onFormSaved(app: OAuthApp, isEdit: boolean) {
  formOpen.value = false
  editTarget.value = null
  toast(t(isEdit ? 'openPlatform.developers.saved' : 'openPlatform.developers.created'))
  if (!isEdit) showAppSecret(app)
}

function onActionSuccess(res: AppActionResult) {
  if (res.kind === 'rotate') {
    toast(t('openPlatform.developers.secretRotated'))
    showAppSecret(res.app)
    return
  }
  revealedSecret.value = null
  replayNotice.value = false
  if (hooksTarget.value?.id === res.id) hooksTarget.value = null
  toast(t('openPlatform.developers.revoked'))
}

function runAppAction(input: AppActionInput) {
  if (actionLocked.value) return
  appAction.mutate(input, { onSuccess: onActionSuccess })
}

function retryAppAction() {
  const vars = appAction.variables.value
  if (vars && !appAction.isPending.value) appAction.mutate(vars, { onSuccess: onActionSuccess })
}
</script>

<template>
  <MeLayout :title="t('openPlatform.developers.title')">
    <div class="op-stack">
      <div class="op-card-head">
        <p class="m-0 muted">{{ t('openPlatform.developers.subtitle') }}</p>
        <button
          class="btn btn-primary"
          type="button"
          @click="
            () => {
              editTarget = null
              formOpen = true
            }
          "
        >
          <Plus aria-hidden="true" :size="16" />
          {{ t('openPlatform.developers.createApp') }}
        </button>
      </div>

      <OneTimeSecretBox
        :title="t('openPlatform.developers.oneTimeSecretTitle')"
        :secret="revealedSecret"
        :replay-notice="replayNotice"
        :replay-hint="t('openPlatform.developers.secretReplayHint')"
        test-id="one-time-secret"
        @dismiss-secret="revealedSecret = null"
        @dismiss-replay="replayNotice = false"
      />

      <MutationNotice
        :busy="appAction.isPending.value"
        :error="appAction.error.value ? errorCode(appAction.error.value) : ''"
        :uncertain="actionUncertain"
        @retry="retryAppAction"
      />

      <PagedState
        :status="appsStatus"
        :error="appsQuery.error.value ? errorCode(appsQuery.error.value) : ''"
        :count="apps.length"
        :next="appsNext"
        :appending="appsQuery.isFetchingNextPage.value"
        :append-error="appsQuery.isFetchNextPageError.value"
        :empty-text="t('openPlatform.developers.empty')"
        @retry="appsQuery.refetch()"
        @more="appsQuery.fetchNextPage()"
      >
        <div class="op-stack">
          <article v-for="item in apps" :key="item.id" class="card op-card">
            <div class="op-card-head">
              <div>
                <h2 class="op-card-title">{{ item.name }}</h2>
                <div class="op-meta">
                  <code dir="ltr">{{ item.client_id }}</code>
                  <StatusTag :tone="stateTone(item.state)">
                    {{ t('openPlatform.states.' + item.state) }}
                  </StatusTag>
                  <StatusTag>{{ t('openPlatform.clientTypes.' + item.client_type) }}</StatusTag>
                </div>
              </div>
              <div class="op-actions">
                <button
                  v-if="item.client_type === 'public'"
                  class="btn btn-sm"
                  type="button"
                  @click="noticesTarget = item"
                >
                  {{ t('openPlatform.notices.title') }}
                </button>
                <button
                  v-if="item.state !== 'revoked'"
                  class="btn btn-sm"
                  type="button"
                  @click="
                    () => {
                      editTarget = item
                      formOpen = true
                    }
                  "
                >
                  {{ t('openPlatform.developers.editApp') }}
                </button>
                <button
                  v-if="item.state !== 'revoked' && item.client_type === 'confidential'"
                  class="btn btn-sm"
                  type="button"
                  :disabled="actionLocked"
                  @click="runAppAction({ kind: 'rotate', id: item.id })"
                >
                  <RefreshCw aria-hidden="true" :size="14" />
                  {{ t('openPlatform.developers.rotateSecret') }}
                </button>
                <button
                  v-if="item.state !== 'revoked'"
                  class="btn btn-sm"
                  type="button"
                  @click="hooksTarget = item"
                >
                  <Webhook aria-hidden="true" :size="14" />
                  {{ t('openPlatform.webhooks.title') }}
                </button>
                <button
                  v-if="item.state !== 'revoked'"
                  class="btn btn-sm btn-danger"
                  type="button"
                  :disabled="actionLocked"
                  @click="runAppAction({ kind: 'revoke', id: item.id })"
                >
                  <Trash2 aria-hidden="true" :size="14" />
                  {{ t('openPlatform.developers.revokeApp') }}
                </button>
              </div>
            </div>

            <p v-if="item.client_type === 'confidential'" class="m-0 muted">
              {{ t('openPlatform.notices.serverHint') }}
              <code dir="ltr">GET /api/v1/open/notices</code>
            </p>
            <p v-if="item.description" class="m-0">{{ item.description }}</p>
            <p v-if="item.decision_reason" class="m-0 muted">
              {{ t('openPlatform.developers.decisionReason', { reason: item.decision_reason }) }}
            </p>
            <div class="op-meta">
              <span v-for="sc in item.allowed_scopes" :key="sc" class="tag">
                {{ t('openPlatform.scopes.' + sc) }}
              </span>
            </div>
            <div v-if="item.secret_prefix" class="muted">
              {{ t('openPlatform.developers.secretPrefix') }}:
              <code dir="ltr">{{ item.secret_prefix }}...</code>
            </div>
          </article>
        </div>
      </PagedState>
    </div>

    <AppFormSheet
      :open="formOpen"
      :edit-target="editTarget"
      @close="
        () => {
          formOpen = false
          editTarget = null
        }
      "
      @saved="onFormSaved"
    />

    <AppNoticesSheet
      v-if="noticesTarget"
      :key="noticesTarget.id"
      :app="noticesTarget"
      @close="noticesTarget = null"
    />
    <AppWebhooksSheet
      v-if="hooksTarget"
      :key="hooksTarget.id"
      :app="hooksTarget"
      @close="hooksTarget = null"
    />
  </MeLayout>
</template>
