<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Drawer, Input, Select, Space, Table, Tag } from 'ant-design-vue'
import { errorCode, useDebouncedValue, useErrorText, useRuntime } from '@stuhelper/vue-core'
import { useFilter } from '../../shared/scope'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import { stateColor } from '../../shared/ui/state-color'
import { useAdminGroups, useModerateGroup, type AdminGroup, type GroupAction } from './api'

const { t } = useI18n()
const { principal, sessionEpoch } = useRuntime()
const selection = useFilter()
const errorText = useErrorText()

const state = ref<'' | AdminGroup['state']>('')
const q = ref('')
const campus = ref('')
const groupId = ref('')
const reason = ref('')

const campusLocked = computed(() => selection.value.campus !== '*')
const groupLocked = computed(() => selection.value.group_id !== '*')

watch(
  [() => selection.value.school, () => selection.value.campus, () => selection.value.group_id],
  ([, c, g]) => {
    campus.value = c === '*' ? '' : c
    groupId.value = g === '*' ? '' : g
  },
  { immediate: true, flush: 'sync' },
)

const resetOn = () => [
  selection.value.school,
  selection.value.campus,
  selection.value.group_id,
  state.value,
]
const searchQuery = useDebouncedValue(() => q.value, { resetOn })
const searchCampus = useDebouncedValue(() => campus.value.trim(), { resetOn })
const searchGroupId = useDebouncedValue(() => groupId.value.trim(), { resetOn })

const query = computed(() => ({
  school: selection.value.school === '*' ? undefined : selection.value.school,
  campus: campusLocked.value ? selection.value.campus : searchCampus.value || undefined,
  group_id: groupLocked.value ? selection.value.group_id : searchGroupId.value || undefined,
  state: state.value || undefined,
  q: searchQuery.value || undefined,
}))

const pages = useAdminGroups(() => query.value)
const rows = computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? [])
const item = ref<AdminGroup>()
const moderate = useModerateGroup()

watch([() => JSON.stringify(query.value), sessionEpoch], () => (item.value = undefined), {
  flush: 'sync',
})
watch(
  item,
  () => {
    reason.value = ''
    moderate.reset()
  },
  { flush: 'sync' },
)

const actions = computed<GroupAction[]>(() => {
  const r = item.value
  if (!r) return []
  const out: GroupAction[] = []
  if (r.state === 'pending') out.push('approve')
  if (r.state === 'hidden' || r.state === 'removed') out.push('restore')
  if (r.state !== 'removed' && r.state !== 'archived') out.push('hide', 'archive')
  if (r.state !== 'removed') out.push('remove')
  return out
})

function submit(action: GroupAction) {
  const r = item.value
  if (!r || moderate.isPending.value) return
  moderate.mutate(
    {
      id: r.id,
      body: {
        action,
        reason: reason.value.trim() || undefined,
        expected_revision: r.revision,
      },
    },
    {
      onSuccess: () => {
        item.value = undefined
        void pages.refetch()
      },
    },
  )
}

const columns = computed(() => [
  { key: 'name', title: t('groups.title') },
  { dataIndex: 'school', title: t('scope.school') },
  { dataIndex: 'campus', title: t('scope.campus') },
  { key: 'members', title: t('groups.members') },
  { key: 'state', title: t('page.common.status') },
  { key: 'actions', title: t('page.common.operation') },
])
const states: AdminGroup['state'][] = ['pending', 'published', 'hidden', 'archived', 'removed']
</script>

<template>
  <AdminPage :title="t('groups.title')">
    <Space wrap class="mb-3">
      <Input
        v-model:value="q"
        allow-clear
        :maxlength="128"
        :placeholder="t('page.common.search')"
      />
      <Input
        v-model:value="campus"
        :disabled="campusLocked"
        :allow-clear="!campusLocked"
        :placeholder="t('scope.campus')"
      />
      <Select
        v-model:value="state"
        class="min-w-36"
        :options="
          ['', ...states].map((value) => ({
            value,
            label: value ? t('page.moderation.state.' + value) : t('page.common.all'),
          }))
        "
      />
    </Space>

    <LoadState
      :status="pages.error.value ? 'error' : pages.data.value ? 'ready' : 'loading'"
      :error="errorCode(pages.error.value)"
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
            <span class="break-words">{{ record.name }}</span> · <code>{{ record.short_code }}</code>
          </template>
          <template v-else-if="column.key === 'members'">
            {{ record.member_count }} / {{ record.member_limit }}
          </template>
          <Tag v-else-if="column.key === 'state'" :color="stateColor(record.state)">
            {{ t('page.moderation.state.' + record.state) }}
          </Tag>
          <Button
            v-else-if="column.key === 'actions'"
            type="link"
            @click="item = record as AdminGroup"
          >
            {{ t('groups.manage') }}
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

    <Drawer :open="!!item" :title="item?.short_code" :width="480" @close="item = undefined">
      <div v-if="item" class="grid gap-4 break-words">
        <strong>{{ item.name }}</strong>
        <p class="m-0">
          {{ t('groups.kinds.' + item.kind) }} · {{ t('groups.joinModes.' + item.join_mode) }} ·
          {{ t('groups.visibilities.' + item.visibility) }} · {{ item.member_count }} /
          {{ item.member_limit }}
        </p>
        <p v-if="item.tags.length" class="m-0">{{ item.tags.join(' · ') }}</p>
        <p v-if="item.description" class="whitespace-pre-wrap">{{ item.description }}</p>
        <Alert v-if="item.decision_reason" type="warning" :message="item.decision_reason" />
        <ReasonInput v-if="actions.length" v-model="reason" />
        <Space wrap>
          <Button
            v-for="action in actions"
            :key="action"
            :disabled="!principal?.is_super_admin && !reason.trim()"
            :loading="moderate.isPending.value"
            @click="submit(action)"
          >
            {{ t('page.moderation.actions.' + action) }}
          </Button>
        </Space>
        <Alert
          v-if="moderate.error.value"
          type="error"
          :message="errorText(moderate.error.value)"
        />
      </div>
    </Drawer>
  </AdminPage>
</template>
