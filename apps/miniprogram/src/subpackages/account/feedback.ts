import { options, pagination, screen } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { upload } from '../../runtime/files'
import { allowsModeration } from '@stuhelper/client-core'
import { session, type Schema } from '../../runtime/session'
const categories = ['general', 'bug', 'suggestion', 'appeal', 'abuse', 'other'] as const

Page(
  screen('feedback', (v) => {
    const canDownload = () =>
      allowsModeration(session.principal, 'feedback.read', { school: '*', module: '*' })
    let id = v.query.id
    let ticket: Schema['MemberFeedbackDetail'] | undefined
    const canReply = () => !!ticket && ticket.state !== 'spam' && ticket.state !== 'resolved'
    const attachments: { id: string; name: string }[] = []
    const list = pagination(
      v,
      async (cursor) =>
        (await api().GET('/api/v1/me/feedback/tickets', { params: { query: { cursor } } })).data!,
    )
    const reset = () => {
      attachments.length = 0
      v.fill({ category: 'general', subject: '', body: '' })
      v.set({ attachments, progress: 0, creating: false, more: false })
    }
    async function load() {
      v.set({ canDownload: canDownload(), categories: options('feedback.categories.', categories) })
      if (!id) return list()
      ticket = (await api().GET('/api/v1/me/feedback/tickets/{id}', { params: { path: { id } } }))
        .data!
      v.set({ ticket, canReply: canReply() })
    }
    return {
      load,
      more: () => list(true),
      create() {
        reset()
        v.set({ creating: true })
      },
      async back() {
        id = ''
        ticket = undefined
        reset()
        v.set({ ticket: null })
        await load()
      },
      async download({ attachment }) {
        const file = ticket?.messages.flatMap((m) => m.attachments).find((f) => f.id === attachment)
        if (!canDownload() || file?.status !== 'stored') return
        const response = await api().GET(
          '/api/v1/admin/feedback/tickets/{id}/attachments/{att_id}',
          {
            params: { path: { id, att_id: file.id } },
            parseAs: 'arrayBuffer',
            signal: v.signal,
          },
        )
        v.signal.throwIfAborted()
        const safeName = file.filename.replace(/[\\/<>:"|?*]/g, '_').slice(-100)
        await v.files.share(safeName || 'attachment', response.data!)
      },
      async attach() {
        if ((id && !canReply()) || attachments.length >= 5) return
        const file = await v.pick()
        const asset = await upload(file, '', 'feedback_attachment', v.signal, (n) =>
          v.set({ progress: Math.round((n * 100) / file.size) }),
        )
        attachments.push({ id: asset, name: file.name })
        v.set({ attachments, progress: 0 })
      },
      remove({ index }) {
        attachments.splice(Number(index), 1)
        v.set({ attachments })
      },
      async send() {
        const body = v.form.body?.trim()
        if (!body || (id && !canReply())) return
        const message = { body, media_asset_ids: attachments.map((a) => a.id) }
        if (id) {
          await api().POST('/api/v1/me/feedback/tickets/{id}/messages', {
            params: { path: { id }, ...mutation() },
            body: message,
          })
          reset()
          v.done('feedback.replied')
          await load()
        } else {
          const category = categories.find((c) => c === v.form.category)
          if (!category || !v.form.subject?.trim()) return v.done('error.invalid')
          ticket = (
            await api().POST('/api/v1/feedback/tickets', {
              params: mutation(),
              body: { ...message, category, subject: v.form.subject.trim() },
            })
          ).data!
          id = ticket.id
          reset()
          v.set({ ticket, canReply: canReply() })
          v.done('feedback.submitted')
        }
      },
    }
  }),
)
