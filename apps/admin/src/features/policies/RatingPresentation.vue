<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Alert, Button, Input, Select } from 'ant-design-vue'
import { useI18n } from 'vue-i18n'
import { useErrorText, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import type { components } from '@stuhelper/client-core'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

const props = defineProps<{ scope: string }>()
const { t } = useI18n()
const errorText = useErrorText()
const language = ref('zh-CN')
const reason = ref('')
const values = ref<Record<string, string>>({})
const original = ref<components['schemas']['PresentationSettings']>()
const settings = useScopedQuery('review-presentation-settings', async (api) =>
  (await api().GET('/api/v1/admin/reviews/presentation/{school_scope}', {
    params: { path: { school_scope: props.scope } },
  })).data, () => props.scope)
const keys = computed(() => Object.keys(original.value?.rating_texts ?? {})
  .filter(key => key.startsWith(language.value + '.')).sort())
watch(settings.data, (data) => {
  if (!original.value && data) {
    original.value = data
    values.value = { ...data.configured }
  }
}, { immediate: true })
const save = useScopedMutation<components['schemas']['PresentationChange']>(async (http, body, id) => {
  await http.api().PUT('/api/v1/admin/reviews/presentation/{school_scope}', {
    params: { path: { school_scope: props.scope }, header: { 'Idempotency-Key': id } }, body,
  })
})
function submit() {
  if (!original.value || !reason.value.trim()) return
  save.mutate({
    rating_texts: Object.fromEntries(Object.entries(values.value).filter(([, v]) => v.trim())),
    expected_revision: original.value.revision, reason: reason.value.trim(),
  }, { onSuccess: async () => {
    const fresh = await settings.refetch()
    if (fresh.data) {
      original.value = fresh.data
      values.value = { ...fresh.data.configured }
      reason.value = ''
    }
  } })
}
</script>

<template>
  <Alert v-if="settings.error.value" type="error" :message="errorText(settings.error.value)" />
  <form v-if="original" class="mt-4 grid gap-3" @submit.prevent="submit">
    <Select v-model:value="language" :aria-label="t('moderation.ratingTexts.language')"
      :options="['zh-CN','en-US','fr-FR','ja-JP','ko-KR','ru-RU','es-ES','ar-EG'].map(value => ({value}))" />
    <label v-for="key in keys" :key="key" class="flex flex-wrap items-center gap-2">
      <span class="w-40">{{ t('moderation.ratingTexts.' + key.split('.')[1]) }} · {{ key.split('.')[2] }}</span>
      <Input v-model:value="values[key]" class="flex-1" :maxlength="100" :dir="language === 'ar-EG' ? 'rtl' : 'ltr'"
        :placeholder="original.rating_texts[key]" />
      <Button :disabled="!values[key]" @click="delete values[key]">{{ t('moderation.ratingTexts.reset') }}</Button>
    </label>
    <ReasonInput v-model="reason" />
    <Alert v-if="save.error.value" type="error" :message="errorText(save.error.value)" />
    <Button html-type="submit" type="primary" :loading="save.isPending.value" :disabled="!reason.trim()">{{ t('page.common.save') }}</Button>
  </form>
</template>
