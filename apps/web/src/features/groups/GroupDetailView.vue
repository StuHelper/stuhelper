<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { Copy, Flag, Megaphone, Pencil, Plus, ShieldAlert, Trash2, Users } from 'lucide-vue-next'
import { errorCode, isUncertainMutation, useFormat, useRuntime } from '@stuhelper/vue-core'
import { useToast } from '../../shared/ui/toast'
import BackLink from '../../shared/ui/BackLink.vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import AsyncState from '../../shared/ui/AsyncState.vue'
import PagedState from '../../shared/ui/PagedState.vue'
import TabBar from '../../shared/ui/TabBar.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import SheetDialog from '../../shared/ui/SheetDialog.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import TagInput from '../../shared/ui/TagInput.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import ViolationSelect from '../moderation/ViolationSelect.vue'
import type { ViolationCategory } from '../moderation/categories'
import {
  groupKinds,
  joinModes,
  useCreateAnnouncement,
  useCreateGroupInvite,
  useDecideJoinRequest,
  useDeleteAnnouncement,
  useGroup,
  useGroupAnnouncements,
  useGroupInvites,
  useGroupJoinRequests,
  useGroupMembers,
  useJoinGroup,
  useLeaveGroup,
  useReportGroup,
  useRevokeGroupInvite,
  useUpdateGroup,
  useUpdateGroupMember,
  visibilities,
  type Group,
  type GroupInvite,
} from './api'
import './groups.css'

const { t } = useI18n()
const route = useRoute()
const toast = useToast()
const format = useFormat()
const { principal } = useRuntime()

const code = computed(() => String(route.params.code ?? ''))
const groupQuery = useGroup(() => code.value)
const group = computed(() => groupQuery.data.value)
const groupId = computed(() => group.value?.id ?? '')
const isOwner = computed(() => group.value?.my_role === 'owner' && Boolean(group.value?.mine))
const isManager = computed(
  () => group.value?.my_role === 'owner' || group.value?.my_role === 'admin',
)
const isActiveMember = computed(() => Boolean(group.value?.my_role))

