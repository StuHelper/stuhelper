<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { Copy, Flag, Megaphone, Pencil, Plus, ShieldAlert, Trash2, Users } from 'lucide-vue-next'
import { HttpError } from '@stuhelper/client-core'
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
  type UpdateGroupBody,
} from './api'
import './groups.css'

const { t } = useI18n()
const route = useRoute()
const toast = useToast()
const format = useFormat()
const { principal } = useRuntime()

const code = computed(() => String(route.params.code ?? ''))
const groupQuery = useGroup(() => code.value)
const group = computed(() => {
  const err = groupQuery.error.value
  if (err instanceof HttpError && (err.status === 403 || err.status === 404)) {
    return null
  }
  return groupQuery.data.value ?? null
})
const groupId = computed(() => group.value?.id ?? '')
const isOwner = computed(() => group.value?.my_role === 'owner' && Boolean(group.value?.mine))
const isManager = computed(
  () => group.value?.my_role === 'owner' || group.value?.my_role === 'admin',
)
const isActiveMember = computed(() => Boolean(group.value?.my_role))
// Tri-state authoritative membership: null while loading or on 403/404/network error so temporary errors
// never clear in-flight or uncertain join/leave mutations.
const authoritativeMember = computed<boolean | null>(() => {
  if (groupQuery.error.value || !group.value) return null
  return Boolean(group.value.my_role)
})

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
const hasRequestsTab = computed(() => tabs.value.some((item) => item.value === 'requests'))
const hasInvitesTab = computed(() => tabs.value.some((item) => item.value === 'invites'))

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
  () => hasRequestsTab.value && tab.value === 'requests',
)
const invites = useGroupInvites(
  () => groupId.value,
  () => hasInvitesTab.value && tab.value === 'invites',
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

// Frozen snapshots prevent cross-group, stale-revision, or in-flight edit drift on retry.
type FrozenTarget = { id: string; shortCode: string; revision: number; state: Group['state'] }

const joinOpen = ref(false)
const joinMessage = ref('')
const joinTarget = ref<FrozenTarget | null>(null)
const frozenJoinPayload = ref<{ target: FrozenTarget; message: string } | null>(null)

const editOpen = ref(false)
const editTarget = ref<FrozenTarget | null>(null)
const frozenUpdatePayload = ref<{
  kind: 'edit' | 'archive'
  target: FrozenTarget
  body: UpdateGroupBody
} | null>(null)

const frozenDirectJoinTarget = ref<FrozenTarget | null>(null)
const frozenLeaveTarget = ref<FrozenTarget | null>(null)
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
const frozenInviteCreatePayload = ref<{
  target: FrozenTarget
  maxUses: number
  expiresDays: number
} | null>(null)
const frozenInviteRevokePayload = ref<{ id: string; inviteId: string } | null>(null)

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
const frozenAnnPayload = ref<{
  target: FrozenTarget
  title: string
  body: string
  pinned: boolean
} | null>(null)

const invMaxUses = ref(20)
const invExpiresDays = ref(7)
const freshInvite = ref<{ groupId: string; invite: GroupInvite } | null>(null)

const reportOpen = ref(false)
const reportTarget = ref<FrozenTarget | null>(null)
const reportKind = ref<'report' | 'appeal'>('report')
const reportCategory = ref<ViolationCategory | ''>('')
const reportReason = ref('')
const frozenReportPayload = ref<{
  target: FrozenTarget
  kind: 'report' | 'appeal'
  category?: string
  reason: string
} | null>(null)

const uncertainOf = (err: unknown) => Boolean(err) && isUncertainMutation(err)
const joinUncertain = computed(() => uncertainOf(joinMut.error.value))
const joinLocked = computed(() => joinMut.isPending.value || joinUncertain.value)
const leaveUncertain = computed(() => uncertainOf(leaveMut.error.value))
const leaveLocked = computed(() => leaveMut.isPending.value || leaveUncertain.value)
const editUncertain = computed(() => uncertainOf(updateMut.error.value))
const editLocked = computed(() => updateMut.isPending.value || editUncertain.value)
const annUncertain = computed(() => uncertainOf(announceMut.error.value))
const annLocked = computed(() => announceMut.isPending.value || annUncertain.value)
const reportUncertain = computed(() => uncertainOf(reportMut.error.value))
const reportLocked = computed(() => reportMut.isPending.value || reportUncertain.value)
const inviteCreateUncertain = computed(() => uncertainOf(inviteCreateMut.error.value))
const inviteCreateLocked = computed(
  () => inviteCreateMut.isPending.value || inviteCreateUncertain.value,
)

// Synchronously clear all per-group ephemeral state when navigating between groups.
watch(
  code,
  () => {
    tab.value = 'announcements'
    reqState.value = 'pending'
    joinOpen.value = false
    joinTarget.value = null
    joinMessage.value = ''
    frozenJoinPayload.value = null
    editOpen.value = false
    editTarget.value = null
    frozenUpdatePayload.value = null
    frozenDirectJoinTarget.value = null
    frozenLeaveTarget.value = null
    lastMemberAction.value = null
    lastDecideAction.value = null
    lastDeleteAnnAction.value = null
    frozenInviteCreatePayload.value = null
    frozenInviteRevokePayload.value = null
    annOpen.value = false
    annTarget.value = null
    annForm.value = { title: '', body: '', pinned: false }
    frozenAnnPayload.value = null
    invMaxUses.value = 20
    invExpiresDays.value = 7
    freshInvite.value = null
    reportOpen.value = false
    reportTarget.value = null
    reportCategory.value = ''
    reportReason.value = ''
    frozenReportPayload.value = null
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
  tabs,
  (nextTabs) => {
    if (!nextTabs.some((item) => item.value === tab.value)) {
      tab.value = 'announcements'
      freshInvite.value = null
    } else if (!nextTabs.some((item) => item.value === 'invites')) {
      freshInvite.value = null
    }
  },
  { flush: 'sync' },
)

watch(tab, (nextTab) => {
  if (nextTab !== 'invites') freshInvite.value = null
})

watch(
  [authoritativeMember, () => joinMut.isPending.value, () => leaveMut.isPending.value],
  ([member, joinPending, leavePending]) => {
    if (member === null) return
    if (member && !joinPending) {
      if (joinOpen.value) {
        joinOpen.value = false
        joinTarget.value = null
        frozenJoinPayload.value = null
      }
      if (joinMut.error.value) {
        frozenDirectJoinTarget.value = null
        frozenJoinPayload.value = null
        joinTarget.value = null
        joinMut.reset()
      }
    }
    if (!member && !leavePending && leaveMut.error.value) {
      frozenLeaveTarget.value = null
      leaveMut.reset()
    }
  },
  { flush: 'sync' },
)

function freezeGroup(g: Group): FrozenTarget {
  return { id: g.id, shortCode: g.short_code, revision: g.revision, state: g.state }
}

function runDirectJoin(target: FrozenTarget) {
  joinMut.mutate(
    { id: target.id },
    {
      onSuccess: () => {
        frozenDirectJoinTarget.value = null
        if (target.shortCode === code.value) toast(t('groups.joined'))
      },
    },
  )
}
function startJoin() {
  const g = group.value
  if (!g || joinLocked.value) return
  if (!leaveMut.isPending.value) {
    leaveMut.reset()
    frozenLeaveTarget.value = null
  }
  joinMut.reset()
  frozenJoinPayload.value = null
  frozenDirectJoinTarget.value = null
  const target = freezeGroup(g)
  if (g.join_mode === 'approval') {
    joinTarget.value = target
    joinMessage.value = ''
    joinOpen.value = true
    return
  }
  frozenDirectJoinTarget.value = target
  runDirectJoin(target)
}
function retryDirectJoin() {
  const target = frozenDirectJoinTarget.value
  if (!target || joinMut.isPending.value || target.shortCode !== code.value) return
  runDirectJoin(target)
}
function runJoinRequest(payload: { target: FrozenTarget; message: string }) {
  joinMut.mutate(
    { id: payload.target.id, message: payload.message },
    {
      onSuccess: (res) => {
        if (payload.target.shortCode !== code.value) return
        joinOpen.value = false
        joinTarget.value = null
        frozenJoinPayload.value = null
        toast(res.status === 'pending' ? t('groups.requestSent') : t('groups.joined'))
      },
    },
  )
}
function submitJoinRequest() {
  const target = joinTarget.value
  if (!target || joinLocked.value || isActiveMember.value) return
  const payload = { target, message: joinMessage.value.trim() }
  frozenJoinPayload.value = payload
  runJoinRequest(payload)
}
function retryJoinRequest() {
  const payload = frozenJoinPayload.value
  if (!payload || joinMut.isPending.value) return
  runJoinRequest(payload)
}

function runLeave(target: FrozenTarget) {
  leaveMut.mutate(target.id, {
    onSuccess: () => {
      frozenLeaveTarget.value = null
      if (target.shortCode === code.value) toast(t('groups.left'))
    },
  })
}
function doLeave() {
  const g = group.value
  if (!g || leaveLocked.value) return
  if (!joinMut.isPending.value) {
    joinMut.reset()
    frozenDirectJoinTarget.value = null
    frozenJoinPayload.value = null
  }
  const target = freezeGroup(g)
  frozenLeaveTarget.value = target
  runLeave(target)
}
function retryLeave() {
  const target = frozenLeaveTarget.value
  if (!target || leaveMut.isPending.value || target.shortCode !== code.value) return
  runLeave(target)
}

function openEdit() {
  const g = group.value
  if (!g) return
  updateMut.reset()
  frozenUpdatePayload.value = null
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
function runUpdate(payload: {
  kind: 'edit' | 'archive'
  target: FrozenTarget
  body: UpdateGroupBody
}) {
  updateMut.mutate(
    { id: payload.target.id, body: payload.body },
    {
      onSuccess: () => {
        if (payload.target.shortCode !== code.value) return
        editOpen.value = false
        editTarget.value = null
        frozenUpdatePayload.value = null
        toast(payload.kind === 'archive' ? t('groups.archived') : t('groups.saved'))
      },
    },
  )
}
function submitEdit() {
  const target = editTarget.value
  if (!target || editLocked.value) return
  const payload: { kind: 'edit'; target: FrozenTarget; body: UpdateGroupBody } = {
    kind: 'edit',
    target,
    body: {
      expected_revision: target.revision,
      name: editForm.value.name.trim(),
      description: editForm.value.description.trim(),
      kind: editForm.value.kind,
      join_mode: editForm.value.join_mode,
      visibility: editForm.value.visibility,
      member_limit: Number(editForm.value.member_limit) || 200,
      tags: [...editForm.value.tags],
    },
  }
  frozenUpdatePayload.value = payload
  runUpdate(payload)
}
function doArchive() {
  const target = editTarget.value
  if (!target || target.state !== 'published' || editLocked.value) return
  const payload: { kind: 'archive'; target: FrozenTarget; body: UpdateGroupBody } = {
    kind: 'archive',
    target,
    body: { expected_revision: target.revision, archive: true },
  }
  frozenUpdatePayload.value = payload
  runUpdate(payload)
}
function retryUpdate() {
  const payload = frozenUpdatePayload.value
  if (!payload || updateMut.isPending.value) return
  runUpdate(payload)
}

function openAnnouncement() {
  const g = group.value
  if (!g) return
  announceMut.reset()
  frozenAnnPayload.value = null
  annTarget.value = freezeGroup(g)
  annForm.value = { title: '', body: '', pinned: false }
  annOpen.value = true
}
function runAnnouncement(payload: {
  target: FrozenTarget
  title: string
  body: string
  pinned: boolean
}) {
  announceMut.mutate(
    {
      id: payload.target.id,
      title: payload.title,
      body: payload.body,
      pinned: payload.pinned,
    },
    {
      onSuccess: () => {
        if (payload.target.shortCode !== code.value) return
        annOpen.value = false
        annTarget.value = null
        frozenAnnPayload.value = null
        annForm.value = { title: '', body: '', pinned: false }
        toast(t('groups.announcementCreated'))
      },
    },
  )
}
function submitAnnouncement() {
  const target = annTarget.value
  if (!target || annLocked.value) return
  const payload = {
    target,
    title: annForm.value.title.trim(),
    body: annForm.value.body.trim(),
    pinned: annForm.value.pinned,
  }
  frozenAnnPayload.value = payload
  runAnnouncement(payload)
}
function retryAnnouncement() {
  const payload = frozenAnnPayload.value
  if (!payload || announceMut.isPending.value) return
  runAnnouncement(payload)
}

function runCreateInvite(payload: {
  target: FrozenTarget
  maxUses: number
  expiresDays: number
}) {
  inviteCreateMut.mutate(
    {
      id: payload.target.id,
      maxUses: payload.maxUses,
      expiresDays: payload.expiresDays,
    },
    {
      onSuccess: (inv) => {
        frozenInviteCreatePayload.value = null
        // Guard against late responses arriving after navigating away, switching tabs, or losing invites access.
        if (
          payload.target.shortCode !== code.value ||
          tab.value !== 'invites' ||
          !hasInvitesTab.value
        ) {
          return
        }
        if (inv.code) {
          freshInvite.value = { groupId: payload.target.id, invite: inv }
          toast(t('groups.inviteCreated'))
        } else {
          freshInvite.value = null
        }
      },
    },
  )
}
function submitCreateInvite() {
  const g = group.value
  if (!g || inviteCreateLocked.value) return
  const target = freezeGroup(g)
  const payload = {
    target,
    maxUses: Number(invMaxUses.value) || 20,
    expiresDays: Number(invExpiresDays.value) || 7,
  }
  frozenInviteCreatePayload.value = payload
  runCreateInvite(payload)
}
function retryCreateInvite() {
  const payload = frozenInviteCreatePayload.value
  if (!payload || inviteCreateMut.isPending.value || payload.target.shortCode !== code.value) return
  runCreateInvite(payload)
}

function runRevokeInvite(payload: { id: string; inviteId: string }) {
  inviteRevokeMut.mutate(payload, {
    onSuccess: () => {
      frozenInviteRevokePayload.value = null
      if (freshInvite.value?.invite.id === payload.inviteId) {
        freshInvite.value = null
      }
    },
    onError: (err) => {
      if (
        err instanceof HttpError &&
        err.status === 404 &&
        freshInvite.value?.invite.id === payload.inviteId
      ) {
        freshInvite.value = null
      }
    },
  })
}
function revokeInvite(id: string, inviteId: string) {
  if (inviteRevokeMut.isPending.value) return
  const payload = { id, inviteId }
  frozenInviteRevokePayload.value = payload
  runRevokeInvite(payload)
}
function retryRevokeInvite() {
  const payload = frozenInviteRevokePayload.value
  if (!payload || inviteRevokeMut.isPending.value) return
  runRevokeInvite(payload)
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
  frozenReportPayload.value = null
  reportTarget.value = freezeGroup(g)
  reportKind.value = kind
  reportCategory.value = ''
  reportReason.value = ''
  reportOpen.value = true
}
function runReport(payload: {
  target: FrozenTarget
  kind: 'report' | 'appeal'
  category?: string
  reason: string
}) {
  reportMut.mutate(
    {
      id: payload.target.id,
      kind: payload.kind,
      category: payload.category,
      reason: payload.reason,
    },
    {
      onSuccess: () => {
        if (payload.target.shortCode !== code.value) return
        reportOpen.value = false
        reportTarget.value = null
        frozenReportPayload.value = null
        toast(
          payload.kind === 'appeal' ? t('groups.appealSubmitted') : t('groups.reportSubmitted'),
        )
      },
    },
  )
}
function submitReport() {
  const target = reportTarget.value
  if (!target || reportLocked.value) return
  const payload = {
    target,
    kind: reportKind.value,
    category: reportKind.value === 'report' ? reportCategory.value || undefined : undefined,
    reason: reportReason.value.trim(),
  }
  frozenReportPayload.value = payload
  runReport(payload)
}
function retryReport() {
  const payload = frozenReportPayload.value
  if (!payload || reportMut.isPending.value) return
  runReport(payload)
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
                !(group.join_mode === 'approval' && group.my_request_state === 'pending')
              "
              class="btn btn-primary"
              type="button"
              :disabled="joinLocked"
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
            <button
              v-if="isActiveMember"
              class="btn"
              type="button"
              :disabled="leaveLocked"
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
          <div data-testid="group-join-notice">
            <MutationNotice
              :busy="!joinOpen && joinMut.isPending.value"
              :error="!joinOpen && joinMut.error.value ? errorCode(joinMut.error.value) : ''"
              :uncertain="!joinOpen && joinUncertain"
              @retry="retryDirectJoin"
            />
          </div>
          <div data-testid="group-leave-notice">
            <MutationNotice
              :busy="leaveMut.isPending.value"
              :error="leaveMut.error.value ? errorCode(leaveMut.error.value) : ''"
              :uncertain="leaveUncertain"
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
          <section v-if="tab === 'requests' && hasRequestsTab" class="list-stack">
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
          <section v-if="tab === 'invites' && hasInvitesTab" class="list-stack">
            <form
              v-if="group.state === 'published'"
              class="card group-form-stack"
              data-testid="invite-create-form"
              @submit.prevent="submitCreateInvite"
            >
              <div class="group-form-row">
                <label class="field">
                  <span class="field-label">{{ t('groups.fields.maxUses') }}</span>
                  <input
                    v-model.number="invMaxUses"
                    class="input"
                    name="invite-max-uses"
                    type="number"
                    min="1"
                    max="500"
                    :disabled="inviteCreateLocked"
                  />
                </label>
                <label class="field">
                  <span class="field-label">{{ t('groups.fields.expiresDays') }}</span>
                  <input
                    v-model.number="invExpiresDays"
                    class="input"
                    name="invite-expires-days"
                    type="number"
                    min="1"
                    max="30"
                    :disabled="inviteCreateLocked"
                  />
                </label>
              </div>
              <MutationNotice
                :busy="inviteCreateMut.isPending.value"
                :error="inviteCreateMut.error.value ? errorCode(inviteCreateMut.error.value) : ''"
                :uncertain="inviteCreateUncertain"
                @retry="retryCreateInvite"
              />
              <div class="tools">
                <button class="btn btn-primary" type="submit" :disabled="inviteCreateLocked">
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

            <div data-testid="invite-revoke-notice">
              <MutationNotice
                :busy="inviteRevokeMut.isPending.value"
                :error="inviteRevokeMut.error.value ? errorCode(inviteRevokeMut.error.value) : ''"
                :uncertain="uncertainOf(inviteRevokeMut.error.value)"
                @retry="retryRevokeInvite"
              />
            </div>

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
              if (!joinLocked) {
                joinOpen = false
                frozenJoinPayload = null
              }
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
                :disabled="joinLocked"
              />
            </label>
            <MutationNotice
              :busy="joinMut.isPending.value"
              :error="joinMut.error.value ? errorCode(joinMut.error.value) : ''"
              :uncertain="joinUncertain"
              @retry="retryJoinRequest"
            />
            <button class="btn btn-primary" type="submit" :disabled="joinLocked">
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
              if (!editLocked) {
                editOpen = false
                frozenUpdatePayload = null
              }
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
                :disabled="editLocked"
              />
            </label>
            <div class="group-form-row">
              <label class="field">
                <span class="field-label">{{ t('groups.kind') }}</span>
                <AppSelect v-model="editForm.kind" :disabled="editLocked">
                  <option v-for="k in groupKinds" :key="k" :value="k">
                    {{ t('groups.kinds.' + k) }}
                  </option>
                </AppSelect>
              </label>
              <label class="field">
                <span class="field-label">{{ t('groups.fields.joinMode') }}</span>
                <AppSelect v-model="editForm.join_mode" :disabled="editLocked">
                  <option v-for="m in joinModes" :key="m" :value="m">
                    {{ t('groups.joinModes.' + m) }}
                  </option>
                </AppSelect>
              </label>
              <label class="field">
                <span class="field-label">{{ t('groups.fields.visibility') }}</span>
                <AppSelect v-model="editForm.visibility" :disabled="editLocked">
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
                  :disabled="editLocked"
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
                :disabled="editLocked"
              />
            </label>
            <TagInput
              v-model="editForm.tags"
              :label="t('groups.fields.tags')"
              :max="6"
              :max-length="32"
              :disabled="editLocked"
            />
            <MutationNotice
              :busy="updateMut.isPending.value"
              :error="updateMut.error.value ? errorCode(updateMut.error.value) : ''"
              :uncertain="editUncertain"
              @retry="retryUpdate"
            />
            <div class="tools">
              <button class="btn btn-primary" type="submit" :disabled="editLocked">
                {{ t('common.confirm') }}
              </button>
              <button
                v-if="editTarget?.state === 'published'"
                class="btn"
                type="button"
                :disabled="editLocked"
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
              if (!annLocked) {
                annOpen = false
                frozenAnnPayload = null
              }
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
                :disabled="annLocked"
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
                :disabled="annLocked"
              />
            </label>
            <label class="tools">
              <input v-model="annForm.pinned" type="checkbox" :disabled="annLocked" />
              <span>{{ t('groups.pinAnnouncement') }}</span>
            </label>
            <MutationNotice
              :busy="announceMut.isPending.value"
              :error="announceMut.error.value ? errorCode(announceMut.error.value) : ''"
              :uncertain="annUncertain"
              @retry="retryAnnouncement"
            />
            <button
              class="btn btn-primary"
              type="submit"
              :disabled="annLocked || !annForm.title.trim() || !annForm.body.trim()"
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
              if (!reportLocked) {
                reportOpen = false
                frozenReportPayload = null
              }
            }
          "
        >
          <form class="group-form-stack" @submit.prevent="submitReport">
            <ViolationSelect
              v-if="reportKind === 'report'"
              v-model="reportCategory"
              :disabled="reportLocked"
            />
            <label class="field">
              <span class="field-label">{{ t('groups.fields.reason') }}</span>
              <textarea
                v-model="reportReason"
                class="input"
                rows="3"
                required
                maxlength="500"
                :disabled="reportLocked"
              />
            </label>
            <MutationNotice
              :busy="reportMut.isPending.value"
              :error="reportMut.error.value ? errorCode(reportMut.error.value) : ''"
              :uncertain="reportUncertain"
              @retry="retryReport"
            />
            <button
              class="btn btn-primary"
              type="submit"
              :disabled="
                reportLocked ||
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
