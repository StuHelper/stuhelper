<script setup lang="ts">
import { useRouter } from 'vue-router'
import { askConfirm } from '../../shared/ui/confirm'
import QuickModeration from '../moderation/QuickModeration.vue'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Flag, Pencil, ShieldAlert, Users } from 'lucide-vue-next'
import { HttpError } from '@stuhelper/client-core'
import { errorCode, isUncertainMutation, useRuntime } from '@stuhelper/vue-core'
import { useToast } from '../../shared/ui/toast'
import BackLink from '../../shared/ui/BackLink.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import AsyncState from '../../shared/ui/AsyncState.vue'
import TabBar from '../../shared/ui/TabBar.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import TagInput from '../../shared/ui/TagInput.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import ViolationSelect from '../moderation/ViolationSelect.vue'
import type { ViolationCategory } from '../moderation/categories'
import GroupAnnouncementsTab from './GroupAnnouncementsTab.vue'
import GroupMembersTab from './GroupMembersTab.vue'
import GroupManageTabs from './GroupManageTabs.vue'
import {
  groupKinds,
  joinModes,
  useGroup,
  useJoinGroup,
  useLeaveGroup,
  useReportGroup,
  useUpdateGroup,
  visibilities,
  type Group,
} from './api'
import './groups.css'

const props = defineProps<{ code: string }>()

const { t } = useI18n()
const toast = useToast()
const router = useRouter()
const { principal, client, sessionEpoch } = useRuntime()
const writable = computed(() => !principal.value?.closure_effective_at)

const groupQuery = useGroup(() => props.code)
const group = computed(() => {
  const err = groupQuery.error.value
  if (err instanceof HttpError && (err.status === 403 || err.status === 404)) return null
  return groupQuery.data.value ?? null
})
const isOwner = computed(() => group.value?.my_role === 'owner' && Boolean(group.value?.mine))
const isManager = computed(
  () => group.value?.my_role === 'owner' || group.value?.my_role === 'admin',
)
const transferFirst = computed(
  () => isOwner.value && group.value?.state !== 'archived' && (group.value?.member_count ?? 0) > 1,
)
const canRevoke = computed(() => writable.value && !!group.value && group.value.state !== 'removed' &&
  (isOwner.value || (isManager.value && group.value.state === 'published')))
const isActiveMember = computed(() => Boolean(group.value?.my_role))

type TabKey = 'announcements' | 'members' | 'requests' | 'invites'
const tab = ref<TabKey>('announcements')
watch(
  [() => group.value?.member_count, groupQuery.dataUpdatedAt, groupQuery.isFetching],
  ([count, updatedAt, fetching], [previous, prevUpdatedAt, wasFetching]) => {
    const refreshed =
      updatedAt !== prevUpdatedAt || (wasFetching && !fetching && groupQuery.isSuccess.value)
    if (group.value && previous != null && (count !== previous || (tab.value === 'members' && refreshed)))
      void client.invalidateQueries({ queryKey: ['group-members', sessionEpoch.value, {}, group.value.id] })
  },
)
const tabs = computed(() => {
  const base: { value: TabKey; label: string }[] = [
    { value: 'announcements', label: t('groups.tabs.announcements') },
    { value: 'members', label: t('groups.tabs.members') },
  ]
  if (
    isManager.value &&
    group.value &&
    (group.value.state === 'published' ||
      group.value.state === 'archived' ||
      (isOwner.value && group.value.state !== 'removed'))
  ) {
    base.push(
      { value: 'requests', label: t('groups.tabs.requests') },
      { value: 'invites', label: t('groups.tabs.invites') },
    )
  }
  return base
})
const hasManageTabs = computed(() => tabs.value.some((item) => item.value === 'invites'))

watch(
  tabs,
  (nextTabs) => {
    if (!nextTabs.some((item) => item.value === tab.value)) tab.value = 'announcements'
  },
  { flush: 'sync' },
)

const joinMut = useJoinGroup()
const leaveMut = useLeaveGroup()
const updateMut = useUpdateGroup()
const reportMut = useReportGroup()
const uncertainOf = (err: unknown) => Boolean(err) && isUncertainMutation(err)

