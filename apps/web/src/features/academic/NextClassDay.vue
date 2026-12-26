<script setup lang="ts">
import { useScopedQuery, useErrorText, useRuntime } from '@stuhelper/vue-core'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ school: string }>()
const { t } = useI18n()
const { locale } = useRuntime()
const errorText = useErrorText()
const { data, error, refetch } = useScopedQuery(
  'next-class-day',
  async (api) => (await api().GET('/api/v1/me/next-class-day', {
    params: { query: { school: props.school } },
  })).data!,
  () => props.school,
  { staleTime: 60_000, refetchOnWindowFocus: true, recoverAfterDenial: () => false },
)
function time(value: string) {
  return new Intl.DateTimeFormat(locale.value, {
    timeZone: data.value?.time_zone || undefined, timeStyle: 'short',
  }).format(new Date(value))
}
</script>

<template>
  <section v-if="data || error" class="card stack">
    <h2 class="d-title">{{ t('schedule.nextClassDay') }} <bdi>{{ data?.date }}</bdi></h2>
    <p v-if="error" role="alert">
      {{ errorText(error) }}
      <button class="btn btn-sm" @click="refetch()">{{ t('common.retry') }}</button>
    </p>
    <ul v-else-if="data?.state === 'available'" class="rows">
      <li v-for="lesson in data.items" :key="lesson.course_id + lesson.starts_at" class="row-item">
        <bdi>{{ time(lesson.starts_at) }} – {{ time(lesson.ends_at) }}</bdi>
        <strong>{{ lesson.course_name }}</strong>
        <span>{{ lesson.location }}</span>
      </li>
    </ul>
    <p v-else class="muted">{{ t(data?.state === 'empty' ? 'schedule.noUpcoming' : 'schedule.nextUnavailable') }}</p>
  </section>
</template>
