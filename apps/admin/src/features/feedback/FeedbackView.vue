<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Card,
  Descriptions,
  DescriptionsItem,
  Drawer,
  Form,
  FormItem,
  Input,
  Select,
  Space,
  Switch,
  Table,
  Tag,
} from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import {
  errorCode,
  hasPermission,
  useDebouncedValue,
  useErrorText,
  useFormat,
  useRuntime,
  useScopedMutation,
  useScopedPages,
  useScopedQuery,
} from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { stateColor } from '../../shared/ui/state-color'

type Schema = components['schemas']
type Ticket = Schema['AdminFeedbackTicket']
type TicketState = Ticket['state']

const { t } = useI18n()
const format = useFormat()
const errorText = useErrorText()
const { principal, http, client, sessionEpoch } = useRuntime()

const canManage = computed(() => hasPermission(principal.value, 'feedback.manage', true))

const state = ref<'' | TicketState>('')
const source = ref<'' | 'web' | 'email'>('')
const suspicious = ref(false)
const q = ref('')
const debouncedQ = useDebouncedValue(() => q.value, {
  resetOn: () => [state.value, source.value, suspicious.value],
})

const pages = useScopedPages<Schema['AdminFeedbackPage']>({
  name: 'admin-feedback-tickets',
  args: () => ({
    state: state.value,
    source: source.value,
    suspicious: suspicious.value,
    q: debouncedQ.value,
  }),
  load: async (api, cursor) =>
    (
      await api().GET('/api/v1/admin/feedback/tickets', {
        params: {
          query: {
            state: (state.value || undefined) as TicketState | undefined,
            source: (source.value || undefined) as 'web' | 'email' | undefined,
            suspicious: suspicious.value ? true : undefined,
            q: debouncedQ.value || undefined,
            cursor,
            limit: 20,
          },
        },
      })
    ).data!,
})

const rows = computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? [])
const selectedId = ref('')

const detail = useScopedQuery(
  'admin-feedback-detail',
  async (api) => {
    if (!selectedId.value) return null
    return (
      await api().GET('/api/v1/admin/feedback/tickets/{id}', {
        params: { path: { id: selectedId.value } },
      })
    ).data!
  },
  () => selectedId.value,
)

const editState = ref<TicketState>('new')
const editNote = ref('')
const editReason = ref('')
const replyBody = ref('')
const replyReason = ref('')
const replyTo = ref('')
const original = computed(() => detail.data.value?.messages.find((m) => m.id === replyTo.value))
const downloadError = ref('')

watch(
  () => detail.data.value,
  (val) => {
    if (!val) return
    editState.value = val.state
    editNote.value = val.internal_note ?? ''
    editReason.value = ''
    replyTo.value = ''
    replyBody.value = ''
    replyReason.value = ''
    downloadError.value = ''
  },
  { immediate: true },
)

const updateTicket = useScopedMutation<void>(async (h) => {
  const cur = detail.data.value
  if (!cur) return
  const epoch = sessionEpoch.value
  await h.api().PATCH('/api/v1/admin/feedback/tickets/{id}', {
    params: { path: { id: cur.id } },
    body: {
      expected_revision: cur.revision,
      state: editState.value,
      internal_note: editNote.value,
      reason: editReason.value.trim() || undefined,
    },
  })
  await Promise.all([
    client.invalidateQueries({ queryKey: ['admin-feedback-detail', epoch] }),
    client.invalidateQueries({ queryKey: ['admin-feedback-tickets', epoch] }),
  ])
})

const replyTicket = useScopedMutation<Schema['ReplyAdminFeedbackTicketRequest'] & { id: string }>(
  async (h, input, key) => {
    const epoch = sessionEpoch.value
    await h.api().POST('/api/v1/admin/feedback/tickets/{id}/replies', {
      params: { path: { id: input.id }, header: { 'Idempotency-Key': key } },
      body: { body: input.body, reason: input.reason, reply_to_message_id: input.reply_to_message_id },
    })
    replyTo.value = ''
    replyBody.value = ''
    replyReason.value = ''
    await Promise.all([
      client.invalidateQueries({ queryKey: ['admin-feedback-detail', epoch] }),
      client.invalidateQueries({ queryKey: ['admin-feedback-tickets', epoch] }),
    ])
  },
)

