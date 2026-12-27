<script setup lang="ts">
import { formatInstant } from '@stuhelper/client-core'
import { useScopedQuery, errorCode, useFormat } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'

const props = defineProps<{ school: string }>()
const { t, locale } = useI18n()
const format = useFormat()
const { data, error, refetch } = useScopedQuery(
  'next-class-day',
  async (api) => (await api().GET('/api/v1/me/next-class-day', {
    params: { query: { school: props.school } },
  })).data!,
  () => props.school,
  { staleTime: 60_000, refetchOnWindowFocus: true, recoverAfterDenial: () => false },
)
function time(value: string) {
  return formatInstant(value, locale.value, data.value?.time_zone, { timeStyle: 'short' })
}
</script>

<template>
  <section v-if="data || error" class="card stack">
    <h2 class="d-title day-heading">
      <span>{{ t('schedule.nextClassDay') }}</span>
      <time v-if="!error && data?.date" :datetime="data.date">{{ format.calendarDate(data.date) }}</time>
    </h2>
    <ErrorNotice v-if="error" :code="errorCode(error)" @retry="refetch()" />
    <ul v-else-if="data?.state === 'available'" class="rows">
      <li v-for="lesson in data.items" :key="lesson.course_id + lesson.starts_at" class="row-item lesson">
        <bdi dir="ltr" class="lesson-time">{{ time(lesson.starts_at) }} – {{ time(lesson.ends_at) }}</bdi>
        <strong><bdi>{{ lesson.course_name }}</bdi></strong>
        <bdi v-if="lesson.location" class="muted small">{{ lesson.location }}</bdi>
      </li>
    </ul>
    <p v-else class="muted">{{ t(data?.state === 'empty' ? 'schedule.noUpcoming' : 'schedule.nextUnavailable') }}</p>
  </section>
</template>
<style scoped>
.day-heading { display: flex; flex-wrap: wrap; align-items: baseline; gap: .25rem .75rem; overflow-wrap: anywhere; }
.day-heading time { color: var(--label-2); font-size: .9375rem; font-weight: 500; }
.lesson { display: grid; grid-template-columns: minmax(0, 1fr); gap: .25rem; padding: .75rem 1rem; overflow-wrap: anywhere; }
.lesson-time { justify-self: start; font-variant-numeric: tabular-nums; color: var(--accent); font-weight: 550; }
@media (min-width: 761px) {
  .lesson { grid-template-columns: max-content minmax(0, 1fr) minmax(0, 1fr); gap: 1rem; }
}
</style>
