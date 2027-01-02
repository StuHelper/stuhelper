import { HttpError } from '@stuhelper/client-core'
import { screen, pagination, favorite, violations } from '../../runtime/page'
import { api, mutation, retryable } from '../../runtime/http'
import { t } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'
import { has } from '../../runtime/routes'
import { labels, reviewFacts, reviewActions, reviewExpansion } from './actions'

const initial = () => ({
  form: { body: '', parent: '', reason: '', content: '', category: 'wrong_info' },
  flags: { signed: false },
  model: {
    review: null,
    displayName: '',
    items: [],
    expanded: {},
    actions: [],
    categories: [],
    discussion: false,
    edit: false,
    more: false,
    selected: '',
    confirmation: '',
    actionKey: '',
    replyPlaceholder: t('community.replyPlaceholder'),
  },
})

function displayName(item: Schema['Review']) {
  if (!item.signed) return item.is_root_author ? t('academic.author.root') : item.anonymous_label || t('academic.author.anonymous')
  return item.author?.display_name || item.teacher_name || t('academic.author.unavailable')
}

Page(
  screen('review', (v) => {
    const path = { short_code: v.query.code }
    const saveDraft = retryable(v.signal)
    const sendReply = retryable(v.signal)
    let review: Schema['Review']
    const canVote = () =>
      !!session.principal &&
      !session.principal.closure_effective_at &&
      review?.state === 'published'
    const canReply = () => canVote() && review.kind !== 'reply'
    const replyTargets = new Map<string, { name: string; official: boolean }>()
    const official = () =>
      v.form.parent
        ? replyTargets.get(v.form.parent)?.official === true
        : !!review.can_teacher_reply
    let own = v.query.mine === '1' ? v.query.id : ''
    let selected: Schema['ReviewAction']['action'] | undefined
    function target({ id }: Record<string, string> = {}) {
      const row = replyTargets.get(id)
      v.fill({ parent: row ? id : '' })
      v.set({
        official: official(),
        replyPlaceholder: row
          ? t('academic.replies.placeholder', { name: row.name })
          : t('community.replyPlaceholder'),
      })
    }
    const list = pagination(v, async (cursor) => {
      // On refresh the target may still exist beyond the first page of replies.
      const focus = cursor ? undefined : v.form.parent || undefined
      const { data } = await api()
        .GET('/api/v1/reviews/{short_code}/replies', {
          params: { path, query: { cursor, focus_id: focus } },
          signal: v.signal,
        })
        .catch((error) => {
          if (focus && error instanceof HttpError && error.status === 404) target()
          throw error
        })
      if (!cursor) replyTargets.clear()
      for (const row of [...data!.items, ...(data!.focused_chain ?? [])]) {
        replyTargets.set(row.id, { name: displayName(row), official: !!row.can_teacher_reply })
      }
      if (focus) {
        const parent =
          data!.focused_chain?.find((item) => item.id === focus) ??
          data!.items.find((item) => item.id === focus)
        target(parent ? { id: parent.id, name: displayName(parent) } : {})
      }
      return {
        next_cursor: data!.next_cursor,
        items: data!.items.map((item) => ({ ...item, displayName: displayName(item) })),
      }
    })
    function actions() {
      const available = reviewActions(review)
      v.set({
        edit: available.edit,
        actions: available.actions.map((action) => ({
          action,
          key: action === 'withdraw' && available.expired ? 'academic.review.requestWithdrawal' : labels[action],
        })),
      })
    }
    async function load(preserve = true) {
      review = own
        ? (
            await api().GET('/api/v1/me/reviews/{id}', {
              params: { path: { id: own } },
              signal: v.signal,
            })
          ).data!
        : (
            await api().GET('/api/v1/reviews/{short_code}', {
              params: { path },
              signal: v.signal,
            })
          ).data!
      path.short_code = review.short_code
      if (review.school) v.school = review.school
      if (review.mine) own = review.id
      if (!preserve) selected = undefined
      actions()
      const discussion = review.state === 'published' && review.kind !== 'reply'
      v.set({
        review,
        facts: reviewFacts(review),
        displayName: displayName(review),
        official: !!review.can_teacher_reply,
        discussion,
        items: [],
        more: false,
        selected: selected ?? '',
        categories: violations(),
      })
      if (!preserve) v.fill({ reason: '', content: '', category: 'wrong_info' })
      if (discussion) await list()
      else if (v.form.parent) target()
    }
    return {
      load: () => load(),
      more: () => list(true),
      toggleReview: reviewExpansion(v),
      conflict: () => load(),
      select({ value }) {
        const available = reviewActions(review)
        selected = available.actions.find((a) => a === value)
        const requested = selected === 'withdraw' && available.expired
        const confirmation =
          selected === 'withdraw'
            ? requested
              ? 'academic.review.requestWithdrawalConfirm'
              : 'academic.review.withdrawConfirm'
            : selected === 'delete'
              ? 'academic.review.deleteConfirm'
              : selected === 'republish'
                ? 'academic.review.republishConfirm'
                : 'common.confirm'
        v.set({
          selected: selected || '',
          confirmation,
          actionKey: requested
            ? 'academic.review.requestWithdrawal'
            : selected
              ? labels[selected]
              : '',
        })
        v.fill({ content: selected === 'request_edit' ? review.body : '', reason: '' })
      },
      async apply() {
        if (
          session.principal?.closure_effective_at &&
          selected !== 'withdraw'
        )
          return
        const available = reviewActions(review)
        if (!selected || !available.actions.includes(selected)) {
          selected = undefined
          v.set({ selected: '' })
          actions()
          return v.done('error.conflict')
        }
        const body: Schema['ReviewAction'] = {
          action: selected,
          expected_revision: review.revision,
        }
        if (selected === 'append' || selected === 'request_edit') {
          if (!v.form.content?.trim()) return v.done('error.invalid')
          body.body = v.form.content.trim()
        }
        if (selected === 'report') body.category = v.form.category
        if (!['append', 'republish'].includes(selected))
          body.reason = v.form.reason?.trim() || undefined
        if (
          ['report', 'appeal', 'request_delete', 'request_edit'].includes(selected) &&
          !body.reason
        )
          return v.done('error.invalid')
        const result = await api().POST('/api/v1/reviews/{short_code}/actions', {
          signal: v.signal,
          params: { path, ...mutation() },
          body,
        })
        v.done('academic.review.requestSent')
        if (result.data?.state === 'deleted') {
          target()
          return v.back()
        }
        await load(false)
      },
      target(data) {
        target(data)
        if (v.form.parent) v.scroll.revealAnchor('reply-editor', -72)
      },
      async vote({ vote }) {
        if (!canVote() || !['1', '-1'].includes(vote)) return
        const value = vote === '1' ? 1 : -1
        await api().PUT('/api/v1/reviews/{short_code}/vote', {
          signal: v.signal,
          params: { path },
          body: { vote: review.my_vote === value ? 0 : value },
        })
        await load()
      },
      async saveReply() {
        if (!canReply() || official() || !review.school || !review.target_id || !review.id) return
        const body = v.form.body?.trim()
        if (!body) return v.done('error.invalid')
        const input: Schema['NewDraft'] = {
            kind: 'reply',
            school: review.school,
            target_id: review.target_id,
            target_kind: review.target_kind,
            root_id: review.id,
            parent_id: v.form.parent || review.id,
            payload: { body, signed: !!v.flags.signed },
        }
        await saveDraft(input, (params) => api().POST('/api/v1/me/review-drafts', {
          signal: v.signal, params, body: input,
        }))
        target()
        v.fill({ body: '' }, { signed: false })
        v.done('academic.editor.draftSaved')
      },
      async reply() {
        if (!canReply() || !v.form.body?.trim()) return v.done('error.invalid')
        const teacher = official()
        const input = {
          parent_id: v.form.parent || undefined,
          body: v.form.body,
          signed: teacher ? true : !!v.flags.signed,
          ...(teacher ? { teacher_reply: true } : {}),
        }
        await sendReply([path, input], (params) => api().POST('/api/v1/reviews/{short_code}/replies', {
          signal: v.signal, params: { path, ...params }, body: input,
        }))
        target()
        v.fill({ body: '' })
        await load()
      },
      async save() {
        if (!canReply() || !has('favorites')) return
        await favorite(v, 'review', review.id)
      },
    }
  }, { initial }),
)
