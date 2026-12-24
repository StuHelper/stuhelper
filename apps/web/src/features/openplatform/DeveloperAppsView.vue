<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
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
  type CreateWebhookBody,
  type OAuthApp,
  type OAuthWebhook,
  type UpdateOAuthAppBody,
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
const revealedAppSecret = ref<{ label: string; value: string } | null>(null)
const revealedWebhookSecret = ref<{ label: string; value: string } | null>(null)
const appSecretReplayNotice = ref(false)
const webhookSecretReplayNotice = ref(false)

const frozenCreatePayload = ref<CreateOAuthAppBody | null>(null)
const frozenUpdatePayload = ref<{ id: string; body: UpdateOAuthAppBody } | null>(null)
const frozenRotateApp = ref<{ id: string; label: string } | null>(null)
const frozenRevokeApp = ref<{ id: string; label: string } | null>(null)
const frozenWebhookPayload = ref<{ appId: string; body: CreateWebhookBody } | null>(null)
const frozenUpdateWebhook = ref<{
  appId: string
  webhookId: string
  label: string
  body: { expected_revision: number; enabled: boolean }
} | null>(null)
const frozenRotateWebhook = ref<{ appId: string; webhookId: string; label: string } | null>(null)
const frozenDeleteWebhook = ref<{ appId: string; webhookId: string; label: string } | null>(null)
const frozenTestWebhook = ref<{
  appId: string
  webhookId: string
  label: string
  target: OAuthWebhook
} | null>(null)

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

let deliveryPollTimer: ReturnType<typeof setInterval> | undefined
let deliveryPollCount = 0
const maxDeliveryPolls = 10

function stopDeliveryPoll() {
  if (deliveryPollTimer !== undefined) {
    clearInterval(deliveryPollTimer)
    deliveryPollTimer = undefined
  }
  deliveryPollCount = 0
}

watch(
  [() => selectedAppForHooks.value?.id, () => selectedWebhookForDeliveries.value?.id, hasInFlightDeliveries],
  ([appId, whId, pending]) => {
    stopDeliveryPoll()
    if (!appId || !whId || !pending) return
    deliveryPollTimer = setInterval(() => {
      deliveryPollCount += 1
      if (deliveryPollCount > maxDeliveryPolls) {
        stopDeliveryPoll()
        return
      }
      void deliveriesQuery.refetch()
    }, 3000)
  },
  { flush: 'post' },
)

onBeforeUnmount(stopDeliveryPoll)

watch(
  sessionEpoch,
  () => {
    stopDeliveryPoll()
    createOpen.value = false
    editTarget.value = null
    selectedAppForHooks.value = null
    selectedWebhookForDeliveries.value = null
    revealedAppSecret.value = null
    revealedWebhookSecret.value = null
    appSecretReplayNotice.value = false
    webhookSecretReplayNotice.value = false
    frozenCreatePayload.value = null
    frozenUpdatePayload.value = null
    frozenRotateApp.value = null
    frozenRevokeApp.value = null
    frozenWebhookPayload.value = null
    frozenUpdateWebhook.value = null
    frozenRotateWebhook.value = null
    frozenDeleteWebhook.value = null
    frozenTestWebhook.value = null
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
    stopDeliveryPoll()
    selectedWebhookForDeliveries.value = null
    revealedWebhookSecret.value = null
    webhookSecretReplayNotice.value = false
    frozenWebhookPayload.value = null
    frozenUpdateWebhook.value = null
    frozenRotateWebhook.value = null
    frozenDeleteWebhook.value = null
    frozenTestWebhook.value = null
    createWebhook.reset()
    updateWebhook.reset()
    rotateWebhookSecret.reset()
    deleteWebhook.reset()
    testWebhook.reset()
  },
  { flush: 'sync' },
)

watch(
  () => appForm.value.client_type,
  (next) => {
    if (next === 'public') {
      appForm.value.grant_types = appForm.value.grant_types.filter((g) => g !== 'client_credentials')
    }
  },
)