let download: AbortController | undefined
watch(selectedId, () => download?.abort())
onBeforeUnmount(() => download?.abort())
async function downloadAttachment(ticketId: string, attId: string, filename: string) {
  download?.abort()
  downloadError.value = ''
  const ac = new AbortController()
  download = ac
  try {
    const { data: blob } = await http.api().GET('/api/v1/admin/feedback/tickets/{id}/attachments/{att_id}', {
      params: { path: { id: ticketId, att_id: attId } }, parseAs: 'blob', signal: ac.signal,
    })
    if (!blob || ac.signal.aborted) return
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename || 'attachment'
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
  } catch (err) {
    if (!ac.signal.aborted) downloadError.value = errorText(err)
  }
}

const states: TicketState[] = ['new', 'processing', 'resolved', 'spam']
const columns = computed(() => [
  { dataIndex: 'ticket_no', title: t('feedback.ticketNo') },
  { dataIndex: 'subject', title: t('feedback.subject') },
  { key: 'source', title: t('feedback.source') },
  { key: 'state', title: t('page.common.status') },
  { key: 'updated', title: t('page.common.updatedAt') },
  { key: 'actions', title: t('page.common.operation') },
])
</script>

<template>
  <AdminPage :title="t('feedback.title')" :description="t('feedback.description')">
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <Input v-model:value="q" class="sm:w-56!" allow-clear :placeholder="t('page.common.search')" />
      <label class="inline-flex items-center gap-2">
        <span>{{ t('page.common.status') }}</span>
        <Select
          v-model:value="state"
          :aria-label="t('page.common.status')"
          class="min-w-36"
          :options="[
            { value: '', label: t('page.common.all') },
            ...states.map((s) => ({ value: s, label: t('feedback.states.' + s) })),
          ]"
        />
      </label>
      <label class="inline-flex items-center gap-2">
        <span>{{ t('feedback.source') }}</span>
        <Select
          v-model:value="source"
          :aria-label="t('feedback.source')"
          class="min-w-36"
          :options="[
            { value: '', label: t('page.common.all') },
            { value: 'web', label: t('feedback.sources.web') },
            { value: 'email', label: t('feedback.sources.email') },
          ]"
        />
      </label>
      <Space>
        <Switch v-model:checked="suspicious" :aria-label="t('feedback.suspiciousOnly')" />
        <span>{{ t('feedback.suspiciousOnly') }}</span>
      </Space>
    </div>

    <LoadState
      :status="pages.error.value ? 'error' : pages.data.value ? 'ready' : 'loading'"
      :error="pages.error.value ? errorCode(pages.error.value) : ''"
      :empty="!rows.length"
      retain-rows
      @retry="pages.refetch()"
    >
      <Table
        :columns="columns"
        :data-source="rows"
        row-key="id"
        :pagination="false"
        size="middle"
        :scroll="{ x: 820 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'source'">
            <Tag>{{ t('feedback.sources.' + record.source) }}</Tag>
            <Tag v-if="record.suspicious" color="red">{{ t('feedback.suspicious') }}</Tag>
          </template>
          <Tag v-else-if="column.key === 'state'" :color="stateColor(record.state)">
            {{ t('feedback.states.' + record.state) }}
          </Tag>
          <template v-else-if="column.key === 'updated'">
            {{ format.dateTime(record.updated_at) }}
          </template>
          <Button
            v-else-if="column.key === 'actions'"
            type="link"
            @click="selectedId = record.id"
          >
            {{ t('feedback.inspect') }}
          </Button>
        </template>
      </Table>
      <Button
        v-if="pages.hasNextPage.value"
        class="mt-3"
        :loading="pages.isFetchingNextPage.value"
        @click="pages.fetchNextPage()"
      >
        {{ t('page.common.loadMore') }}
      </Button>
    </LoadState>

    <Drawer
      :open="!!selectedId"
      :title="detail.data.value?.subject || t('feedback.detailTitle')"
      :width="680"
      @close="selectedId = ''"
    >
      <LoadState
        :status="detail.error.value ? 'error' : detail.data.value ? 'ready' : 'loading'"
        :error="detail.error.value ? errorCode(detail.error.value) : ''"
        @retry="detail.refetch()"
      >
        <div v-if="detail.data.value" class="flex flex-col gap-4">
          <Descriptions bordered size="small" :column="2">
            <DescriptionsItem :label="t('feedback.ticketNo')">
              <code>{{ detail.data.value.ticket_no }}</code>
            </DescriptionsItem>
            <DescriptionsItem :label="t('page.common.status')">
              <Tag :color="stateColor(detail.data.value.state)">
                {{ t('feedback.states.' + detail.data.value.state) }}
              </Tag>
            </DescriptionsItem>
            <DescriptionsItem v-if="detail.data.value.reporter_username" :label="t('users.username')">
              @{{ detail.data.value.reporter_username }}
            </DescriptionsItem>
            <DescriptionsItem v-if="detail.data.value.sender_email" :label="t('feedback.senderEmail')">
              {{ detail.data.value.sender_email }}
            </DescriptionsItem>
            <DescriptionsItem v-if="detail.data.value.auth_results" :label="t('feedback.authResults')" :span="2">
              <code>{{ detail.data.value.auth_results }}</code>
            </DescriptionsItem>
          </Descriptions>

          <Alert v-if="downloadError" type="error" :message="downloadError" />

          <div class="flex flex-col gap-2">
            <Card
              v-for="msg in detail.data.value.messages"
              :key="msg.id"
              size="small"
              :title="`${msg.direction === 'outbound' ? t('feedback.outbound') : t('feedback.inbound')} · ${format.dateTime(msg.created_at)}`"
            >
              <template #extra>
                <Tag>{{ msg.delivery_state }}</Tag>
                <Button v-if="canManage && detail.data.value.source === 'email' && msg.direction === 'inbound' && detail.data.value.state !== 'spam'"
                  size="small" data-testid="feedback-reply-to" :type="replyTo === msg.id ? 'primary' : 'default'" @click="replyTo = msg.id">
                  {{ t('feedback.replyTo') }}
                </Button>
              </template>
              <p class="m-0 whitespace-pre-wrap break-words">{{ msg.body }}</p>
              <Space v-if="msg.attachments.length" wrap class="mt-2">
                <Button
                  v-for="att in msg.attachments"
                  :key="att.id"
                  size="small"
                  :disabled="att.status === 'rejected'"
                  @click="downloadAttachment(detail.data.value!.id, att.id, att.filename)"
                >
                  {{ att.filename }}
                </Button>
              </Space>
            </Card>
          </div>

          <Card v-if="canManage" size="small" :title="t('feedback.triageTitle')">
            <Form layout="vertical" @submit.prevent="updateTicket.mutate()">
              <FormItem :label="t('page.common.status')">
                <Select
                  v-model:value="editState"
                  :options="states.map((s) => ({ value: s, label: t('feedback.states.' + s) }))"
                />
              </FormItem>
              <FormItem :label="t('feedback.internalNote')">
                <Input.TextArea v-model:value="editNote" :rows="3" />
              </FormItem>
              <ReasonInput v-model="editReason" />
              <Alert
                v-if="updateTicket.error.value"
                type="error"
                :message="errorText(updateTicket.error.value)"
                class="mb-2"
              />
              <Button
                type="primary"
                html-type="submit"
                :loading="updateTicket.isPending.value"
                :disabled="!principal?.is_super_admin && !editReason.trim()"
              >
                {{ t('page.common.save') }}
              </Button>
            </Form>
          </Card>

          <Alert v-if="canManage && detail.data.value.state === 'spam'" type="warning" :message="t('feedback.spamLocked')" />
          <Card v-else-if="canManage" size="small" :title="t('feedback.replyTitle')">
            <Alert v-if="detail.data.value.source === 'email'" :message="t('feedback.sourceMailbox')" />
            <blockquote v-if="original" class="my-2 break-words">
              {{ format.dateTime(original.created_at) }} · {{ original.body.slice(0, 120) }}
              <Button size="small" @click="replyTo = ''">{{ t('common.cancel') }}</Button>
            </blockquote>
            <Form
              layout="vertical"
              @submit.prevent="
                detail.data.value &&
                replyTicket.mutate({
                  id: detail.data.value.id,
                  body: replyBody.trim(),
                  reply_to_message_id: detail.data.value.source === 'email' ? original?.id : undefined,
                  reason: replyReason.trim() || undefined,
                })
              "
            >
              <FormItem :label="t('feedback.replyBody')">
                <Input.TextArea
                  v-model:value="replyBody"
                  :rows="4"
                  data-testid="admin-feedback-reply-input"
                />
              </FormItem>
              <ReasonInput v-model="replyReason" />
              <Alert
                v-if="replyTicket.error.value"
                type="error"
                :message="errorText(replyTicket.error.value)"
                class="mb-2"
              />
              <Button
                type="primary"
                html-type="submit"
                data-testid="admin-feedback-reply-submit"
                :loading="replyTicket.isPending.value"
                :disabled="!replyBody.trim() || (!principal?.is_super_admin && !replyReason.trim())"
              >
                {{ t('feedback.sendReply') }}
              </Button>
            </Form>
          </Card>
        </div>
      </LoadState>
    </Drawer>
  </AdminPage>
</template>
