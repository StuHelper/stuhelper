<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Unlink } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useFormat, useRuntime } from '@stuhelper/vue-core'
import MeLayout from '../account/MeLayout.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { useToast } from '../../shared/ui/toast'
import { useMyOAuthGrants, useRevokeMyOAuthGrant, type AuthorizedGrant } from './api'
import './openplatform.css'

const { t } = useI18n()
const toast = useToast()
const format = useFormat()
const { sessionEpoch } = useRuntime()

const grants = useMyOAuthGrants()
const revoke = useRevokeMyOAuthGrant()
const frozenRevoke = ref<{
  appId: string
  grantId: string
  label: string
  baselineData: AuthorizedGrant[] | undefined
} | null>(null)
const revokeUncertain = computed(
  () => Boolean(revoke.error.value) && isUncertainMutation(revoke.error.value),
)
const revokeContext = computed(() =>
  frozenRevoke.value
    ? `${frozenRevoke.value.label} · ${t('openPlatform.authorizedApps.revoke')}`
    : '',
)

watch(
  sessionEpoch,
  () => {
    frozenRevoke.value = null
    revoke.reset()
  },
  { flush: 'sync' },
)

// Reconcile uncertain revoke against a confirmed post-mutation grant list:
// if the exact grant_id is already gone or replaced by a fresh re-authorization,
// immediately retire the stale retry banner so the new grant cannot be targeted.
watch(
  [() => grants.data.value, revokeUncertain, () => revoke.isPending.value],
  ([list, uncertain, pending]) => {
    const target = frozenRevoke.value
    if (!target || !uncertain || pending || !list || list === target.baselineData) return
    const stillPresent = list.some(
      (g) => g.app_id === target.appId && g.grant_id === target.grantId,
    )
    if (!stillPresent) {
      frozenRevoke.value = null
      revoke.reset()
    }
  },
)

function runRevoke(payload: { appId: string; grantId: string }) {
  revoke.mutate(payload, {
    onSuccess: () => {
      frozenRevoke.value = null
      toast(t('openPlatform.authorizedApps.revoked'))
    },
  })
}

function onRevoke(grant: AuthorizedGrant) {
  if (revoke.isPending.value || revokeUncertain.value) return
  frozenRevoke.value = {
    appId: grant.app_id,
    grantId: grant.grant_id,
    label: grant.name,
    baselineData: grants.data.value,
  }
  runRevoke({ appId: grant.app_id, grantId: grant.grant_id })
}

function retryRevoke() {
  if (revoke.isPending.value || !revokeUncertain.value || !frozenRevoke.value) return
  runRevoke({ appId: frozenRevoke.value.appId, grantId: frozenRevoke.value.grantId })
}
</script>

<template>
  <MeLayout :title="t('openPlatform.authorizedApps.title')">
    <div class="op-stack">
      <p class="m-0 muted">{{ t('openPlatform.authorizedApps.subtitle') }}</p>
      <ErrorNotice
        v-if="grants.error.value"
        :code="errorCode(grants.error.value)"
        @retry="grants.refetch()"
      />
      <MutationNotice
        :busy="revoke.isPending.value"
        :error="revoke.error.value ? errorCode(revoke.error.value) : ''"
        :uncertain="revokeUncertain"
        :context="revokeContext"
        @retry="retryRevoke"
      />

      <p v-if="grants.isPending.value" class="m-0 muted">{{ t('common.loading') }}</p>
      <EmptyState
        v-else-if="!grants.data.value?.length"
        :text="t('openPlatform.authorizedApps.empty')"
      />
      <div v-else class="op-stack">
        <article v-for="g in grants.data.value" :key="g.app_id" class="card op-card">
          <div class="op-card-head">
            <div>
              <h2 class="op-card-title">{{ g.name }}</h2>
              <div class="op-meta muted">
                <code dir="ltr">{{ g.client_id }}</code>
                <StatusTag :tone="g.app_state === 'active' ? 'success' : 'warning'">
                  {{ t('openPlatform.states.' + g.app_state) }}
                </StatusTag>
                <span>{{ format.dateTime(g.updated_at) }}</span>
              </div>
            </div>
            <button
              class="btn btn-sm btn-danger"
              type="button"
              :disabled="revoke.isPending.value || revokeUncertain"
              @click="onRevoke(g)"
            >
              <Unlink aria-hidden="true" :size="14" />
              {{ t('openPlatform.authorizedApps.revoke') }}
            </button>
          </div>
          <p v-if="g.description" class="m-0">{{ g.description }}</p>
          <div class="op-meta">
            <span v-for="sc in g.scopes" :key="sc" class="tag">
              {{ t('openPlatform.scopes.' + sc) }}
            </span>
          </div>
        </article>
      </div>
    </div>
  </MeLayout>
</template>
