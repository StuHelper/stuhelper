<script setup lang="ts">
import { askConfirm } from '../../shared/ui/confirm'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Megaphone, Trash2 } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useFormat } from '@stuhelper/vue-core'
import { useToast } from '../../shared/ui/toast'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import { useCreateAnnouncement, useDeleteAnnouncement, useGroupAnnouncements } from './api'

const props = defineProps<{ groupId: string; canManage: boolean }>()

const { t } = useI18n()
const toast = useToast()
const format = useFormat()

const announcements = useGroupAnnouncements(
  () => props.groupId,
  () => true,
)
const rows = computed(() => announcements.data.value?.pages.flatMap((p) => p.items) ?? [])
const nextCursor = computed(() => {
  const pages = announcements.data.value?.pages
  return pages?.[pages.length - 1]?.next_cursor ?? ''
})

const announceMut = useCreateAnnouncement()
const deleteMut = useDeleteAnnouncement()
async function confirmDelete(id: string, announcementId: string, title: string) {
  if (await askConfirm(`${t('groups.deleteAction')} · ${title}`, t('groups.deleteAction')))
    deleteMut.mutate({ id, announcementId })
}

const open = ref(false)
const form = ref({ title: '', body: '', pinned: false })

function openCreate() {
  announceMut.reset()
  form.value = { title: '', body: '', pinned: false }
  open.value = true
}

const onCreated = () => {
  open.value = false
  form.value = { title: '', body: '', pinned: false }
  toast(t('groups.announcementCreated'))
}

function submit() {
  if (announceMut.isPending.value) return
  announceMut.mutate(
    {
      id: props.groupId,
      title: form.value.title.trim(),
      body: form.value.body.trim(),
      pinned: form.value.pinned,
    },
    { onSuccess: onCreated },
  )
}

function retryCreate() {
  const vars = announceMut.variables.value
  if (vars && !announceMut.isPending.value) announceMut.mutate(vars, { onSuccess: onCreated })
}

function retryDelete() {
  const vars = deleteMut.variables.value
  if (vars && !deleteMut.isPending.value) deleteMut.mutate(vars)
}
</script>

<template>
  <section class="list-stack">
    <div v-if="canManage" class="tools">
      <button class="btn btn-primary" type="button" @click="openCreate">
        <Megaphone aria-hidden="true" />{{ t('groups.newAnnouncement') }}
      </button>
    </div>
    <MutationNotice
      :busy="deleteMut.isPending.value"
      :error="deleteMut.error.value ? errorCode(deleteMut.error.value) : ''"
      :uncertain="Boolean(deleteMut.error.value) && isUncertainMutation(deleteMut.error.value)"
      @retry="retryDelete"
    />
    <PagedState
      :status="
        announcements.error.value ? 'error' : announcements.isPending.value ? 'loading' : 'ready'
      "
      :error="announcements.error.value ? errorCode(announcements.error.value) : ''"
      :count="rows.length"
      :next="nextCursor"
      :appending="announcements.isFetchingNextPage.value"
      :append-error="announcements.isFetchNextPageError.value"
      :empty-text="t('groups.emptyAnnouncements')"
      @retry="announcements.refetch()"
      @more="announcements.fetchNextPage()"
    >
      <div class="list-stack">
        <article v-for="a in rows" :key="a.id" class="card group-card">
          <div class="item-row">
            <div class="group-meta">
              <strong>{{ a.title }}</strong>
              <StatusTag v-if="a.pinned" tone="info">{{ t('groups.pinned') }}</StatusTag>
            </div>
            <button
              v-if="canManage"
              class="btn btn-sm"
              type="button"
              :disabled="deleteMut.isPending.value"
              @click="confirmDelete(groupId, a.id, a.title)"
            >
              <Trash2 aria-hidden="true" />{{ t('groups.deleteAction') }}
            </button>
          </div>
          <p class="body">{{ a.body }}</p>
          <span class="small muted">
            {{ a.author_display_name || a.author_username || t('common.unknown') }} ·
            {{ format.date(a.created_at) }}
          </span>
        </article>
      </div>
    </PagedState>

    <SheetDialog
      :open="open"
      :title="t('groups.newAnnouncement')"
      @close="!announceMut.isPending.value && (open = false)"
    >
      <form class="group-form-stack" @submit.prevent="submit">
        <fieldset class="group-form-stack" :disabled="announceMut.isPending.value">
          <label class="field">
            <span class="field-label">{{ t('groups.fields.announcementTitle') }}</span>
            <input
              v-model="form.title"
              class="input"
              name="announcement-title"
              required
              maxlength="120"
            />
          </label>
          <label class="field">
            <span class="field-label">{{ t('groups.fields.announcementBody') }}</span>
            <textarea
              v-model="form.body"
              class="input"
              name="announcement-body"
              rows="4"
              required
              maxlength="4000"
            />
          </label>
          <label class="tools">
            <input v-model="form.pinned" type="checkbox" />
            <span>{{ t('groups.pinAnnouncement') }}</span>
          </label>
        </fieldset>
        <MutationNotice
          :busy="announceMut.isPending.value"
          :error="announceMut.error.value ? errorCode(announceMut.error.value) : ''"
          :uncertain="Boolean(announceMut.error.value) && isUncertainMutation(announceMut.error.value)"
          @retry="retryCreate"
        />
        <button
          class="btn btn-primary"
          type="submit"
          :disabled="announceMut.isPending.value || !form.title.trim() || !form.body.trim()"
        >
          {{ t('groups.publishAnnouncement') }}
        </button>
      </form>
    </SheetDialog>
  </section>
</template>
