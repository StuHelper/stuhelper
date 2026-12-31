<script setup lang="ts">
import { retryPages } from '../../shared/editing'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Alert,
  Button,
  Descriptions,
  DescriptionsItem,
  Drawer,
  Input,
  Select,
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
type UserItem = Schema['AdminUserItem']

const { t } = useI18n()
const format = useFormat()
const errorText = useErrorText()
const { principal, client, sessionEpoch } = useRuntime()

const q = ref('')
const status = ref<'' | UserItem['status']>('')
const debouncedQ = useDebouncedValue(() => q.value, { resetOn: () => [status.value] })

const pages = useScopedPages<Schema['AdminUserPage']>({
  name: 'admin-users',
  args: () => ({ q: debouncedQ.value, status: status.value }),
  load: async (api, cursor) =>
    (
      await api().GET('/api/v1/admin/users', {
        params: {
          query: {
            q: debouncedQ.value || undefined,
            status: (status.value || undefined) as UserItem['status'] | undefined,
            cursor,
            limit: 20,
          },
        },
      })
    ).data!,
})

const rows = computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? [])
const selectedId = ref('')
const reason = ref('')
const canReadSessions = computed(() => hasPermission(principal.value, 'sessions.read', true))
const canManageSessions = computed(() => hasPermission(principal.value, 'sessions.manage', true))

const detail = useScopedQuery(
  'admin-user-detail',
  async (api) => {
    if (!selectedId.value) return null
    return (
      await api().GET('/api/v1/admin/users/{id}', { params: { path: { id: selectedId.value } } })
    ).data!
  },
  () => selectedId.value,
)

const sessions = useScopedQuery(
  'admin-user-sessions',
  async (api) => {
    if (!selectedId.value || !canReadSessions.value) return []
    return (
      await api().GET('/api/v1/admin/users/{id}/sessions', {
        params: { path: { id: selectedId.value } },
      })
    ).data!
  },
  () => [selectedId.value, canReadSessions.value],
)

const revokeOne = useScopedMutation<{ userId: string; sessionId: string; reason?: string }>(
  async (http, input) => {
    const epoch = sessionEpoch.value
    await http.api().DELETE('/api/v1/admin/users/{id}/sessions/{session_id}', {
      params: { path: { id: input.userId, session_id: input.sessionId } },
      body: { reason: input.reason },
    })
    await Promise.all([
      client.invalidateQueries({ queryKey: ['admin-user-sessions', epoch] }),
      client.invalidateQueries({ queryKey: ['admin-user-detail', epoch] }),
    ])
  },
)

const revokeAll = useScopedMutation<{ userId: string; reason?: string }>(async (http, input) => {
  const epoch = sessionEpoch.value
  await http.api().POST('/api/v1/admin/users/{id}/sessions/revoke-all', {
    params: { path: { id: input.userId } },
    body: { reason: input.reason },
  })
  await Promise.all([
    client.invalidateQueries({ queryKey: ['admin-user-sessions', epoch] }),
    client.invalidateQueries({ queryKey: ['admin-user-detail', epoch] }),
  ])
})

watch(selectedId, () => {
  reason.value = ''
  revokeOne.reset()
  revokeAll.reset()
})

const columns = computed(() => [
  { key: 'user', title: t('users.username') },
  { key: 'status', title: t('page.common.status') },
  { dataIndex: 'preferred_school', title: t('users.school') },
  { key: 'created', title: t('users.createdAt') },
  { key: 'actions', title: t('page.common.operation') },
])

const revoking = computed(() => revokeOne.isPending.value || revokeAll.isPending.value)
const canRevoke = computed(() => canManageSessions.value && !revoking.value &&
  !sessions.error.value && !!sessions.data.value?.length && (!!principal.value?.is_super_admin || !!reason.value.trim()))
const sessionTime = (date: string) => format.value.dateTime(date, { dateStyle: 'medium', timeStyle: 'medium' })
const sessionLabel = (item: Schema['AdminUserSession'], index: number) =>
  ['#' + (index + 1), item.client_kind, item.device_label || t('page.common.notProvided'), sessionTime(item.created_at)].join(' · ')
function revoke(index?: number) {
  if (!canRevoke.value || !sessions.data.value || !detail.data.value) return
  const input = { userId: selectedId.value, reason: reason.value.trim() || undefined }
  const item = index != null ? sessions.data.value[index] : undefined
  const done = () => { if (selectedId.value === input.userId) reason.value = '' }
  if (index == null) {
    revokeAll.mutate(input, { onSuccess: done })
  } else if (item) {
    revokeOne.mutate({ ...input, sessionId: item.id }, { onSuccess: done })
  }
}

