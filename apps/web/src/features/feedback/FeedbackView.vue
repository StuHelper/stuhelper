<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { wikiFeedback } from '../wiki/paths'
import { useI18n } from 'vue-i18n'
import { MessageSquarePlus } from 'lucide-vue-next'
import { errorCode, useErrorText, useFormat } from '@stuhelper/vue-core'
import FeedbackAttachments from './FeedbackAttachments.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { useToast } from '../../shared/ui/toast'
import MeLayout from '../account/MeLayout.vue'
import {
  feedbackCategories,
  useCreateFeedbackTicket,
  useMyFeedbackDetail,
  useMyFeedbackTickets,
  useReplyMyFeedbackTicket,
  type FeedbackCategory,
} from './api'

const { t } = useI18n()
const format = useFormat()
const errorText = useErrorText()
const toast = useToast()

const pages = useMyFeedbackTickets()
const rows = computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? [])

const creating = ref(false)
const category = ref<FeedbackCategory>('general')
const subject = ref('')
const body = ref('')
const attachments = ref<{ id: string; name: string }[]>([])
const uploading = ref(false)

const createTicket = useCreateFeedbackTicket()
const selectedId = ref('')
const detail = useMyFeedbackDetail(() => selectedId.value)
type Reply = { body: string; files: { id: string; name: string }[]; uploading: boolean }
const drafts = reactive(new Map<string, Reply>())
function draft(id: string) {
  if (!drafts.has(id)) drafts.set(id, { body: '', files: [], uploading: false })
  return drafts.get(id)!
}
const reply = computed(() => draft(selectedId.value))
const replyMutation = useReplyMyFeedbackTicket()

const route = useRoute()
watch(() => route.query.ticket, (id) => {
  if (typeof id === 'string' && /^[a-zA-Z0-9-]{1,64}$/.test(id)) selectedId.value = id
}, { immediate: true })
watch(
  () => route.query,
  (query) => {
    const source = wikiFeedback(query)
    if (!source || creating.value || attachments.value.length || subject.value || body.value) return
    category.value = 'suggestion'
    subject.value = t('wiki.feedbackSubject', source)
    body.value = t('wiki.feedbackBody', source)
    creating.value = true
  },
  { immediate: true },
)

function stateTone(state: string) {
  if (state === 'resolved') return 'success'
  if (state === 'processing') return 'info'
  if (state === 'spam') return 'danger'
  return 'warning'
}

function submitNew() {
  if (uploading.value || !subject.value.trim() || !body.value.trim() || createTicket.isPending.value) return
  createTicket.mutate(
    {
      category: category.value,
      subject: subject.value.trim(),
      body: body.value.trim(),
      media_asset_ids: attachments.value.map((a) => a.id),
    },
    {
      onSuccess: (res) => {
        creating.value = false
        subject.value = ''
        body.value = ''
        attachments.value = []
        selectedId.value = res.id
        toast(t('feedback.submitted'))
      },
    },
  )
}

const replying = computed(() => replyMutation.variables.value?.id === selectedId.value && replyMutation.isPending.value)
function submitReply() {
  const id = selectedId.value
  const current = reply.value
  const text = current.body
  if (!id || !text.trim() || current.uploading || replyMutation.isPending.value) return
  replyMutation.mutate(
    { id, body: text.trim(), media_asset_ids: current.files.map((item) => item.id) },
    {
      onSuccess: () => {
        if (current.body === text) {
          current.body = ''
          current.files = []
        }
        if (selectedId.value === id) toast(t('feedback.replied'))
      },
    },
  )
}
</script>

