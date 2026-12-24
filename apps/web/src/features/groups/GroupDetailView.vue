<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { Copy, Flag, Megaphone, Pencil, Plus, ShieldAlert, Trash2, Users } from 'lucide-vue-next'
import { errorCode, useFormat, useRuntime } from '@stuhelper/vue-core'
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
const isOwner = computed(() => group.value?.my_role === 'owner' || Boolean(group.value?.mine))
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
  if (isManager.value && group.value?.state !== 'removed') {
    base.push(
      { value: 'requests', label: t('groups.tabs.requests') },
      { value: 'invites', label: t('groups.tabs.invites') },
    )
  }
  return base
})
watch(isManager, (mgr) => {
  if (!mgr && (tab.value === 'requests' || tab.value === 'invites')) {
    tab.value = 'announcements'
  }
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

// Join dialog for approval mode
const joinOpen = ref(false)
const joinMessage = ref('')
function startJoin() {
  const g = group.value
  if (!g) return
  joinMut.reset()
  if (g.join_mode === 'approval') {
    joinMessage.value = ''
    joinOpen.value = true
    return
  }
  joinMut.mutate(
    { id: g.id },
    {
      onSuccess: () => toast(t('groups.joined')),
    },
  )
}
function submitJoinRequest() {
  const g = group.value
  if (!g || joinMut.isPending.value) return
  joinMut.mutate(
    { id: g.id, message: joinMessage.value.trim() },
    {
      onSuccess: (res) => {
        joinOpen.value = false
        toast(res.status === 'pending' ? t('groups.requestSent') : t('groups.joined'))
      },
    },
  )
}

function doLeave() {
  const g = group.value
  if (!g || leaveMut.isPending.value) return
  leaveMut.mutate(g.id, {
    onSuccess: () => toast(t('groups.left')),
  })
}

// Edit / Archive sheet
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
function openEdit() {
  const g = group.value
  if (!g) return
  updateMut.reset()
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
  const g = group.value
  if (!g || updateMut.isPending.value) return
  updateMut.mutate(
    {
      id: g.id,
      body: {
        expected_revision: g.revision,
        name: editForm.value.name.trim(),
        description: editForm.value.description.trim(),
        kind: editForm.value.kind,
        join_mode: editForm.value.join_mode,
        visibility: editForm.value.visibility,
        member_limit: Number(editForm.value.member_limit) || g.member_limit,
        tags: editForm.value.tags,
      },
    },
    {
      onSuccess: () => {
        editOpen.value = false
        toast(t('groups.saved'))
      },
    },
  )
}
function doArchive() {
  const g = group.value
  if (!g || updateMut.isPending.value) return
  updateMut.mutate(
    {
      id: g.id,
      body: { expected_revision: g.revision, archive: true },
    },
    {
      onSuccess: () => {
        editOpen.value = false
        toast(t('groups.archived'))
      },
    },
  )
}

// Announcements
const annOpen = ref(false)
const annForm = ref({ title: '', body: '', pinned: false })
function submitAnnouncement() {
  const g = group.value
  if (!g || announceMut.isPending.value) return
  announceMut.mutate(
    {
      id: g.id,
      title: annForm.value.title.trim(),
      body: annForm.value.body.trim(),
      pinned: annForm.value.pinned,
    },
    {
      onSuccess: () => {
        annOpen.value = false
        annForm.value = { title: '', body: '', pinned: false }
        toast(t('groups.announcementCreated'))
      },
    },
  )
}

// Invites
const invMaxUses = ref(20)
const invExpiresDays = ref(7)
const freshInvite = ref<GroupInvite | null>(null)
function submitCreateInvite() {
  const g = group.value
  if (!g || inviteCreateMut.isPending.value) return
  inviteCreateMut.mutate(
    { id: g.id, maxUses: Number(invMaxUses.value) || 20, expiresDays: Number(invExpiresDays.value) || 7 },
    {
      onSuccess: (inv) => {
        freshInvite.value = inv
        toast(t('groups.inviteCreated'))
      },
    },
  )
}
async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast(t('groups.copied'))
  } catch {
    toast(t('groups.copyFailed'))
  }
}

