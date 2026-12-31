import { formatInstant, HttpError } from '@stuhelper/client-core'
import { screen, options, violations } from '../../runtime/page'
import { api } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'
import { groupForm, groupBody, groupOptions, numberIn, writes } from './fields'

type Row = Schema['GroupAnnouncement' | 'GroupMember' | 'GroupInvite' | 'GroupJoinRequest']
const requestStates = ['pending', 'approved', 'rejected', 'canceled'] as const
const sections = ['announcements', 'members', 'requests', 'invites']
function rights(group: Schema['Group']) {
  const owner = group.my_role === 'owner' && group.mine === true
  const manager = owner || group.my_role === 'admin'
  const active = !!session.principal && !session.principal.closure_effective_at
  const published = group.state === 'published'
  const joinMode = group.visibility === 'members_only' ? 'invite_only' : group.join_mode
  const pending =
    published &&
    !group.my_role &&
    joinMode === 'approval' &&
    group.my_request_state === 'pending'
  const manage =
    manager && (published || group.state === 'archived' || (owner && group.state !== 'removed'))
  return {
    owner,
    manager,
    manage,
    pending,
    transferFirst: owner && group.state !== 'archived' && group.member_count > 1,
    canManage: active && manager && published,
    canRevoke: active && manage && (published || owner),
    editable: active && owner && (published || group.state === 'pending'),
    canAppeal: active && owner && (group.state === 'hidden' || group.state === 'removed'),
    canReport: active && published,
    canJoin: active && published && !group.my_role && joinMode !== 'invite_only' && !pending,
  }
}
Page(
  screen('group', (v) => {
    const { signal } = v,
      write = writes(v)
    let group: Schema['Group'] | undefined
    let rows: Row[] = [],
      next: string | undefined
    let fresh: Schema['GroupInvite'] | undefined
    let editing = false,
      reportKind: 'report' | 'appeal' | undefined
    v.fill(
      {
        section: 'announcements',
        requestState: 'pending',
        uses: '20',
        days: '7',
        message: '',
        body: '',
        title: '',
        category: '',
        reason: '',
      },
      { pinned: false },
    )
    const clearCode = () => {
      fresh = undefined
      v.set({ code: '' })
    }
    signal.addEventListener(
      'abort',
      () => {
        fresh = group = reportKind = undefined
        rows.length = 0
      },
      { once: true },
    )
    function actions(member: Schema['GroupMember']) {
      if (
        !group ||
        !rights(group).canManage ||
        member.user_id === session.principal?.id ||
        member.role === 'owner'
      )
        return []
      const result: Schema['UpdateMemberBody']['action'][] = []
      if (rights(group).owner)
        result.push(member.role === 'member' ? 'set_admin' : 'set_member', 'transfer_owner')
      if (rights(group).owner || member.role === 'member') result.push('remove')
      return result
    }
    function project() {
      if (!group) return
      const access = rights(group)
      v.set({
        ...groupOptions(),
        ...access,
        group,
        categories: violations(),
        reason: group.decision_reason
          ? t('groups.decisionReason', { reason: group.decision_reason })
          : '',
        sections: options('groups.tabs.', access.manage ? sections : sections.slice(0, 2)),
        requestStates: [
          ...options('groups.requestStates.', requestStates),
          { value: '', label: t('common.all') },
        ],
        more: !!next,
        items: rows.map((r) => {
          if ('user_id' in r)
            return {
              ...r,
              actions: actions(r).map((op) => ({
                op,
                key:
                  'groups.memberActions.' +
                  {
                    set_admin: 'setAdmin',
                    set_member: 'setMember',
                    transfer_owner: 'transferOwner',
                    remove: 'remove',
                  }[op],
              })),
            }
          const when = 'expires_at' in r ? r.expires_at : r.created_at
          return { ...r, date: when ? formatInstant(when, ui.loadedLocale) : '' }
        }),
      })
    }
    async function list(more = false) {
      signal.throwIfAborted()
      if (!group || (more && !next)) return
      const { section, requestState } = v.form
      if (
        !sections.includes(section) ||
        (!rights(group).manage && ['requests', 'invites'].includes(section))
      )
        return
      if (!more) {
        rows = []
        next = undefined
        project()
      }
      if (section !== 'invites') clearCode()
      const path = { id: group.id },
        cursor = more ? next : undefined
      const params = { path, query: { cursor, limit: section === 'announcements' ? 20 : 30 } }
      const state = requestStates.find((k) => k === requestState)
      if (section === 'requests' && requestState && !state) return
      const { data } =
        section === 'requests'
          ? await api().GET('/api/v1/groups/{id}/requests', {
              signal,
              params: { path, query: { ...params.query, state } },
            })
          : section === 'members'
            ? await api().GET('/api/v1/groups/{id}/members', { signal, params })
            : section === 'invites'
              ? await api().GET('/api/v1/groups/{id}/invites', { signal, params })
              : await api().GET('/api/v1/groups/{id}/announcements', { signal, params })
      signal.throwIfAborted()
      rows = [...rows, ...data!.items]
      next = data!.next_cursor
      project()
    }
    async function load() {
      signal.throwIfAborted()
      group = undefined
      rows = []
      next = undefined
      editing = false
      reportKind = undefined
      clearCode()
      v.set({ group: null, items: [], more: false, editing: false, reporting: false })
      const short_code = v.query.code
      if (!/^[1-9]\d{9}$/.test(short_code)) throw new HttpError(400, 'invalid')
      const { data } = await api().GET('/api/v1/groups/{short_code}', {
        signal,
        params: { path: { short_code } },
      })
      signal.throwIfAborted()
      group = data!
      if (!rights(group).manage && ['requests', 'invites'].includes(v.form.section))
        v.fill({ section: 'announcements' })
      await list()
    }
    async function update(archive: boolean) {
      if (!group || !editing || !rights(group).editable || (archive && group.state !== 'published'))
        return
      const payload = archive ? { archive: true } : groupBody(v, group.member_count)
      if (!payload) return v.done('error.invalid')
      const path = { id: group.id },
        body = { ...payload, expected_revision: group.revision }
      await write(['update', path, body], (headers) =>
        api().PATCH('/api/v1/groups/{id}', { signal, params: { path, ...headers }, body }),
      )
      v.done(archive ? 'groups.archived' : 'groups.saved')
      await load()
    }
    async function remove(id: string, invite: boolean) {
      if (!group) return
      const path = { id: group.id }
      if (invite) {
        if (
          !rights(group).canRevoke ||
          v.form.section !== 'invites' ||
          !rows.some((r) => 'code_prefix' in r && r.id === id && !r.revoked_at)
        )
          return
      } else if (
        !rights(group).canManage ||
        v.form.section !== 'announcements' ||
        !rows.some((r) => 'title' in r && r.id === id)
      )
        return
      try {
        if (invite)
          await api().DELETE('/api/v1/groups/{id}/invites/{invite_id}', {
            signal,
            params: { path: { ...path, invite_id: id } },
          })
        else
          await api().DELETE('/api/v1/groups/{id}/announcements/{announcement_id}', {
            signal,
            params: { path: { ...path, announcement_id: id } },
          })
      } catch (error) {
        if (!(error instanceof HttpError && error.status === 404)) throw error
      }
      if (fresh?.id === id) clearCode()
      await list()
    }
    return {
      load,
      project,
      conflict: load,
      visibility() {
        if (v.form.visibility === 'members_only') v.fill({ mode: 'invite_only' })
      },
      list: () => list(),
      more: () => list(true),
      filter({ value }) {
        v.fill({ requestState: value })
        return list()
      },
      edit() {
        if (editing || !group || !rights(group).editable) return
        clearCode()
        groupForm(v, group)
        editing = true
        v.set({ editing: true, more: false })
      },
      cancel() {
        editing = false
        v.set({ editing: false, more: !!next })
      },
      update: () => update(false),
      archive: () => update(true),
      report({ value }) {
        if (!group) return
        const access = rights(group)
        reportKind =
          value === 'appeal' && access.canAppeal
            ? 'appeal'
            : value === 'open' && access.canReport
              ? 'report'
              : undefined
        v.fill({ category: '', reason: '' })
        v.set({ reporting: !!reportKind, appealing: reportKind === 'appeal' })
      },
      async reportGroup() {
        if (!group || !reportKind) return
        const appeal = reportKind === 'appeal'
        if (!(appeal ? rights(group).canAppeal : rights(group).canReport)) return
        const reason = v.form.reason.trim()
        const category = appeal
          ? undefined
          : violations().find((c) => c.value === v.form.category)?.value
        if (!reason || [...reason].length > 500 || (!appeal && !category))
          return v.done('error.invalid')
        const path = { id: group.id },
          body = appeal ? { kind: 'appeal' as const, reason } : { kind: 'report' as const, category: category!, reason }
        await write(['report', path, body], (headers) =>
          api().POST('/api/v1/groups/{id}/report', { signal, params: { path, ...headers }, body }),
        )
        reportKind = undefined
        v.fill({ category: '', reason: '' })
        v.set({ reporting: false })
        v.done(appeal ? 'groups.appealSubmitted' : 'groups.reportSubmitted')
      },
      async join() {
        if (!group || !rights(group).canJoin) return
        const path = { id: group.id },
          message = group.join_mode === 'approval' ? v.form.message.trim() : undefined
        if (message && [...message].length > 300) return v.done('error.invalid')
        const { data } = await write(['join', path, message], (headers) =>
          api().POST('/api/v1/groups/{id}/join', {
            signal,
            params: { path, ...headers },
            body: { message },
          }),
        )
        v.done(data!.status === 'pending' ? 'groups.requestSent' : 'groups.joined')
        v.fill({ message: '' })
        await load()
      },
      async leave() {
        if (!group?.my_role || rights(group).transferFirst) return
        const wasArchived = group.state === 'archived'
        const path = { id: group.id }
        const { data } = await write(['leave', path], (headers) =>
          api().POST('/api/v1/groups/{id}/leave', { signal, params: { path, ...headers } }),
        )
        v.done(data?.state === 'archived' && !wasArchived ? 'groups.archived' : 'groups.left')
        v.back()
      },
      async announce() {
        if (!group || !rights(group).canManage || v.form.section !== 'announcements') return
        const title = v.form.title.trim(),
          text = v.form.body.trim()
        if (!title || [...title].length > 120 || !text || [...text].length > 4000)
          return v.done('error.invalid')
        const path = { id: group.id },
          body = { title, body: text, pinned: v.flags.pinned }
        await write(['announce', path, body], (headers) =>
          api().POST('/api/v1/groups/{id}/announcements', {
            signal,
            params: { path, ...headers },
            body,
          }),
        )
        v.fill({ title: '', body: '' }, { pinned: false })
        v.done('groups.announcementCreated')
        await list()
      },
      remove: ({ id }) => remove(id, false),
      async issue() {
        if (!group || !rights(group).canManage || v.form.section !== 'invites') return
        const max_uses = numberIn(v.form.uses, 1, 500),
          expires_days = numberIn(v.form.days, 1, 30)
        if (!max_uses || !expires_days) return v.done('error.invalid')
        clearCode()
        const path = { id: group.id },
          body = { max_uses, expires_days }
        const { data } = await write(['issue', path, body], (headers) =>
          api().POST('/api/v1/groups/{id}/invites', { signal, params: { path, ...headers }, body }),
        )
        if (v.form.section !== 'invites' || !data?.code) return
        fresh = data
        v.set({ code: data.code })
        v.done('groups.inviteCreated')
        await list()
      },
      async copy() {
        if (!fresh?.code || v.form.section !== 'invites') return
        try {
          await wx.setClipboardData({ data: fresh.code })
        } catch {
          return v.done('groups.copyFailed')
        }
        v.done('groups.copied')
      },
      revoke: ({ id }) => remove(id, true),
      async decide({ id: request_id, decision }) {
        if (
          !group ||
          !rights(group).canManage ||
          v.form.section !== 'requests' ||
          !rows.some((r) => 'state' in r && r.id === request_id && r.state === 'pending') ||
          (decision !== 'approve' && decision !== 'reject')
        )
          return
        const path = { id: group.id, request_id }
        await write(['decide', path, decision], (headers) =>
          api().POST('/api/v1/groups/{id}/requests/{request_id}/decide', {
            signal,
            params: { path, ...headers },
            body: { decision },
          }),
        )
        await load()
      },
      async role({ id: user_id, op }) {
        if (!group || v.form.section !== 'members') return
        const target = rows.find(
          (r): r is Schema['GroupMember'] => 'user_id' in r && r.user_id === user_id,
        )
        const action = target && actions(target).find((a) => a === op)
        if (!action) return
        const path = { id: group.id, user_id }
        await write(['role', path, action], (headers) =>
          api().PATCH('/api/v1/groups/{id}/members/{user_id}', {
            signal,
            params: { path, ...headers },
            body: { action },
          }),
        )
        await load()
      },
    }
  }),
)
