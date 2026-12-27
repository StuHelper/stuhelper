<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useErrorText, useScopedQuery, useScopedMutation } from '@stuhelper/vue-core'
import WikiImage from './WikiImage.vue'
import { workState } from './api'

const props = defineProps<{ school: string; id: string }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const errorText = useErrorText()
const path = () => ({ school: props.school, id: props.id })
const {
  data: item,
  error,
  refetch,
} = useScopedQuery(
  'wiki-submission',
  async (api) =>
    (await api().GET('/api/v1/schools/{school}/wiki/me/submissions/{id}', { params: { path: path() } }))
      .data!,
  path,
  { recoverAfterDenial: () => false },
)
const withdraw = useScopedMutation<string>(async (http, id, key) => {
  await http.api().POST('/api/v1/schools/{school}/wiki/me/submissions/{id}/withdraw', {
    params: { path: { school: props.school, id }, header: { 'Idempotency-Key': key } },
  })
})
</script>
<template>
  <div class="card stack-sm" data-testid="wiki-proposal">
    <template v-if="item">
      <strong>{{ t('quick.taskKind.wiki_submit') }} · {{ item.ticket_no }} · {{ t(workState(item)) }}</strong>
      <details>
        <summary>{{ item.title }} · {{ item.summary }}</summary>
        <pre>{{ item.markdown }}</pre>
        <WikiImage
          v-for="asset in item.image_ids"
          :key="asset"
          :alt="item.title || ''"
          :path="'/api/v1/schools/' + school + '/wiki/me/submissions/' + item.id + '/images/' + asset"
        />
      </details>
      <button
        v-if="item.state === 'waiting'"
        type="button"
        class="btn"
        :disabled="withdraw.isPending.value"
        @click="
          withdraw.mutate(item.id, {
            onSuccess: () => {
              refetch()
              emit('changed')
            },
          })
        "
      >
        {{ t('resources.withdraw') }}
      </button>
    </template>
    <p v-if="error || withdraw.error.value" role="alert">{{ errorText(error || withdraw.error.value) }}</p>
  </div>
</template>
<style scoped>
pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
