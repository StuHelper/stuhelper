<script setup lang="ts">
import { retryPages } from '../../shared/editing'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, Button, Drawer, Input, Select, Space, Table, Tag } from 'ant-design-vue'
import {
  errorCode,
  useDebouncedValue,
  useErrorText,
  useRuntime,
  useSchoolScope,
} from '@stuhelper/vue-core'
import AdminPage from '../../shared/ui/AdminPage.vue'
import ReasonInput from '../../shared/ui/ReasonInput.vue'
import LoadState from '../../shared/ui/LoadState.vue'
import { stateColor } from '../../shared/ui/state-color'
import {
  useAdminGroupDetail,
  useAdminGroups,
  useModerateGroup,
  type AdminGroup,
  type GroupAction,
} from './api'

const { t, te } = useI18n()
const { principal, sessionEpoch } = useRuntime()
const selectedSchool = useSchoolScope()
const errorText = useErrorText()

const state = ref<'' | AdminGroup['state']>('')
const q = ref('')
const campus = ref('')
const groupId = ref('')
const reason = ref('')

// Derive fine-grained 4D grants for groups.moderate without locking multi-group admins to grants[0].
const groupGrants = computed(() => {
  const school = selectedSchool.value || '*'
  return (principal.value?.grants ?? []).filter(
    (g) =>
      g.permission === 'groups.moderate' &&
      (g.module === '*' || g.module === 'groups') &&
      (g.school === '*' || school === '*' || g.school === school),
  )
})

const fixedCampus = computed(() => {
  const grants = groupGrants.value
  if (!grants.length || grants.some((g) => g.campus === '*')) return ''
  const distinct = [...new Set(grants.map((g) => g.campus))]
  return distinct.length === 1 ? distinct[0] : ''
})

const specificGroupIds = computed(() => {
  const grants = groupGrants.value
  if (!grants.length || grants.some((g) => g.group_id === '*')) return []
  return [...new Set(grants.map((g) => g.group_id))]
})

const fixedGroupId = computed(() =>
  specificGroupIds.value.length === 1 ? specificGroupIds.value[0] : '',
)

const campusLocked = computed(() => !!fixedCampus.value)

watch(
  [selectedSchool, fixedCampus, fixedGroupId],
  ([, fc, fg]) => {
    campus.value = fc
    groupId.value = fg
  },
  { immediate: true, flush: 'sync' },
)

const resetOn = () => [selectedSchool.value, fixedCampus.value, fixedGroupId.value, state.value]
const searchQuery = useDebouncedValue(() => q.value, { resetOn })
const searchCampus = useDebouncedValue(() => campus.value.trim(), { resetOn })

const query = computed(() => ({
  school: selectedSchool.value || undefined,
  campus: campusLocked.value ? fixedCampus.value : searchCampus.value || undefined,
  group_id: fixedGroupId.value || groupId.value || undefined,
  state: state.value || undefined,
  q: searchQuery.value || undefined,
}))

const pages = useAdminGroups(() => query.value)
const rows = computed(() => pages.data.value?.pages.flatMap((p) => p.items) ?? [])
const selectedRow = ref<AdminGroup>()
const detailQuery = useAdminGroupDetail(() => selectedRow.value?.id ?? '')
const item = computed(() => detailQuery.data.value ?? selectedRow.value)
const moderate = useModerateGroup()

watch([() => JSON.stringify(query.value), sessionEpoch], () => (selectedRow.value = undefined), {
  flush: 'sync',
})
watch(
  () => selectedRow.value?.id,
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
  if (r.state !== 'removed' && r.state !== 'hidden') out.push('hide')
  if (r.state === 'published') out.push('archive')
  if (r.state !== 'removed') out.push('remove')
  return out
})

function submit(action: GroupAction) {
  const r = item.value
  if (!r || moderate.isPending.value || !actions.value.includes(action)) return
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
        selectedRow.value = undefined
        void pages.refetch()
      },
    },
  )
}

const columns = computed(() => [
  { key: 'name', title: t('groups.title') },
  { dataIndex: 'school', title: t('scope.school') },
  { dataIndex: 'campus', title: t('scope.campus') },
  { key: 'visibility', title: t('groups.visibility') },
  { key: 'members', title: t('groups.members') },
  { key: 'state', title: t('page.common.status') },
  { key: 'actions', title: t('page.common.operation') },
])
const states: AdminGroup['state'][] = ['pending', 'published', 'hidden', 'archived', 'removed']
const stateLabel = (value: string) =>
  value === 'published' ? t('groups.states.published') : t('page.moderation.state.' + value)
const actionLabel = (action: GroupAction) =>
  action === 'restore' ? t('groups.actions.restore') : t('page.moderation.actions.' + action)
const visibilityLabel = (visibility: string) => {
  const key = 'groups.visibilities.' + visibility
  return te(key) ? t(key) : visibility
}
</script>

<template>
  <AdminPage :title="t('groups.title')">
    <div class="mb-3 flex flex-wrap items-center gap-2">
      <Input
        v-model:value="q"
        class="sm:w-56!"
        allow-clear
        :maxlength="128"
        :aria-label="t('page.common.search')"
        :placeholder="t('page.common.search')"
      />
      <Input
        v-model:value="campus"
        class="sm:w-44!"
        :disabled="campusLocked"
        :allow-clear="!campusLocked"
        :aria-label="t('scope.campus')"
        :placeholder="t('scope.campus')"
      />
      <Select
        v-if="specificGroupIds.length > 1"
        v-model:value="groupId"
        class="min-w-44"
        :aria-label="t('scope.group_id')"
        :options="[
          { value: '', label: t('page.common.all') },
          ...specificGroupIds.map((gid) => ({ value: gid, label: gid })),
        ]"
      />
      <Select
        v-model:value="state"
        class="min-w-36"
        :aria-label="t('page.common.status')"
        :options="
          ['', ...states].map((value) => ({
            value,
            label: value ? stateLabel(value) : t('page.common.all'),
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
            <code>{{ record.short_code }}</code>
          </template>
          <template v-else-if="column.key === 'visibility'">
            <Tag>{{ visibilityLabel(record.visibility) }}</Tag>
          </template>
          <template v-else-if="column.key === 'members'">
            {{ record.member_count }} / {{ record.member_limit }}
          </template>
          <Tag v-else-if="column.key === 'state'" :color="stateColor(record.state)">
            {{ stateLabel(record.state) }}
          </Tag>
          <Button
            v-else-if="column.key === 'actions'"
            type="link"
            @click="selectedRow = record as AdminGroup"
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

    <Drawer
      :open="!!selectedRow"
      :title="item?.short_code"
      :width="480"
      @close="selectedRow = undefined"
    >
      <div v-if="item" class="grid gap-4 break-words">
        <strong>{{ item.name }}</strong>
        <p class="m-0">
          {{ t('groups.kinds.' + item.kind) }} · {{ t('groups.joinModes.' + item.join_mode) }} ·
          {{ visibilityLabel(item.visibility) }} · {{ item.member_count }} /
          {{ item.member_limit }}
        </p>
        <p v-if="item.tags.length" class="m-0">{{ item.tags.join(' · ') }}</p>
        <p v-if="item.description" class="whitespace-pre-wrap">{{ item.description }}</p>
        <Alert
          v-if="detailQuery.error.value"
          type="error"
          :message="errorText(detailQuery.error.value)"
        />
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
            {{ actionLabel(action) }}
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
