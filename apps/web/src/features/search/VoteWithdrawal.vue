<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { errorCode, useScopedMutation } from '@stuhelper/vue-core'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import { useReviewAPI } from '../academic/api'

defineProps<{ id: string }>()
const { t } = useI18n()
const academic = useReviewAPI()
const write = useScopedMutation<string>(async (_, id) => {
  await academic.vote(id, 0)
  await academic.invalidate()
})
</script>

<template>
  <button
    class="btn btn-sm btn-ghost"
    type="button"
    :disabled="write.isPending.value"
    @click="write.mutate(id)"
  >
    {{ t('search.votes.cancel') }}
  </button>
  <MutationNotice
    :busy="write.isPending.value"
    :error="write.error.value ? errorCode(write.error.value) : ''"
    :uncertain="false"
  />
</template>
