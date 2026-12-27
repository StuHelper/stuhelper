<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { wikiFeedback } from '../wiki/paths'
import { useI18n } from 'vue-i18n'
import { MessageSquarePlus, Paperclip, X } from 'lucide-vue-next'
import { errorCode, useErrorText, useFormat } from '@stuhelper/vue-core'
import { useUploadSession } from '../../shared/composables/upload'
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
const uploader = useUploadSession()

const pages = useMyFeedbackTickets()
const rows = computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? [])

const creating = ref(false)
const category = ref<FeedbackCategory>('general')
const subject = ref('')
const body = ref('')
const attachments = ref<{ id: string; name: string }[]>([])
const uploading = ref(false)
const uploadError = ref('')

const createTicket = useCreateFeedbackTicket()
const selectedId = ref('')
const detail = useMyFeedbackDetail(() => selectedId.value)
const replyBody = ref('')
const replyMutation = useReplyMyFeedbackTicket()

const route = useRoute()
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

async function onPickFile(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || attachments.value.length >= 5) return
  uploadError.value = ''
  uploading.value = true
  try {
    uploader.start()
    const res = await uploader.upload(
      '',
      file,
      { purpose: 'feedback_attachment', filename: file.name, declared_size: file.size },
      () => {},
    )
    if (res.asset_id) attachments.value.push({ id: res.asset_id, name: file.name })
  } catch (err) {
    uploadError.value = errorText(err)
  } finally {
    uploading.value = false
  }
}

function submitNew() {
  if (!subject.value.trim() || !body.value.trim() || createTicket.isPending.value) return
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

function submitReply() {
  if (!selectedId.value || !replyBody.value.trim() || replyMutation.isPending.value) return
  replyMutation.mutate(
    { id: selectedId.value, body: replyBody.value.trim() },
    {
      onSuccess: () => {
        replyBody.value = ''
        toast(t('feedback.replied'))
      },
    },
  )
}
</script>

<template>
  <MeLayout :title="t('feedback.title')" :description="t('feedback.description')">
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
        <label class="field">
          <span class="field-label">{{ t('feedback.category') }}</span>
          <AppSelect
            class="select"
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
        <div class="stack-sm">
          <label class="btn btn-sm attach-label">
            <Paperclip aria-hidden="true" />
            {{ t('feedback.addAttachment') }} ({{ attachments.length }}/5)
            <input
              type="file"
              class="visually-hidden"
              accept="image/*,application/pdf,text/plain"
              :disabled="uploading || attachments.length >= 5"
              @change="onPickFile"
            />
          </label>
          <p v-if="uploadError" class="notice notice-error small" role="alert">{{ uploadError }}</p>
          <ul v-if="attachments.length" class="row attach-list">
            <li v-for="att in attachments" :key="att.id" class="tag">
              <span>{{ att.name }}</span>
              <button
                type="button"
                class="icon-x"
                :aria-label="t('common.remove')"
                @click="attachments = attachments.filter((x) => x.id !== att.id)"
              >
                <X :size="14" />
              </button>
            </li>
          </ul>
        </div>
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
      <div v-if="detail.data.value" class="stack">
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
            v-model="replyBody"
            class="textarea"
            rows="3"
            maxlength="20000"
            :placeholder="t('feedback.replyPlaceholder')"
            required
          />
          <p v-if="replyMutation.error.value" class="notice notice-error" role="alert">
            {{ errorText(replyMutation.error.value) }}
          </p>
          <div class="form-actions">
            <button
              class="btn btn-primary btn-sm"
              type="submit"
              :disabled="replyMutation.isPending.value || !replyBody.trim()"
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
.attach-label { justify-self: start; cursor: pointer; }
.attach-list { flex-wrap: wrap; gap: 0.375rem; list-style: none; padding: 0; margin: 0; }
.icon-x { border: 0; background: none; color: inherit; padding: 0; margin-inline-start: 0.25rem; cursor: pointer; display: inline-flex; }
.messages { list-style: none; padding: 0; margin: 0; }
.msg-staff { border-inline-start: 3px solid var(--accent-fill); }
</style>
