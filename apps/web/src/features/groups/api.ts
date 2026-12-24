import { HttpError } from '@stuhelper/client-core'
import {
  useRuntime,
  useScopedMutation,
  useScopedPages,
  useScopedQuery,
} from '@stuhelper/vue-core'
import type { Schema } from '../../shared/school'

export type Group = Schema['Group']
export type GroupPage = Schema['GroupPage']
export type GroupReceipt = Schema['GroupReceipt']
export type GroupMember = Schema['GroupMember']
export type GroupMemberPage = Schema['GroupMemberPage']
export type GroupJoinRequest = Schema['GroupJoinRequest']
export type GroupJoinRequestPage = Schema['GroupJoinRequestPage']
export type JoinRequestDecisionReceipt = Schema['JoinRequestDecisionReceipt']
export type GroupInvite = Schema['GroupInvite']
export type GroupInvitePage = Schema['GroupInvitePage']
export type GroupAnnouncement = Schema['GroupAnnouncement']
export type GroupAnnouncementPage = Schema['GroupAnnouncementPage']
export type CreateGroupBody = Schema['CreateGroupBody']
export type UpdateGroupBody = Schema['UpdateGroupBody']
export type JoinGroupResult = Schema['JoinGroupResult']

export const groupKinds = ['study', 'club', 'course', 'project', 'interest'] as const
export const joinModes = ['open', 'approval', 'invite_only'] as const
export const visibilities = ['school', 'members_only'] as const

export const groupPath = (code: string) => '/groups/' + code

function useInvalidateGroups() {
  const { client, sessionEpoch } = useRuntime()
  return async () => {
    const epoch = sessionEpoch.value
    await Promise.all([
      client.invalidateQueries({ queryKey: ['groups-browse', epoch] }),
      client.invalidateQueries({ queryKey: ['groups-mine', epoch] }),
      client.invalidateQueries({ queryKey: ['group-detail', epoch] }),
      client.invalidateQueries({ queryKey: ['group-members', epoch] }),
      client.invalidateQueries({ queryKey: ['group-requests', epoch] }),
      client.invalidateQueries({ queryKey: ['group-invites', epoch] }),
      client.invalidateQueries({ queryKey: ['group-announcements', epoch] }),
    ])
  }
}

export function useSchoolGroups(
  school: () => string,
  filters: () => { campus?: string; kind?: Group['kind']; q?: string },
) {
  return useScopedPages<GroupPage>({
    name: 'groups-browse',
    enabled: () => !!school(),
    args: () => [school(), filters()],
    load: async (api, cursor) => {
      const f = filters()
      return (
        await api().GET('/api/v1/schools/{school}/groups', {
          params: {
            path: { school: school() },
            query: {
              campus: f.campus || undefined,
              kind: f.kind || undefined,
              q: f.q || undefined,
              cursor,
              limit: 20,
            },
          },
        })
      ).data!
    },
  })
}

export function useMyGroups(enabled: () => boolean = () => true, school: () => string = () => '') {
  return useScopedPages<GroupPage>({
    name: 'groups-mine',
    enabled,
    args: () => [school()],
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/me/groups', {
          params: { query: { school: school() || undefined, cursor, limit: 20 } },
        })
      ).data!,
  })
}

export function useGroup(code: () => string) {
  return useScopedQuery(
    'group-detail',
    async (api) => {
      const c = code()
      if (!/^[1-9]\d{9}$/.test(c)) return null
      return (
        await api().GET('/api/v1/groups/{short_code}', {
          params: { path: { short_code: c } },
        })
      ).data!
    },
    () => (/^[1-9]\d{9}$/.test(code()) ? code() : null),
  )
}

export function useGroupMembers(groupId: () => string, enabled: () => boolean) {
  return useScopedPages<GroupMemberPage>({
    name: 'group-members',
    enabled: () => !!groupId() && enabled(),
    args: groupId,
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/groups/{id}/members', {
          params: { path: { id: groupId() }, query: { cursor, limit: 30 } },
        })
      ).data!,
  })
}

export function useGroupJoinRequests(
  groupId: () => string,
  state: () => '' | GroupJoinRequest['state'],
  enabled: () => boolean,
) {
  return useScopedPages<GroupJoinRequestPage>({
    name: 'group-requests',
    enabled: () => !!groupId() && enabled(),
    args: () => [groupId(), state()],
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/groups/{id}/requests', {
          params: {
            path: { id: groupId() },
            query: { state: state() || undefined, cursor, limit: 30 },
          },
        })
      ).data!,
  })
}

export function useGroupInvites(groupId: () => string, enabled: () => boolean) {
  return useScopedPages<GroupInvitePage>({
    name: 'group-invites',
    enabled: () => !!groupId() && enabled(),
    args: groupId,
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/groups/{id}/invites', {
          params: { path: { id: groupId() }, query: { cursor, limit: 30 } },
        })
      ).data!,
  })
}

export function useGroupAnnouncements(groupId: () => string, enabled: () => boolean) {
  return useScopedPages<GroupAnnouncementPage>({
    name: 'group-announcements',
    enabled: () => !!groupId() && enabled(),
    args: groupId,
    load: async (api, cursor) =>
      (
        await api().GET('/api/v1/groups/{id}/announcements', {
          params: { path: { id: groupId() }, query: { cursor, limit: 20 } },
        })
      ).data!,
  })
}

