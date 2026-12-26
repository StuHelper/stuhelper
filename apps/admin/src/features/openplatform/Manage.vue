<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Drawer, Input, InputNumber, Select, Space, Table, Tag } from 'ant-design-vue'
import { errorCode, useDebouncedValue, useErrorText, useFormat, useRuntime } from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { stateColor } from '../../shared/ui/state-color'
import {
  useAdminOAuthApps,
  useOverdueDeletionNotices,
  useUpdateAdminOAuthAppQuota,
  useUpdateAdminOAuthAppState,
  type AdminAppStateAction,
  type AdminOAuthApp,
} from './api'

const { t } = useI18n()
const format = useFormat()
const { sessionEpoch } = useRuntime()
const errorText = useErrorText()

const state = ref<'' | AdminOAuthApp['state']>('')
const q = ref('')
const reason = ref('')
const quotaDraft = ref(10000)
const overdueDays = ref(7)
const selected = ref<AdminOAuthApp>()

const searchQuery = useDebouncedValue(() => q.value, {
  resetOn: () => [state.value],
})

const query = computed(() => ({
  state: state.value || undefined,
  q: searchQuery.value || undefined,
}))

const pages = useAdminOAuthApps(() => query.value)
const rows = computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? [])
const transition = useUpdateAdminOAuthAppState()
const updateQuota = useUpdateAdminOAuthAppQuota()
const overdue = useOverdueDeletionNotices(() => overdueDays.value)

watch([() => JSON.stringify(query.value), sessionEpoch], () => (selected.value = undefined), {
  flush: 'sync',
})
watch(
  () => selected.value?.id,
  () => {
    reason.value = ''
    quotaDraft.value = selected.value?.daily_quota ?? 10000
    transition.reset()
    updateQuota.reset()
  },
  { flush: 'sync' },
)

const actions = computed<AdminAppStateAction[]>(() => {
  const item = selected.value
  if (!item) return []
  const list: AdminAppStateAction[] = []
  if (item.state === 'pending') list.push('approve')
  if (item.state === 'active') list.push('suspend')
  if (item.state === 'suspended') list.push('restore')
  if (item.state !== 'revoked') list.push('revoke')
  return list
})

function submit(action: AdminAppStateAction) {
  const item = selected.value
  if (!item || transition.isPending.value) return
  transition.mutate(
    {
      id: item.id,
      body: {
        action,
        reason: reason.value.trim() || undefined,
        expected_revision: item.revision,
      },
    },
    {
      onSuccess: () => {
        selected.value = undefined
        void pages.refetch()
      },
    },
  )
}

function saveQuota() {
  const item = selected.value
  if (!item || updateQuota.isPending.value) return
  updateQuota.mutate(
    {
      id: item.id,
      body: {
        daily_quota: quotaDraft.value,
        reason: reason.value.trim() || undefined,
        expected_revision: item.revision,
      },
    },
    {
      onSuccess: (updated) => {
        selected.value = updated
        void pages.refetch()
      },
    },
  )
}

const columns = computed(() => [
  { key: 'name', title: t('openPlatform.appName') },
  { dataIndex: 'owner_username', title: t('openPlatform.owner') },
  { key: 'client_type', title: t('openPlatform.clientType') },
  { dataIndex: 'daily_quota', title: t('openPlatform.dailyQuota') },
  { key: 'state', title: t('page.common.status') },
  { key: 'actions', title: t('page.common.operation') },
])
const overdueColumns = computed(() => [
  { dataIndex: 'name', title: t('openPlatform.appName') },
  { dataIndex: 'client_id', title: t('openPlatform.clientId') },
  { dataIndex: 'pending_count', title: t('openPlatform.pendingNotices') },
  { key: 'oldest', title: t('openPlatform.oldestNotice') },
])
const states: AdminOAuthApp['state'][] = ['pending', 'active', 'suspended', 'revoked']
</script>

