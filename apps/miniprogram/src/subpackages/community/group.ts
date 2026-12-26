import { screen, pagination, options, violations } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { session, type Schema } from '../../runtime/session'
Page(
  screen('group', (v) => {
    let id = ''
    v.fill({ section: 'announcements', uses: '1', days: '7' })
    const list = pagination<
      Schema['GroupAnnouncement' | 'GroupMember' | 'GroupInvite' | 'GroupJoinRequest']
    >(v, async (cursor) => {
      const params = { path: { id }, query: { cursor } }
      switch (v.form.section) {
        case 'requests':
          return (
            await api().GET('/api/v1/groups/{id}/requests', {
              params: { ...params, query: { cursor, state: 'pending' } },
            })
          ).data!
        case 'members':
          return (await api().GET('/api/v1/groups/{id}/members', { params })).data!
        case 'invites':
          return (await api().GET('/api/v1/groups/{id}/invites', { params })).data!
        default:
          return (await api().GET('/api/v1/groups/{id}/announcements', { params })).data!
      }
    })
    async function load() {
      const group = (
        await api().GET('/api/v1/groups/{short_code}', {
          params: { path: { short_code: v.query.code } },
        })
      ).data!
      id = group.id
      const owner = group.my_role === 'owner',
        manager = owner || group.my_role === 'admin'
      const sections = ['announcements', 'members', ...(manager ? ['requests', 'invites'] : [])]
      v.set({
        group,
        categories: violations(),
        owner,
        manager,
        user: session.principal?.id,
        sections: options('groups.tabs.', sections),
      })
      if (group.my_role) await list()
    }
    const params = () => ({ path: { id }, ...mutation() })
    return {
      load,
      list: () => list(),
      more: () => list(true),
      async reportGroup() {
        const category = v.form.category
        const reason = v.form.reason?.trim()
        if (!category || !reason) return v.done('error.invalid')
        await api().POST('/api/v1/groups/{id}/report', {
          params: params(),
          body: { kind: 'report', category, reason },
        })
        v.fill({ category: '', reason: '' })
        v.set({ reporting: false })
        v.done('groups.reportSubmitted')
      },
      report({ value }) {
        v.set({ reporting: value === 'open' })
      },
      async join() {
        const { data } = await api().POST('/api/v1/groups/{id}/join', {
          params: params(),
          body: { message: v.form.message },
        })
        v.done(data!.status === 'pending' ? 'groups.requestSent' : 'groups.joined')
        await load()
      },
      async leave() {
        await api().POST('/api/v1/groups/{id}/leave', { params: params() })
        v.back()
      },
      async announce() {
        await api().POST('/api/v1/groups/{id}/announcements', {
          params: params(),
          body: { title: v.form.title, body: v.form.body, pinned: v.flags.pinned },
        })
        v.fill({ title: '', body: '' })
        await list()
      },
      async remove({ id: announcement_id }) {
        await api().DELETE('/api/v1/groups/{id}/announcements/{announcement_id}', {
          params: { path: { id, announcement_id } },
        })
        await list()
      },
      async issue() {
        const { data } = await api().POST('/api/v1/groups/{id}/invites', {
          params: params(),
          body: { max_uses: Number(v.form.uses), expires_days: Number(v.form.days) },
        })
        v.set({ code: data!.code })
        await list()
      },
      async revoke({ id: invite_id }) {
        await api().DELETE('/api/v1/groups/{id}/invites/{invite_id}', {
          params: { path: { id, invite_id } },
        })
        v.set({ code: '' })
        await list()
      },
      async decide({ id: request_id, decision }) {
        await api().POST('/api/v1/groups/{id}/requests/{request_id}/decide', {
          params: { path: { id, request_id }, ...mutation() },
          body: { decision: decision === 'approve' ? 'approve' : 'reject' },
        })
        await list()
      },
      async role({ id: user_id, op }) {
        await api().PATCH('/api/v1/groups/{id}/members/{user_id}', {
          params: { path: { id, user_id }, ...mutation() },
          body: { action: op as Schema['UpdateMemberBody']['action'] },
        })
        await load()
      },
    }
  }),
)
