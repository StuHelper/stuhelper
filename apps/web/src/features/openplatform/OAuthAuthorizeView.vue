<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ShieldCheck } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useRuntime } from '@stuhelper/vue-core'
import RequireSignIn from '../account/RequireSignIn.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import {
  isSafeOAuthRedirect,
  useDecideOAuthAuthorize,
  useOAuthAuthorizePreview,
  type AuthorizeQueryParams,
} from './api'
import './openplatform.css'

const { t } = useI18n()
const route = useRoute()
const { sessionEpoch } = useRuntime()

function strParam(val: unknown): string {
  return typeof val === 'string' ? val.trim() : ''
}

const queryParams = computed<AuthorizeQueryParams | null>(() => {
  const q = route.query
  const client_id = strParam(q.client_id)
  const redirect_uri = strParam(q.redirect_uri)
  const response_type = strParam(q.response_type)
  const scope = strParam(q.scope)
  const state = strParam(q.state)
  const code_challenge = strParam(q.code_challenge)
  const code_challenge_method = strParam(q.code_challenge_method)
  if (
    !client_id ||
    !redirect_uri ||
    response_type !== 'code' ||
    !scope ||
    !state ||
    !code_challenge ||
    code_challenge_method !== 'S256'
  ) {
    return null
  }
  return {
    client_id,
    redirect_uri,
    response_type: 'code',
    scope,
    state,
    code_challenge,
    code_challenge_method: 'S256',
  }
})

const preview = useOAuthAuthorizePreview(() => queryParams.value)
const decide = useDecideOAuthAuthorize()
const selectedScopes = ref<string[]>([])
const redirectError = ref(false)

watch(
  () => preview.data.value,
  (next) => {
    selectedScopes.value = next ? [...next.requested_scopes] : []
    redirectError.value = false
  },
  { immediate: true },
)

watch(
  sessionEpoch,
  () => {
    decide.reset()
    redirectError.value = false
  },
  { flush: 'sync' },
)

function toggleScope(sc: string) {
  const idx = selectedScopes.value.indexOf(sc)
  if (idx >= 0) selectedScopes.value.splice(idx, 1)
  else selectedScopes.value.push(sc)
}

function submitDecision(decision: 'approve' | 'deny') {
  const q = queryParams.value
  if (!q || decide.isPending.value) return
  if (decision === 'approve' && !selectedScopes.value.length) return
  redirectError.value = false
  decide.mutate(
    {
      ...q,
      decision,
      granted_scopes: decision === 'approve' ? [...selectedScopes.value] : undefined,
    },
    {
      onSuccess: (res) => {
        if (!isSafeOAuthRedirect(res.redirect_to)) {
          redirectError.value = true
          return
        }
        window.location.assign(res.redirect_to)
      },
    },
  )
}
</script>

<template>
  <RequireSignIn>
    <div class="op-authorize-shell">
      <section class="card op-card">
      <div class="op-meta">
        <ShieldCheck aria-hidden="true" :size="20" />
        <h1 class="op-card-title">{{ t('openPlatform.authorize.title') }}</h1>
      </div>

      <p v-if="!queryParams" class="m-0 muted">{{ t('openPlatform.authorize.invalidParams') }}</p>
      <ErrorNotice v-else-if="preview.error.value" :code="errorCode(preview.error.value)" />
      <p v-else-if="preview.isPending.value" class="m-0 muted">{{ t('common.loading') }}</p>

      <template v-else-if="preview.data.value">
        <MutationNotice
          :busy="decide.isPending.value"
          :error="decide.error.value ? errorCode(decide.error.value) : ''"
          :uncertain="Boolean(decide.error.value) && isUncertainMutation(decide.error.value)"
        />
        <p v-if="redirectError" class="m-0 muted">{{ t('openPlatform.authorize.invalidParams') }}</p>

        <div>
          <strong>{{ preview.data.value.name }}</strong>
          <p v-if="preview.data.value.description" class="m-0 muted">
            {{ preview.data.value.description }}
          </p>
          <p class="m-0 muted">
            {{ t('openPlatform.authorize.redirectNotice', { uri: preview.data.value.redirect_uri }) }}
          </p>
        </div>

        <fieldset class="field">
          <legend>{{ t('openPlatform.authorize.requestedScopes') }}</legend>
          <div class="op-check-list">
            <label
              v-for="sc in preview.data.value.requested_scopes"
              :key="sc"
              class="op-check-row"
            >
              <input
                type="checkbox"
                :checked="selectedScopes.includes(sc)"
                :disabled="decide.isPending.value"
                @change="toggleScope(sc)"
              />
              <span>{{ t('openPlatform.scopes.' + sc) }}</span>
            </label>
          </div>
        </fieldset>

        <div class="op-actions">
          <button
            class="btn btn-primary"
            type="button"
            :disabled="decide.isPending.value || !selectedScopes.length"
            @click="submitDecision('approve')"
          >
            {{ t('openPlatform.authorize.approve') }}
          </button>
          <button
            class="btn"
            type="button"
            :disabled="decide.isPending.value"
            @click="submitDecision('deny')"
          >
            {{ t('openPlatform.authorize.deny') }}
          </button>
        </div>
      </template>
      </section>
    </div>
  </RequireSignIn>
</template>
