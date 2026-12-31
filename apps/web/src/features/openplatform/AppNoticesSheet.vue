<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { components } from '@stuhelper/client-core'
import { useScopedPages, useScopedMutation, useFormat, errorCode } from '@stuhelper/vue-core'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import type { OAuthApp } from './api'

const props = defineProps<{ app: OAuthApp }>()
const emit = defineEmits<{ close: [] }>()
const { t, te } = useI18n()
const format = useFormat()
type Schema = components['schemas']
type Ack = Schema['AcknowledgeNoticeBody']
const notes = ref<Record<string, string>>({})
const notices = useScopedPages<Schema['DeletionNoticePage']>({
  name: 'openplatform-deletion-notices',
  args: () => props.app.id,
  load: async (api, cursor) => (await api().GET('/api/v1/me/developer-apps/{id}/notices', {
    params: { path: { id: props.app.id }, query: { cursor, limit: 20 } },
  })).data!,
})
const rows = computed(() => notices.data.value?.pages.flatMap((page) => page.items) ?? [])
const acknowledge = useScopedMutation<{ notice_id: string; body: Ack }>(
  async (http, { notice_id, body }) => {
    await http.api().POST('/api/v1/me/developer-apps/{id}/notices/{notice_id}/acknowledge', {
      params: { path: { id: props.app.id, notice_id } }, body,
    })
    delete notes.value[notice_id]
    await notices.refetch()
  },
)
function transitions(status: Schema['DeletionNotice']['acknowledgement']): Ack['acknowledgement'][] {
  switch (status) {
    case 'pending': return ['received', 'deleted']
    case 'received': return ['retention_exception', 'deleted']
    case 'retention_exception': return ['deleted']
    default: return []
  }
}
</script>

<template>
  <SheetDialog open :title="t('openPlatform.notices.title')" :description="app.name" @close="emit('close')">
    <div class="op-stack">
      <ErrorNotice v-if="notices.error.value" :code="errorCode(notices.error.value)" @retry="notices.refetch()" />
      <p v-else-if="notices.isPending.value">{{ t('common.loading') }}</p>
      <p v-else-if="!rows.length">{{ t('openPlatform.notices.empty') }}</p>
      <article v-for="item in rows" :key="item.id" class="card op-card">
        <div class="op-meta">
          <strong>{{ t('openPlatform.notices.' + item.acknowledgement) }}</strong>
          <span>{{ format.dateTime(item.created_at) }}</span>
          <bdi>{{ item.reason }}</bdi>
        </div>
        <code class="wrap" dir="ltr">{{ item.user_ref }}</code>
        <div class="op-meta">
          <span v-for="scope in item.scopes" :key="scope" class="tag">
            {{ te('openPlatform.scopes.' + scope) ? t('openPlatform.scopes.' + scope) : scope }}
          </span>
        </div>
        <p v-if="item.acknowledged_at">{{ format.dateTime(item.acknowledged_at) }} · {{ item.ack_note }}</p>
        <template v-if="item.acknowledgement !== 'deleted'">
          <label class="field">
            {{ t('openPlatform.notices.note') }}
            <input v-model="notes[item.id]" class="input" maxlength="500" :disabled="acknowledge.isPending.value" />
          </label>
          <div class="op-actions">
            <button
              v-for="acknowledgement in transitions(item.acknowledgement)"
              :key="acknowledgement"
              class="btn btn-sm"
              type="button"
              :disabled="acknowledge.isPending.value"
              @click="acknowledge.mutate({ notice_id: item.id, body: { acknowledgement, ack_note: notes[item.id]?.trim() || undefined } })"
            >
              {{ t('openPlatform.notices.' + acknowledgement) }}
            </button>
          </div>
        </template>
        <ErrorNotice
          v-if="acknowledge.error.value && acknowledge.variables.value?.notice_id === item.id"
          :code="errorCode(acknowledge.error.value)"
          @retry="acknowledge.variables.value && !acknowledge.isPending.value && acknowledge.mutate(acknowledge.variables.value)"
        />
      </article>
      <button v-if="notices.hasNextPage.value" class="btn" :disabled="notices.isFetching.value" @click="notices.fetchNextPage()">
        {{ t('common.loadMore') }}
      </button>
    </div>
  </SheetDialog>
</template>