<template>
  <MeLayout :title="t('me.helpFeedback')" :description="t('feedback.description')">
    <template #actions>
      <button class="btn btn-primary btn-sm" type="button" @click="creating = true">
        <MessageSquarePlus aria-hidden="true" />
        {{ t('feedback.newTicket') }}
      </button>
    </template>

    <PagedState
      :status="pages.error.value ? 'error' : pages.isPending.value ? 'loading' : 'ready'"
      :error="errorCode(pages.error.value)"
      :count="rows.length"
      :next="pages.data.value?.pages.at(-1)?.next_cursor ?? ''"
      :appending="pages.isFetchingNextPage.value"
      :append-error="pages.isFetchNextPageError.value"
      @more="pages.fetchNextPage()"
      @retry="pages.refetch()"
    >
      <template #empty>
        <EmptyState :icon="MessageSquarePlus" :text="t('feedback.empty')" />
      </template>
      <ul class="group">
        <li v-for="item in rows" :key="item.id">
          <button
            class="group-row ticket-btn"
            type="button"
            @click="selectedId = item.id"
          >
            <span class="group-body">
              <span class="group-title row">
                <bdi>{{ item.subject }}</bdi>
                <StatusTag :tone="stateTone(item.state)">
                  {{ t('feedback.states.' + item.state) }}
                </StatusTag>
              </span>
              <span class="group-detail">
                {{ item.ticket_no }} · {{ t('feedback.categories.' + item.category) }} ·
                {{ format.dateTime(item.updated_at) }}
              </span>
            </span>
          </button>
        </li>
      </ul>
    </PagedState>

    <SheetDialog
      :open="creating"
      :title="t('feedback.newTicket')"
      @close="!createTicket.isPending.value && (creating = false)"
    >
      <form class="stack" @submit.prevent="submitNew">
        <fieldset class="stack create-fields" :disabled="createTicket.isPending.value">
        <label class="field">
          <span class="field-label">{{ t('feedback.category') }}</span>
          <AppSelect
            class="select"
            :disabled="createTicket.isPending.value"
            :model-value="category"
            @update:model-value="
              category = feedbackCategories.find((c) => c === $event) ?? 'general'
            "
          >
            <option v-for="c in feedbackCategories" :key="c" :value="c">
              {{ t('feedback.categories.' + c) }}
            </option>
          </AppSelect>
        </label>
        <label class="field">
          <span class="field-label">{{ t('feedback.subject') }}</span>
          <input v-model="subject" class="input" name="subject" maxlength="200" required />
        </label>
        <label class="field">
          <span class="field-label">{{ t('feedback.body') }}</span>
          <textarea v-model="body" class="textarea" name="body" rows="5" maxlength="20000" required />
        </label>
        <FeedbackAttachments v-model="attachments" v-model:uploading="uploading" :disabled="createTicket.isPending.value" />
        </fieldset>
        <p v-if="createTicket.error.value" class="notice notice-error" role="alert">
          {{ errorText(createTicket.error.value) }}
        </p>
        <div class="form-actions">
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="createTicket.isPending.value || uploading || !subject.trim() || !body.trim()"
          >
            {{ t('common.submit') }}
          </button>
        </div>
      </form>
    </SheetDialog>

    <SheetDialog
      :open="!!selectedId"
      :title="detail.data.value?.subject || t('feedback.detailTitle')"
      @close="selectedId = ''"
    >
      <div v-if="detail.data.value && detail.data.value.id === selectedId" :key="selectedId" class="stack">
        <div class="row">
          <span class="mono small">{{ detail.data.value.ticket_no }}</span>
          <StatusTag :tone="stateTone(detail.data.value.state)">
            {{ t('feedback.states.' + detail.data.value.state) }}
          </StatusTag>
        </div>
        <ol class="stack messages">
          <li
            v-for="msg in detail.data.value.messages"
            :key="msg.id"
            class="card stack-sm"
            :class="msg.direction === 'outbound' ? 'msg-staff' : ''"
          >
            <div class="row-between small subtle">
              <strong>{{
                msg.direction === 'outbound' ? t('feedback.staffReply') : t('feedback.yourMessage')
              }}</strong>
              <time :datetime="msg.created_at">{{ format.dateTime(msg.created_at) }}</time>
            </div>
            <p class="prewrap" dir="auto">{{ msg.body }}</p>
            <div v-if="msg.attachments.length" class="row">
              <span v-for="att in msg.attachments" :key="att.id" class="tag">
                {{ att.filename }}
              </span>
            </div>
          </li>
        </ol>
        <form
          v-if="detail.data.value.state !== 'resolved' && detail.data.value.state !== 'spam'"
          class="stack-sm"
          @submit.prevent="submitReply"
        >
          <textarea
            v-model="reply.body" :disabled="replying"
            class="textarea"
            rows="3"
            maxlength="20000"
            :placeholder="t('feedback.replyPlaceholder')"
            required
          />
          <FeedbackAttachments :key="selectedId" v-model="reply.files" v-model:uploading="reply.uploading" :disabled="replying" />
          <p v-if="replyMutation.variables.value?.id === selectedId && replyMutation.error.value" class="notice notice-error" role="alert">
            {{ errorText(replyMutation.error.value) }}
          </p>
          <div class="form-actions">
            <button
              class="btn btn-primary btn-sm"
              type="submit"
              :disabled="replyMutation.isPending.value || reply.uploading || !reply.body.trim()"
            >
              {{ t('feedback.sendReply') }}
            </button>
          </div>
        </form>
      </div>
      <ErrorNotice
        v-else-if="detail.error.value"
        :code="errorCode(detail.error.value)"
        @retry="detail.refetch()"
      />
      <p v-else class="skeleton"><span aria-hidden="true" /></p>
    </SheetDialog>
  </MeLayout>
</template>

<style scoped>
.ticket-btn { width: 100%; border: 0; background: none; text-align: start; font: inherit; color: inherit; cursor: pointer; }
.create-fields { min-inline-size: 0; margin: 0; padding: 0; border: 0; }
.messages { list-style: none; padding: 0; margin: 0; }
.msg-staff { border-inline-start: 3px solid var(--accent-fill); }
</style>
