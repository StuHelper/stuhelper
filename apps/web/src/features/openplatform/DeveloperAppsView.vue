<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Plus, RefreshCw, Send, Trash2, Webhook } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useFormat, useRuntime } from '@stuhelper/vue-core'
import MeLayout from '../account/MeLayout.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import { useToast } from '../../shared/ui/toast'
import {
  oauthGrantTypes,
  oauthScopes,
  useAppWebhookDeliveries,
  useAppWebhooks,
  useCreateAppWebhook,
  useCreateDeveloperApp,
  useDeleteAppWebhook,
  useMyDeveloperApps,
  useRevokeDeveloperApp,
  useRotateAppWebhookSecret,
  useRotateDeveloperAppSecret,
  useTestAppWebhook,
  useUpdateAppWebhook,
  useUpdateDeveloperApp,
  webhookEvents,
  type CreateOAuthAppBody,
  type OAuthApp,
  type OAuthWebhook,
} from './api'
import './openplatform.css'

const { t } = useI18n()
const toast = useToast()
const format = useFormat()
const { sessionEpoch } = useRuntime()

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

const createApp = useCreateDeveloperApp()
const updateApp = useUpdateDeveloperApp()
const rotateSecret = useRotateDeveloperAppSecret()
const revokeApp = useRevokeDeveloperApp()

const createOpen = ref(false)
const editTarget = ref<OAuthApp | null>(null)
const revealedSecret = ref<{ label: string; value: string } | null>(null)

const appForm = ref({
  name: '',
  description: '',
  homepage_url: '',
  client_type: 'confidential' as OAuthApp['client_type'],
  redirect_uris_text: '',
  allowed_scopes: ['profile:read', 'catalog:read'] as string[],
  grant_types: ['authorization_code', 'refresh_token'] as string[],
})

const selectedAppForHooks = ref<OAuthApp | null>(null)
const webhooksQuery = useAppWebhooks(() => selectedAppForHooks.value?.id ?? '')
const createWebhook = useCreateAppWebhook()
const updateWebhook = useUpdateAppWebhook()
const rotateWebhookSecret = useRotateAppWebhookSecret()
const deleteWebhook = useDeleteAppWebhook()
const testWebhook = useTestAppWebhook()

const webhookForm = ref({
  url: '',
  description: '',
  events: ['webhook.test', 'oauth.grant.revoked'] as string[],
})
const selectedWebhookForDeliveries = ref<OAuthWebhook | null>(null)
const deliveriesQuery = useAppWebhookDeliveries(
  () => selectedAppForHooks.value?.id ?? '',
  () => selectedWebhookForDeliveries.value?.id ?? '',
)
const deliveries = computed(() => deliveriesQuery.data.value?.pages.flatMap((p) => p.items) ?? [])

watch(
  sessionEpoch,
  () => {
    createOpen.value = false
    editTarget.value = null
    selectedAppForHooks.value = null
    selectedWebhookForDeliveries.value = null
    revealedSecret.value = null
    createApp.reset()
    updateApp.reset()
    rotateSecret.reset()
    revokeApp.reset()
    createWebhook.reset()
    updateWebhook.reset()
    rotateWebhookSecret.reset()
    deleteWebhook.reset()
    testWebhook.reset()
  },
  { flush: 'sync' },
)

watch(
  () => selectedAppForHooks.value?.id,
  () => {
    selectedWebhookForDeliveries.value = null
    createWebhook.reset()
    updateWebhook.reset()
    rotateWebhookSecret.reset()
    deleteWebhook.reset()
    testWebhook.reset()
  },
  { flush: 'sync' },
)

function stateTone(state: OAuthApp['state']) {
  if (state === 'active') return 'success' as const
  if (state === 'pending') return 'warning' as const
  if (state === 'suspended' || state === 'revoked') return 'danger' as const
  return 'neutral' as const
}

function deliveryTone(status: string) {
  if (status === 'delivered') return 'success' as const
  if (status === 'failed') return 'danger' as const
  return 'warning' as const
}

watch(
  () => appForm.value.client_type,
  (next) => {
    if (next === 'public') {
      appForm.value.grant_types = appForm.value.grant_types.filter((g) => g !== 'client_credentials')
    }
  },
)

function openCreate() {
  editTarget.value = null
  createApp.reset()
  updateApp.reset()
  appForm.value = {
    name: '',
    description: '',
    homepage_url: '',
    client_type: 'confidential',
    redirect_uris_text: '',
    allowed_scopes: ['profile:read', 'catalog:read'],
    grant_types: ['authorization_code', 'refresh_token'],
  }
  createOpen.value = true
}

