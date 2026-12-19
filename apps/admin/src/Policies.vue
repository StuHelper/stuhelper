<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Alert } from 'ant-design-vue'
import { errorKey, useScopedQuery } from '@stuhelper/vue-core'
import PolicyCard from './PolicyCard.vue'
const { t } = useI18n()
const { data, refetch, error } = useScopedQuery(
  'policies',
  async (api) => (await api().GET('/api/v1/admin/policies')).data ?? [],
)
</script>
<template>
  <Alert v-if="error" type="error" :message="t(errorKey(error))" />
  <div class="policies">
    <PolicyCard v-for="p of data" :key="p.key" :policy="p" :reload="refetch" />
  </div>
</template>
