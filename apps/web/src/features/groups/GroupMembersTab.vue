<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorCode, isUncertainMutation, useRuntime } from '@stuhelper/vue-core'
import PagedState from '../../shared/ui/PagedState.vue'
import StatusTag from '../../shared/ui/StatusTag.vue'
import MutationNotice from '../../shared/ui/MutationNotice.vue'
import { useGroupMembers, useUpdateGroupMember, type Group } from './api'

const props = defineProps<{
  groupId: string
  memberCount: number
  groupState: Group['state']
  isOwner: boolean
  isManager: boolean
}>()

const { t } = useI18n()
const { principal } = useRuntime()

const members = useGroupMembers(
  () => props.groupId,
  () => true,
)
const rows = computed(() => members.data.value?.pages.flatMap((p) => p.items) ?? [])
const nextCursor = computed(() => {
  const pages = members.data.value?.pages
  return pages?.[pages.length - 1]?.next_cursor ?? ''
})
// Only a complete list gives an exact count. A partial page gives a lower bound.
const emit = defineEmits<{ stale: [] }>()
watch(members.data, (data) => {
  if (data && (nextCursor.value ? rows.value.length >= props.memberCount : rows.value.length !== props.memberCount))
    emit('stale')
})
const memberMut = useUpdateGroupMember()

function retry() {
  const vars = memberMut.variables.value
  if (vars && !memberMut.isPending.value) memberMut.mutate(vars)
}
</script>

<template>
  <section class="list-stack">
    <MutationNotice
      :busy="memberMut.isPending.value"
      :error="memberMut.error.value ? errorCode(memberMut.error.value) : ''"
      :uncertain="Boolean(memberMut.error.value) && isUncertainMutation(memberMut.error.value)"
      @retry="retry"
    />
    <PagedState
      :status="members.error.value ? 'error' : members.isPending.value ? 'loading' : 'ready'"
      :error="members.error.value ? errorCode(members.error.value) : ''"
      :count="rows.length"
      :next="nextCursor"
      :appending="members.isFetchingNextPage.value"
      :append-error="members.isFetchNextPageError.value"
      :empty-text="t('common.empty')"
      @retry="members.refetch()"
      @more="members.fetchNextPage()"
    >
      <div class="list-stack">
        <article v-for="m in rows" :key="m.user_id" class="card item-row">
          <div class="group-meta">
            <strong>{{ m.display_name || m.username || t('common.unknown') }}</strong>
            <span v-if="m.username" class="small muted">@{{ m.username }}</span>
            <StatusTag
              :tone="m.role === 'owner' ? 'success' : m.role === 'admin' ? 'info' : 'neutral'"
            >
              {{ t('groups.roles.' + m.role) }}
            </StatusTag>
          </div>
          <div
            v-if="
              groupState === 'published' &&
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
              @click="memberMut.mutate({ id: groupId, userId: m.user_id, action: 'set_admin' })"
            >
              {{ t('groups.memberActions.setAdmin') }}
            </button>
            <button
              v-if="isOwner && m.role === 'admin'"
              class="btn btn-sm"
              type="button"
              :disabled="memberMut.isPending.value"
              @click="memberMut.mutate({ id: groupId, userId: m.user_id, action: 'set_member' })"
            >
              {{ t('groups.memberActions.setMember') }}
            </button>
            <button
              v-if="isOwner"
              class="btn btn-sm"
              type="button"
              :disabled="memberMut.isPending.value"
              @click="
                memberMut.mutate({ id: groupId, userId: m.user_id, action: 'transfer_owner' })
              "
            >
              {{ t('groups.memberActions.transferOwner') }}
            </button>
            <button
              v-if="isOwner || m.role === 'member'"
              class="btn btn-sm"
              type="button"
              :disabled="memberMut.isPending.value"
              @click="memberMut.mutate({ id: groupId, userId: m.user_id, action: 'remove' })"
            >
              {{ t('groups.memberActions.remove') }}
            </button>
          </div>
        </article>
      </div>
    </PagedState>
  </section>
</template>