function openEdit(item: OAuthApp) {
  editTarget.value = item
  createApp.reset()
  updateApp.reset()
  appForm.value = {
    name: item.name,
    description: item.description,
    homepage_url: item.homepage_url,
    client_type: item.client_type,
    redirect_uris_text: item.redirect_uris.join('\n'),
    allowed_scopes: [...item.allowed_scopes],
    grant_types: [...item.grant_types],
  }
  createOpen.value = true
}

function toggleList(list: string[], value: string) {
  const idx = list.indexOf(value)
  if (idx >= 0) list.splice(idx, 1)
  else list.push(value)
}

function parseRedirectURIs(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
}

function submitAppForm() {
  const redirects = parseRedirectURIs(appForm.value.redirect_uris_text)
  if (editTarget.value) {
    if (updateApp.isPending.value) return
    const target = editTarget.value
    updateApp.mutate(
      {
        id: target.id,
        body: {
          expected_revision: target.revision,
          name: appForm.value.name.trim(),
          description: appForm.value.description.trim(),
          homepage_url: appForm.value.homepage_url.trim(),
          redirect_uris: redirects,
          allowed_scopes: [...appForm.value.allowed_scopes],
          grant_types: [...appForm.value.grant_types],
        },
      },
      {
        onSuccess: () => {
          createOpen.value = false
          editTarget.value = null
          toast(t('openPlatform.developers.saved'))
        },
      },
    )
    return
  }
  if (createApp.isPending.value) return
  const payload: CreateOAuthAppBody = {
    name: appForm.value.name.trim(),
    description: appForm.value.description.trim() || undefined,
    homepage_url: appForm.value.homepage_url.trim() || undefined,
    client_type: appForm.value.client_type,
    redirect_uris: redirects,
    allowed_scopes: [...appForm.value.allowed_scopes],
    grant_types: [...appForm.value.grant_types],
  }
  createApp.mutate(payload, {
    onSuccess: (created) => {
      createOpen.value = false
      toast(t('openPlatform.developers.created'))
      if (created.client_secret) {
        revealedSecret.value = {
          label: `${created.name} (${created.client_id})`,
          value: created.client_secret,
        }
      }
    },
  })
}

function onRotateSecret(item: OAuthApp) {
  if (rotateSecret.isPending.value) return
  rotateSecret.mutate(item.id, {
    onSuccess: (updated) => {
      toast(t('openPlatform.developers.secretRotated'))
      if (updated.client_secret) {
        revealedSecret.value = {
          label: `${updated.name} (${updated.client_id})`,
          value: updated.client_secret,
        }
      }
    },
  })
}

function onRevokeApp(item: OAuthApp) {
  if (revokeApp.isPending.value) return
  revokeApp.mutate(item.id, {
    onSuccess: () => {
      if (selectedAppForHooks.value?.id === item.id) selectedAppForHooks.value = null
      toast(t('openPlatform.developers.revoked'))
    },
  })
}

function submitWebhook() {
  const target = selectedAppForHooks.value
  if (!target || createWebhook.isPending.value) return
  createWebhook.mutate(
    {
      appId: target.id,
      body: {
        url: webhookForm.value.url.trim(),
        description: webhookForm.value.description.trim() || undefined,
        events: [...webhookForm.value.events],
      },
    },
    {
      onSuccess: (created) => {
        webhookForm.value = {
          url: '',
          description: '',
          events: ['webhook.test', 'oauth.grant.revoked'],
        }
        toast(t('openPlatform.webhooks.created'))
        if (created.signing_secret) {
          revealedSecret.value = {
            label: created.url,
            value: created.signing_secret,
          }
        }
      },
    },
  )
}

function onToggleWebhook(wh: OAuthWebhook) {
  const target = selectedAppForHooks.value
  if (!target || updateWebhook.isPending.value) return
  updateWebhook.mutate(
    {
      appId: target.id,
      webhookId: wh.id,
      body: {
        expected_revision: wh.revision,
        enabled: !wh.enabled,
      },
    },
    {
      onSuccess: () => toast(t('openPlatform.webhooks.saved')),
    },
  )
}

function onRotateWebhookSecret(wh: OAuthWebhook) {
  const target = selectedAppForHooks.value
  if (!target || rotateWebhookSecret.isPending.value) return
  rotateWebhookSecret.mutate(
    { appId: target.id, webhookId: wh.id },
    {
      onSuccess: (updated) => {
        toast(t('openPlatform.webhooks.secretRotated'))
        if (updated.signing_secret) {
          revealedSecret.value = {
            label: updated.url,
            value: updated.signing_secret,
          }
        }
      },
    },
  )
}

