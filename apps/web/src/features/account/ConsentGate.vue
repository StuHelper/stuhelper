<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { FileCheck2, LogOut } from 'lucide-vue-next'
import { useErrorText, errorCode, isolate } from '@stuhelper/vue-core'
import { useConsent } from './api'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
defineEmits<{ logout: [] }>()
defineProps<{ gate?: boolean }>()
const { t } = useI18n()
const { activeVersion, checked, accept, error, refetch, submit } = useConsent()
const sending = accept.isPending
const errorText = useErrorText()
</script>

<template>
  <div class="consent stack" :class="{ 'consent-gate': gate }">
    <section class="card stack" aria-labelledby="consent-title">
      <span class="consent-icon" aria-hidden="true"><FileCheck2 /></span>
      <component :is="gate ? 'h1' : 'h2'" id="consent-title" class="consent-title">
        {{ t('consent.title') }}
      </component>
      <p class="muted">
        {{ t('consent.documents.terms') }}
      </p>
      <ErrorNotice v-if="error" :code="errorCode(error)" @retry="refetch()" />
      <form v-else-if="activeVersion" class="stack" @submit.prevent="submit">
        <ul class="consent-list">
          <li class="consent-item">
            <label class="check">
              <input v-model="checked" type="checkbox" required :disabled="sending" />
              <span>{{ t('consent.agree', { name: t('consent.documents.terms') }) }}</span>
            </label>
            <p class="small muted consent-meta">
              {{ t('consent.version', { version: isolate(activeVersion) }) }}
            </p>
          </li>
        </ul>
        <p v-if="accept.error.value" class="notice notice-error" role="alert">
          {{ errorText(accept.error.value) }}
        </p>
        <div class="form-actions">
          <button class="btn btn-primary" type="submit" :disabled="!checked || sending">
            {{ t(sending ? 'consent.sending' : 'consent.submit') }}
          </button>
        </div>
      </form>
    </section>
    <section class="card stack-sm" aria-labelledby="consent-decline">
      <h2 id="consent-decline" class="d-title">
        {{ t('consent.declineTitle') }}
      </h2>
      <p class="muted small">
        {{ t('consent.decline') }}
      </p>
      <div class="row">
        <button class="btn btn-sm" type="button" @click="$emit('logout')">
          <LogOut aria-hidden="true" />
          {{ t('account.menu.signOut') }}
        </button>
      </div>
    </section>
  </div>
</template>
<style scoped>
.consent { max-width: 40rem; margin-inline: auto; }
.consent-gate { margin-block-start: clamp(1rem, 6vw, 3rem); }
.consent-icon { display: grid; place-items: center; width: 48px; height: 48px; border-radius: 50%; background: var(--accent-soft); color: var(--accent); }
.consent-icon svg { width: 24px; height: 24px; }
.consent-title { font-size: clamp(1.25rem, 1.1rem + .7vw, 1.625rem); font-weight: 650; }
.consent-list { display: grid; gap: 1rem; }
.consent-item { display: grid; gap: .375rem; }
.consent-meta { display: flex; flex-wrap: wrap; gap: .25rem 1rem; padding-inline-start: 2rem; }
.consent-done { display: flex; flex-wrap: wrap; align-items: baseline; gap: .5rem; font-weight: 550; }
</style>
