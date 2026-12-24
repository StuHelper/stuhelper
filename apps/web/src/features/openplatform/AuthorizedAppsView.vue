<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Unlink } from 'lucide-vue-next'
import { errorCode, useFormat } from '@stuhelper/vue-core'
import MeLayout from '../account/MeLayout.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { useToast } from '../../shared/ui/toast'
import { useMyOAuthGrants, useRevokeMyOAuthGrant, type AuthorizedGrant } from './api'
import './openplatform.css'

const { t } = useI18n()
const toast = useToast()
const format = useFormat()

const grants = useMyOAuthGrants()
const revoke = useRevokeMyOAuthGrant()

function onRevoke(grant: AuthorizedGrant) {
  if (revoke.isPending.value) return
  revoke.mutate(grant.app_id, {
    onSuccess: () => toast(t('openPlatform.authorizedApps.revoked')),
  })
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
      <ErrorNotice
        v-if="revoke.error.value"
        :code="errorCode(revoke.error.value)"
        :retryable="false"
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
              :disabled="revoke.isPending.value"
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
