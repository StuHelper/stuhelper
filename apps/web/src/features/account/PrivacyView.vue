<script setup lang="ts">
import { useRoute } from 'vue-router'
import { computed } from 'vue'
import { FileCheck2 } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { errorCode, isolate, useCapabilities, useErrorText, useRuntime } from '@stuhelper/vue-core'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import MeLayout from './MeLayout.vue'
import { useProfileEditor, useTerms } from './api'

const route = useRoute()
const { t, te } = useI18n()
const errorText = useErrorText()
const { extensions } = useRuntime()
const capabilities = useCapabilities()
const showGroupCard = computed(
  () =>
    capabilities.has('ee.qq_groups') ||
    extensions.some(
      (ext) => !!ext.groupCardCapability && capabilities.has(ext.groupCardCapability),
    ),
)
const { data, error, refetch } = useTerms()
const {
  activeProfile,
  error: profileError,
  refetch: retryProfile,
  busy,
  privacy,
  groupCardFields,
  privacySave,
  groupCardSave,
} = useProfileEditor()

function docTitle(doc: { document_key: string; title: string }) {
  if (doc.title) return doc.title
  const key = 'consent.documents.' + doc.document_key
  return te(key) ? t(key) : doc.document_key
}

function togglePrivacy(key: (typeof privacy)[number], event: Event) {
  const input = event.target as HTMLInputElement
  const checked = input.checked
  input.checked = !checked
  privacySave.mutate({ [key]: checked })
}

function toggleGroupCard(key: (typeof groupCardFields)[number], event: Event) {
  const input = event.target as HTMLInputElement
  const checked = input.checked
  input.checked = !checked
  groupCardSave.mutate({ [key]: checked })
}
</script>

<template>
  <MeLayout :title="t('privacy.title')">
    <section class="section" aria-labelledby="privacy-agreements">
      <h2 id="privacy-agreements" class="d-title">
        {{ t('privacy.agreements') }}
      </h2>
      <ErrorNotice v-if="error" :code="errorCode(error)" @retry="refetch()" />
      <ul v-else-if="data" class="group">
        <li
          v-for="doc in data.documents"
          :key="doc.document_key"
          class="group-row has-icon"
        >
          <span class="icon-tile" style="--tile: var(--c-indigo)">
            <FileCheck2 aria-hidden="true" />
          </span>
          <span class="group-body">
            <span class="group-title">
              {{ docTitle(doc) }}
            </span>
            <span class="group-detail">
              {{ t('consent.version', { version: isolate(doc.version) }) }}
              · {{ t(doc.accepted ? 'consent.accepted' : 'consent.pending') }}
            </span>
            <span class="row small">
              <RouterLink :to="`/legal/${doc.document_key}`">{{ t('legal.readFull') }}</RouterLink>
              <RouterLink :to="`/legal/${doc.document_key}/versions`">
                {{ t('legal.viewVersions') }}
              </RouterLink>
            </span>
          </span>
        </li>
      </ul>
      <p v-else class="skeleton">
        <span aria-hidden="true" />
      </p>
    </section>

    <ErrorNotice v-if="profileError" :code="errorCode(profileError)" @retry="retryProfile()" />
    <section v-if="activeProfile" class="section" aria-labelledby="privacy-profile-flags">
      <h2 id="privacy-profile-flags" class="d-title">
        {{ t('profile.privacy') }}
      </h2>
      <p class="muted small">{{ t('profile.visibilityHint') }}</p>
      <div class="card stack">
        <label v-for="key in privacy" :key="key" class="check switch">
          <input
            type="checkbox"
            role="switch"
            :disabled="busy"
            :data-testid="'privacy-' + key"
            :checked="activeProfile.privacy_settings[key]"
            :aria-checked="activeProfile.privacy_settings[key]"
            @change="togglePrivacy(key, $event)"
          />
          <span>{{ t('profile.' + key) }}</span>
        </label>
        <p v-if="privacySave.error.value" class="notice notice-error small" role="alert">
          {{ errorText(privacySave.error.value) }}
        </p>
      </div>
    </section>

    <section
      v-if="activeProfile && showGroupCard"
      class="section"
      aria-labelledby="privacy-group-card"
    >
      <h2 id="privacy-group-card" class="d-title">
        {{ t('privacy.groupCardTitle') }}
      </h2>
      <p class="muted small">{{ t('privacy.groupCardHint') }}</p>
      <div class="card stack">
        <label v-for="key in groupCardFields" :key="key" class="check switch">
          <input
            type="checkbox"
            role="switch"
            :disabled="busy"
            :data-testid="'group-card-' + key"
            :checked="activeProfile.group_card_consent[key]"
            :aria-checked="activeProfile.group_card_consent[key]"
            @change="toggleGroupCard(key, $event)"
          />
          <span>{{ t('privacy.groupCard.' + key) }}</span>
        </label>
        <p v-if="groupCardSave.error.value" class="notice notice-error small" role="alert">
          {{ errorText(groupCardSave.error.value) }}
        </p>
      </div>
    </section>

    <p class="row subtle small">
      <RouterLink :to="{ path: '/me/profile', query: { school: route.query.school }, hash: '#privacy' }">{{ t('profile.privacy') }}</RouterLink>
      <RouterLink :to="{ path: '/me/account', query: { school: route.query.school }, hash: '#security-closure' }">
        {{ t('privacy.closure') }}
      </RouterLink>
    </p>
  </MeLayout>
</template>
