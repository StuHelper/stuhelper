<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Plus } from 'lucide-vue-next'
import { HttpError } from '@stuhelper/client-core'
import { errorCode, isUncertainMutation, useFormat } from '@stuhelper/vue-core'
import { useToast } from '../../shared/ui/toast'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import AppSelect from '../../shared/ui/AppSelect.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import {
  useCreateGroupInvite,
  useDecideJoinRequest,
  useGroupInvites,
  useGroupJoinRequests,
  useRevokeGroupInvite,
  type Group,
  type GroupInvite,
} from './api'

const props = defineProps<{
  canRevoke: boolean
  groupId: string
  groupState: Group['state']
  section: 'requests' | 'invites'
}>()

const { t } = useI18n()
const toast = useToast()
const format = useFormat()

let active = true
onUnmounted(() => {
  active = false
})

const reqState = ref<'' | 'pending' | 'approved' | 'rejected' | 'canceled'>('pending')
const requests = useGroupJoinRequests(
  () => props.groupId,
  () => reqState.value,
  () => props.section === 'requests',
)
const invites = useGroupInvites(
  () => props.groupId,
  () => props.section === 'invites',
)

const requestRows = computed(() => requests.data.value?.pages.flatMap((p) => p.items) ?? [])
const inviteRows = computed(() => invites.data.value?.pages.flatMap((p) => p.items) ?? [])
const reqNext = computed(() => {
  const pages = requests.data.value?.pages
  return pages?.[pages.length - 1]?.next_cursor ?? ''
})
const invNext = computed(() => {
  const pages = invites.data.value?.pages
  return pages?.[pages.length - 1]?.next_cursor ?? ''
})

const decideMut = useDecideJoinRequest()
const inviteCreateMut = useCreateGroupInvite()
const inviteRevokeMut = useRevokeGroupInvite()

const invMaxUses = ref(20)
const invExpiresDays = ref(7)
const freshInvite = ref<GroupInvite | null>(null)
let inviteTabSeq = 0

watch(
  () => props.section,
  (next) => {
    inviteTabSeq++
    if (next !== 'invites') freshInvite.value = null
  },
)

function createInvite(payload: { id: string; maxUses?: number; expiresDays?: number }) {
  const seq = inviteTabSeq
  inviteCreateMut.mutate(payload, {
    onSuccess: (inv) => {
      if (!active || props.section !== 'invites' || seq !== inviteTabSeq) return
      freshInvite.value = inv.code ? inv : null
      toast(t(inv.code ? 'groups.inviteCreated' : 'groups.inviteReplayed'))
    },
  })
}

function submitCreateInvite() {
  if (inviteCreateMut.isPending.value || props.groupState !== 'published' ||
    !Number.isInteger(invMaxUses.value) || invMaxUses.value < 1 || invMaxUses.value > 500 ||
    !Number.isInteger(invExpiresDays.value) || invExpiresDays.value < 1 || invExpiresDays.value > 30) return
  createInvite({
    id: props.groupId,
    maxUses: invMaxUses.value,
    expiresDays: invExpiresDays.value,
  })
}

function retryCreateInvite() {
  const vars = inviteCreateMut.variables.value
  if (vars && !inviteCreateMut.isPending.value) createInvite(vars)
}

function revokeInvite(inviteId: string) {
  if (!props.canRevoke || inviteRevokeMut.isPending.value) return
  inviteRevokeMut.mutate(
    { id: props.groupId, inviteId },
    {
      onSuccess: () => {
        if (freshInvite.value?.id === inviteId) freshInvite.value = null
      },
      onError: (err) => {
        if (err instanceof HttpError && err.status === 404 && freshInvite.value?.id === inviteId) {
          freshInvite.value = null
        }
      },
    },
  )
}

function retryRevokeInvite() {
  const vars = inviteRevokeMut.variables.value
  if (vars && !inviteRevokeMut.isPending.value) revokeInvite(vars.inviteId)
}

function retryDecide() {
  const vars = decideMut.variables.value
  if (vars && !decideMut.isPending.value) decideMut.mutate(vars)
}

async function copyText(text: string) {
  try {
    if (!globalThis.navigator?.clipboard?.writeText) return toast(t('groups.copyFailed'))
    await navigator.clipboard.writeText(text)
    toast(t('groups.copied'))
  } catch {
    toast(t('groups.copyFailed'))
  }
}
</script>

