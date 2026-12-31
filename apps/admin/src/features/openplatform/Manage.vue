<script setup lang="ts">
import { retryPages } from '../../shared/editing'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import NumericDraft from '../../shared/ui/NumericDraft.vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Card, Drawer, Input, Select, Space, Table, Tag } from 'ant-design-vue'
import {
  errorCode,
  useDebouncedValue,
  useErrorText,
  useFormat,
  useRuntime,
} from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { stateColor } from '../../shared/ui/state-color'
import {
  validInteger,
  useAdminOAuthApps,
  useOverdueDeletionNotices,
  useUpdateAdminOAuthAppQuota,
  useUpdateAdminOAuthAppState,
  type AdminAppStateAction,
  type AdminOAuthApp,
} from './api'

const { t } = useI18n()
const format = useFormat()
const { principal, sessionEpoch } = useRuntime()
const errorText = useErrorText()

const state = ref<'' | AdminOAuthApp['state']>('')
const q = ref('')
const reason = ref('')
const quotaReason = ref('')
const quotaDraft = ref<number | null>(10000)
const overdueDays = ref<number | null>(7)
const route = useRoute()
const noticesFirst = computed(() => route.query.tab === 'notices' && route.query.overdue === 'true')
const states: AdminOAuthApp['state'][] = ['pending', 'active', 'suspended', 'revoked']
watch(
  () => route.query.state,
  (value) => {
    state.value = states.find((s) => s === value) ?? ''
  },
  { immediate: true },
)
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
    quotaReason.value = reason.value = ''
    quotaDraft.value = selected.value?.daily_quota ?? 10000
    transition.reset()
    updateQuota.reset()
  },
  { flush: 'sync' },
)

const nextAction = computed(() => {
  const state = selected.value?.state
  if (state === 'pending') return 'approve'
  if (state === 'active') return 'suspend'
  if (state === 'suspended') return 'restore'
  return undefined
})

const busy = computed(() => transition.isPending.value || updateQuota.isPending.value)
const canTransition = computed(
  () => !busy.value && (!!principal.value?.is_super_admin || !!reason.value.trim()),
)
const canSaveQuota = computed(
  () =>
    !busy.value &&
    validInteger(quotaDraft.value, 100, 1000000) &&
    (!!principal.value?.is_super_admin || !!quotaReason.value.trim()),
)
function submit(action: AdminAppStateAction) {
  const item = selected.value
  if (!item || !nextAction.value || !canTransition.value) return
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
        if (selected.value?.id === item.id) selected.value = undefined
      },
    },
  )
}

function saveQuota() {
  const item = selected.value
  if (!item || !canSaveQuota.value || quotaDraft.value == null) return
  updateQuota.mutate(
    {
      id: item.id,
      body: {
        daily_quota: quotaDraft.value,
        reason: quotaReason.value.trim() || undefined,
        expected_revision: item.revision,
      },
    },
    {
      onSuccess: (updated) => {
        if (selected.value?.id !== updated.id) return
        quotaReason.value = ''
        quotaDraft.value = updated.daily_quota
        selected.value = updated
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
</script>

<template>
  <AdminPage :title="t('openPlatform.title')">
    <div class="flex min-w-0 flex-col gap-3">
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

      <Card
        size="small"
        class="wrap-heading"
        :class="{ 'order-first': noticesFirst }"
        :title="t('openPlatform.overdueNoticesTitle')"
      >
        <template #extra>
          <Space>
            <span>{{ t('openPlatform.olderThanDays') }}</span>
            <NumericDraft
              v-model:value="overdueDays"
              :before="7"
              :minimum="1"
              :maximum="365"
              size="small"
            />
          </Space>
        </template>
        <LoadState
          v-if="validInteger(overdueDays, 1, 365)"
          :status="overdue.error.value ? 'error' : overdue.data.value ? 'ready' : 'loading'"
          :error="errorCode(overdue.error.value)"
          :empty="!overdue.data.value?.length"
          @retry="overdue.refetch()"
        >
          <Table
            :scroll="{ x: 640 }"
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
        </LoadState>
      </Card>
    </div>

    <Drawer
      :open="!!selected"
      :title="selected?.name"
      :width="500"
      @close="!busy && (selected = undefined)"
    >
      <div v-if="selected" class="grid gap-4 break-words">
        <div>
          <code>{{ selected.client_id }}</code> ·
          <Tag :color="stateColor(selected.state)">
            {{ t('openPlatform.states.' + selected.state) }}
          </Tag>
        </div>
        <p v-if="selected.description" class="m-0 whitespace-pre-wrap">
          {{ selected.description }}
        </p>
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
            <li v-for="uri in selected.redirect_uris" :key="uri">
              <code>{{ uri }}</code>
            </li>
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
          <span
            >{{ t('policyCenter.boundsHint', { min: 100, max: 1000000 }) }} ·
            {{ t('policyCenter.errors.invalidInteger') }}</span
          >
          <ReasonInput v-model="quotaReason" />
          <Space wrap>
            <NumericDraft
              v-model:value="quotaDraft"
              :before="selected.daily_quota"
              :minimum="100"
              :maximum="1000000"
            />
            <Button
              :disabled="!canSaveQuota"
              :loading="updateQuota.isPending.value"
              @click="saveQuota"
            >
              {{ t('openPlatform.saveQuota') }}
            </Button>
          </Space>
        </div>

        <template v-if="nextAction">
          <ReasonInput v-model="reason" />
          <Button
            class="justify-self-start"
            :type="nextAction === 'suspend' ? 'default' : 'primary'"
            :danger="nextAction === 'suspend'"
            :disabled="!canTransition"
            :loading="transition.isPending.value"
            @click="submit(nextAction)"
          >
            {{ t('openPlatform.actions.' + nextAction) }}
          </Button>
          <section class="grid justify-items-start gap-2 rounded border border-destructive/40 p-3">
            <strong class="text-destructive">{{ t('openPlatform.dangerZone') }}</strong>
            <p class="m-0">{{ t('openPlatform.revokeHint') }}</p>
            <Button
              danger
              :disabled="!canTransition"
              :loading="transition.isPending.value"
              @click="submit('revoke')"
            >
              {{ t('openPlatform.actions.revoke') }}
            </Button>
          </section>
        </template>
      </div>
    </Drawer>
  </AdminPage>
</template>
