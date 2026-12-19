<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileCheck2 } from 'lucide-vue-next'
import { errorKey, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
const { t } = useI18n()
const { principal, refreshSession } = useRuntime()
const { data, error, refetch } = useScopedQuery(
  'terms',
  async (api) => (await api().GET('/api/v1/auth/consents')).data!,
)
const activeVersion = ref('')
watch(
  data,
  (terms) => {
    if (terms?.version) activeVersion.value = terms.version
  },
  { immediate: true },
)
const accept = useScopedMutation<string>(async (http, version) => {
  try {
    await http.api().POST('/api/v1/auth/consents', { body: { document_key: 'terms', version } })
    await refreshSession()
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
    <template v-if="activeVersion">
      <p>{{ t('consent.version', { version: activeVersion }) }}</p>
      <button
        class="primary"
        :disabled="accept.isPending.value"
        @click="accept.mutate(activeVersion)"
      >
        {{ t('consent.accept') }}
      </button>
    </template>
    <p v-if="error || accept.error.value" role="alert">
      {{ t(errorKey(error ?? accept.error.value)) }}
    </p>
  </section>
</template>
