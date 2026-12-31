import { HttpError, type HttpClient } from '@stuhelper/client-core'
import {
  useRuntime,
  useScopedMutation,
  useScopedPages,
  useScopedQuery,
  type MutationInput,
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

type GroupQueryKey =
  | 'groups-browse'
  | 'groups-mine'
  | 'group-detail'
  | 'group-members'
  | 'group-requests'
  | 'group-invites'
  | 'group-announcements'

function useGroupMutation<T extends MutationInput, R>(
  keys: readonly GroupQueryKey[],
  fn: (http: HttpClient, input: T, key: string) => Promise<R>,
  opts?: { invalidateOn404?: boolean },
) {
  const { client, sessionEpoch } = useRuntime()
  const invalidate = async () => {
    const epoch = sessionEpoch.value
    await Promise.all(keys.map((k) => client.invalidateQueries({ queryKey: [k, epoch] })))
  }
  return useScopedMutation<T, R>(async (http, input, key) => {
    try {
      const res = await fn(http, input, key)
      await invalidate()
      return res
    } catch (error) {
      if (opts?.invalidateOn404 && error instanceof HttpError && error.status === 404) {
        await invalidate()
      }
      throw error
    }
  })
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
    { refetchOnWindowFocus: true },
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
  return useGroupMutation<{ school: string; body: CreateGroupBody }, GroupReceipt>(
    ['groups-browse', 'groups-mine'],
    async (http, { school, body }, key) =>
      (
        await http.api().POST('/api/v1/schools/{school}/groups', {
          params: { path: { school }, header: { 'Idempotency-Key': key } },
          body,
        })
      ).data!,
  )
}

export function useUpdateGroup() {
  return useGroupMutation<{ id: string; body: UpdateGroupBody }, GroupReceipt>(
    ['groups-browse', 'groups-mine', 'group-detail'],
    async (http, { id, body }, key) =>
      (
        await http.api().PATCH('/api/v1/groups/{id}', {
          params: { path: { id }, header: { 'Idempotency-Key': key } },
          body,
        })
      ).data!,
  )
}

export function useJoinGroup() {
  return useGroupMutation<{ id: string; message?: string }, JoinGroupResult>(
    ['groups-browse', 'groups-mine', 'group-detail', 'group-members', 'group-requests'],
    async (http, { id, message }, key) =>
      (
        await http.api().POST('/api/v1/groups/{id}/join', {
          params: { path: { id }, header: { 'Idempotency-Key': key } },
          body: { message: message || undefined },
        })
      ).data!,
  )
}

export function useJoinByInvite() {
  return useGroupMutation<{ code: string }, JoinGroupResult>(
    ['groups-browse', 'groups-mine', 'group-detail', 'group-members'],
    async (http, { code }, key) =>
      (
        await http.api().POST('/api/v1/groups/join-by-invite', {
          params: { header: { 'Idempotency-Key': key } },
          body: { code },
        })
      ).data!,
  )
}

export function useLeaveGroup() {
  return useGroupMutation<string, GroupReceipt>(
    ['groups-browse', 'groups-mine'],
    async (http, id, key) =>
      (
        await http.api().POST('/api/v1/groups/{id}/leave', {
          params: { path: { id }, header: { 'Idempotency-Key': key } },
        })
      ).data!,
  )
}

export function useUpdateGroupMember() {
  return useGroupMutation<
    { id: string; userId: string; action: Schema['UpdateMemberBody']['action'] },
    GroupReceipt
  >(['groups-mine', 'group-detail', 'group-members'], async (http, { id, userId, action }, key) =>
    (
      await http.api().PATCH('/api/v1/groups/{id}/members/{user_id}', {
        params: { path: { id, user_id: userId }, header: { 'Idempotency-Key': key } },
        body: { action },
      })
    ).data!,
  )
}

export function useDecideJoinRequest() {
  return useGroupMutation<
    { id: string; requestId: string; decision: 'approve' | 'reject'; note?: string },
    JoinRequestDecisionReceipt
  >(
    ['group-detail', 'group-members', 'group-requests'],
    async (http, { id, requestId, decision, note }, key) =>
      (
        await http.api().POST('/api/v1/groups/{id}/requests/{request_id}/decide', {
          params: { path: { id, request_id: requestId }, header: { 'Idempotency-Key': key } },
          body: { decision, note: note || undefined },
        })
      ).data!,
  )
}

export function useCreateGroupInvite() {
  return useGroupMutation<{ id: string; maxUses?: number; expiresDays?: number }, GroupInvite>(
    ['group-invites'],
    async (http, { id, maxUses, expiresDays }, key) =>
      (
        await http.api().POST('/api/v1/groups/{id}/invites', {
          params: { path: { id }, header: { 'Idempotency-Key': key } },
          body: { max_uses: maxUses, expires_days: expiresDays },
        })
      ).data!,
  )
}

export function useRevokeGroupInvite() {
  return useGroupMutation<{ id: string; inviteId: string }, void>(
    ['group-invites'],
    async (http, { id, inviteId }) => {
      await http.api().DELETE('/api/v1/groups/{id}/invites/{invite_id}', {
        params: { path: { id, invite_id: inviteId } },
      })
    },
    { invalidateOn404: true },
  )
}

export function useCreateAnnouncement() {
  return useGroupMutation<
    { id: string; title: string; body: string; pinned?: boolean },
    GroupAnnouncement
  >(['group-announcements'], async (http, { id, title, body, pinned }, key) =>
    (
      await http.api().POST('/api/v1/groups/{id}/announcements', {
        params: { path: { id }, header: { 'Idempotency-Key': key } },
        body: { title, body, pinned },
      })
    ).data!,
  )
}

export function useDeleteAnnouncement() {
  return useGroupMutation<{ id: string; announcementId: string }, void>(
    ['group-announcements'],
    async (http, { id, announcementId }) => {
      await http.api().DELETE('/api/v1/groups/{id}/announcements/{announcement_id}', {
        params: { path: { id, announcement_id: announcementId } },
      })
    },
    { invalidateOn404: true },
  )
}

export function useReportGroup() {
  return useGroupMutation<
    { id: string; kind: 'report' | 'appeal'; category?: import('../moderation/categories').ViolationCategory; reason: string },
    GroupReceipt
  >(['group-detail'], async (http, { id, kind, category, reason }, key) => {
    if (kind === 'report' && !category) throw new HttpError(422, 'invalid')
    return (
      await http.api().POST('/api/v1/groups/{id}/report', {
        params: { path: { id }, header: { 'Idempotency-Key': key } },
        body: kind === 'report' ? { kind, category: category!, reason } : { kind, reason },
      })
    ).data!
  })
}