// Report / Appeal
const reportOpen = ref(false)
const reportKind = ref<'report' | 'appeal'>('report')
const reportCategory = ref<ViolationCategory | ''>('')
const reportReason = ref('')
function openReport(kind: 'report' | 'appeal') {
  reportMut.reset()
  reportKind.value = kind
  reportCategory.value = ''
  reportReason.value = ''
  reportOpen.value = true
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
    {
      onSuccess: () => {
        reportOpen.value = false
        toast(reportKind.value === 'appeal' ? t('groups.appealSubmitted') : t('groups.reportSubmitted'))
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
</script>

<template>
  <div class="groups-page appear">
    <BackLink to="/groups" :label="t('groups.backToList')" />

    <AsyncState
      :status="groupQuery.error.value ? 'error' : groupQuery.isPending.value ? 'loading' : 'ready'"
      :error="errorCode(groupQuery.error.value)"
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
            <StatusTag :tone="stateTone(group.state)">{{ t('groups.states.' + group.state) }}</StatusTag>
            <StatusTag tone="info">{{ t('groups.kinds.' + group.kind) }}</StatusTag>
            <StatusTag>{{ t('groups.joinModes.' + group.join_mode) }}</StatusTag>
            <StatusTag>{{ t('groups.visibilities.' + group.visibility) }}</StatusTag>
            <StatusTag v-if="group.my_role" tone="success">{{
              t('groups.roles.' + group.my_role)
            }}</StatusTag>
            <span><Users aria-hidden="true" /> {{ group.member_count }} / {{ group.member_limit }}</span>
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
            :error="errorCode(joinMut.error.value || leaveMut.error.value)"
            :uncertain="false"
            @retry="groupQuery.refetch()"
          />
        </section>

        <TabBar v-model="tab" :tabs="tabs" :label="group.name" id-prefix="group-detail" />

        <!-- Announcements -->
        <section v-if="tab === 'announcements'" class="list-stack">
          <div v-if="isManager && group.state === 'published'" class="tools">
            <button
              class="btn btn-primary"
              type="button"
              @click="
                () => {
                  announceMut.reset()
                  annOpen = true
                }
              "
            >
              <Megaphone aria-hidden="true" />{{ t('groups.newAnnouncement') }}
            </button>
          </div>
          <PagedState
            :status="
              announcements.error.value
                ? 'error'
                : announcements.isPending.value
                  ? 'loading'
                  : 'ready'
            "
            :error="errorCode(announcements.error.value)"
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
                    @click="deleteAnnMut.mutate({ id: group.id, announcementId: a.id })"
                  >
                    <Trash2 aria-hidden="true" />{{ t('groups.deleteAction') }}
                  </button>
                </div>
                <p class="body">{{ a.body }}</p>
                <span class="small muted">
                  {{ a.author_display_name || a.author_username }} · {{ format.date(a.created_at) }}
                </span>
              </article>
            </div>
          </PagedState>
        </section>

        <!-- Members -->
        <section v-if="tab === 'members'" class="list-stack">
          <MutationNotice
            :busy="memberMut.isPending.value"
            :error="errorCode(memberMut.error.value)"
            :uncertain="false"
            @retry="members.refetch()"
          />
          <PagedState
            :status="
              members.error.value ? 'error' : members.isPending.value ? 'loading' : 'ready'
            "
            :error="errorCode(members.error.value)"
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
                  <strong>{{ m.display_name || m.username }}</strong>
                  <span class="small muted">@{{ m.username }}</span>
                  <StatusTag :tone="m.role === 'owner' ? 'success' : m.role === 'admin' ? 'info' : 'neutral'">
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
                    @click="memberMut.mutate({ id: group.id, userId: m.user_id, action: 'set_admin' })"
                  >
                    {{ t('groups.memberActions.setAdmin') }}
                  </button>
                  <button
                    v-if="isOwner && m.role === 'admin'"
                    class="btn btn-sm"
                    type="button"
                    :disabled="memberMut.isPending.value"
                    @click="memberMut.mutate({ id: group.id, userId: m.user_id, action: 'set_member' })"
                  >
                    {{ t('groups.memberActions.setMember') }}
                  </button>
                  <button
                    v-if="isOwner"
                    class="btn btn-sm"
                    type="button"
                    :disabled="memberMut.isPending.value"
                    @click="memberMut.mutate({ id: group.id, userId: m.user_id, action: 'transfer_owner' })"
                  >
                    {{ t('groups.memberActions.transferOwner') }}
                  </button>
                  <button
                    v-if="isOwner || m.role === 'member'"
                    class="btn btn-sm"
                    type="button"
                    :disabled="memberMut.isPending.value"
                    @click="memberMut.mutate({ id: group.id, userId: m.user_id, action: 'remove' })"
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
            :error="errorCode(decideMut.error.value)"
            :uncertain="false"
            @retry="requests.refetch()"
          />
          <PagedState
            :status="
              requests.error.value ? 'error' : requests.isPending.value ? 'loading' : 'ready'
            "
            :error="errorCode(requests.error.value)"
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
                    <strong>{{ r.display_name || r.username }}</strong>
                    <span class="small muted">@{{ r.username }}</span>
                    <StatusTag>{{ t('groups.requestStates.' + r.state) }}</StatusTag>
                  </div>
                  <div v-if="r.state === 'pending' && group.state === 'published'" class="tools">
                    <button
                      class="btn btn-sm btn-primary"
                      type="button"
                      :disabled="decideMut.isPending.value"
                      @click="
                        decideMut.mutate({ id: group.id, requestId: r.id, decision: 'approve' })
                      "
                    >
                      {{ t('groups.approve') }}
                    </button>
                    <button
                      class="btn btn-sm"
                      type="button"
                      :disabled="decideMut.isPending.value"
                      @click="
                        decideMut.mutate({ id: group.id, requestId: r.id, decision: 'reject' })
                      "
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
            class="card form-stack"
            @submit.prevent="submitCreateInvite"
          >
            <div class="form-row">
              <label class="field">
                <span class="field-label">{{ t('groups.fields.maxUses') }}</span>
                <input v-model.number="invMaxUses" class="input" type="number" min="1" max="500" />
              </label>
              <label class="field">
                <span class="field-label">{{ t('groups.fields.expiresDays') }}</span>
                <input v-model.number="invExpiresDays" class="input" type="number" min="1" max="30" />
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
            <div v-if="freshInvite?.code" class="code-box" role="status">
              <code data-testid="fresh-invite-code">{{ freshInvite.code }}</code>
              <button
                class="btn btn-sm"
                type="button"
                @click="copyText(freshInvite.code!)"
              >
                <Copy aria-hidden="true" />{{ t('groups.copyCode') }}
              </button>
            </div>
          </form>

          <AsyncState
            :status="invites.error.value ? 'error' : invites.isPending.value ? 'loading' : 'ready'"
            :error="errorCode(invites.error.value)"
            :empty="!(invites.data.value?.length)"
            :empty-text="t('groups.emptyInvites')"
            @retry="invites.refetch()"
          >
            <div class="list-stack">
              <article v-for="inv in invites.data.value ?? []" :key="inv.id" class="card item-row">
                <div class="group-meta small">
                  <code>{{ inv.code_prefix }}…</code>
                  <span>{{ inv.used_count }} / {{ inv.max_uses }}</span>
                  <span class="muted">{{ format.date(inv.expires_at) }}</span>
                  <StatusTag v-if="inv.revoked_at" tone="danger">{{ t('groups.revoked') }}</StatusTag>
                </div>
                <button
                  v-if="!inv.revoked_at"
                  class="btn btn-sm"
                  type="button"
                  :disabled="inviteRevokeMut.isPending.value"
                  @click="inviteRevokeMut.mutate({ id: group.id, inviteId: inv.id })"
                >
                  {{ t('groups.revoke') }}
                </button>
              </article>
            </div>
          </AsyncState>
        </section>

        <!-- Join Approval Sheet -->
        <SheetDialog :open="joinOpen" :title="t('groups.applyJoin')" @close="joinOpen = false">
          <form class="form-stack" @submit.prevent="submitJoinRequest">
            <label class="field">
              <span class="field-label">{{ t('groups.fields.joinMessage') }}</span>
              <textarea v-model="joinMessage" class="input" rows="3" maxlength="300" />
            </label>
            <MutationNotice
              :busy="joinMut.isPending.value"
              :error="errorCode(joinMut.error.value)"
              :uncertain="false"
              @retry="submitJoinRequest"
            />
            <button class="btn btn-primary" type="submit" :disabled="joinMut.isPending.value">
              {{ t('groups.submitRequest') }}
            </button>
          </form>
        </SheetDialog>

        <!-- Edit Group Sheet -->
        <SheetDialog :open="editOpen" :title="t('groups.edit')" wide @close="editOpen = false">
          <form class="form-stack" @submit.prevent="submitEdit">
            <label class="field">
              <span class="field-label">{{ t('groups.fields.name') }}</span>
              <input v-model="editForm.name" class="input" required minlength="2" maxlength="80" />
            </label>
            <div class="form-row">
              <label class="field">
                <span class="field-label">{{ t('groups.kind') }}</span>
                <AppSelect v-model="editForm.kind">
                  <option v-for="k in groupKinds" :key="k" :value="k">
                    {{ t('groups.kinds.' + k) }}
                  </option>
                </AppSelect>
              </label>
              <label class="field">
                <span class="field-label">{{ t('groups.fields.joinMode') }}</span>
                <AppSelect v-model="editForm.join_mode">
                  <option v-for="m in joinModes" :key="m" :value="m">
                    {{ t('groups.joinModes.' + m) }}
                  </option>
                </AppSelect>
              </label>
              <label class="field">
                <span class="field-label">{{ t('groups.fields.visibility') }}</span>
                <AppSelect v-model="editForm.visibility">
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
                />
              </label>
            </div>
            <label class="field">
              <span class="field-label">{{ t('groups.fields.description') }}</span>
              <textarea v-model="editForm.description" class="input" rows="3" maxlength="2000" />
            </label>
            <TagInput v-model="editForm.tags" :label="t('groups.fields.tags')" :max="6" :max-length="32" />
            <MutationNotice
              :busy="updateMut.isPending.value"
              :error="errorCode(updateMut.error.value)"
              :uncertain="false"
              @retry="submitEdit"
            />
            <div class="tools">
              <button class="btn btn-primary" type="submit" :disabled="updateMut.isPending.value">
                {{ t('common.confirm') }}
              </button>
              <button class="btn" type="button" :disabled="updateMut.isPending.value" @click="doArchive">
                {{ t('groups.archiveAction') }}
              </button>
            </div>
          </form>
        </SheetDialog>

        <!-- New Announcement Sheet -->
        <SheetDialog :open="annOpen" :title="t('groups.newAnnouncement')" @close="annOpen = false">
          <form class="form-stack" @submit.prevent="submitAnnouncement">
            <label class="field">
              <span class="field-label">{{ t('groups.fields.announcementTitle') }}</span>
              <input
                v-model="annForm.title"
                class="input"
                name="announcement-title"
                required
                maxlength="120"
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
              />
            </label>
            <label class="tools">
              <input v-model="annForm.pinned" type="checkbox" />
              <span>{{ t('groups.pinAnnouncement') }}</span>
            </label>
            <MutationNotice
              :busy="announceMut.isPending.value"
              :error="errorCode(announceMut.error.value)"
              :uncertain="false"
              @retry="submitAnnouncement"
            />
            <button
              class="btn btn-primary"
              type="submit"
              :disabled="announceMut.isPending.value || !annForm.title.trim() || !annForm.body.trim()"
            >
              {{ t('groups.publishAnnouncement') }}
            </button>
          </form>
        </SheetDialog>

        <!-- Report / Appeal Sheet -->
        <SheetDialog
          :open="reportOpen"
          :title="reportKind === 'appeal' ? t('groups.appeal') : t('groups.report')"
          @close="reportOpen = false"
        >
          <form class="form-stack" @submit.prevent="submitReport">
            <ViolationSelect v-if="reportKind === 'report'" v-model="reportCategory" />
            <label class="field">
              <span class="field-label">{{ t('groups.fields.reason') }}</span>
              <textarea v-model="reportReason" class="input" rows="3" required maxlength="500" />
            </label>
            <MutationNotice
              :busy="reportMut.isPending.value"
              :error="errorCode(reportMut.error.value)"
              :uncertain="false"
              @retry="submitReport"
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
