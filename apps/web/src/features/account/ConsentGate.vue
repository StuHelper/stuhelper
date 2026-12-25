<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileCheck2, LogOut } from 'lucide-vue-next'
import { useErrorText, errorCode, isolate } from '@stuhelper/vue-core'
import { useConsent } from './api'
import { usePublicLegalDocument } from '../legal/api'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'

defineEmits<{ logout: [] }>()
defineProps<{ gate?: boolean }>()
const { t } = useI18n()
const { documents, checked, accept, error, refetch, submit } = useConsent()
const sending = accept.isPending
const errorText = useErrorText()
const previewSlug = ref('')
const previewDoc = usePublicLegalDocument(() => previewSlug.value || 'terms')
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
      <form v-else-if="documents.length" class="stack" @submit.prevent="submit">
        <ul class="consent-list">
          <li v-for="doc in documents" :key="doc.document_key" class="consent-item">
            <div class="row-between">
              <strong>{{ doc.title || t('consent.documents.' + doc.document_key) }}</strong>
              <button
                class="btn btn-sm btn-ghost"
                type="button"
                @click="previewSlug = doc.document_key"
              >
                {{ t('legal.readFull') }}
              </button>
            </div>
            <p class="small muted">
              {{ t('consent.version', { version: isolate(doc.version) }) }}
              <template v-if="doc.accepted"> · {{ t('consent.allAccepted') }}</template>
            </p>
          </li>
        </ul>
        <label class="check">
          <input v-model="checked" type="checkbox" required :disabled="sending" />
          <span>{{ t('consent.agree', { name: t('consent.documents.terms') }) }}</span>
        </label>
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
    <SheetDialog
      :open="!!previewSlug"
      :title="previewDoc.data.value?.title || t('legal.title')"
      @close="previewSlug = ''"
    >
      <div
        v-if="previewDoc.data.value"
        class="legal-preview"
        dir="auto"
        v-html="previewDoc.data.value.html"
      />
      <p v-else class="skeleton"><span aria-hidden="true" /></p>
    </SheetDialog>
  </div>
</template>

<style scoped>
.consent { max-width: 40rem; margin-inline: auto; }
.consent-gate { margin-block-start: clamp(1rem, 6vw, 3rem); }
.consent-icon { display: grid; place-items: center; width: 48px; height: 48px; border-radius: 50%; background: var(--accent-soft); color: var(--accent); }
.consent-icon svg { width: 24px; height: 24px; }
.consent-title { font-size: clamp(1.25rem, 1.1rem + .7vw, 1.625rem); font-weight: 650; }
.consent-list { display: grid; gap: 0.75rem; list-style: none; padding: 0; margin: 0; }
.consent-item { display: grid; gap: 0.25rem; padding: 0.75rem; border-radius: var(--radius-sm); background: var(--fill); }
.legal-preview { max-block-size: 60vh; overflow-y: auto; line-height: 1.7; overflow-wrap: anywhere; }
</style>
