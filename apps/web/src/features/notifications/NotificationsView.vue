<script setup lang="ts">
import {
  Bell,
  Check,
  CheckCheck,
  ClipboardCheck,
  MessageCircleHeart,
  Settings,
  ShieldCheck,
  Trash2,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { errorCode, isolate, useFormat } from '@stuhelper/vue-core'
import { usePageFilters } from '../../shared/pageFilters'
import ChipScroller from '../../shared/ui/ChipScroller.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import ErrorNotice from '../../shared/ui/ErrorNotice.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import { useToast } from '../../shared/ui/toast'
import MeLayout from '../account/MeLayout.vue'
import NotificationPreferences from './NotificationPreferences.vue'
import {
  boxes,
  useDeleteNotification,
  useMarkAllRead,
  useMarkRead,
  useNotificationRoute,
  useNotifications,
  useUnreadCount,
  type Notification,
} from './api'

const { t } = useI18n()
const router = useRouter()
const destination = useNotificationRoute()
const format = useFormat()
const toast = useToast()
const preferences = ref(false)
const looks = {
  interaction: { icon: MessageCircleHeart, tile: 'var(--c-pink)' },
  review: { icon: ClipboardCheck, tile: 'var(--c-orange)' },
  verification: { icon: ShieldCheck, tile: 'var(--c-green)' },
  system: { icon: Bell, tile: 'var(--c-blue)' },
}
const { values, replace } = usePageFilters(['box', 'unread_only'], { defaults: { box: 'all' } })
const box = computed(() => boxes.find((name) => name === values.value.box) ?? 'all')
const activeBox = computed(() => (box.value === 'all' ? undefined : box.value))
const unreadOnly = computed(() => values.value.unread_only === 'true')
const summary = useUnreadCount()
const count = (name: (typeof boxes)[number]) =>
  (name === 'all' ? summary.data.value?.count : summary.data.value?.by_box[name]) ?? 0
const {
  data,
  isPending,
  error,
  refetch,
  isFetching,
  dataUpdatedAt,
  hasNextPage,
  isFetchNextPageError, isFetchingNextPage,
  fetchNextPage,
} = useNotifications(() => ({ box: activeBox.value, unread_only: unreadOnly.value }))
const rows = computed(() => data.value?.pages.flatMap((p) => p.items) ?? [])
const entries = computed(() => rows.value.map((item) => ({ item, linked: !!destination(item) })))
const hasUnread = computed(() => rows.value.some((item) => !item.read_at))
const mark = useMarkRead()
const markAll = useMarkAllRead()
const remove = useDeleteNotification()
const writing = computed(
  () => mark.isPending.value || markAll.isPending.value || remove.isPending.value,
)
// Follow deliveries while the inbox stays open. Local writes already invalidate the list.
watch(summary.data, (next, previous) => {
  if (!next || !previous || !data.value || writing.value) return
  const selected = activeBox.value
  const countChanged = selected
    ? next.by_box[selected] !== previous.by_box[selected]
    : boxes.some((name) => name !== 'all' && next.by_box[name] !== previous.by_box[name])
  const hasUnreadInView = selected ? next.by_box[selected] > 0 : next.count > 0
  if (countChanged || (hasUnreadInView && next.latest_updated_at !== previous.latest_updated_at)) {
    void refetch()
  }
})
// A newer list can reveal deliveries or reads from another tab before the next poll.
let lastReconciledListAt = 0
// A filter change can precede the query update and still expose the previous box's rows.
watch(
  [dataUpdatedAt, summary.dataUpdatedAt, isFetching, summary.isFetching, writing],
  ([listAt, summaryAt]) => {
    if (writing.value || isPending.value || isFetching.value || error.value || !data.value) return
    if (summary.isFetching.value || !summary.data.value) return
    if (summaryAt <= 0 || summaryAt >= listAt || lastReconciledListAt === listAt) return

    let visibleUnread = 0
    const visibleByBox = { interaction: 0, review: 0, verification: 0, system: 0 }
    for (const item of rows.value) {
      if (item.read_at) continue
      visibleUnread++
      if (box.value === 'all') visibleByBox[item.box]++
    }
    // Until the last page, visible counts are only lower bounds.
    const mismatch = (visible: number, cached: number) =>
      hasNextPage.value ? visible > cached : visible !== cached
    if (
      mismatch(visibleUnread, count(box.value)) ||
      (box.value === 'all' &&
        boxes.some((name) => name !== 'all' && mismatch(visibleByBox[name], count(name))))
    ) {
      lastReconciledListAt = listAt
      void summary.refetch()
    }
  },
  { immediate: true, flush: 'post' },
)
const failure = ref<unknown>()
watch([box, unreadOnly], () => {
  failure.value = undefined
})
const onError = (error: unknown) => {
  if (error instanceof DOMException && error.name === 'AbortError') return
  failure.value = error
}
function read(id: string, open = false) {
  const item = rows.value.find((row) => row.id === id)
  if (!item || writing.value) return
  const visit = () => {
    if (!open) return
    // Visibility and route permissions can change while the read receipt is pending.
    const current = rows.value.find((row) => row.id === id)
    const to = current && destination(current)
    if (to) void router.push(to)
  }
  failure.value = undefined
  if (item.read_at) visit()
  else mark.mutate(id, { onSuccess: visit, onError })
}
function readAll() {
  failure.value = undefined
  markAll.mutate(
    { box: activeBox.value },
    { onError, onSuccess: () => toast(t('notifications.allRead')) },
  )
}
function deleteItem(item: Notification) {
  failure.value = undefined
  remove.mutate(item.id, { onError, onSuccess: () => toast(t('notifications.deleted')) })
}
function roleDetails({ params }: Notification) {
  const scope = (value: string) => (value === '*' ? t('common.all') : isolate(value))
  return [
    params.role_code && t('notifications.role', { role: isolate(params.role_code) }),
    params.school && t('notifications.school', { school: scope(params.school) }),
    params.module && t('notifications.module', { module: scope(params.module) }),
  ]
    .filter(Boolean)
    .join(' · ')
}
</script>

<template>
  <MeLayout :title="t('notifications.title')">
    <template #actions>
      <button
        type="button"
        class="btn btn-sm"
        :disabled="writing || (!count(box) && !hasUnread)"
        @click="readAll"
      >
        <CheckCheck aria-hidden="true" />{{ t('notifications.readAll') }}
      </button>
      <button type="button" class="btn btn-sm" @click="preferences = true">
        <Settings aria-hidden="true" />{{ t('notifications.preferences.title') }}
      </button>
    </template>
    <div class="filters">
      <ChipScroller :label="t('notifications.boxesLabel')" :active="box">
        <button
          v-for="name in boxes"
          :key="name"
          type="button"
          class="d-chip"
          :aria-pressed="box === name"
          @click="replace({ box: name })"
        >
          {{ t('notifications.boxes.' + name) }}
          <span
            v-if="count(name)"
            class="num"
            :aria-label="t('notifications.unreadCount', { count: format.number(count(name)) })"
            >{{ format.number(count(name)) }}</span
          >
        </button>
      </ChipScroller>
      <label class="check switch">
        <input
          type="checkbox"
          role="switch"
          name="unread_only"
          :checked="unreadOnly"
          @change="replace({ unread_only: unreadOnly ? '' : 'true' })"
        />
        <span>{{ t('notifications.unreadOnly') }}</span>
      </label>
    </div>
    <ErrorNotice
      v-if="summary.error.value"
      :code="errorCode(summary.error.value)"
      @retry="summary.refetch()"
    />
    <ErrorNotice v-if="failure" :code="errorCode(failure)" :retryable="false" />
    <PagedState
      :status="error ? 'error' : isPending ? 'loading' : 'ready'"
      :error="errorCode(error)"
      :count="rows.length"
      :next="data?.pages.at(-1)?.next_cursor ?? ''"
      :appending="isFetchingNextPage"
      :append-error="isFetchNextPageError"
      @more="fetchNextPage()"
      @retry="refetch()"
    >
      <template #empty>
        <EmptyState
          :icon="Bell"
          :text="t(unreadOnly ? 'notifications.caughtUp' : 'notifications.empty')"
        />
      </template>
      <ul class="group">
        <li
          v-for="{ item, linked } in entries"
          :key="item.id"
          class="group-row has-icon notification-row"
        >
          <button
            class="note"
            type="button"
            :disabled="writing || (!linked && !!item.read_at)"
            :title="!linked && !item.read_at ? t('notifications.markRead') : undefined"
            @click="read(item.id, linked)"
          >
            <span class="icon-tile" :style="{ '--tile': looks[item.box].tile }">
              <component :is="looks[item.box].icon" aria-hidden="true" />
            </span>
            <span class="group-body">
              <span class="group-title" :class="{ unread: !item.read_at }">
                <span v-if="!item.read_at" class="dot"
                  ><span class="visually-hidden">{{ t('notifications.unreadMark') }}</span></span
                >
                {{ t('notifications.' + item.title_key) }}
              </span>
              <span
                v-if="item.kind === 'interaction' && item.actor_count > 1"
                class="group-detail"
                >{{ t('notifications.count', { count: format.number(item.actor_count) }) }}</span
              >
              <bdi
                v-if="item.target_status !== 'unavailable' && item.target_title"
                class="group-detail"
                >{{ item.target_title }}</bdi
              >
              <span v-if="item.reason_code" class="group-detail">{{
                t('violation.receipt', {
                  name: t('violation.categories.' + item.reason_code + '.name'),
                })
              }}</span>
              <span v-if="item.target_kind === 'role_binding'" class="group-detail">{{
                roleDetails(item)
              }}</span>
              <StatusTag v-if="item.target_status === 'owner_only'" tone="info">{{
                t(linked ? 'notifications.ownerOnly' : 'notifications.ownerOnlyStatus')
              }}</StatusTag>
              <StatusTag v-else-if="item.target_status === 'unavailable'">{{
                t('notifications.unavailable')
              }}</StatusTag>
              <time class="subtle" :datetime="item.updated_at">{{
                format.dateTime(item.updated_at)
              }}</time>
            </span>
          </button>
          <div class="note-actions">
            <button
              v-if="!item.read_at"
              class="btn btn-icon"
              type="button"
              :aria-label="t('notifications.markRead')"
              :title="t('notifications.markRead')"
              :disabled="writing"
              @click="read(item.id)"
            >
              <Check aria-hidden="true" />
            </button>
            <button
              class="btn btn-icon"
              type="button"
              :aria-label="t('notifications.delete')"
              :title="t('notifications.delete')"
              :disabled="writing"
              @click="deleteItem(item)"
            >
              <Trash2 aria-hidden="true" />
            </button>
          </div>
        </li>
      </ul>
    </PagedState>
    <NotificationPreferences v-if="preferences" @close="preferences = false" />
  </MeLayout>
</template>

<style scoped>
.filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  min-width: 0;
}
.filters .switch {
  gap: 0.625rem;
}
.num {
  display: inline-block;
  margin-inline-start: 0.375rem;
  padding-inline: 0.375rem;
  border-radius: var(--pill);
  background: var(--badge-fill);
  color: white;
  font-variant-numeric: tabular-nums;
}
.notification-row {
  gap: 0.5rem;
}
.note {
  display: flex;
  align-items: flex-start;
  gap: 0.875rem;
  flex: 1;
  min-width: 0;
  padding: 0.375rem 0;
  text-align: start;
  background: none;
  border: 0;
  font: inherit;
  color: inherit;
}
.note:enabled {
  cursor: pointer;
}
.note:enabled:hover .group-title {
  color: var(--accent);
}
.note .group-body {
  gap: 0.375rem;
  overflow-wrap: anywhere;
}
.unread {
  font-weight: 650;
}
.dot {
  display: inline-block;
  width: 0.5rem;
  height: 0.5rem;
  margin-inline-end: 0.375rem;
  border-radius: 50%;
  background: var(--accent-fill);
  vertical-align: 0.125rem;
}
.note-actions {
  display: flex;
  gap: 0.25rem;
}
.note-actions .btn-icon {
  color: var(--label-2);
}
@media (max-width: 480px) {
  .note-actions {
    flex-direction: column;
  }
  .notification-row {
    padding-inline: 0.75rem;
  }
  .note {
    gap: 0.625rem;
  }
}
</style>