const joinOpen = ref(false)
const joinMessage = ref('')
const editOpen = ref(false)
const editForm = ref({
  name: '',
  description: '',
  kind: 'study' as Group['kind'],
  join_mode: 'open' as Group['join_mode'],
  visibility: 'school' as Group['visibility'],
  member_limit: 200,
  tags: [] as string[],
})
const reportOpen = ref(false)
const reportKind = ref<'report' | 'appeal'>('report')
const reportCategory = ref<ViolationCategory | ''>('')
const reportReason = ref('')

const onJoined = (res: { status: string }) => {
  joinOpen.value = false
  toast(res.status === 'pending' ? t('groups.requestSent') : t('groups.joined'))
}
function startJoin() {
  const g = group.value
  if (!g || joinMut.isPending.value) return
  joinMut.reset()
  if (g.join_mode === 'approval') {
    joinMessage.value = ''
    joinOpen.value = true
    return
  }
  joinMut.mutate({ id: g.id }, { onSuccess: onJoined })
}
function submitJoinRequest() {
  const g = group.value
  if (!g || joinMut.isPending.value) return
  joinMut.mutate({ id: g.id, message: joinMessage.value.trim() }, { onSuccess: onJoined })
}
function retryJoin() {
  const vars = joinMut.variables.value
  if (vars && !joinMut.isPending.value) joinMut.mutate(vars, { onSuccess: onJoined })
}

async function onLeft(receipt: { state: string }, wasArchived = false) {
  const epoch = sessionEpoch.value
  toast(t(receipt.state === 'archived' && !wasArchived ? 'groups.archived' : 'groups.left'))
  await router.replace({ path: '/groups', query: { school: group.value?.school } })
  for (const key of ['group-detail', 'group-members', 'group-invites', 'group-requests', 'group-announcements']) {
    client.removeQueries({ queryKey: [key, epoch], type: 'inactive' })
  }
}
async function doLeave() {
  if (isOwner.value && group.value?.state !== 'archived') {
    const latest = await groupQuery.refetch()
    if (latest.isError || !isOwner.value || transferFirst.value) return
  }
  const g = group.value
  if (!g || !writable.value || leaveMut.isPending.value) return
  const wasArchived = g.state === 'archived'
  if (isOwner.value && !wasArchived && !await askConfirm(t('groups.archiveAndLeaveHint'), t('groups.archiveAndLeave'))) return
  if (group.value?.id !== g.id || group.value.revision !== g.revision || transferFirst.value) return
  leaveMut.mutate(g.id, { onSuccess: (receipt) => onLeft(receipt, wasArchived) })
}
function retryLeave() {
  const vars = leaveMut.variables.value
  const wasArchived = group.value?.state === 'archived'
  if (vars && !transferFirst.value && writable.value && !leaveMut.isPending.value)
    leaveMut.mutate(vars, { onSuccess: (receipt) => onLeft(receipt, wasArchived) })
}

const baseline = ref<{ id: string; revision: number }>()
const changed = computed(() => group.value?.id !== baseline.value?.id || group.value?.revision !== baseline.value?.revision)
function openEdit() {
  const g = group.value
  if (!g) return
  updateMut.reset()
  baseline.value = { id: g.id, revision: g.revision }
  editForm.value = {
    name: g.name,
    description: g.description,
    kind: g.kind,
    join_mode: g.visibility === 'members_only' ? 'invite_only' : g.join_mode,
    visibility: g.visibility,
    member_limit: g.member_limit,
    tags: [...g.tags],
  }
  editOpen.value = true
}
watch(
  () => editForm.value.visibility,
  (vis) => {
    if (vis === 'members_only') editForm.value.join_mode = 'invite_only'
  },
)
const switchingToMembersOnly = computed(
  () => group.value?.visibility !== 'members_only' && editForm.value.visibility === 'members_only',
)
const onUpdated = () => {
  const archived = Boolean(updateMut.variables.value?.body.archive)
  editOpen.value = false
  toast(archived ? t('groups.archived') : t('groups.saved'))
}
async function submitEdit() {
  const g = group.value
  if (!g || !baseline.value || changed.value || !writable.value || !isOwner.value || updateMut.isPending.value) return
  const limit = editForm.value.member_limit
  if (!Number.isInteger(limit) || limit < 2 || limit > 2000) return
  if (switchingToMembersOnly.value && !(await askConfirm(t('groups.membersOnlyCancelRequestsHint')))) return
  if (changed.value || !baseline.value) return
  updateMut.mutate(
    {
      id: g.id,
      body: {
        expected_revision: baseline.value.revision,
        name: editForm.value.name.trim(),
        description: editForm.value.description.trim(),
        kind: editForm.value.kind,
        join_mode:
          editForm.value.visibility === 'members_only' ? 'invite_only' : editForm.value.join_mode,
        visibility: editForm.value.visibility,
        member_limit: limit,
        tags: [...editForm.value.tags],
      },
    },
    { onSuccess: onUpdated },
  )
}
async function doArchive() {
  const g = group.value
  if (!g || g.state !== 'published' || changed.value || !isOwner.value || !writable.value || updateMut.isPending.value) return
  if (!await askConfirm(t('groups.archiveHint'), t('groups.archiveAction')) || !baseline.value || changed.value) return
  updateMut.mutate(
    { id: g.id, body: { expected_revision: baseline.value.revision, archive: true } },
    { onSuccess: onUpdated },
  )
}
function retryUpdate() {
  const vars = updateMut.variables.value
  if (vars && !updateMut.isPending.value) updateMut.mutate(vars, { onSuccess: onUpdated })
}

