<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileCheck2, LogOut } from 'lucide-vue-next'
import { errorKey, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
defineEmits<{ logout: [] }>()
const { t } = useI18n()
const { principal, refreshSession } = useRuntime()
const { data, error, refetch } = useScopedQuery(
  'terms',
  async (api) => (await api().GET('/api/v1/auth/consents')).data!,
)
const activeVersion = ref('')
const checked = ref(false)
watch(
  data,
  (terms) => {
    if (!terms?.version || terms.version === activeVersion.value) return
    activeVersion.value = terms.version
    checked.value = false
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
function submit() {
  if (!checked.value || !activeVersion.value || accept.isPending.value) return
  accept.mutate(activeVersion.value)
}
</script>
<template>
  <div class="consent stack">
    <section class="card stack" aria-labelledby="consent-title">
      <span class="consent-icon" aria-hidden="true"><FileCheck2 /></span>
      <h1 id="consent-title">{{ t('consent.title') }}</h1>
      <p class="muted">{{ t('common.welcome', { name: principal?.display_name }) }}</p>
      <form v-if="activeVersion" class="stack" @submit.prevent="submit">
        <p class="muted small">{{ t('consent.version', { version: activeVersion }) }}</p>
        <label class="check">
          <input v-model="checked" type="checkbox" required :disabled="accept.isPending.value" />
          <span>{{ t('consent.agree') }}</span>
        </label>
        <div class="row">
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="!checked || accept.isPending.value"
          >
            {{ t('consent.accept') }}
          </button>
        </div>
      </form>
      <p v-if="error || accept.error.value" role="alert">
        {{ t(errorKey(error ?? accept.error.value)) }}
      </p>
    </section>
    <section class="card row-between">
      <p class="muted small">{{ t('consent.decline') }}</p>
      <button class="btn btn-sm" type="button" @click="$emit('logout')">
        <LogOut aria-hidden="true" />{{ t('auth.logout') }}
      </button>
    </section>
  </div>
</template>
