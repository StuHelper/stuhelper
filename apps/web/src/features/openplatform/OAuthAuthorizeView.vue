<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ShieldCheck } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useRuntime, isolate } from '@stuhelper/vue-core'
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
const { sessionEpoch, principal } = useRuntime()

const trimmedParam = (val: unknown) => (typeof val === 'string' ? val.trim() : '')
const rawParam = (val: unknown) => (typeof val === 'string' ? val : '')

const queryParams = computed<AuthorizeQueryParams | null>(() => {
  const q = route.query
  const client_id = trimmedParam(q.client_id)
  const redirect_uri = trimmedParam(q.redirect_uri)
  const response_type = trimmedParam(q.response_type)
  const scope = trimmedParam(q.scope)
  // RFC 6749 §4.1.2 / §4.1.2.1: state is opaque and must round-trip verbatim without trimming.
  const state = rawParam(q.state)
  const code_challenge = trimmedParam(q.code_challenge)
  const code_challenge_method = trimmedParam(q.code_challenge_method)
  if (
    !client_id ||
    !redirect_uri ||
    response_type !== 'code' ||
    !scope ||
    state.length < 8 ||
    state.length > 256 ||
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
const uncertainSubmit = ref(false)
let submitSeq = 0
let initialized = false

watch(
  [sessionEpoch, () => principal.value?.id, () => JSON.stringify(queryParams.value)],
  () => {
    submitSeq++
    initialized = false
    decide.reset()
    selectedScopes.value = []
    redirectError.value = false
    uncertainSubmit.value = false
  },
  { flush: 'sync' },
)

watch(
  () => preview.data.value,
  (next) => {
    if (!next) return
    selectedScopes.value = initialized
      ? selectedScopes.value.filter((scope) => next.requested_scopes.includes(scope))
      : [...next.requested_scopes]
    initialized = true
  },
  { immediate: true },
)

function toggleScope(sc: string) {
  const idx = selectedScopes.value.indexOf(sc)
  if (idx >= 0) selectedScopes.value.splice(idx, 1)
  else selectedScopes.value.push(sc)
}

function submitDecision(decision: 'approve' | 'deny') {
  const q = queryParams.value
  if (!q || decide.isPending.value || uncertainSubmit.value) return
  if (decision === 'approve' && !selectedScopes.value.length) return
  const seq = submitSeq
  redirectError.value = false
  uncertainSubmit.value = false
  decide.mutate(
    {
      ...q,
      decision,
      granted_scopes: decision === 'approve' ? [...selectedScopes.value] : undefined,
    },
    {
      onSuccess: (res) => {
        if (seq !== submitSeq) return
        if (!isSafeOAuthRedirect(res.redirect_to)) {
          redirectError.value = true
          return
        }
        window.location.assign(res.redirect_to)
      },
      onError: (err) => {
        if (seq !== submitSeq) return
        if (isUncertainMutation(err)) uncertainSubmit.value = true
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
        <ErrorNotice
          v-else-if="preview.error.value"
          :code="errorCode(preview.error.value)"
          @retry="preview.refetch()"
        />
        <p v-else-if="preview.isPending.value" class="m-0 muted">{{ t('common.loading') }}</p>

        <template v-else-if="preview.data.value">
          <MutationNotice
            :busy="decide.isPending.value"
            :error="!uncertainSubmit && decide.error.value ? errorCode(decide.error.value) : ''"
            :uncertain="false"
          />
          <p v-if="uncertainSubmit" class="m-0 muted" role="alert">
            {{ t('openPlatform.authorize.uncertainHint') }}
          </p>
          <p v-if="redirectError" class="m-0 muted" role="alert">
            {{ t('openPlatform.authorize.invalidParams') }}
          </p>

          <div>
            <strong>{{ preview.data.value.name }}</strong>
            <p v-if="preview.data.value.description" class="m-0 muted">
              {{ preview.data.value.description }}
            </p>
            <p class="m-0 muted">
              {{ t('openPlatform.authorize.redirectNotice', { uri: isolate(preview.data.value.redirect_uri) }) }}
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
                  :disabled="decide.isPending.value || uncertainSubmit"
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
              :disabled="decide.isPending.value || uncertainSubmit || !selectedScopes.length"
              @click="submitDecision('approve')"
            >
              {{ t('openPlatform.authorize.approve') }}
            </button>
            <button
              class="btn"
              type="button"
              :disabled="decide.isPending.value || uncertainSubmit"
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
