<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { errorCode, isolate, useFormat } from '@stuhelper/vue-core'
import AsyncState from '../../shared/ui/AsyncState.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { usePublicLegalVersions } from './api'

const route = useRoute()
const { t } = useI18n()
const format = useFormat()
const slug = computed(() => String(route.params.slug || ''))
const { data, error, isPending, refetch } = usePublicLegalVersions(() => slug.value)
const todayDate = () =>
  new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai' }).format(new Date())
const isInEffect = (v: { status: string; effective_date?: string }) =>
  v.status === 'published' && (!v.effective_date || v.effective_date <= todayDate())
</script>

<template>
  <div class="legal-page stack-lg appear">
    <PageHeader
      :title="t('legal.historyTitle')"
      :back="`/legal/${slug}`"
      :back-label="t('legal.backToCurrent')"
    />
    <AsyncState
      :status="error ? 'error' : isPending ? 'loading' : 'ready'"
      :error="errorCode(error)"
      @retry="refetch()"
    >
      <EmptyState v-if="data && !data.length" :text="t('legal.noVersions')" />
      <ul v-else-if="data" class="group">
        <li v-for="item in data" :key="item.version">
          <RouterLink
            class="group-row"
            :to="`/legal/${slug}/versions/${encodeURIComponent(item.version)}`"
          >
            <span class="group-body">
              <span class="group-title row">
                <bdi dir="ltr">{{ item.version }}</bdi>
                <StatusTag :tone="item.status === 'published' ? 'success' : 'warning'">
                  {{ t('legal.status.' + item.status) }}
                </StatusTag>
                <StatusTag v-if="isInEffect(item)" tone="info">
                  {{ t('legal.status.inEffect') }}
                </StatusTag>
              </span>
              <span class="group-detail">
                {{
                  [
                    item.effective_date
                      ? t('legal.effectiveDate', { date: isolate(item.effective_date) })
                      : '',
                    item.published_at ? format.dateTime(item.published_at) : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')
                }}
              </span>
              <span class="subtle small mono">{{ item.digest.slice(0, 16) }}</span>
            </span>
          </RouterLink>
        </li>
      </ul>
    </AsyncState>
  </div>
</template>

<style scoped>
.legal-page { max-inline-size: 48rem; margin-inline: auto; }
</style>