<template>
  <AdminPage :title="t('openPlatform.title')">
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <Input
        v-model:value="q"
        class="sm:w-56!"
        allow-clear
        :maxlength="128"
        :aria-label="t('page.common.search')"
        :placeholder="t('page.common.search')"
      />
      <Select
        v-model:value="state"
        class="min-w-36"
        :aria-label="t('page.common.status')"
        :options="
          ['', ...states].map((value) => ({
            value,
            label: value ? t('openPlatform.states.' + value) : t('page.common.all'),
          }))
        "
      />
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
        :scroll="{ x: 760 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <span class="break-words">{{ record.name }}</span> ·
            <code>{{ record.client_id }}</code>
          </template>
          <template v-else-if="column.key === 'client_type'">
            {{ t('openPlatform.clientTypes.' + record.client_type) }}
          </template>
          <Tag v-else-if="column.key === 'state'" :color="stateColor(record.state)">
            {{ t('openPlatform.states.' + record.state) }}
          </Tag>
          <Button
            v-else-if="column.key === 'actions'"
            type="link"
            @click="selected = record as AdminOAuthApp"
          >
            {{ t('openPlatform.manage') }}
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

    <Card size="small" class="wrap-heading mt-4" :title="t('openPlatform.overdueNoticesTitle')">
      <template #extra>
        <Space>
          <span>{{ t('openPlatform.olderThanDays') }}</span>
          <InputNumber v-model:value="overdueDays" :min="1" :max="365" size="small" />
        </Space>
      </template>
      <Table
        :columns="overdueColumns"
        :data-source="overdue.data.value ?? []"
        row-key="app_id"
        :pagination="false"
        size="small"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'oldest'">
            {{ format.dateTime(record.oldest_created_at) }}
          </template>
        </template>
      </Table>
    </Card>

    <Drawer
      :open="!!selected"
      :title="selected?.name"
      :width="500"
      @close="selected = undefined"
    >
      <div v-if="selected" class="grid gap-4 break-words">
        <div>
          <code>{{ selected.client_id }}</code> ·
          <Tag :color="stateColor(selected.state)">
            {{ t('openPlatform.states.' + selected.state) }}
          </Tag>
        </div>
        <p v-if="selected.description" class="m-0 whitespace-pre-wrap">{{ selected.description }}</p>
        <div v-if="selected.homepage_url">
          <strong>{{ t('openPlatform.homepage') }}:</strong> {{ selected.homepage_url }}
        </div>
        <div>
          <strong>{{ t('openPlatform.allowedScopes') }}:</strong>
          <Space wrap class="mt-1">
            <Tag v-for="sc in selected.allowed_scopes" :key="sc">{{ sc }}</Tag>
          </Space>
        </div>
        <div v-if="selected.redirect_uris.length">
          <strong>{{ t('openPlatform.redirectUris') }}:</strong>
          <ul class="m-0 ps-4">
            <li v-for="uri in selected.redirect_uris" :key="uri"><code>{{ uri }}</code></li>
          </ul>
        </div>
        <p v-if="selected.decision_reason" class="m-0">
          <strong>{{ t('openPlatform.decisionReason') }}:</strong> {{ selected.decision_reason }}
        </p>

        <Alert
          v-if="transition.error.value || updateQuota.error.value"
          type="error"
          :message="errorText(transition.error.value ?? updateQuota.error.value)"
        />

        <div class="flex flex-col gap-2 rounded border border-border p-3">
          <strong>{{ t('openPlatform.dailyQuota') }}</strong>
          <Space>
            <InputNumber v-model:value="quotaDraft" :min="100" :max="1000000" />
            <Button :loading="updateQuota.isPending.value" @click="saveQuota">
              {{ t('openPlatform.saveQuota') }}
            </Button>
          </Space>
        </div>

        <template v-if="actions.length">
          <ReasonInput v-model="reason" />
          <Space wrap>
            <Button
              v-for="act in actions"
              :key="act"
              :type="act === 'approve' || act === 'restore' ? 'primary' : 'default'"
              :danger="act === 'revoke' || act === 'suspend'"
              :loading="transition.isPending.value"
              @click="submit(act)"
            >
              {{ t('openPlatform.actions.' + act) }}
            </Button>
          </Space>
        </template>
      </div>
    </Drawer>
  </AdminPage>
</template>
