<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Modal, Select, Space, Switch, Table, Tag } from 'ant-design-vue'
import type { components } from '@stuhelper/client-core'
import {
  errorCode,
  hasPermission,
  useErrorText,
  useFormat,
  useRuntime,
  useScopedMutation,
  useScopedPages,
} from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import { stateColor } from '../../shared/ui/state-color'

type Schema = components['schemas']
type ClosureItem = Schema['AdminClosureItem']

const { t } = useI18n()
const format = useFormat()
const errorText = useErrorText()
const { principal, client, sessionEpoch } = useRuntime()

const status = ref<'closing' | 'disabled'>('closing')
const actionable = ref(true)
const target = ref<ClosureItem>()
const reason = ref('')

const canManage = computed(() => hasPermission(principal.value, 'users.manage', true))

const pages = useScopedPages<Schema['AdminClosurePage']>({
  name: 'admin-closures',
  args: () => ({ status: status.value, actionable: actionable.value }),
  load: async (api, cursor) =>
    (
      await api().GET('/api/v1/admin/closures', {
        params: {
          query: {
            status: status.value,
            actionable: actionable.value ? true : undefined,
            cursor,
            limit: 20,
          },
        },
      })
    ).data!,
})

const rows = computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? [])

const cancelClosure = useScopedMutation<{ id: string; reason?: string }>(async (http, input) => {
  const epoch = sessionEpoch.value
  await http.api().POST('/api/v1/admin/closures/{id}/cancel', {
    params: { path: { id: input.id } },
    body: { reason: input.reason },
  })
  target.value = undefined
  reason.value = ''
  await client.invalidateQueries({ queryKey: ['admin-closures', epoch] })
})

const columns = computed(() => [
  { key: 'user', title: t('users.username') },
  { key: 'status', title: t('page.common.status') },
  { key: 'requested', title: t('closures.requestedAt') },
  { key: 'effective', title: t('closures.effectiveAt') },
  { key: 'actions', title: t('page.common.operation') },
])
</script>

<template>
  <AdminPage :title="t('closures.title')" :description="t('closures.description')">
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <Select
        v-model:value="status"
        class="min-w-36"
        :options="[
          { value: 'closing', label: t('users.states.closing') },
          { value: 'disabled', label: t('users.states.disabled') },
        ]"
      />
      <Space>
        <Switch v-model:checked="actionable" />
        <span>{{ t('closures.actionableOnly') }}</span>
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
          <template v-else-if="column.key === 'requested'">
            {{ record.closure_requested_at ? format.dateTime(record.closure_requested_at) : '—' }}
          </template>
          <template v-else-if="column.key === 'effective'">
            {{ record.closure_effective_at ? format.dateTime(record.closure_effective_at) : '—' }}
          </template>
          <Button
            v-else-if="column.key === 'actions' && canManage && record.actionable"
            type="link"
            @click="
              () => {
                target = record as ClosureItem
                reason = ''
                cancelClosure.reset()
              }
            "
          >
            {{ t('closures.cancelAction') }}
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

    <Modal
      :open="!!target"
      :title="t('closures.cancelConfirmTitle')"
      :confirm-loading="cancelClosure.isPending.value"
      :ok-button-props="{ disabled: !principal?.is_super_admin && !reason.trim() }"
      @ok="
        target &&
        cancelClosure.mutate({ id: target.id, reason: reason.trim() || undefined })
      "
      @cancel="target = undefined"
    >
      <div v-if="target" class="flex flex-col gap-3">
        <p class="m-0">{{ t('closures.cancelConfirmBody', { username: target.username }) }}</p>
        <ReasonInput v-model="reason" />
        <Alert
          v-if="cancelClosure.error.value"
          type="error"
          :message="errorText(cancelClosure.error.value)"
        />
      </div>
    </Modal>
  </AdminPage>
</template>