function onTestWebhook(wh: OAuthWebhook) {
  const target = selectedAppForHooks.value
  if (!target || testWebhook.isPending.value) return
  testWebhook.mutate(
    { appId: target.id, webhookId: wh.id },
    {
      onSuccess: () => {
        selectedWebhookForDeliveries.value = wh
        toast(t('openPlatform.webhooks.testQueued'))
      },
    },
  )
}

function onDeleteWebhook(wh: OAuthWebhook) {
  const target = selectedAppForHooks.value
  if (!target || deleteWebhook.isPending.value) return
  deleteWebhook.mutate(
    { appId: target.id, webhookId: wh.id },
    {
      onSuccess: () => {
        if (selectedWebhookForDeliveries.value?.id === wh.id) {
          selectedWebhookForDeliveries.value = null
        }
        toast(t('openPlatform.webhooks.deleted'))
      },
    },
  )
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast(t('openPlatform.common.copied'))
  } catch {
    toast(t('openPlatform.common.copyFailed'))
  }
}

const formMutation = computed(() => (editTarget.value ? updateApp : createApp))
const formUncertain = computed(
  () => Boolean(formMutation.value.error.value) && isUncertainMutation(formMutation.value.error.value),
)
</script>

<template>
  <MeLayout :title="t('openPlatform.developers.title')">
    <div class="op-stack">
      <div class="op-card-head">
        <p class="m-0 muted">{{ t('openPlatform.developers.subtitle') }}</p>
        <button class="btn btn-primary" type="button" @click="openCreate">
          <Plus aria-hidden="true" :size="16" />
          {{ t('openPlatform.developers.createApp') }}
        </button>
      </div>

      <section v-if="revealedSecret" class="op-secret-box" aria-live="polite">
        <div class="op-card-head">
          <strong>{{ t('openPlatform.developers.oneTimeSecretTitle') }}</strong>
          <button class="btn btn-sm" type="button" @click="revealedSecret = null">
            {{ t('common.close') }}
          </button>
        </div>
        <p class="m-0 muted">{{ revealedSecret.label }}</p>
        <code class="op-secret-code" data-testid="one-time-secret" dir="ltr">{{ revealedSecret.value }}</code>
        <p class="m-0 muted">{{ t('openPlatform.developers.oneTimeSecretHint') }}</p>
        <div class="op-actions">
          <button class="btn btn-sm" type="button" @click="copyText(revealedSecret.value)">
            <Copy aria-hidden="true" :size="14" />
            {{ t('openPlatform.common.copy') }}
          </button>
        </div>
      </section>

      <ErrorNotice v-if="rotateSecret.error.value" :code="errorCode(rotateSecret.error.value)" />
      <ErrorNotice v-if="revokeApp.error.value" :code="errorCode(revokeApp.error.value)" />

      <PagedState
        :status="appsStatus"
        :error="appsQuery.error.value ? errorCode(appsQuery.error.value) : ''"
        :count="apps.length"
        :next="appsNext"
        :appending="appsQuery.isFetchingNextPage.value"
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
                  v-if="item.state !== 'revoked'"
                  class="btn btn-sm"
                  type="button"
                  @click="openEdit(item)"
                >
                  {{ t('openPlatform.developers.editApp') }}
                </button>
                <button
                  v-if="item.state !== 'revoked' && item.client_type === 'confidential'"
                  class="btn btn-sm"
                  type="button"
                  :disabled="rotateSecret.isPending.value"
                  @click="onRotateSecret(item)"
                >
                  <RefreshCw aria-hidden="true" :size="14" />
                  {{ t('openPlatform.developers.rotateSecret') }}
                </button>
                <button
                  v-if="item.state !== 'revoked'"
                  class="btn btn-sm"
                  type="button"
                  @click="selectedAppForHooks = item"
                >
                  <Webhook aria-hidden="true" :size="14" />
                  {{ t('openPlatform.webhooks.title') }}
                </button>
                <button
                  v-if="item.state !== 'revoked'"
                  class="btn btn-sm btn-danger"
                  type="button"
                  :disabled="revokeApp.isPending.value"
                  @click="onRevokeApp(item)"
                >
                  <Trash2 aria-hidden="true" :size="14" />
                  {{ t('openPlatform.developers.revokeApp') }}
                </button>
              </div>
            </div>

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

    <SheetDialog
      v-model:open="createOpen"
      :title="
        editTarget ? t('openPlatform.developers.editApp') : t('openPlatform.developers.createApp')
      "
    >
      <form class="op-form-stack" @submit.prevent="submitAppForm">
        <MutationNotice
          :busy="formMutation.isPending.value"
          :error="formMutation.error.value ? errorCode(formMutation.error.value) : ''"
          :uncertain="formUncertain"
        />
        <label class="field">
          <span>{{ t('openPlatform.fields.name') }}</span>
          <input
            v-model="appForm.name"
            class="input"
            type="text"
            required
            minlength="2"
            maxlength="80"
            :disabled="formUncertain"
          />
        </label>
        <label class="field">
          <span>{{ t('openPlatform.fields.description') }}</span>
          <textarea
            v-model="appForm.description"
            class="input"
            rows="2"
            maxlength="500"
            :disabled="formUncertain"
          />
        </label>
        <label class="field">
          <span>{{ t('openPlatform.fields.homepageUrl') }}</span>
          <input
            v-model="appForm.homepage_url"
            class="input"
            type="url"
            maxlength="512"
            placeholder="https://example.org"
            :disabled="formUncertain"
          />
        </label>
        <label v-if="!editTarget" class="field">
          <span>{{ t('openPlatform.fields.clientType') }}</span>
          <AppSelect v-model="appForm.client_type" :disabled="formUncertain">
            <option value="confidential">{{ t('openPlatform.clientTypes.confidential') }}</option>
            <option value="public">{{ t('openPlatform.clientTypes.public') }}</option>
          </AppSelect>
        </label>
        <label class="field">
          <span>{{ t('openPlatform.fields.redirectUris') }}</span>
          <textarea
            v-model="appForm.redirect_uris_text"
            class="input"
            rows="3"
            placeholder="https://app.example.org/callback"
            :disabled="formUncertain"
          />
        </label>
        <fieldset class="field">
          <legend>{{ t('openPlatform.fields.allowedScopes') }}</legend>
          <div class="op-check-list">
            <label v-for="sc in oauthScopes" :key="sc" class="op-check-row">
              <input
                type="checkbox"
                :checked="appForm.allowed_scopes.includes(sc)"
                :disabled="formUncertain"
                @change="toggleList(appForm.allowed_scopes, sc)"
              />
              <span>{{ t('openPlatform.scopes.' + sc) }}</span>
            </label>
          </div>
        </fieldset>
        <fieldset class="field">
          <legend>{{ t('openPlatform.fields.grantTypes') }}</legend>
          <div class="op-check-list">
            <label v-for="gt in oauthGrantTypes" :key="gt" class="op-check-row">
              <input
                type="checkbox"
                :checked="appForm.grant_types.includes(gt)"
                :disabled="
                  formUncertain ||
                  (appForm.client_type === 'public' && gt === 'client_credentials')
                "
                @change="toggleList(appForm.grant_types, gt)"
              />
              <span>{{ t('openPlatform.grantTypes.' + gt) }}</span>
            </label>
          </div>
        </fieldset>
        <div class="op-actions">
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="formMutation.isPending.value || !appForm.allowed_scopes.length"
          >
            {{ editTarget ? t('common.submit') : t('openPlatform.developers.createApp') }}
          </button>
        </div>
      </form>
    </SheetDialog>

    <SheetDialog
      :open="Boolean(selectedAppForHooks)"
      :title="
        selectedAppForHooks
          ? `${t('openPlatform.webhooks.title')} · ${selectedAppForHooks.name}`
          : t('openPlatform.webhooks.title')
      "
      @update:open="
        (open: boolean) => {
          if (!open) selectedAppForHooks = null
        }
      "
    >
      <div v-if="selectedAppForHooks" class="op-stack">
        <form class="op-form-stack" @submit.prevent="submitWebhook">
          <MutationNotice
            :busy="createWebhook.isPending.value"
            :error="createWebhook.error.value ? errorCode(createWebhook.error.value) : ''"
            :uncertain="
              Boolean(createWebhook.error.value) && isUncertainMutation(createWebhook.error.value)
            "
          />
          <label class="field">
            <span>{{ t('openPlatform.webhooks.url') }}</span>
            <input
              v-model="webhookForm.url"
              class="input"
              type="url"
              required
              placeholder="https://hooks.example.org/stuhelper"
            />
          </label>
          <label class="field">
            <span>{{ t('openPlatform.fields.description') }}</span>
            <input v-model="webhookForm.description" class="input" type="text" maxlength="200" />
          </label>
          <fieldset class="field">
            <legend>{{ t('openPlatform.webhooks.events') }}</legend>
            <div class="op-check-list">
              <label v-for="ev in webhookEvents" :key="ev" class="op-check-row">
                <input
                  type="checkbox"
                  :checked="webhookForm.events.includes(ev)"
                  @change="toggleList(webhookForm.events, ev)"
                />
                <span>{{ t('openPlatform.webhookEvents.' + ev) }}</span>
              </label>
            </div>
          </fieldset>
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="createWebhook.isPending.value || !webhookForm.events.length"
          >
            {{ t('openPlatform.webhooks.add') }}
          </button>
        </form>

        <ErrorNotice v-if="webhooksQuery.error.value" :code="errorCode(webhooksQuery.error.value)" />
        <ErrorNotice v-if="testWebhook.error.value" :code="errorCode(testWebhook.error.value)" />
        <ErrorNotice v-if="updateWebhook.error.value" :code="errorCode(updateWebhook.error.value)" />
        <ErrorNotice v-if="deleteWebhook.error.value" :code="errorCode(deleteWebhook.error.value)" />

        <div v-if="webhooksQuery.data.value?.length" class="op-stack">
          <article v-for="wh in webhooksQuery.data.value" :key="wh.id" class="card op-card">
            <div class="op-card-head">
              <code dir="ltr">{{ wh.url }}</code>
              <StatusTag :tone="wh.enabled ? 'success' : 'neutral'">
                {{
                  wh.enabled
                    ? t('openPlatform.webhooks.enabled')
                    : t('openPlatform.webhooks.disabled')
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
                :disabled="updateWebhook.isPending.value"
                @click="onToggleWebhook(wh)"
              >
                {{
                  wh.enabled
                    ? t('openPlatform.webhooks.disable')
                    : t('openPlatform.webhooks.enable')
                }}
              </button>
              <button
                class="btn btn-sm"
                type="button"
                :disabled="rotateWebhookSecret.isPending.value"
                @click="onRotateWebhookSecret(wh)"
              >
                <RefreshCw aria-hidden="true" :size="14" />
                {{ t('openPlatform.developers.rotateSecret') }}
              </button>
              <button
                v-if="wh.enabled && selectedAppForHooks.state === 'active'"
                class="btn btn-sm"
                type="button"
                :disabled="testWebhook.isPending.value"
                @click="onTestWebhook(wh)"
              >
                <Send aria-hidden="true" :size="14" />
                {{ t('openPlatform.webhooks.sendTest') }}
              </button>
              <button
                class="btn btn-sm"
                type="button"
                @click="selectedWebhookForDeliveries = wh"
              >
                {{ t('openPlatform.webhooks.deliveries') }}
              </button>
              <button
                class="btn btn-sm btn-danger"
                type="button"
                :disabled="deleteWebhook.isPending.value"
                @click="onDeleteWebhook(wh)"
              >
                <Trash2 aria-hidden="true" :size="14" />
                {{ t('openPlatform.webhooks.delete') }}
              </button>
            </div>
          </article>
        </div>
        <EmptyState v-else-if="!webhooksQuery.isPending.value" :text="t('openPlatform.webhooks.empty')" />

        <section v-if="selectedWebhookForDeliveries" class="op-stack">
          <h3 class="m-0">{{ t('openPlatform.webhooks.deliveries') }}</h3>
          <ErrorNotice v-if="deliveriesQuery.error.value" :code="errorCode(deliveriesQuery.error.value)" />
          <div v-if="deliveries.length" class="op-stack">
            <div v-for="d in deliveries" :key="d.id" class="card op-card">
              <div class="op-card-head">
                <span>{{ d.event_type }}</span>
                <StatusTag :tone="deliveryTone(d.status)">
                  {{ t('openPlatform.deliveryStates.' + d.status) }}
                </StatusTag>
              </div>
              <div class="op-meta muted">
                <span v-if="d.http_status">HTTP {{ d.http_status }}</span>
                <span v-if="d.error_code">{{ d.error_code }}</span>
                <span>{{ format.dateTime(d.created_at) }}</span>
              </div>
            </div>
          </div>
          <EmptyState
            v-else-if="!deliveriesQuery.isPending.value"
            :text="t('openPlatform.webhooks.emptyDeliveries')"
          />
        </section>
      </div>
    </SheetDialog>
  </MeLayout>
</template>
