<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Card, Button, Alert, Space, Drawer } from 'ant-design-vue'
import { PREVIEW_MAX_BYTES, isPreviewableMime, type ResourceModeration } from '@stuhelper/client-core'
import { useScopedQuery, useScopedMutation, useRuntime, useFormat, useErrorText, errorCode } from '@stuhelper/vue-core'
import { useInvalidateModeration } from '../../shared/moderationCache'
import AttachmentPreviewModal from '../../shared/ui/AttachmentPreviewModal.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'

const props = defineProps<{ id: string; title: string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { principal } = useRuntime()
const invalidate = useInvalidateModeration()
const format = useFormat()
const open = ref(true)
const reason = ref('')
const attachment = ref<{ url: string; name: string }>()
const { data: detail, error, refetch, isFetching } = useScopedQuery(
  'admin-resource-detail',
  async (api) =>
    (await api().GET('/api/v1/admin/resources/{id}', { params: { path: { id: props.id } } })).data!,
  () => props.id,
  {
    staleTime: 0,
    // A denied moderation action requires an explicit reload of sensitive history.
    recoverAfterDenial: () => !moderate.isPending.value && errorCode(moderate.error.value) !== 'forbidden',
  },
)
const moderate = useScopedMutation<{ id: string; body: ResourceModeration }>(
  async (http, { id, body }, key) => {
    await http.api().POST('/api/v1/admin/resources/{id}/moderate', {
      params: { path: { id }, header: { 'Idempotency-Key': key } },
      body,
    })
    open.value = false
    await invalidate()
  },
)
const status = computed(() =>
  open.value && isFetching.value ? 'loading' : error.value ? 'error' : detail.value ? 'ready' : 'idle',
)
function reload() {
  moderate.reset()
  void refetch()
}
const actions = computed(() =>
  detail.value?.state === 'published'
    ? (['hide', 'remove'] as const)
    : ['hidden', 'removed'].includes(detail.value?.state ?? '')
      ? (['restore'] as const)
      : [],
)
const errorText = useErrorText()
</script>

<template>
  <Drawer
    v-model:open="open"
    :title="detail?.version.title ?? title"
    @after-open-change="(visible) => !visible && emit('close')"
  >
    <LoadState :status="status" :error="errorCode(error)" @retry="reload">
      <template v-if="detail">
        <Card v-for="v in detail.history" :key="v.id" class="mb-3" size="small">
          <strong>#{{ v.version_no }} · {{ t('resources.' + v.state) }} · {{ v.title }}</strong>
          <p>{{ v.description }}</p>
          <p v-for="file in v.files" :key="file.id" class="break-words">
            {{ file.display_name }} · {{ format.bytes(file.size_bytes) }}
            <Button
              v-if="file.size_bytes <= PREVIEW_MAX_BYTES && isPreviewableMime(file.mime_type)"
              type="link"
              size="small"
              @click="
                attachment = {
                  name: file.display_name,
                  url: `/api/v1/admin/resources/${detail.id}/versions/${v.id}/files/${file.id}/preview`,
                }
              "
              >{{ t('resources.preview') }}</Button
            >
          </p>
          <p>{{ v.decision_reason }}</p>
        </Card>
      </template>
    </LoadState>
    <ReasonInput v-if="actions.length || moderate.error.value" v-model="reason" />
    <Space v-if="status === 'ready' && detail" class="mt-3">
      <Button
        v-for="action in actions"
        :key="action"
        :disabled="!principal?.is_super_admin && !reason.trim()"
        :loading="moderate.isPending.value"
        @click="
          moderate.mutate({
            id: detail.id,
            body: { action, expected_revision: detail.revision, reason: reason.trim() },
          })
        "
        >{{ t('page.moderation.actions.' + action) }}</Button
      >
    </Space>
    <Alert
      v-if="moderate.error.value"
      type="error"
      role="alert"
      :message="errorText(moderate.error.value)"
    >
      <template #action>
        <Button size="small" :disabled="isFetching" @click="reload">
          {{ t('page.common.retry') }}
        </Button>
      </template>
    </Alert>
  </Drawer>
  <AttachmentPreviewModal v-if="attachment" v-bind="attachment" @close="attachment = undefined" />
</template>
