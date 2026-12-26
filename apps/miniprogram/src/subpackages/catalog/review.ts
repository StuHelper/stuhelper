import { screen, pagination, favorite, violations } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
import { labels, reviewActions, reviewExpansion } from './actions'
Page(
  screen('review', (v) => {
    const path = { short_code: v.query.code }
    let review: Schema['Review']
    let own = v.query.mine === '1' ? v.query.id : ''
    let selected: Schema['ReviewAction']['action'] | undefined
    const list = pagination(
      v,
      async (cursor) =>
        (
          await api().GET('/api/v1/reviews/{short_code}/replies', {
            params: { path, query: { cursor } },
          })
        ).data!,
    )
    async function load() {
      review = own
        ? (await api().GET('/api/v1/me/reviews/{id}', { params: { path: { id: own } } })).data!
        : (await api().GET('/api/v1/reviews/{short_code}', { params: { path } })).data!
      path.short_code = review.short_code
      if (review.mine) own = review.id
      selected = undefined
      const available = reviewActions(review)
      const discussion = review.state === 'published' && review.kind !== 'reply'
      v.set({
        review,
        discussion,
        edit: available.edit,
        items: [],
        more: false,
        selected: '',
        categories: violations(),
        actions: available.actions.map((action) => ({
          action,
          key:
            action === 'withdraw' && available.expired
              ? 'academic.review.requestWithdrawal'
              : labels[action],
        })),
      })
      v.fill({ reason: '', content: '', category: 'wrong_info' })
      if (discussion) await list()
    }
    return {
      load,
      more: () => list(true),
      toggleReview: reviewExpansion(v),
      conflict: load,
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
        if (!selected || !reviewActions(review).actions.includes(selected)) return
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
        const { data } = await api().POST('/api/v1/reviews/{short_code}/actions', {
          params: { path, ...mutation() },
          body,
        })
        v.done('academic.review.requestSent')
        if (data?.state === 'deleted') return v.back()
        await load()
      },
      target({ id }) {
        v.fill({ parent: id || '' })
      },
      async vote({ vote }) {
        const value = vote === '1' ? 1 : -1
        await api().PUT('/api/v1/reviews/{short_code}/vote', {
          params: { path },
          body: { vote: review.my_vote === value ? 0 : value },
        })
        await load()
      },
      async reply() {
        const official = review.can_teacher_reply
        await api().POST('/api/v1/reviews/{short_code}/replies', {
          params: { path, ...mutation() },
          body: {
            parent_id: v.form.parent || undefined,
            body: v.form.body,
            signed: official || v.flags.signed,
            teacher_reply: official || undefined,
          },
        })
        v.fill({ body: '', parent: '' })
        await load()
      },
      async save() {
        await favorite('review', review.id)
        v.done('favorites.saved')
      },
    }
  }),
)
