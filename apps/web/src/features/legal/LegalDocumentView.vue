<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { errorCode, isolate, useFormat } from '@stuhelper/vue-core'
import AsyncState from '../../shared/ui/AsyncState.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { usePublicLegalDocument } from './api'

const route = useRoute()
const { t } = useI18n()
const format = useFormat()
const slug = computed(() => String(route.params.slug || ''))
const version = computed(() =>
  typeof route.params.version === 'string' && route.params.version ? route.params.version : undefined,
)
const { data, error, isPending, refetch } = usePublicLegalDocument(
  () => slug.value,
  () => version.value,
)
const todayDate = () =>
  new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai' }).format(new Date())
const isInEffect = (v: { status: string; effective_date?: string }) =>
  v.status === 'published' && (!v.effective_date || v.effective_date <= todayDate())
</script>

<template>
  <div class="legal-page stack-lg appear">
    <PageHeader
      :title="data?.title || t('legal.title')"
      :back="version ? `/legal/${slug}/versions` : '/me/privacy'"
      :back-label="version ? t('legal.historyTitle') : t('privacy.title')"
    >
      <template #actions>
        <RouterLink class="btn btn-sm" :to="`/legal/${slug}/versions`">
          {{ t('legal.viewVersions') }}
        </RouterLink>
      </template>
    </PageHeader>
    <AsyncState
      :status="error ? 'error' : isPending ? 'loading' : 'ready'"
      :error="errorCode(error)"
      skeleton="detail"
      @retry="refetch()"
    >
      <article v-if="data" class="card stack">
        <div class="row legal-meta">
          <StatusTag :tone="data.status === 'published' ? 'success' : 'warning'">
            {{ t('legal.status.' + data.status) }}
          </StatusTag>
          <StatusTag v-if="isInEffect(data)" tone="info">
            {{ t('legal.status.inEffect') }}
          </StatusTag>
          <span class="subtle">{{ t('consent.version', { version: isolate(data.version) }) }}</span>
          <span v-if="data.effective_date" class="subtle">
            {{ t('legal.effectiveDate', { date: isolate(data.effective_date) }) }}
          </span>
          <span v-if="data.published_at" class="subtle">
            {{ format.dateTime(data.published_at) }}
          </span>
        </div>
        <p v-if="data.fallback" class="notice notice-info small">
          {{ t('legal.fallbackNotice') }}
        </p>
        <div class="legal-html" dir="auto" v-html="data.html" />
        <footer class="subtle small mono legal-digest">
          {{ t('legal.digest') }}: {{ data.digest }}
        </footer>
      </article>
    </AsyncState>
  </div>
</template>

<style scoped>
.legal-page { max-inline-size: 48rem; margin-inline: auto; }
.legal-meta { flex-wrap: wrap; gap: 0.5rem 1rem; }
.legal-html { line-height: 1.75; overflow-wrap: anywhere; }
.legal-html :deep(h1),
.legal-html :deep(h2),
.legal-html :deep(h3) { margin-block: 1.25rem 0.5rem; font-weight: 650; }
.legal-html :deep(p),
.legal-html :deep(ul),
.legal-html :deep(ol) { margin-block: 0.5rem; }
.legal-html :deep(ul),
.legal-html :deep(ol) { padding-inline-start: 1.5rem; }
.legal-digest { overflow-wrap: anywhere; border-block-start: 0.5px solid var(--separator); padding-block-start: 0.75rem; }
</style>
