<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button } from 'ant-design-vue'
import { HttpError, type components } from '@stuhelper/client-core'
import { useErrorText, useRuntime, useScopedMutation, useScopedQuery } from '@stuhelper/vue-core'
import TextDiffView from '@stuhelper/vue-core/diff'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

type Schema = components['schemas']
const props = defineProps<{ school: string; item: Schema['WikiPendingPage'] }>()
const emit = defineEmits<{ changed: [] }>()
const { principal, client } = useRuntime()
const { t } = useI18n()
const errorText = useErrorText()
const reason = ref('')
const path = { school: props.school, short_code: props.item.short_code }
const diff = useScopedQuery(
  'admin-wiki-patrol-diff',
  async (api) => {
    const { data } = await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/history', {
      params: { path, query: { limit: 2 } },
    })
    const [current, previous] = data!.items
    if (current?.id !== props.item.revision_id) throw new HttpError(409, 'wiki_page_changed')
    if (previous && previous.version_no + 1 === current.version_no) {
      const result = await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/diff', {
        params: { path, query: { from: previous.id, to: current.id } },
      })
      return { before: result.data!.from.markdown, after: result.data!.to.markdown, summary: current.summary }
    }
    // Never substitute a different revision for a suppressed predecessor.
    const result = await api().GET(
      '/api/v1/schools/{school}/wiki/pages/{short_code}/revisions/{revision_id}',
      {
        params: { path: { ...path, revision_id: current.id } },
      },
    )
    return { before: '', after: result.data!.markdown, summary: current.summary }
  },
  () => [path, props.item.revision_id, props.item.page_revision],
)
const check = useScopedMutation<Schema['CheckInputBody']>(async (http, body, key) => {
  await http.api().POST('/api/v1/admin/schools/{school}/wiki/pages/{short_code}/checks', {
    params: { path, header: { 'Idempotency-Key': key } },
    body,
  })
  void client.invalidateQueries({ queryKey: ['admin-wiki-page'] })
  void client.invalidateQueries({ queryKey: ['admin-wiki-tree'] })
})
const error = computed(() => diff.error.value || check.error.value)
const disabled = computed(
  () =>
    props.item.own_revision ||
    !diff.data.value ||
    !!diff.error.value ||
    diff.isFetching.value ||
    check.isPending.value ||
    (!principal.value?.is_super_admin && !reason.value.trim()),
)
function submit() {
  if (disabled.value) return
  check.mutate(
    {
      reason: reason.value.trim(),
      expected_page_revision: props.item.page_revision,
      revision_id: props.item.revision_id,
    },
    { onSuccess: () => emit('changed') },
  )
}
</script>
<template>
  <form class="mt-3 grid min-w-0 gap-3" @submit.prevent="submit">
    <template v-if="diff.data.value && !diff.error.value">
      <p>{{ diff.data.value.summary }}</p>
      <TextDiffView :before="diff.data.value.before" :after="diff.data.value.after" />
    </template>
    <Alert v-if="item.own_revision" type="warning" :message="t('wiki.self')" />
    <ReasonInput v-else v-model="reason" />
    <Alert v-if="error" type="error" :message="errorText(error)" />
    <Button v-if="error" @click="emit('changed')">{{ t('page.common.retry') }}</Button>
    <Button html-type="submit" type="primary" :disabled="disabled">{{ t('wiki.check') }}</Button>
  </form>
</template>
