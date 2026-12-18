<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from 'ant-design-vue'
import { errorKey, useScopedQuery } from '@stuhelper/vue-core'
const cursor = ref('')
const { t, locale } = useI18n()
const { data, error } = useScopedQuery(
  'audit',
  async (api) =>
    (await api().GET('/api/v1/admin/audit-logs', { params: { query: { cursor: cursor.value } } }))
      .data!,
  () => cursor.value,
)
</script>
<template>
  <p v-if="error">{{ t(errorKey(error)) }}</p>
  <p v-if="data && !data.items?.length">{{ t('audit.empty') }}</p>
  <article v-for="item in data?.items" :key="item.id">
    <h2>{{ item.target_id }}</h2>
    <p>
      {{ t('audit.change') }} · {{ item.before_value ?? '—' }} → <b>{{ item.after_value }}</b>
    </p>
    <p>{{ item.reason }}</p>
    <small
      >{{ t('audit.actor') }} · {{ item.actor_id }} · {{ t('audit.time') }} ·
      {{ new Date(item.created_at).toLocaleString(locale) }}</small
    >
  </article>
  <Button v-if="cursor" @click="cursor = ''">{{ t('audit.first') }}</Button>
  <Button v-if="data?.cursor" @click="cursor = data.cursor">{{ t('audit.next') }}</Button>
</template>