const statuses: UserItem['status'][] = ['active', 'closing', 'disabled']
</script>

<template>
  <AdminPage :title="t('users.title')" :description="t('users.description')">
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <Input
        v-model:value="q"
        class="sm:w-80!"
        allow-clear
        :maxlength="128"
        :placeholder="t('users.searchPlaceholder')"
      />
      <Select
        v-model:value="status"
        class="min-w-36"
        :options="[
          { value: '', label: t('page.common.all') },
          ...statuses.map((s) => ({ value: s, label: t('users.states.' + s) })),
        ]"
      />
    </div>

    <LoadState
      :status="pages.error.value ? 'error' : pages.data.value ? 'ready' : 'loading'"
      :error="pages.error.value ? errorCode(pages.error.value) : ''"
      :empty="!rows.length"
      retain-rows
      @retry="retryPages(pages)"
    >
      <Table
        :columns="columns"
        :data-source="rows"
        row-key="id"
        :pagination="false"
        size="middle"
        :scroll="{ x: 760 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'user'">
            <strong>{{ record.display_name }}</strong>
            <span class="ms-2 text-muted-foreground">@{{ record.username }}</span>
          </template>
          <Tag v-else-if="column.key === 'status'" :color="stateColor(record.status)">
            {{ t('users.states.' + record.status) }}
          </Tag>
          <template v-else-if="column.key === 'created'">
            {{ format.dateTime(record.created_at) }}
          </template>
          <Button
            v-else-if="column.key === 'actions'"
            type="link"
            @click="selectedId = record.id"
          >
            {{ t('users.inspect') }}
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
      :title="detail.data.value ? `@${detail.data.value.username}` : t('users.detailTitle')"
      :width="640"
      @close="!revoking && (selectedId = '')"
    >
      <LoadState
        :status="detail.error.value ? 'error' : detail.data.value ? 'ready' : 'loading'"
        :error="detail.error.value ? errorCode(detail.error.value) : ''"
        @retry="detail.refetch()"
      >
        <div v-if="detail.data.value" class="flex flex-col gap-4">
          <Descriptions bordered size="small" :column="2">
            <DescriptionsItem :label="t('users.displayName')">
              {{ detail.data.value.display_name }}
            </DescriptionsItem>
            <DescriptionsItem :label="t('page.common.status')">
              <Tag :color="stateColor(detail.data.value.status)">
                {{ t('users.states.' + detail.data.value.status) }}
              </Tag>
            </DescriptionsItem>
            <DescriptionsItem :label="t('users.reviews')">
              {{ detail.data.value.review_count }}
            </DescriptionsItem>
            <DescriptionsItem :label="t('users.resources')">
              {{ detail.data.value.resource_count }}
            </DescriptionsItem>
            <DescriptionsItem :label="t('users.posts')">
              {{ detail.data.value.post_count }}
            </DescriptionsItem>
            <DescriptionsItem :label="t('users.activeSessions')">
              {{ detail.data.value.active_session_count }}
            </DescriptionsItem>
          </Descriptions>

          <LoadState v-if="canReadSessions"
            :status="sessions.error.value ? 'error' : sessions.isPending.value ? 'loading' : 'ready'"
            :empty="!sessions.data.value?.length" :error="errorCode(sessions.error.value)" @retry="sessions.refetch()">
            <div class="flex items-center justify-between">
              <h3 class="m-0 text-base font-semibold">{{ t('users.sessionsTitle') }}</h3>
              <Button
                v-if="canManageSessions && (sessions.data.value?.length ?? 0) > 0"
                danger
                size="small"
                :loading="revokeAll.isPending.value"
                :disabled="!canRevoke"
                @click="revoke()"
              >
                {{ t('users.revokeAllSessions') }}
              </Button>
            </div>
            <ReasonInput v-if="canManageSessions" v-model="reason" />
            <Alert
              v-if="revokeOne.error.value || revokeAll.error.value"
              type="error"
              :message="errorText(revokeOne.error.value ?? revokeAll.error.value)"
            />
            <div v-for="(item, index) in sessions.data.value" :key="item.id" class="grid gap-2 rounded-lg border p-3 [overflow-wrap:anywhere]">
              <strong>{{ sessionLabel(item, index) }}</strong>
              <div>{{ t('users.sessionExpiresAt') }} · {{ sessionTime(item.expires_at) }}</div>
              <Button v-if="canManageSessions" danger size="small" :disabled="!canRevoke" @click="revoke(index)">
                {{ t('users.revokeSession') }}
              </Button>
            </div>
          </LoadState>
        </div>
      </LoadState>
    </Drawer>
  </AdminPage>
</template>