const formMutation = computed(() => (editTarget.value ? updateApp : createApp))
const formUncertain = computed(
  () => Boolean(formMutation.value.error.value) && isUncertainMutation(formMutation.value.error.value),
)
const appRotateUncertain = computed(
  () => Boolean(rotateSecret.error.value) && isUncertainMutation(rotateSecret.error.value),
)
const appRevokeUncertain = computed(
  () => Boolean(revokeApp.error.value) && isUncertainMutation(revokeApp.error.value),
)
const webhookCreateUncertain = computed(
  () => Boolean(createWebhook.error.value) && isUncertainMutation(createWebhook.error.value),
)
const webhookUpdateUncertain = computed(
  () => Boolean(updateWebhook.error.value) && isUncertainMutation(updateWebhook.error.value),
)
const webhookRotateUncertain = computed(
  () =>
    Boolean(rotateWebhookSecret.error.value) && isUncertainMutation(rotateWebhookSecret.error.value),
)
const webhookDeleteUncertain = computed(
  () => Boolean(deleteWebhook.error.value) && isUncertainMutation(deleteWebhook.error.value),
)
const webhookTestUncertain = computed(
  () => Boolean(testWebhook.error.value) && isUncertainMutation(testWebhook.error.value),
)
const appFormContext = computed(() => {
  if (editTarget.value && frozenUpdatePayload.value) {
    return `${frozenUpdatePayload.value.body.name || editTarget.value.name} · ${t('openPlatform.developers.editApp')}`
  }
  if (!editTarget.value && frozenCreatePayload.value) {
    return `${frozenCreatePayload.value.name} · ${t('openPlatform.developers.createApp')}`
  }
  return ''
})
const appRotateContext = computed(() =>
  frozenRotateApp.value
    ? `${frozenRotateApp.value.label} · ${t('openPlatform.developers.rotateSecret')}`
    : '',
)
const appRevokeContext = computed(() =>
  frozenRevokeApp.value
    ? `${frozenRevokeApp.value.label} · ${t('openPlatform.developers.revokeApp')}`
    : '',
)
const webhookCreateContext = computed(() =>
  frozenWebhookPayload.value
    ? `${frozenWebhookPayload.value.body.url} · ${t('openPlatform.webhooks.add')}`
    : '',
)
const webhookRotateContext = computed(() =>
  frozenRotateWebhook.value
    ? `${frozenRotateWebhook.value.label} · ${t('openPlatform.developers.rotateSecret')}`
    : '',
)
const webhookTestContext = computed(() =>
  frozenTestWebhook.value
    ? `${frozenTestWebhook.value.label} · ${t('openPlatform.webhooks.sendTest')}`
    : '',
)
const webhookUpdateContext = computed(() =>
  frozenUpdateWebhook.value
    ? `${frozenUpdateWebhook.value.label} · ${t(
        frozenUpdateWebhook.value.body.enabled
          ? 'openPlatform.webhooks.enable'
          : 'openPlatform.webhooks.disable',
      )}`
    : '',
)
const webhookDeleteContext = computed(() =>
  frozenDeleteWebhook.value
    ? `${frozenDeleteWebhook.value.label} · ${t('openPlatform.webhooks.delete')}`
    : '',
)
const hooksUncertain = computed(() =>
  [
    createWebhook.error.value,
    updateWebhook.error.value,
    rotateWebhookSecret.error.value,
    deleteWebhook.error.value,
    testWebhook.error.value,
  ].some((err) => Boolean(err) && isUncertainMutation(err)),
)
const hooksBusy = computed(
  () =>
    createWebhook.isPending.value ||
    updateWebhook.isPending.value ||
    rotateWebhookSecret.isPending.value ||
    deleteWebhook.isPending.value ||
    testWebhook.isPending.value,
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

function openCreate() {
  editTarget.value = null
  frozenCreatePayload.value = null
  frozenUpdatePayload.value = null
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
  frozenCreatePayload.value = null
  frozenUpdatePayload.value = null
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

function closeAppSheet() {
  if (formMutation.value.isPending.value) return
  if (formUncertain.value && !window.confirm(t('common.leaveUncertain'))) return
  createOpen.value = false
  editTarget.value = null
  frozenCreatePayload.value = null
  frozenUpdatePayload.value = null
  createApp.reset()
  updateApp.reset()
}

function openHooks(item: OAuthApp) {
  if (hooksBusy.value) return
  if (
    selectedAppForHooks.value &&
    selectedAppForHooks.value.id !== item.id &&
    hooksUncertain.value &&
    !window.confirm(t('common.leaveUncertain'))
  ) {
    return
  }
  selectedAppForHooks.value = item
}

function closeHooksSheet() {
  if (hooksBusy.value) return
  if (hooksUncertain.value && !window.confirm(t('common.leaveUncertain'))) return
  selectedAppForHooks.value = null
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

function runCreateApp(payload: CreateOAuthAppBody) {
  createApp.mutate(payload, {
    onSuccess: (created) => {
      createOpen.value = false
      frozenCreatePayload.value = null
      toast(t('openPlatform.developers.created'))
      if (created.client_secret) {
        appSecretReplayNotice.value = false
        revealedAppSecret.value = {
          label: `${created.name} (${created.client_id})`,
          value: created.client_secret,
        }
      } else if (created.client_type === 'confidential') {
        revealedAppSecret.value = null
        appSecretReplayNotice.value = true
        toast(t('openPlatform.developers.secretReplayHint'))
      }
    },
  })
}

function runUpdateApp(payload: { id: string; body: UpdateOAuthAppBody }) {
  updateApp.mutate(payload, {
    onSuccess: () => {
      createOpen.value = false
      editTarget.value = null
      frozenUpdatePayload.value = null
      toast(t('openPlatform.developers.saved'))
    },
  })
}

function submitAppForm() {
  if (formMutation.value.isPending.value || formUncertain.value) return
  if (!appForm.value.allowed_scopes.length || !appForm.value.grant_types.length) return
  const redirects = parseRedirectURIs(appForm.value.redirect_uris_text)
  if (editTarget.value) {
    const payload = {
      id: editTarget.value.id,
      body: {
        expected_revision: editTarget.value.revision,
        name: appForm.value.name.trim(),
        description: appForm.value.description.trim(),
        homepage_url: appForm.value.homepage_url.trim(),
        redirect_uris: redirects,
        allowed_scopes: [...appForm.value.allowed_scopes],
        grant_types: [...appForm.value.grant_types],
      },
    }
    frozenUpdatePayload.value = payload
    runUpdateApp(payload)
    return
  }
  const payload: CreateOAuthAppBody = {
    name: appForm.value.name.trim(),
    description: appForm.value.description.trim() || undefined,
    homepage_url: appForm.value.homepage_url.trim() || undefined,
    client_type: appForm.value.client_type,
    redirect_uris: redirects,
    allowed_scopes: [...appForm.value.allowed_scopes],
    grant_types: [...appForm.value.grant_types],
  }
  frozenCreatePayload.value = payload
  runCreateApp(payload)
}

function retryAppForm() {
  if (formMutation.value.isPending.value) return
  if (editTarget.value && frozenUpdatePayload.value) {
    runUpdateApp(frozenUpdatePayload.value)
  } else if (!editTarget.value && frozenCreatePayload.value) {
    runCreateApp(frozenCreatePayload.value)
  }
}

function runRotateAppSecret(appId: string) {
  rotateSecret.mutate(appId, {
    onSuccess: (updated) => {
      frozenRotateApp.value = null
      toast(t('openPlatform.developers.secretRotated'))
      if (updated.client_secret) {
        appSecretReplayNotice.value = false
        revealedAppSecret.value = {
          label: `${updated.name} (${updated.client_id})`,
          value: updated.client_secret,
        }
      } else {
        revealedAppSecret.value = null
        appSecretReplayNotice.value = true
        toast(t('openPlatform.developers.secretReplayHint'))
      }
    },
  })
}

function onRotateSecret(item: OAuthApp) {
  if (rotateSecret.isPending.value || appRotateUncertain.value) return
  frozenRotateApp.value = { id: item.id, label: item.name }
  runRotateAppSecret(item.id)
}

function retryRotateAppSecret() {
  if (rotateSecret.isPending.value || !appRotateUncertain.value || !frozenRotateApp.value) return
  runRotateAppSecret(frozenRotateApp.value.id)
}

function runRevokeApp(appId: string) {
  revokeApp.mutate(appId, {
    onSuccess: () => {
      frozenRevokeApp.value = null
      if (frozenRotateApp.value?.id === appId) {
        frozenRotateApp.value = null
        rotateSecret.reset()
      }
      if (selectedAppForHooks.value?.id === appId) selectedAppForHooks.value = null
      toast(t('openPlatform.developers.revoked'))
    },
  })
}

function onRevokeApp(item: OAuthApp) {
  if (revokeApp.isPending.value || appRevokeUncertain.value) return
  frozenRevokeApp.value = { id: item.id, label: item.name }
  runRevokeApp(item.id)
}

function retryRevokeApp() {
  if (revokeApp.isPending.value || !appRevokeUncertain.value || !frozenRevokeApp.value) return
  runRevokeApp(frozenRevokeApp.value.id)
}

function runCreateWebhook(payload: { appId: string; body: CreateWebhookBody }) {
  createWebhook.mutate(payload, {
    onSuccess: (created) => {
      frozenWebhookPayload.value = null
      webhookForm.value = {
        url: '',
        description: '',
        events: ['webhook.test', 'oauth.grant.revoked'],
      }
      toast(t('openPlatform.webhooks.created'))
      if (created.signing_secret) {
        webhookSecretReplayNotice.value = false
        revealedWebhookSecret.value = {
          label: created.url,
          value: created.signing_secret,
        }
      } else {
        revealedWebhookSecret.value = null
        webhookSecretReplayNotice.value = true
        toast(t('openPlatform.webhooks.secretReplayHint'))
      }
    },
  })
}

function submitWebhook() {
  const target = selectedAppForHooks.value
  if (!target || createWebhook.isPending.value || webhookCreateUncertain.value) return
  if (!webhookForm.value.events.length) return
  const payload = {
    appId: target.id,
    body: {
      url: webhookForm.value.url.trim(),
      description: webhookForm.value.description.trim() || undefined,
      events: [...webhookForm.value.events],
    },
  }
  frozenWebhookPayload.value = payload
  runCreateWebhook(payload)
}

function retryCreateWebhook() {
  if (createWebhook.isPending.value || !frozenWebhookPayload.value) return
  runCreateWebhook(frozenWebhookPayload.value)
}

function runUpdateWebhook(payload: {
  appId: string
  webhookId: string
  body: { expected_revision: number; enabled: boolean }
}) {
  updateWebhook.mutate(payload, {
    onSuccess: () => {
      frozenUpdateWebhook.value = null
      toast(t('openPlatform.webhooks.saved'))
    },
  })
}

function onToggleWebhook(wh: OAuthWebhook) {
  const target = selectedAppForHooks.value
  if (!target || updateWebhook.isPending.value || webhookUpdateUncertain.value) return
  const payload = {
    appId: target.id,
    webhookId: wh.id,
    label: wh.url,
    body: {
      expected_revision: wh.revision,
      enabled: !wh.enabled,
    },
  }
  frozenUpdateWebhook.value = payload
  runUpdateWebhook({ appId: payload.appId, webhookId: payload.webhookId, body: payload.body })
}

function retryUpdateWebhook() {
  if (updateWebhook.isPending.value || !webhookUpdateUncertain.value || !frozenUpdateWebhook.value) {
    return
  }
  runUpdateWebhook({
    appId: frozenUpdateWebhook.value.appId,
    webhookId: frozenUpdateWebhook.value.webhookId,
    body: frozenUpdateWebhook.value.body,
  })
}

function runRotateWebhookSecret(payload: { appId: string; webhookId: string }) {
  rotateWebhookSecret.mutate(payload, {
    onSuccess: (updated) => {
      frozenRotateWebhook.value = null
      toast(t('openPlatform.webhooks.secretRotated'))
      if (updated.signing_secret) {
        webhookSecretReplayNotice.value = false
        revealedWebhookSecret.value = {
          label: updated.url,
          value: updated.signing_secret,
        }
      } else {
        revealedWebhookSecret.value = null
        webhookSecretReplayNotice.value = true
        toast(t('openPlatform.webhooks.secretReplayHint'))
      }
    },
  })
}

function onRotateWebhookSecret(wh: OAuthWebhook) {
  const target = selectedAppForHooks.value
  if (!target || rotateWebhookSecret.isPending.value || webhookRotateUncertain.value) return
  const payload = { appId: target.id, webhookId: wh.id, label: wh.url }
  frozenRotateWebhook.value = payload
  runRotateWebhookSecret({ appId: payload.appId, webhookId: payload.webhookId })
}

function retryRotateWebhookSecret() {
  if (
    rotateWebhookSecret.isPending.value ||
    !webhookRotateUncertain.value ||
    !frozenRotateWebhook.value
  ) {
    return
  }
  runRotateWebhookSecret({
    appId: frozenRotateWebhook.value.appId,
    webhookId: frozenRotateWebhook.value.webhookId,
  })
}

function runTestWebhook(payload: { appId: string; webhookId: string; target: OAuthWebhook }) {
  testWebhook.mutate(
    { appId: payload.appId, webhookId: payload.webhookId },
    {
      onSuccess: () => {
        frozenTestWebhook.value = null
        selectedWebhookForDeliveries.value = payload.target
        toast(t('openPlatform.webhooks.testQueued'))
      },
    },
  )
}

function onTestWebhook(wh: OAuthWebhook) {
  const target = selectedAppForHooks.value
  if (!target || testWebhook.isPending.value || webhookTestUncertain.value) return
  const payload = { appId: target.id, webhookId: wh.id, label: wh.url, target: wh }
  frozenTestWebhook.value = payload
  runTestWebhook({ appId: payload.appId, webhookId: payload.webhookId, target: payload.target })
}

function retryTestWebhook() {
  if (testWebhook.isPending.value || !webhookTestUncertain.value || !frozenTestWebhook.value) return
  runTestWebhook({
    appId: frozenTestWebhook.value.appId,
    webhookId: frozenTestWebhook.value.webhookId,
    target: frozenTestWebhook.value.target,
  })
}

function runDeleteWebhook(payload: { appId: string; webhookId: string }) {
  deleteWebhook.mutate(payload, {
    onSuccess: () => {
      frozenDeleteWebhook.value = null
      if (frozenUpdateWebhook.value?.webhookId === payload.webhookId) {
        frozenUpdateWebhook.value = null
        updateWebhook.reset()
      }
      if (frozenRotateWebhook.value?.webhookId === payload.webhookId) {
        frozenRotateWebhook.value = null
        rotateWebhookSecret.reset()
      }
      if (frozenTestWebhook.value?.webhookId === payload.webhookId) {
        frozenTestWebhook.value = null
        testWebhook.reset()
      }
      if (selectedWebhookForDeliveries.value?.id === payload.webhookId) {
        selectedWebhookForDeliveries.value = null
      }
      toast(t('openPlatform.webhooks.deleted'))
    },
  })
}

function onDeleteWebhook(wh: OAuthWebhook) {
  const target = selectedAppForHooks.value
  if (!target || deleteWebhook.isPending.value || webhookDeleteUncertain.value) return
  const payload = { appId: target.id, webhookId: wh.id, label: wh.url }
  frozenDeleteWebhook.value = payload
  runDeleteWebhook({ appId: payload.appId, webhookId: payload.webhookId })
}

function retryDeleteWebhook() {
  if (deleteWebhook.isPending.value || !webhookDeleteUncertain.value || !frozenDeleteWebhook.value) {
    return
  }
  runDeleteWebhook({
    appId: frozenDeleteWebhook.value.appId,
    webhookId: frozenDeleteWebhook.value.webhookId,
  })
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast(t('openPlatform.common.copied'))
  } catch {
    toast(t('openPlatform.common.copyFailed'))
  }
}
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

      <section v-if="revealedAppSecret" class="op-secret-box" aria-live="polite">
        <div class="op-card-head">
          <strong>{{ t('openPlatform.developers.oneTimeSecretTitle') }}</strong>
          <button class="btn btn-sm" type="button" @click="revealedAppSecret = null">
            {{ t('common.close') }}
          </button>
        </div>
        <p class="m-0 muted">{{ revealedAppSecret.label }}</p>
        <code class="op-secret-code" data-testid="one-time-secret" dir="ltr">{{ revealedAppSecret.value }}</code>
        <p class="m-0 muted">{{ t('openPlatform.developers.oneTimeSecretHint') }}</p>
        <div class="op-actions">
          <button class="btn btn-sm" type="button" @click="copyText(revealedAppSecret.value)">
            <Copy aria-hidden="true" :size="14" />
            {{ t('openPlatform.common.copy') }}
          </button>
        </div>
      </section>

      <section v-if="appSecretReplayNotice" class="op-secret-box" role="status">
        <div class="op-card-head">
          <p class="m-0">{{ t('openPlatform.developers.secretReplayHint') }}</p>
          <button class="btn btn-sm" type="button" @click="appSecretReplayNotice = false">
            {{ t('common.close') }}
          </button>
        </div>
      </section>

      <MutationNotice
        :busy="rotateSecret.isPending.value"
        :error="rotateSecret.error.value ? errorCode(rotateSecret.error.value) : ''"
        :uncertain="appRotateUncertain"
        :context="appRotateContext"
        @retry="retryRotateAppSecret"
      />
      <MutationNotice
        :busy="revokeApp.isPending.value"
        :error="revokeApp.error.value ? errorCode(revokeApp.error.value) : ''"
        :uncertain="appRevokeUncertain"
        :context="appRevokeContext"
        @retry="retryRevokeApp"
      />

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
                  :disabled="rotateSecret.isPending.value || appRotateUncertain"
                  @click="onRotateSecret(item)"
                >
                  <RefreshCw aria-hidden="true" :size="14" />
                  {{ t('openPlatform.developers.rotateSecret') }}
                </button>
                <button
                  v-if="item.state !== 'revoked'"
                  class="btn btn-sm"
                  type="button"
                  @click="openHooks(item)"
                >
                  <Webhook aria-hidden="true" :size="14" />
                  {{ t('openPlatform.webhooks.title') }}
                </button>
                <button
                  v-if="item.state !== 'revoked'"
                  class="btn btn-sm btn-danger"
                  type="button"
                  :disabled="revokeApp.isPending.value || appRevokeUncertain"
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
      :open="createOpen"
      :title="
        editTarget ? t('openPlatform.developers.editApp') : t('openPlatform.developers.createApp')
      "
      @close="closeAppSheet"
    >
      <form class="op-form-stack" @submit.prevent="submitAppForm">
        <MutationNotice
          :busy="formMutation.isPending.value"
          :error="formMutation.error.value ? errorCode(formMutation.error.value) : ''"
          :uncertain="formUncertain"
          :context="appFormContext"
          @retry="retryAppForm"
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
            :disabled="
              formMutation.isPending.value ||
              formUncertain ||
              !appForm.allowed_scopes.length ||
              !appForm.grant_types.length
            "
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
      wide
      @close="closeHooksSheet"
    >
      <div v-if="selectedAppForHooks" class="op-stack">
        <section v-if="revealedWebhookSecret" class="op-secret-box" aria-live="polite">
          <div class="op-card-head">
            <strong>{{ t('openPlatform.developers.oneTimeSecretTitle') }}</strong>
            <button class="btn btn-sm" type="button" @click="revealedWebhookSecret = null">
              {{ t('common.close') }}
            </button>
          </div>
          <p class="m-0 muted">{{ revealedWebhookSecret.label }}</p>
          <code class="op-secret-code" data-testid="one-time-webhook-secret" dir="ltr">{{ revealedWebhookSecret.value }}</code>
          <p class="m-0 muted">{{ t('openPlatform.developers.oneTimeSecretHint') }}</p>
          <div class="op-actions">
            <button class="btn btn-sm" type="button" @click="copyText(revealedWebhookSecret.value)">
              <Copy aria-hidden="true" :size="14" />
              {{ t('openPlatform.common.copy') }}
            </button>
          </div>
        </section>

        <section v-if="webhookSecretReplayNotice" class="op-secret-box" role="status">
          <div class="op-card-head">
            <p class="m-0">{{ t('openPlatform.webhooks.secretReplayHint') }}</p>
            <button class="btn btn-sm" type="button" @click="webhookSecretReplayNotice = false">
              {{ t('common.close') }}
            </button>
          </div>
        </section>

        <form class="op-form-stack" @submit.prevent="submitWebhook">
          <MutationNotice
            :busy="createWebhook.isPending.value"
            :error="createWebhook.error.value ? errorCode(createWebhook.error.value) : ''"
            :uncertain="webhookCreateUncertain"
            :context="webhookCreateContext"
            @retry="retryCreateWebhook"
          />
          <label class="field">
            <span>{{ t('openPlatform.webhooks.url') }}</span>
            <input
              v-model="webhookForm.url"
              class="input"
              type="url"
              required
              placeholder="https://hooks.example.org/stuhelper"
              :disabled="webhookCreateUncertain"
            />
          </label>
          <label class="field">
            <span>{{ t('openPlatform.fields.description') }}</span>
            <input
              v-model="webhookForm.description"
              class="input"
              type="text"
              maxlength="200"
              :disabled="webhookCreateUncertain"
            />
          </label>
          <fieldset class="field">
            <legend>{{ t('openPlatform.webhooks.events') }}</legend>
            <div class="op-check-list">
              <label v-for="ev in webhookEvents" :key="ev" class="op-check-row">
                <input
                  type="checkbox"
                  :checked="webhookForm.events.includes(ev)"
                  :disabled="webhookCreateUncertain"
                  @change="toggleList(webhookForm.events, ev)"
                />
                <span>{{ t('openPlatform.webhookEvents.' + ev) }}</span>
              </label>
            </div>
          </fieldset>
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="
              createWebhook.isPending.value || webhookCreateUncertain || !webhookForm.events.length
            "
          >
            {{ t('openPlatform.webhooks.add') }}
          </button>
        </form>

        <ErrorNotice
          v-if="webhooksQuery.error.value"
          :code="errorCode(webhooksQuery.error.value)"
          @retry="webhooksQuery.refetch()"
        />
        <MutationNotice
          :busy="rotateWebhookSecret.isPending.value"
          :error="
            rotateWebhookSecret.error.value ? errorCode(rotateWebhookSecret.error.value) : ''
          "
          :uncertain="webhookRotateUncertain"
          :context="webhookRotateContext"
          @retry="retryRotateWebhookSecret"
        />
        <MutationNotice
          :busy="testWebhook.isPending.value"
          :error="testWebhook.error.value ? errorCode(testWebhook.error.value) : ''"
          :uncertain="webhookTestUncertain"
          :context="webhookTestContext"
          @retry="retryTestWebhook"
        />
        <MutationNotice
          :busy="updateWebhook.isPending.value"
          :error="updateWebhook.error.value ? errorCode(updateWebhook.error.value) : ''"
          :uncertain="webhookUpdateUncertain"
          :context="webhookUpdateContext"
          @retry="retryUpdateWebhook"
        />
        <MutationNotice
          :busy="deleteWebhook.isPending.value"
          :error="deleteWebhook.error.value ? errorCode(deleteWebhook.error.value) : ''"
          :uncertain="webhookDeleteUncertain"
          :context="webhookDeleteContext"
          @retry="retryDeleteWebhook"
        />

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
                :disabled="updateWebhook.isPending.value || webhookUpdateUncertain"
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
                :disabled="rotateWebhookSecret.isPending.value || webhookRotateUncertain"
                @click="onRotateWebhookSecret(wh)"
              >
                <RefreshCw aria-hidden="true" :size="14" />
                {{ t('openPlatform.developers.rotateSecret') }}
              </button>
              <button
                v-if="wh.enabled && selectedAppForHooks.state === 'active'"
                class="btn btn-sm"
                type="button"
                :disabled="testWebhook.isPending.value || webhookTestUncertain"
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
                :disabled="deleteWebhook.isPending.value || webhookDeleteUncertain"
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
            :empty-text="t('openPlatform.webhooks.emptyDeliveries')"
            @retry="deliveriesQuery.refetch()"
            @more="deliveriesQuery.fetchNextPage()"
          >
            <div class="op-stack">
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
          </PagedState>
        </section>
      </div>
    </SheetDialog>
  </MeLayout>
</template>