const tab = ref<'announcements' | 'members' | 'requests' | 'invites'>('announcements')
const tabs = computed(() => {
  const base: { value: 'announcements' | 'members' | 'requests' | 'invites'; label: string }[] = [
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

const announcements = useGroupAnnouncements(
  () => groupId.value,
  () => tab.value === 'announcements',
)
const members = useGroupMembers(
  () => groupId.value,
  () => tab.value === 'members',
)
const reqState = ref<'' | 'pending' | 'approved' | 'rejected' | 'canceled'>('pending')
const requests = useGroupJoinRequests(
  () => groupId.value,
  () => reqState.value,
  () => isManager.value && tab.value === 'requests',
)
const invites = useGroupInvites(
  () => groupId.value,
  () => isManager.value && tab.value === 'invites',
)

const announcementRows = computed(
  () => announcements.data.value?.pages.flatMap((p) => p.items) ?? [],
)
const memberRows = computed(() => members.data.value?.pages.flatMap((p) => p.items) ?? [])
const requestRows = computed(() => requests.data.value?.pages.flatMap((p) => p.items) ?? [])
const inviteRows = computed(() => invites.data.value?.pages.flatMap((p) => p.items) ?? [])

const joinMut = useJoinGroup()
const leaveMut = useLeaveGroup()
const updateMut = useUpdateGroup()
const memberMut = useUpdateGroupMember()
const decideMut = useDecideJoinRequest()
const inviteCreateMut = useCreateGroupInvite()
const inviteRevokeMut = useRevokeGroupInvite()
const announceMut = useCreateAnnouncement()
const deleteAnnMut = useDeleteAnnouncement()
const reportMut = useReportGroup()

// Frozen snapshots prevent cross-group or stale-revision overwrites when switching groups or background-refetching.
type FrozenTarget = { id: string; shortCode: string; revision: number; state: Group['state'] }

const joinOpen = ref(false)
const joinMessage = ref('')
const joinTarget = ref<FrozenTarget | null>(null)

const editOpen = ref(false)
const editTarget = ref<FrozenTarget | null>(null)
const lastUpdateAction = ref<'edit' | 'archive'>('edit')
const lastJoinLeaveAction = ref<{ kind: 'join' | 'leave'; target: FrozenTarget } | null>(null)
const lastMemberAction = ref<{
  id: string
  userId: string
  action: 'set_admin' | 'set_member' | 'transfer_owner' | 'remove'
} | null>(null)
const lastDecideAction = ref<{
  id: string
  requestId: string
  decision: 'approve' | 'reject'
} | null>(null)
const lastDeleteAnnAction = ref<{ id: string; announcementId: string } | null>(null)
const lastInviteAction = ref<
  | { kind: 'create'; target: FrozenTarget; maxUses: number; expiresDays: number }
  | { kind: 'revoke'; id: string; inviteId: string }
  | null
>(null)
const editForm = ref({
  name: '',
  description: '',
  kind: 'study' as Group['kind'],
  join_mode: 'open' as Group['join_mode'],
  visibility: 'school' as Group['visibility'],
  member_limit: 200,
  tags: [] as string[],
})

const annOpen = ref(false)
const annTarget = ref<FrozenTarget | null>(null)
const annForm = ref({ title: '', body: '', pinned: false })

const invMaxUses = ref(20)
const invExpiresDays = ref(7)
const freshInvite = ref<{ groupId: string; invite: GroupInvite } | null>(null)

const reportOpen = ref(false)
const reportTarget = ref<FrozenTarget | null>(null)
const reportKind = ref<'report' | 'appeal'>('report')
const reportCategory = ref<ViolationCategory | ''>('')
const reportReason = ref('')

// Synchronously clear all per-group ephemeral state when navigating between groups.
watch(
  code,
  () => {
    tab.value = 'announcements'
    reqState.value = 'pending'
    joinOpen.value = false
    joinTarget.value = null
    joinMessage.value = ''
    editOpen.value = false
    editTarget.value = null
    lastUpdateAction.value = 'edit'
    lastJoinLeaveAction.value = null
    lastMemberAction.value = null
    lastDecideAction.value = null
    lastDeleteAnnAction.value = null
    lastInviteAction.value = null
    annOpen.value = false
    annTarget.value = null
    annForm.value = { title: '', body: '', pinned: false }
    freshInvite.value = null
    reportOpen.value = false
    reportTarget.value = null
    reportCategory.value = ''
    reportReason.value = ''
    joinMut.reset()
    leaveMut.reset()
    updateMut.reset()
    memberMut.reset()
    decideMut.reset()
    inviteCreateMut.reset()
    inviteRevokeMut.reset()
    announceMut.reset()
    deleteAnnMut.reset()
    reportMut.reset()
  },
  { flush: 'sync' },
)

watch(
  isManager,
  (mgr) => {
    if (!mgr) {
      freshInvite.value = null
      if (tab.value === 'requests' || tab.value === 'invites') {
        tab.value = 'announcements'
      }
    }
  },
  { flush: 'sync' },
)

watch(tab, (nextTab) => {
  if (nextTab !== 'invites') freshInvite.value = null
})

function freezeGroup(g: Group): FrozenTarget {
  return { id: g.id, shortCode: g.short_code, revision: g.revision, state: g.state }
}

function startJoin() {
  const g = group.value
  if (!g) return
  joinMut.reset()
  const target = freezeGroup(g)
  if (g.join_mode === 'approval') {
    joinTarget.value = target
    joinMessage.value = ''
    joinOpen.value = true
    return
  }
  lastJoinLeaveAction.value = { kind: 'join', target }
  joinMut.mutate(
    { id: target.id },
    {
      onSuccess: () => {
        if (target.shortCode === code.value) toast(t('groups.joined'))
      },
    },
  )
}
function submitJoinRequest() {
  const target = joinTarget.value
  if (!target || joinMut.isPending.value) return
  joinMut.mutate(
    { id: target.id, message: joinMessage.value.trim() },
    {
      onSuccess: (res) => {
        if (target.shortCode !== code.value) return
        joinOpen.value = false
        joinTarget.value = null
        toast(res.status === 'pending' ? t('groups.requestSent') : t('groups.joined'))
      },
    },
  )
}

function doLeave() {
  const g = group.value
  if (!g || leaveMut.isPending.value) return
  const target = freezeGroup(g)
  lastJoinLeaveAction.value = { kind: 'leave', target }
  leaveMut.mutate(target.id, {
    onSuccess: () => {
      if (target.shortCode === code.value) toast(t('groups.left'))
    },
  })
}

function retryJoinOrLeave() {
  const last = lastJoinLeaveAction.value
  if (!last || last.target.shortCode !== code.value) {
    void groupQuery.refetch()
    return
  }
  if (last.kind === 'leave') {
    if (leaveMut.isPending.value) return
    leaveMut.mutate(last.target.id, {
      onSuccess: () => {
        if (last.target.shortCode === code.value) toast(t('groups.left'))
      },
    })
    return
  }
  if (joinMut.isPending.value) return
  joinMut.mutate(
    { id: last.target.id },
    {
      onSuccess: () => {
        if (last.target.shortCode === code.value) toast(t('groups.joined'))
      },
    },
  )
}

function openEdit() {
  const g = group.value
  if (!g) return
  updateMut.reset()
  lastUpdateAction.value = 'edit'
  editTarget.value = freezeGroup(g)
  editForm.value = {
    name: g.name,
    description: g.description,
    kind: g.kind,
    join_mode: g.join_mode,
    visibility: g.visibility,
    member_limit: g.member_limit,
    tags: [...g.tags],
  }
  editOpen.value = true
}
function submitEdit() {
  const target = editTarget.value
  if (!target || updateMut.isPending.value) return
  lastUpdateAction.value = 'edit'
  updateMut.mutate(
    {
      id: target.id,
      body: {
        expected_revision: target.revision,
        name: editForm.value.name.trim(),
        description: editForm.value.description.trim(),
        kind: editForm.value.kind,
        join_mode: editForm.value.join_mode,
        visibility: editForm.value.visibility,
        member_limit: Number(editForm.value.member_limit) || 200,
        tags: editForm.value.tags,
      },
    },
    {
      onSuccess: () => {
        if (target.shortCode !== code.value) return
        editOpen.value = false
        editTarget.value = null
        toast(t('groups.saved'))
      },
    },
  )
}
function doArchive() {
  const target = editTarget.value
  if (!target || target.state !== 'published' || updateMut.isPending.value) return
  lastUpdateAction.value = 'archive'
  updateMut.mutate(
    {
      id: target.id,
      body: { expected_revision: target.revision, archive: true },
    },
    {
      onSuccess: () => {
        if (target.shortCode !== code.value) return
        editOpen.value = false
        editTarget.value = null
        toast(t('groups.archived'))
      },
    },
  )
}
function retryUpdate() {
  if (lastUpdateAction.value === 'archive') {
    doArchive()
  } else {
    submitEdit()
  }
}

function openAnnouncement() {
  const g = group.value
  if (!g) return
  announceMut.reset()
  annTarget.value = freezeGroup(g)
  annForm.value = { title: '', body: '', pinned: false }
  annOpen.value = true
}
function submitAnnouncement() {
  const target = annTarget.value
  if (!target || announceMut.isPending.value) return
  announceMut.mutate(
    {
      id: target.id,
      title: annForm.value.title.trim(),
      body: annForm.value.body.trim(),
      pinned: annForm.value.pinned,
    },
    {
      onSuccess: () => {
        if (target.shortCode !== code.value) return
        annOpen.value = false
        annTarget.value = null
        annForm.value = { title: '', body: '', pinned: false }
        toast(t('groups.announcementCreated'))
      },
    },
  )
}

function submitCreateInvite() {
  const g = group.value
  if (!g || inviteCreateMut.isPending.value) return
  const target = freezeGroup(g)
  const maxUses = Number(invMaxUses.value) || 20
  const expiresDays = Number(invExpiresDays.value) || 7
  lastInviteAction.value = { kind: 'create', target, maxUses, expiresDays }
  inviteCreateMut.mutate(
    { id: target.id, maxUses, expiresDays },
    {
      onSuccess: (inv) => {
        // Guard against late responses arriving after navigating away, switching tabs, or losing manager role.
        if (target.shortCode !== code.value || tab.value !== 'invites' || !isManager.value) return
        if (inv.code) {
          freshInvite.value = { groupId: target.id, invite: inv }
          toast(t('groups.inviteCreated'))
        } else {
          freshInvite.value = null
        }
      },
    },
  )
}
function revokeInvite(id: string, inviteId: string) {
  lastInviteAction.value = { kind: 'revoke', id, inviteId }
  inviteRevokeMut.mutate(
    { id, inviteId },
    {
      onSuccess: () => {
        if (freshInvite.value?.invite.id === inviteId) {
          freshInvite.value = null
        }
      },
    },
  )
}
function retryInviteAction() {
  const last = lastInviteAction.value
  if (!last) {
    void invites.refetch()
    return
  }
  if (last.kind === 'revoke') {
    if (!inviteRevokeMut.isPending.value) revokeInvite(last.id, last.inviteId)
    return
  }
  if (inviteCreateMut.isPending.value || last.target.shortCode !== code.value) return
  inviteCreateMut.mutate(
    { id: last.target.id, maxUses: last.maxUses, expiresDays: last.expiresDays },
    {
      onSuccess: (inv) => {
        if (last.target.shortCode !== code.value || tab.value !== 'invites' || !isManager.value) return
        if (inv.code) {
          freshInvite.value = { groupId: last.target.id, invite: inv }
          toast(t('groups.inviteCreated'))
        } else {
          freshInvite.value = null
        }
      },
    },
  )
}
function runMemberAction(
  id: string,
  userId: string,
  action: 'set_admin' | 'set_member' | 'transfer_owner' | 'remove',
) {
  lastMemberAction.value = { id, userId, action }
  memberMut.mutate({ id, userId, action })
}
function retryMemberAction() {
  const last = lastMemberAction.value
  if (!last || memberMut.isPending.value) return
  memberMut.mutate(last)
}
function runDecide(id: string, requestId: string, decision: 'approve' | 'reject') {
  lastDecideAction.value = { id, requestId, decision }
  decideMut.mutate({ id, requestId, decision })
}
function retryDecide() {
  const last = lastDecideAction.value
  if (!last || decideMut.isPending.value) return
  decideMut.mutate(last)
}
function runDeleteAnnouncement(id: string, announcementId: string) {
  lastDeleteAnnAction.value = { id, announcementId }
  deleteAnnMut.mutate({ id, announcementId })
}
function retryDeleteAnnouncement() {
  const last = lastDeleteAnnAction.value
  if (!last || deleteAnnMut.isPending.value) return
  deleteAnnMut.mutate(last)
}
async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast(t('groups.copied'))
  } catch {
    toast(t('groups.copyFailed'))
  }
}

function openReport(kind: 'report' | 'appeal') {
  const g = group.value
  if (!g) return
  reportMut.reset()
  reportTarget.value = freezeGroup(g)
  reportKind.value = kind
  reportCategory.value = ''
  reportReason.value = ''
  reportOpen.value = true
}
function submitReport() {
  const target = reportTarget.value
  if (!target || reportMut.isPending.value) return
  reportMut.mutate(
    {
      id: target.id,
      kind: reportKind.value,
      category: reportKind.value === 'report' ? reportCategory.value || undefined : undefined,
      reason: reportReason.value.trim(),
    },
    {
      onSuccess: () => {
        if (target.shortCode !== code.value) return
        reportOpen.value = false
        reportTarget.value = null
        toast(
          reportKind.value === 'appeal'
            ? t('groups.appealSubmitted')
            : t('groups.reportSubmitted'),
        )
      },
    },
  )
}

function stateTone(state: Group['state']) {
  if (state === 'published') return 'success' as const
  if (state === 'pending') return 'warning' as const
  if (state === 'hidden' || state === 'removed') return 'danger' as const
  return 'neutral' as const
}

const uncertainOf = (err: unknown) => Boolean(err) && isUncertainMutation(err)
const joinError = computed(() => joinMut.error.value || leaveMut.error.value)
const inviteError = computed(() => inviteCreateMut.error.value || inviteRevokeMut.error.value)
const joinUncertain = computed(() => uncertainOf(joinMut.error.value))
const editUncertain = computed(() => uncertainOf(updateMut.error.value))
const annUncertain = computed(() => uncertainOf(announceMut.error.value))
const reportUncertain = computed(() => uncertainOf(reportMut.error.value))
</script>

<template>
  <div class="groups-page appear">
    <BackLink to="/groups" :label="t('groups.backToList')" />

    <AsyncState
      :status="groupQuery.error.value ? 'error' : groupQuery.isPending.value ? 'loading' : 'ready'"
      :error="groupQuery.error.value ? errorCode(groupQuery.error.value) : ''"
      :empty="!group"
      @retry="groupQuery.refetch()"
    >
      <template v-if="group">
        <PageHeader :title="group.name">
          <template #actions>
            <button
              v-if="
                group.state === 'published' &&
                !isActiveMember &&
                group.join_mode !== 'invite_only' &&
                group.my_request_state !== 'pending'
              "
              class="btn btn-primary"
              type="button"
              :disabled="joinMut.isPending.value"
              @click="startJoin"
            >
              {{ group.join_mode === 'approval' ? t('groups.applyJoin') : t('groups.joinAction') }}
            </button>
            <StatusTag v-else-if="group.my_request_state === 'pending'" tone="warning">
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
            <button
              v-if="isActiveMember"
              class="btn"
              type="button"
              :disabled="leaveMut.isPending.value"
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
            <StatusTag>{{ t('groups.joinModes.' + group.join_mode) }}</StatusTag>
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
          <MutationNotice
            :busy="joinMut.isPending.value || leaveMut.isPending.value"
            :error="joinError ? errorCode(joinError) : ''"
            :uncertain="uncertainOf(joinError)"
            @retry="retryJoinOrLeave"
          />
        </section>

        <TabBar v-model="tab" :tabs="tabs" :label="group.name" id-prefix="group-detail" />

        <div
          id="group-detail-panel"
          role="tabpanel"
          :aria-labelledby="'group-detail-tab-' + tab"
          class="list-stack"
        >
          <!-- Announcements -->
          <section v-if="tab === 'announcements'" class="list-stack">
            <div v-if="isManager && group.state === 'published'" class="tools">
              <button class="btn btn-primary" type="button" @click="openAnnouncement">
                <Megaphone aria-hidden="true" />{{ t('groups.newAnnouncement') }}
              </button>
            </div>
            <MutationNotice
              :busy="deleteAnnMut.isPending.value"
              :error="deleteAnnMut.error.value ? errorCode(deleteAnnMut.error.value) : ''"
              :uncertain="uncertainOf(deleteAnnMut.error.value)"
              @retry="retryDeleteAnnouncement"
            />
            <PagedState
              :status="
                announcements.error.value
                  ? 'error'
                  : announcements.isPending.value
                    ? 'loading'
                    : 'ready'
              "
              :error="announcements.error.value ? errorCode(announcements.error.value) : ''"
              :count="announcementRows.length"
              :next="
                announcements.data.value?.pages[announcements.data.value.pages.length - 1]
                  ?.next_cursor ?? ''
              "
              :appending="announcements.isFetchingNextPage.value"
              :empty-text="t('groups.emptyAnnouncements')"
              @retry="announcements.refetch()"
              @more="announcements.fetchNextPage()"
            >
              <div class="list-stack">
                <article v-for="a in announcementRows" :key="a.id" class="card group-card">
                  <div class="item-row">
                    <div class="group-meta">
                      <strong>{{ a.title }}</strong>
                      <StatusTag v-if="a.pinned" tone="info">{{ t('groups.pinned') }}</StatusTag>
                    </div>
                    <button
                      v-if="isManager && group.state === 'published'"
                      class="btn btn-sm"
                      type="button"
                      :disabled="deleteAnnMut.isPending.value"
                      @click="runDeleteAnnouncement(group.id, a.id)"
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
          </section>

          <!-- Members -->
          <section v-if="tab === 'members'" class="list-stack">
            <MutationNotice
              :busy="memberMut.isPending.value"
              :error="memberMut.error.value ? errorCode(memberMut.error.value) : ''"
              :uncertain="uncertainOf(memberMut.error.value)"
              @retry="retryMemberAction"
            />
            <PagedState
              :status="
                members.error.value ? 'error' : members.isPending.value ? 'loading' : 'ready'
              "
              :error="members.error.value ? errorCode(members.error.value) : ''"
              :count="memberRows.length"
              :next="
                members.data.value?.pages[members.data.value.pages.length - 1]?.next_cursor ?? ''
              "
              :appending="members.isFetchingNextPage.value"
              :empty-text="t('common.empty')"
              @retry="members.refetch()"
              @more="members.fetchNextPage()"
            >
              <div class="list-stack">
                <article v-for="m in memberRows" :key="m.user_id" class="card item-row">
                  <div class="group-meta">
                    <strong>{{ m.display_name || m.username || t('common.unknown') }}</strong>
                    <span v-if="m.username" class="small muted">@{{ m.username }}</span>
                    <StatusTag
                      :tone="
                        m.role === 'owner' ? 'success' : m.role === 'admin' ? 'info' : 'neutral'
                      "
                    >
                      {{ t('groups.roles.' + m.role) }}
                    </StatusTag>
                  </div>
                  <div
                    v-if="
                      group.state === 'published' &&
                      isManager &&
                      m.user_id !== principal?.id &&
                      m.role !== 'owner'
                    "
                    class="tools"
                  >
                    <button
                      v-if="isOwner && m.role === 'member'"
                      class="btn btn-sm"
                      type="button"
                      :disabled="memberMut.isPending.value"
                      @click="runMemberAction(group.id, m.user_id, 'set_admin')"
                    >
                      {{ t('groups.memberActions.setAdmin') }}
                    </button>
                    <button
                      v-if="isOwner && m.role === 'admin'"
                      class="btn btn-sm"
                      type="button"
                      :disabled="memberMut.isPending.value"
                      @click="runMemberAction(group.id, m.user_id, 'set_member')"
                    >
                      {{ t('groups.memberActions.setMember') }}
                    </button>
                    <button
                      v-if="isOwner"
                      class="btn btn-sm"
                      type="button"
                      :disabled="memberMut.isPending.value"
                      @click="runMemberAction(group.id, m.user_id, 'transfer_owner')"
                    >
                      {{ t('groups.memberActions.transferOwner') }}
                    </button>
                    <button
                      v-if="isOwner || m.role === 'member'"
                      class="btn btn-sm"
                      type="button"
                      :disabled="memberMut.isPending.value"
                      @click="runMemberAction(group.id, m.user_id, 'remove')"
                    >
                      {{ t('groups.memberActions.remove') }}
                    </button>
                  </div>
                </article>
              </div>
            </PagedState>
          </section>

          <!-- Join Requests (Managers) -->
          <section v-if="tab === 'requests' && isManager" class="list-stack">
            <div class="tools">
              <AppSelect v-model="reqState" class="select" :aria-label="t('groups.tabs.requests')">
                <option value="pending">{{ t('groups.requestStates.pending') }}</option>
                <option value="approved">{{ t('groups.requestStates.approved') }}</option>
                <option value="rejected">{{ t('groups.requestStates.rejected') }}</option>
                <option value="">{{ t('common.all') }}</option>
              </AppSelect>
            </div>
            <MutationNotice
              :busy="decideMut.isPending.value"
              :error="decideMut.error.value ? errorCode(decideMut.error.value) : ''"
              :uncertain="uncertainOf(decideMut.error.value)"
              @retry="retryDecide"
            />
            <PagedState
              :status="
                requests.error.value ? 'error' : requests.isPending.value ? 'loading' : 'ready'
              "
              :error="requests.error.value ? errorCode(requests.error.value) : ''"
              :count="requestRows.length"
              :next="
                requests.data.value?.pages[requests.data.value.pages.length - 1]?.next_cursor ?? ''
              "
              :appending="requests.isFetchingNextPage.value"
              :empty-text="t('groups.emptyRequests')"
              @retry="requests.refetch()"
              @more="requests.fetchNextPage()"
            >
              <div class="list-stack">
                <article v-for="r in requestRows" :key="r.id" class="card group-card">
                  <div class="item-row">
                    <div class="group-meta">
                      <strong>{{ r.display_name || r.username || t('common.unknown') }}</strong>
                      <span v-if="r.username" class="small muted">@{{ r.username }}</span>
                      <StatusTag>{{ t('groups.requestStates.' + r.state) }}</StatusTag>
                    </div>
                    <div v-if="r.state === 'pending' && group.state === 'published'" class="tools">
                      <button
                        class="btn btn-sm btn-primary"
                        type="button"
                        :disabled="decideMut.isPending.value"
                        @click="runDecide(group.id, r.id, 'approve')"
                      >
                        {{ t('groups.approve') }}
                      </button>
                      <button
                        class="btn btn-sm"
                        type="button"
                        :disabled="decideMut.isPending.value"
                        @click="runDecide(group.id, r.id, 'reject')"
                      >
                        {{ t('groups.reject') }}
                      </button>
                    </div>
                  </div>
                  <p v-if="r.message" class="body">{{ r.message }}</p>
                </article>
              </div>
            </PagedState>
          </section>

          <!-- Invites (Managers) -->
          <section v-if="tab === 'invites' && isManager" class="list-stack">
            <form
              v-if="group.state === 'published'"
              class="card group-form-stack"
              @submit.prevent="submitCreateInvite"
            >
              <div class="group-form-row">
                <label class="field">
                  <span class="field-label">{{ t('groups.fields.maxUses') }}</span>
                  <input
                    v-model.number="invMaxUses"
                    class="input"
                    type="number"
                    min="1"
                    max="500"
                  />
                </label>
                <label class="field">
                  <span class="field-label">{{ t('groups.fields.expiresDays') }}</span>
                  <input
                    v-model.number="invExpiresDays"
                    class="input"
                    type="number"
                    min="1"
                    max="30"
                  />
                </label>
              </div>
              <div class="tools">
                <button
                  class="btn btn-primary"
                  type="submit"
                  :disabled="inviteCreateMut.isPending.value"
                >
                  <Plus aria-hidden="true" />{{ t('groups.createInvite') }}
                </button>
              </div>
              <div
                v-if="freshInvite && freshInvite.groupId === group.id && freshInvite.invite.code"
                class="code-box"
                role="status"
              >
                <code data-testid="fresh-invite-code">{{ freshInvite.invite.code }}</code>
                <button
                  class="btn btn-sm"
                  type="button"
                  @click="copyText(freshInvite.invite.code!)"
                >
                  <Copy aria-hidden="true" />{{ t('groups.copyCode') }}
                </button>
              </div>
            </form>

            <MutationNotice
              :busy="inviteCreateMut.isPending.value || inviteRevokeMut.isPending.value"
              :error="inviteError ? errorCode(inviteError) : ''"
              :uncertain="uncertainOf(inviteError)"
              @retry="retryInviteAction"
            />

            <PagedState
              :status="
                invites.error.value ? 'error' : invites.isPending.value ? 'loading' : 'ready'
              "
              :error="invites.error.value ? errorCode(invites.error.value) : ''"
              :count="inviteRows.length"
              :next="
                invites.data.value?.pages[invites.data.value.pages.length - 1]?.next_cursor ?? ''
              "
              :appending="invites.isFetchingNextPage.value"
              :empty-text="t('groups.emptyInvites')"
              @retry="invites.refetch()"
              @more="invites.fetchNextPage()"
            >
              <div class="list-stack">
                <article v-for="inv in inviteRows" :key="inv.id" class="card item-row">
                  <div class="group-meta small">
                    <code>{{ inv.code_prefix }}…</code>
                    <span>{{ inv.used_count }} / {{ inv.max_uses }}</span>
                    <span class="muted">{{ format.date(inv.expires_at) }}</span>
                    <StatusTag v-if="inv.revoked_at" tone="danger">{{
                      t('groups.revoked')
                    }}</StatusTag>
                  </div>
                  <button
                    v-if="!inv.revoked_at"
                    class="btn btn-sm"
                    type="button"
                    :disabled="inviteRevokeMut.isPending.value"
                    @click="revokeInvite(group.id, inv.id)"
                  >
                    {{ t('groups.revoke') }}
                  </button>
                </article>
              </div>
            </PagedState>
          </section>
        </div>

        <!-- Join Approval Sheet -->
        <SheetDialog
          :open="joinOpen"
          :title="t('groups.applyJoin')"
          @close="
            () => {
              if (!joinMut.isPending.value && !joinUncertain) joinOpen = false
            }
          "
        >
          <form class="group-form-stack" @submit.prevent="submitJoinRequest">
            <label class="field">
              <span class="field-label">{{ t('groups.fields.joinMessage') }}</span>
              <textarea
                v-model="joinMessage"
                class="input"
                rows="3"
                maxlength="300"
                :disabled="joinUncertain"
              />
            </label>
            <MutationNotice
              :busy="joinMut.isPending.value"
              :error="joinMut.error.value ? errorCode(joinMut.error.value) : ''"
              :uncertain="joinUncertain"
              @retry="submitJoinRequest"
            />
            <button
              class="btn btn-primary"
              type="submit"
              :disabled="joinMut.isPending.value || joinUncertain"
            >
              {{ t('groups.submitRequest') }}
            </button>
          </form>
        </SheetDialog>

        <!-- Edit Group Sheet -->
        <SheetDialog
          :open="editOpen"
          :title="t('groups.edit')"
          wide
          @close="
            () => {
              if (!updateMut.isPending.value && !editUncertain) editOpen = false
            }
          "
        >
          <form class="group-form-stack" @submit.prevent="submitEdit">
            <label class="field">
              <span class="field-label">{{ t('groups.fields.name') }}</span>
              <input
                v-model="editForm.name"
                class="input"
                required
                minlength="2"
                maxlength="80"
                :disabled="editUncertain"
              />
            </label>
            <div class="group-form-row">
              <label class="field">
                <span class="field-label">{{ t('groups.kind') }}</span>
                <AppSelect v-model="editForm.kind" :disabled="editUncertain">
                  <option v-for="k in groupKinds" :key="k" :value="k">
                    {{ t('groups.kinds.' + k) }}
                  </option>
                </AppSelect>
              </label>
              <label class="field">
                <span class="field-label">{{ t('groups.fields.joinMode') }}</span>
                <AppSelect v-model="editForm.join_mode" :disabled="editUncertain">
                  <option v-for="m in joinModes" :key="m" :value="m">
                    {{ t('groups.joinModes.' + m) }}
                  </option>
                </AppSelect>
              </label>
              <label class="field">
                <span class="field-label">{{ t('groups.fields.visibility') }}</span>
                <AppSelect v-model="editForm.visibility" :disabled="editUncertain">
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
                  type="number"
                  min="2"
                  max="2000"
                  :disabled="editUncertain"
                />
              </label>
            </div>
            <label class="field">
              <span class="field-label">{{ t('groups.fields.description') }}</span>
              <textarea
                v-model="editForm.description"
                class="input"
                rows="3"
                maxlength="2000"
                :disabled="editUncertain"
              />
            </label>
            <TagInput
              v-model="editForm.tags"
              :label="t('groups.fields.tags')"
              :max="6"
              :max-length="32"
              :disabled="editUncertain"
            />
            <MutationNotice
              :busy="updateMut.isPending.value"
              :error="updateMut.error.value ? errorCode(updateMut.error.value) : ''"
              :uncertain="editUncertain"
              @retry="retryUpdate"
            />
            <div class="tools">
              <button
                class="btn btn-primary"
                type="submit"
                :disabled="updateMut.isPending.value || editUncertain"
              >
                {{ t('common.confirm') }}
              </button>
              <button
                v-if="editTarget?.state === 'published'"
                class="btn"
                type="button"
                :disabled="updateMut.isPending.value || editUncertain"
                @click="doArchive"
              >
                {{ t('groups.archiveAction') }}
              </button>
            </div>
          </form>
        </SheetDialog>

        <!-- New Announcement Sheet -->
        <SheetDialog
          :open="annOpen"
          :title="t('groups.newAnnouncement')"
          @close="
            () => {
              if (!announceMut.isPending.value && !annUncertain) annOpen = false
            }
          "
        >
          <form class="group-form-stack" @submit.prevent="submitAnnouncement">
            <label class="field">
              <span class="field-label">{{ t('groups.fields.announcementTitle') }}</span>
              <input
                v-model="annForm.title"
                class="input"
                name="announcement-title"
                required
                maxlength="120"
                :disabled="annUncertain"
              />
            </label>
            <label class="field">
              <span class="field-label">{{ t('groups.fields.announcementBody') }}</span>
              <textarea
                v-model="annForm.body"
                class="input"
                name="announcement-body"
                rows="4"
                required
                maxlength="4000"
                :disabled="annUncertain"
              />
            </label>
            <label class="tools">
              <input v-model="annForm.pinned" type="checkbox" :disabled="annUncertain" />
              <span>{{ t('groups.pinAnnouncement') }}</span>
            </label>
            <MutationNotice
              :busy="announceMut.isPending.value"
              :error="announceMut.error.value ? errorCode(announceMut.error.value) : ''"
              :uncertain="annUncertain"
              @retry="submitAnnouncement"
            />
            <button
              class="btn btn-primary"
              type="submit"
              :disabled="
                announceMut.isPending.value ||
                annUncertain ||
                !annForm.title.trim() ||
                !annForm.body.trim()
              "
            >
              {{ t('groups.publishAnnouncement') }}
            </button>
          </form>
        </SheetDialog>

        <!-- Report / Appeal Sheet -->
        <SheetDialog
          :open="reportOpen"
          :title="reportKind === 'appeal' ? t('groups.appeal') : t('groups.report')"
          @close="
            () => {
              if (!reportMut.isPending.value && !reportUncertain) reportOpen = false
            }
          "
        >
          <form class="group-form-stack" @submit.prevent="submitReport">
            <ViolationSelect
              v-if="reportKind === 'report'"
              v-model="reportCategory"
              :disabled="reportUncertain"
            />
            <label class="field">
              <span class="field-label">{{ t('groups.fields.reason') }}</span>
              <textarea
                v-model="reportReason"
                class="input"
                rows="3"
                required
                maxlength="500"
                :disabled="reportUncertain"
              />
            </label>
            <MutationNotice
              :busy="reportMut.isPending.value"
              :error="reportMut.error.value ? errorCode(reportMut.error.value) : ''"
              :uncertain="reportUncertain"
              @retry="submitReport"
            />
            <button
              class="btn btn-primary"
              type="submit"
              :disabled="
                reportMut.isPending.value ||
                reportUncertain ||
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
