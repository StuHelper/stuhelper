<script setup lang="ts">
import { FileCheck2 } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { errorCode, isolate } from '@stuhelper/vue-core'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import MeLayout from './MeLayout.vue'
import { useTerms } from './api'
const { t } = useI18n()
const { data, error, refetch } = useTerms()
</script>

<template>
  <MeLayout :title="t('privacy.title')">
    <section class="section" aria-labelledby="privacy-agreements">
      <h2 id="privacy-agreements" class="d-title">
        {{ t('privacy.agreements') }}
      </h2>
      <ErrorNotice v-if="error" :code="errorCode(error)" @retry="refetch()" />
      <ul v-else-if="data" class="group">
        <li class="group-row has-icon">
          <span class="icon-tile" style="--tile: var(--c-indigo)">
            <FileCheck2 aria-hidden="true" />
          </span>
          <span class="group-body">
            <span class="group-title">{{ t('consent.documents.terms') }}</span>
            <span class="group-detail">
              {{ t('consent.version', { version: isolate(data.version) }) }}
            </span>
            <span v-if="data.accepted" class="group-detail">{{ t('consent.allAccepted') }}</span>
          </span>
        </li>
      </ul>
      <p v-else class="skeleton">
        <span aria-hidden="true" />
      </p>
      <p class="row subtle small">
        <RouterLink to="/me/profile#privacy">{{ t('profile.privacy') }}</RouterLink>
        <RouterLink to="/me/account#security-closure">
          {{ t('privacy.closure') }}
        </RouterLink>
      </p>
    </section>
  </MeLayout>
</template>
