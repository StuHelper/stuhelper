import { allowsModeration, formatInstant, HttpError } from '@stuhelper/client-core'
import { options, pagination, screen, type Binding } from '../../runtime/page'
import { api, http, retryable } from '../../runtime/http'
import { upload } from '../../runtime/files'
import { t, ui } from '../../runtime/i18n'
import { formatBytes } from '../../runtime/shared-display'
import { session, type Schema } from '../../runtime/session'

const categories = ['general', 'bug', 'suggestion', 'appeal', 'abuse', 'other'] as const
const initial = () => ({
  form: { category: 'general', subject: '', body: '' },
  model: { creating: false, ticket: null, items: [], attachments: [], canReply: false },
})
const uploadKey = 'feedbackAttachment'

function correction(query: Record<string, string>) {
  const { category, wikiSchool: school, wikiCode: code, wikiVersion: version } = query
  if (
    category === 'suggestion' &&
    (!query.school || query.school === school) &&
    /^[a-z0-9][a-z0-9-]{1,47}$/.test(school || '') &&
    /^[1-9]\d{9}$/.test(code) &&
    /^[1-9]\d{0,9}$/.test(version)
  )
    return { school, code, version }
}

Page({
  ...screen(
    'feedback',
    (v) => {
      const canDownload = () =>
        allowsModeration(session.principal, 'feedback.read', { school: '*', module: '*' })
      const active = () => !!session.principal && !session.principal.closure_effective_at
      let id = v.query.id || ''
      let ticket: Schema['MemberFeedbackDetail'] | undefined
      let creating = false
      let source = !id ? correction(v.query) : undefined
      const canReply = () =>
        !!ticket &&
        ticket.id === id &&
        (ticket.state === 'new' || ticket.state === 'processing') &&
        active()
      const composing = () => active() && ((!id && creating) || canReply())
      const attachments: { id: string; name: string }[] = []
      const write = retryable(v.signal)
      let draft = 0
      const rows: Schema['MemberFeedbackTicket'][] = []
      v.signal.addEventListener(
        'abort',
        () => {
          ticket = undefined
          attachments.length = rows.length = 0
        },
        { once: true },
      )
      const display = (item: Schema['MemberFeedbackTicket']) => ({
        ...item,
        updated: formatInstant(item.updated_at, ui.loadedLocale),
      })
      const list = pagination(v, async (cursor) => {
        const { data } = await api().GET('/api/v1/me/feedback/tickets', {
          signal: v.signal,
          params: { query: { cursor, limit: 20 } },
        })
        v.signal.throwIfAborted()
        if (!cursor) rows.length = 0
        rows.push(...data!.items)
        return { ...data!, items: data!.items.map(display) }
      })
      function project() {
        v.set({
          canDownload: canDownload(),
          categories: options('feedback.categories.', categories),
        })
        if (ticket) {
          v.set({
            canReply: canReply(),
            ticket: {
              ...ticket,
              messages: ticket.messages.map((m) => ({
                ...m,
                attachments: m.attachments.map((file) => ({ ...file, size: formatBytes(file.size_bytes) })),
                created: formatInstant(m.created_at, ui.loadedLocale),
              })),
            },
          })
        } else if (!creating) v.set({ items: rows.map(display) })
      }
      function reset() {
        draft++
        creating = false
        attachments.length = 0
        v.fill({ category: 'general', subject: '', body: '' })
        v.set({ attachments, progress: 0, creating: false, canReply: false, more: false })
      }
      function create() {
        if (id || !active() || creating) return
        reset()
        creating = true
        if (source) {
          v.fill({
            category: 'suggestion',
            subject: t('wiki.feedbackSubject', source),
            body: t('wiki.feedbackBody', source),
          })
          source = undefined
          delete v.query.wikiSchool
          delete v.query.wikiCode
          delete v.query.wikiVersion
          delete v.query.category
        }
        v.set({ creating: true, items: [] })
      }
      async function load() {
        if (!id) {
          project()
          if (source && active()) return create()
          if (!creating) await list()
          return
        }
        ticket = undefined
        v.set({ ticket: null, canReply: false })
        const { data } = await api().GET('/api/v1/me/feedback/tickets/{id}', {
          signal: v.signal,
          params: { path: { id } },
        })
        v.signal.throwIfAborted()
        if (!data || data.id !== id) throw new HttpError(404, 'not_found')
        ticket = data
        v.set({ unsent: !canReply() && !!(v.form.body || attachments.length), attachments })
        project()
      }
      return {
        load,
        project,
        conflict: load,
        newTicket() {
          if (!active() || !ticket || canReply()) return
          const subject = ticket.subject
          id = ''
          delete v.query.id
          ticket = undefined
          draft++
          creating = true
          v.fill({ subject, category: 'general' })
          v.set({ ticket: null, creating, unsent: false, attachments })
        },
        more: () => (!creating && !id ? list(true) : undefined),
        create,
        async back() {
          id = ''
          delete v.query.id
          ticket = undefined
          reset()
          v.set({ ticket: null })
          await load()
        },
        async download({ attachment }) {
          const file = ticket?.messages
            .flatMap((m) => m.attachments)
            .find((f) => f.id === attachment)
          if (!canDownload() || file?.status !== 'stored') return
          const signal = AbortSignal.any([v.signal, http.binarySignal])
          const { data, response } = await http.api(undefined, { requireNoStore: true }).GET(
            '/api/v1/admin/feedback/tickets/{id}/attachments/{att_id}',
            {
              params: { path: { id, att_id: file.id } },
              parseAs: 'arrayBuffer',
              headers: { 'Cache-Control': 'no-store' },
              signal,
            },
          )
          try {
            signal.throwIfAborted()
            if (!canDownload() || response.status !== 200 || !data?.byteLength ||
              response.headers.get('X-StuHelper-Delivery-Purpose') !== 'explicit_export')
              throw new HttpError(403, 'forbidden')
            await v.files.share(file.filename, data)
          } finally {
            if (data) new Uint8Array(data).fill(0)
          }
        },
        async attach({ mode }) {
          if (!composing() || attachments.length >= 5) return
          const controller = new AbortController()
          const cancel = () => controller.abort()
          v.signal.addEventListener('abort', cancel, { once: true })
          try {
            const file = await v.pick(mode === 'image')
            v.signal.throwIfAborted()
            if (!file || !composing()) return
            if (!file.name || !Number.isSafeInteger(file.size) || file.size < 1)
              throw new HttpError(422, 'invalid')
            v.memory.set(uploadKey, controller)
            v.set({ uploading: true, progress: 0 })
            const asset = await upload(file, '', 'feedback_attachment', controller.signal, (n) => {
              if (!controller.signal.aborted) v.set({ progress: Math.round((n * 100) / file.size) })
            })
            if (controller.signal.aborted || !composing()) return
            if (asset && !attachments.some((a) => a.id === asset))
              attachments.push({ id: asset, name: file.name })
            v.set({ attachments })
          } catch (err) {
            if (!controller.signal.aborted) throw err
          } finally {
            v.signal.removeEventListener('abort', cancel)
            v.memory.delete(uploadKey)
            if (!v.signal.aborted) v.set({ uploading: false, progress: 0 })
          }
        },
        remove({ index }) {
          if (!composing() || !/^[0-4]$/.test(index)) return
          attachments.splice(Number(index), 1)
          v.set({ attachments })
        },
        async send() {
          if (!composing() || v.memory.has(uploadKey)) return
          const body = v.form.body.trim()
          if (!body || [...body].length > 20_000) return v.done('error.invalid')
          const message = { body, media_asset_ids: attachments.map((a) => a.id) }
          if (id) {
            await write([draft, id, message], (headers) => api().POST('/api/v1/me/feedback/tickets/{id}/messages', {
              signal: v.signal,
              params: { path: { id }, ...headers },
              body: message,
            }))
            reset()
            v.done('feedback.replied')
            await load()
          } else {
            const category = categories.find((c) => c === v.form.category)
            const subject = v.form.subject.trim()
            if (!category || !subject || [...subject].length > 200) return v.done('error.invalid')
            const request = { ...message, category, subject }
            const { data } = await write([draft, request], (params) => api().POST('/api/v1/feedback/tickets', {
              signal: v.signal,
              params,
              body: request,
            }))
            v.signal.throwIfAborted()
            ticket = data!
            id = ticket.id
            v.query.id = id
            reset()
            project()
            v.done('feedback.submitted')
          }
        },
      }
    },
    { initial, incremental: true },
  ),
  cancelUpload(this: Binding) {
    const upload = this.context?.memory.get(uploadKey)
    if (upload instanceof AbortController) upload.abort()
  },
})