export function useCreateGroup() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<{ school: string; body: CreateGroupBody }, GroupReceipt>(
    async (http, { school, body }, key) => {
      const { data } = await http.api().POST('/api/v1/schools/{school}/groups', {
        params: { path: { school }, header: { 'Idempotency-Key': key } },
        body,
      })
      await invalidate()
      return data!
    },
  )
}

export function useUpdateGroup() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<{ id: string; body: UpdateGroupBody }, GroupReceipt>(
    async (http, { id, body }, key) => {
      const { data } = await http.api().PATCH('/api/v1/groups/{id}', {
        params: { path: { id }, header: { 'Idempotency-Key': key } },
        body,
      })
      await invalidate()
      return data!
    },
  )
}

export function useJoinGroup() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<{ id: string; message?: string }, JoinGroupResult>(
    async (http, { id, message }, key) => {
      const { data } = await http.api().POST('/api/v1/groups/{id}/join', {
        params: { path: { id }, header: { 'Idempotency-Key': key } },
        body: { message: message || undefined },
      })
      await invalidate()
      return data!
    },
  )
}

export function useJoinByInvite() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<{ code: string }, JoinGroupResult>(async (http, { code }, key) => {
    const { data } = await http.api().POST('/api/v1/groups/join-by-invite', {
      params: { header: { 'Idempotency-Key': key } },
      body: { code },
    })
    await invalidate()
    return data!
  })
}

export function useLeaveGroup() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<string, GroupReceipt>(async (http, id, key) => {
    const { data } = await http.api().POST('/api/v1/groups/{id}/leave', {
      params: { path: { id }, header: { 'Idempotency-Key': key } },
    })
    await invalidate()
    return data!
  })
}

export function useUpdateGroupMember() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<
    { id: string; userId: string; action: Schema['UpdateMemberBody']['action'] },
    GroupReceipt
  >(async (http, { id, userId, action }, key) => {
    const { data } = await http.api().PATCH('/api/v1/groups/{id}/members/{user_id}', {
      params: { path: { id, user_id: userId }, header: { 'Idempotency-Key': key } },
      body: { action },
    })
    await invalidate()
    return data!
  })
}

export function useDecideJoinRequest() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<
    { id: string; requestId: string; decision: 'approve' | 'reject'; note?: string },
    JoinRequestDecisionReceipt
  >(async (http, { id, requestId, decision, note }, key) => {
    const { data } = await http.api().POST('/api/v1/groups/{id}/requests/{request_id}/decide', {
      params: { path: { id, request_id: requestId }, header: { 'Idempotency-Key': key } },
      body: { decision, note: note || undefined },
    })
    await invalidate()
    return data!
  })
}

export function useCreateGroupInvite() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<{ id: string; maxUses?: number; expiresDays?: number }, GroupInvite>(
    async (http, { id, maxUses, expiresDays }, key) => {
      const { data } = await http.api().POST('/api/v1/groups/{id}/invites', {
        params: { path: { id }, header: { 'Idempotency-Key': key } },
        body: { max_uses: maxUses, expires_days: expiresDays },
      })
      await invalidate()
      return data!
    },
  )
}

export function useRevokeGroupInvite() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<{ id: string; inviteId: string }, void>(
    async (http, { id, inviteId }) => {
      try {
        await http.api().DELETE('/api/v1/groups/{id}/invites/{invite_id}', {
          params: { path: { id, invite_id: inviteId } },
        })
        await invalidate()
      } catch (error) {
        if (error instanceof HttpError && error.status === 404) {
          await invalidate()
        }
        throw error
      }
    },
  )
}

export function useCreateAnnouncement() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<
    { id: string; title: string; body: string; pinned?: boolean },
    GroupAnnouncement
  >(async (http, { id, title, body, pinned }, key) => {
    const { data } = await http.api().POST('/api/v1/groups/{id}/announcements', {
      params: { path: { id }, header: { 'Idempotency-Key': key } },
      body: { title, body, pinned },
    })
    await invalidate()
    return data!
  })
}

export function useDeleteAnnouncement() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<{ id: string; announcementId: string }, void>(
    async (http, { id, announcementId }) => {
      try {
        await http.api().DELETE('/api/v1/groups/{id}/announcements/{announcement_id}', {
          params: { path: { id, announcement_id: announcementId } },
        })
        await invalidate()
      } catch (error) {
        if (error instanceof HttpError && error.status === 404) {
          await invalidate()
        }
        throw error
      }
    },
  )
}

export function useReportGroup() {
  const invalidate = useInvalidateGroups()
  return useScopedMutation<
    { id: string; kind: 'report' | 'appeal'; category?: string; reason: string },
    GroupReceipt
  >(async (http, { id, kind, category, reason }, key) => {
    const { data } = await http.api().POST('/api/v1/groups/{id}/report', {
      params: { path: { id }, header: { 'Idempotency-Key': key } },
      body: { kind, category: category || undefined, reason },
    })
    await invalidate()
    return data!
  })
}