function openReport(kind: 'report' | 'appeal') {
  reportMut.reset()
  reportKind.value = kind
  reportCategory.value = ''
  reportReason.value = ''
  reportOpen.value = true
}
const onReported = () => {
  const isAppeal = reportMut.variables.value?.kind === 'appeal'
  reportOpen.value = false
  toast(isAppeal ? t('groups.appealSubmitted') : t('groups.reportSubmitted'))
}
function submitReport() {
  const g = group.value
  if (!g || reportMut.isPending.value) return
  reportMut.mutate(
    {
      id: g.id,
      kind: reportKind.value,
      category: reportKind.value === 'report' ? reportCategory.value || undefined : undefined,
      reason: reportReason.value.trim(),
    },
    { onSuccess: onReported },
  )
}
function retryReport() {
  const vars = reportMut.variables.value
  if (vars && !reportMut.isPending.value) reportMut.mutate(vars, { onSuccess: onReported })
}

function stateTone(state: Group['state']) {
  if (state === 'published') return 'success' as const
  if (state === 'pending') return 'warning' as const
  if (state === 'hidden' || state === 'removed') return 'danger' as const
  return 'neutral' as const
}
</script>

<template>
  <div class="groups-page appear">
    <BackLink class="btn btn-sm" to="/groups">{{ t('groups.backToList') }}</BackLink>

    <AsyncState
      :status="groupQuery.error.value ? 'error' : groupQuery.isPending.value ? 'loading' : 'ready'"
      :error="groupQuery.error.value ? errorCode(groupQuery.error.value) : ''"
      :empty="!group"
      @retry="groupQuery.refetch()"
    >
      <template v-if="group">
        <PageHeader :title="group.name">
          <template #actions>
            <QuickModeration module="groups" :target="group" />
            <button
              v-if="
                group.state === 'published' &&
                !isActiveMember &&
                group.join_mode !== 'invite_only' &&
                !(group.join_mode === 'approval' && group.my_request_state === 'pending')
              "
              class="btn btn-primary"
              type="button"
              :disabled="joinMut.isPending.value"
              @click="startJoin"
            >
              {{ group.join_mode === 'approval' ? t('groups.applyJoin') : t('groups.joinAction') }}
            </button>
            <StatusTag
              v-else-if="
                group.state === 'published' &&
                !isActiveMember &&
                group.join_mode === 'approval' &&
                group.my_request_state === 'pending'
              "
              tone="warning"
            >
              {{ t('groups.requestPending') }}
            </StatusTag>
            <button
              v-if="isOwner && (group.state === 'published' || group.state === 'pending')"
              class="btn"
              type="button"
              @click="openEdit"
            >
              <Pencil aria-hidden="true" />{{ t('groups.edit') }}
            </button>
            <button v-if="transferFirst" class="btn" type="button"
              :disabled="group.state !== 'published' || !writable" @click="tab = 'members'">
              {{ t('groups.transferFirst') }}
            </button>
            <button
              v-else-if="isActiveMember && writable"
              class="btn"
              type="button"
              :disabled="leaveMut.isPending.value || groupQuery.isFetching.value"
              @click="doLeave"
            >
              {{ t('groups.leave') }}
            </button>
            <button
              v-if="isOwner && (group.state === 'hidden' || group.state === 'removed')"
              class="btn btn-primary"
              type="button"
              @click="openReport('appeal')"
            >
              <ShieldAlert aria-hidden="true" />{{ t('groups.appeal') }}
            </button>
            <button
              v-if="group.state === 'published'"
              class="btn"
              type="button"
              @click="openReport('report')"
            >
              <Flag aria-hidden="true" />{{ t('groups.report') }}
            </button>
          </template>
        </PageHeader>

        <section class="card group-card">
          <div class="group-meta small muted">
            <StatusTag :tone="stateTone(group.state)">{{
              t('groups.states.' + group.state)
            }}</StatusTag>
            <StatusTag tone="info">{{ t('groups.kinds.' + group.kind) }}</StatusTag>
            <StatusTag>{{
              t('groups.joinModes.' + (group.visibility === 'members_only' ? 'invite_only' : group.join_mode))
            }}</StatusTag>
            <StatusTag>{{ t('groups.visibilities.' + group.visibility) }}</StatusTag>
            <StatusTag v-if="group.my_role" tone="success">{{
              t('groups.roles.' + group.my_role)
            }}</StatusTag>
            <span
              ><Users aria-hidden="true" /> {{ group.member_count }} / {{ group.member_limit }}</span
            >
            <span>#{{ group.short_code }}</span>
          </div>
          <p v-if="group.description" class="body">{{ group.description }}</p>
          <div v-if="group.tags.length" class="group-meta">
            <span v-for="tag in group.tags" :key="tag" class="tag">#{{ tag }}</span>
          </div>
          <p v-if="group.decision_reason" class="notice notice-warning" role="status">
            {{ t('groups.decisionReason', { reason: group.decision_reason }) }}
          </p>
          <div v-if="!isActiveMember && !joinOpen" data-testid="group-join-notice">
            <MutationNotice
              :busy="joinMut.isPending.value"
              :error="joinMut.error.value ? errorCode(joinMut.error.value) : ''"
              :uncertain="uncertainOf(joinMut.error.value)"
              @retry="retryJoin"
            />
          </div>
          <div v-if="isActiveMember" data-testid="group-leave-notice">
            <MutationNotice
              :busy="leaveMut.isPending.value"
              :error="leaveMut.error.value ? errorCode(leaveMut.error.value) : ''"
              :uncertain="uncertainOf(leaveMut.error.value)"
              @retry="retryLeave"
            />
          </div>
        </section>

        <TabBar v-model="tab" :tabs="tabs" :label="group.name" id-prefix="group-detail" />

        <div
          id="group-detail-panel"
          role="tabpanel"
          :aria-labelledby="'group-detail-tab-' + tab"
          class="list-stack"
        >
          <GroupAnnouncementsTab
            v-if="tab === 'announcements'"
            :group-id="group.id"
            :can-manage="isManager && group.state === 'published'"
          />
          <GroupMembersTab
            v-else-if="tab === 'members'"
            :group-id="group.id"
            :group-state="group.state"
            :member-count="group.member_count"
            @stale="groupQuery.refetch()"
            :is-owner="isOwner"
            :is-manager="isManager"
          />
          <GroupManageTabs
            v-else-if="hasManageTabs && (tab === 'requests' || tab === 'invites')"
            :group-id="group.id"
            :group-state="group.state"
            :can-revoke="canRevoke"
            :section="tab"
          />
        </div>

        <SheetDialog
          :open="joinOpen"
          :title="t('groups.applyJoin')"
          @close="!joinMut.isPending.value && (joinOpen = false)"
        >
          <form class="group-form-stack" @submit.prevent="submitJoinRequest">
            <fieldset class="group-form-stack" :disabled="joinMut.isPending.value">
              <label class="field">
                <span class="field-label">{{ t('groups.fields.joinMessage') }}</span>
                <textarea v-model="joinMessage" class="input" rows="3" maxlength="300" />
              </label>
            </fieldset>
            <MutationNotice
              :busy="joinMut.isPending.value"
              :error="joinMut.error.value ? errorCode(joinMut.error.value) : ''"
              :uncertain="uncertainOf(joinMut.error.value)"
              @retry="retryJoin"
            />
            <button class="btn btn-primary" type="submit" :disabled="joinMut.isPending.value">
              {{ t('groups.submitRequest') }}
            </button>
          </form>
        </SheetDialog>

        <SheetDialog
          :open="editOpen"
          :title="t('groups.edit')"
          wide
          @close="!updateMut.isPending.value && (editOpen = false)"
        >
          <form class="group-form-stack" @submit.prevent="submitEdit">
            <p v-if="changed" role="alert" class="notice notice-warning">{{ t('error.conflict') }}</p>
            <fieldset class="group-form-stack" :disabled="updateMut.isPending.value">
              <label class="field">
                <span class="field-label">{{ t('groups.fields.name') }}</span>
                <input v-model="editForm.name" class="input" required minlength="2" maxlength="80" />
              </label>
              <div class="group-form-row">
                <label class="field">
                  <span class="field-label">{{ t('groups.kind') }}</span>
                  <AppSelect v-model="editForm.kind" :disabled="updateMut.isPending.value">
                    <option v-for="k in groupKinds" :key="k" :value="k">
                      {{ t('groups.kinds.' + k) }}
                    </option>
                  </AppSelect>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('groups.fields.joinMode') }}</span>
                  <AppSelect
                    v-model="editForm.join_mode"
                    :disabled="updateMut.isPending.value || editForm.visibility === 'members_only'"
                  >
                    <option v-for="m in joinModes" :key="m" :value="m">
                      {{ t('groups.joinModes.' + m) }}
                    </option>
                  </AppSelect>
                  <span v-if="editForm.visibility === 'members_only'" class="field-hint">
                    {{ t('groups.membersOnlyInviteHint') }}
                  </span>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('groups.fields.visibility') }}</span>
                  <AppSelect v-model="editForm.visibility" :disabled="updateMut.isPending.value">
                    <option v-for="v in visibilities" :key="v" :value="v">
                      {{ t('groups.visibilities.' + v) }}
                    </option>
                  </AppSelect>
                </label>
                <label class="field">
                  <span class="field-label">{{ t('groups.fields.memberLimit') }}</span>
                  <input
                    v-model.number="editForm.member_limit"
                    class="input"
                    type="number" required
                    min="2"
                    max="2000"
                  />
                </label>
              </div>
              <label class="field">
                <span class="field-label">{{ t('groups.fields.description') }}</span>
                <textarea v-model="editForm.description" class="input" rows="3" maxlength="2000" />
              </label>
              <TagInput
                v-model="editForm.tags"
                :label="t('groups.fields.tags')"
                :max="6"
                :max-length="32"
                :disabled="updateMut.isPending.value"
              />
            </fieldset>
            <p v-if="switchingToMembersOnly" class="notice notice-warning" role="status">
              {{ t('groups.membersOnlyCancelRequestsHint') }}
            </p>
            <MutationNotice
              :busy="updateMut.isPending.value"
              :error="updateMut.error.value ? errorCode(updateMut.error.value) : ''"
              :uncertain="uncertainOf(updateMut.error.value)"
              @retry="retryUpdate"
            />
            <div class="tools">
              <button class="btn btn-primary" type="submit" :disabled="changed || updateMut.isPending.value">
                {{ t('common.confirm') }}
              </button>
              <button
                v-if="group.state === 'published'"
                class="btn"
                type="button"
                :disabled="changed || updateMut.isPending.value"
                @click="doArchive"
              >
                {{ t('groups.archiveAction') }}
              </button>
            </div>
          </form>
        </SheetDialog>

        <SheetDialog
          :open="reportOpen"
          :title="reportKind === 'appeal' ? t('groups.appeal') : t('groups.report')"
          @close="!reportMut.isPending.value && (reportOpen = false)"
        >
          <form class="group-form-stack" @submit.prevent="submitReport">
            <fieldset class="group-form-stack" :disabled="reportMut.isPending.value">
              <ViolationSelect
                v-if="reportKind === 'report'"
                v-model="reportCategory"
                :disabled="reportMut.isPending.value"
              />
              <label class="field">
                <span class="field-label">{{ t('groups.fields.reason') }}</span>
                <textarea v-model="reportReason" class="input" rows="3" required maxlength="500" />
              </label>
            </fieldset>
            <MutationNotice
              :busy="reportMut.isPending.value"
              :error="reportMut.error.value ? errorCode(reportMut.error.value) : ''"
              :uncertain="uncertainOf(reportMut.error.value)"
              @retry="retryReport"
            />
            <button
              class="btn btn-primary"
              type="submit"
              :disabled="
                reportMut.isPending.value ||
                !reportReason.trim() ||
                (reportKind === 'report' && !reportCategory)
              "
            >
              {{ t('common.submit') }}
            </button>
          </form>
        </SheetDialog>
      </template>
    </AsyncState>
  </div>
</template>
