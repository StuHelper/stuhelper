<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { FileCheck2 } from 'lucide-vue-next'
import { errorKey, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
const props = defineProps<{ refresh: () => Promise<unknown> }>()
const { t } = useI18n()
const { principal } = useRuntime()
const { data, error, refetch } = useScopedQuery(
  'terms',
  async (api) => (await api().GET('/api/v1/auth/consents')).data!,
)
const accept = useScopedMutation<string>(async (http, version) => {
  try {
    await http.api().POST('/api/v1/auth/consents', { body: { document_key: 'terms', version } })
    await props.refresh()
  } catch (err) {
    if (errorKey(err) === 'error.conflict') await refetch()
    throw err
  }
})
</script>
<template>
  <section class="glass panel stack centered">
    <FileCheck2 class="accent" :size="36" />
    <p>{{ t('common.welcome', { name: principal?.display_name }) }}</p>
    <h1>{{ t('consent.title') }}</h1>
    <template v-if="data">
      <p>{{ t('consent.version', { version: data.version }) }}</p>
      <button
        class="primary"
        :disabled="accept.isPending.value"
        @click="accept.mutate(data.version)"
      >
        {{ t('consent.accept') }}
      </button>
    </template>
    <p v-if="error || accept.error.value" role="alert">
      {{ t(errorKey(error ?? accept.error.value)) }}
    </p>
  </section>
</template>