<template>
  <section v-if="section === 'requests'" class="list-stack">
    <div class="tools">
      <AppSelect v-model="reqState" class="select" :aria-label="t('groups.tabs.requests')">
        <option value="pending">{{ t('groups.requestStates.pending') }}</option>
        <option value="approved">{{ t('groups.requestStates.approved') }}</option>
        <option value="canceled">{{ t('groups.requestStates.canceled') }}</option>
        <option value="rejected">{{ t('groups.requestStates.rejected') }}</option>
        <option value="">{{ t('common.all') }}</option>
      </AppSelect>
    </div>
    <MutationNotice
      :busy="decideMut.isPending.value"
      :error="decideMut.error.value ? errorCode(decideMut.error.value) : ''"
      :uncertain="Boolean(decideMut.error.value) && isUncertainMutation(decideMut.error.value)"
      @retry="retryDecide"
    />
    <PagedState
      :status="requests.error.value ? 'error' : requests.isPending.value ? 'loading' : 'ready'"
      :error="requests.error.value ? errorCode(requests.error.value) : ''"
      :count="requestRows.length"
      :next="reqNext"
      :appending="requests.isFetchingNextPage.value"
      :append-error="requests.isFetchNextPageError.value"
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
            <div v-if="r.state === 'pending' && groupState === 'published'" class="tools">
              <button
                class="btn btn-sm btn-primary"
                type="button"
                :disabled="decideMut.isPending.value"
                @click="decideMut.mutate({ id: groupId, requestId: r.id, decision: 'approve' })"
              >
                {{ t('groups.approve') }}
              </button>
              <button
                class="btn btn-sm"
                type="button"
                :disabled="decideMut.isPending.value"
                @click="decideMut.mutate({ id: groupId, requestId: r.id, decision: 'reject' })"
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

  <section v-else class="list-stack">
    <form
      v-if="groupState === 'published'"
      class="card group-form-stack"
      data-testid="invite-create-form"
      @submit.prevent="submitCreateInvite"
    >
      <fieldset class="group-form-row group-form-stack" :disabled="inviteCreateMut.isPending.value">
        <label class="field">
          <span class="field-label">{{ t('groups.fields.maxUses') }}</span>
          <input
            v-model.number="invMaxUses"
            class="input"
            name="invite-max-uses"
            type="number" required
            min="1"
            max="500"
          />
        </label>
        <label class="field">
          <span class="field-label">{{ t('groups.fields.expiresDays') }}</span>
          <input
            v-model.number="invExpiresDays"
            class="input"
            name="invite-expires-days"
            type="number" required
            min="1"
            max="30"
          />
        </label>
      </fieldset>
      <MutationNotice
        :busy="inviteCreateMut.isPending.value"
        :error="inviteCreateMut.error.value ? errorCode(inviteCreateMut.error.value) : ''"
        :uncertain="
          Boolean(inviteCreateMut.error.value) && isUncertainMutation(inviteCreateMut.error.value)
        "
        @retry="retryCreateInvite"
      />
      <div class="tools">
        <button class="btn btn-primary" type="submit" :disabled="inviteCreateMut.isPending.value">
          <Plus aria-hidden="true" />{{ t('groups.createInvite') }}
        </button>
      </div>
      <div v-if="freshInvite?.code" class="code-box" role="status">
        <code data-testid="fresh-invite-code">{{ freshInvite.code }}</code>
        <button class="btn btn-sm" type="button" @click="copyText(freshInvite.code!)">
          <Copy aria-hidden="true" />{{ t('groups.copyCode') }}
        </button>
      </div>
    </form>

    <div v-if="canRevoke" data-testid="invite-revoke-notice">
      <MutationNotice
        :busy="inviteRevokeMut.isPending.value"
        :error="inviteRevokeMut.error.value ? errorCode(inviteRevokeMut.error.value) : ''"
        :uncertain="
          Boolean(inviteRevokeMut.error.value) && isUncertainMutation(inviteRevokeMut.error.value)
        "
        @retry="retryRevokeInvite"
      />
    </div>

    <PagedState
      :status="invites.error.value ? 'error' : invites.isPending.value ? 'loading' : 'ready'"
      :error="invites.error.value ? errorCode(invites.error.value) : ''"
      :count="inviteRows.length"
      :next="invNext"
      :appending="invites.isFetchingNextPage.value"
      :append-error="invites.isFetchNextPageError.value"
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
            <StatusTag v-if="inv.revoked_at" tone="danger">{{ t('groups.revoked') }}</StatusTag>
          </div>
          <button
            v-if="canRevoke && !inv.revoked_at"
            class="btn btn-sm"
            type="button"
            :disabled="inviteRevokeMut.isPending.value"
            @click="revokeInvite(inv.id)"
          >
            {{ t('groups.revoke') }}
          </button>
        </article>
      </div>
    </PagedState>
  </section>
</template>
