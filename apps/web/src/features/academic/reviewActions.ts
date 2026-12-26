import { HttpError } from '@stuhelper/client-core'
import { computed, ref } from 'vue'
import { useReviewAPI, type Review, type Schema } from './api'
import { errorCode, useScopedMutation } from '@stuhelper/vue-core'
import { useNow } from '../../shared/composables/clock'
import type { ViolationCategory } from '../moderation/categories'
import { useModerationReason } from '../moderation/reason'
import { useI18n } from 'vue-i18n'

export function useReviewActions(
  props: { review: Review },
  updated: (review: Review) => void,
  removed: (id: string) => void,
) {
  const { t } = useI18n()
  const api = useReviewAPI()
  const readingGateSlug = ref('')
  const write = useScopedMutation<Schema['ReviewAction'] | Schema['PatchReviewInputBody']>(
    async (_, body, key) => {
      const review = props.review
      if ('action' in body) {
        const res = await api.act(review.short_code, body, key).catch((err: unknown) => {
          if (body.action === 'republish' && review.kind === 'course' &&
            err instanceof HttpError && err.code === 'reading_required') {
            readingGateSlug.value = err.meta?.readingSlug ?? 'review-faq'
          }
          throw err
        })
        if (body.action === 'append') {
          appendBody.value = ''
          success.value = t(res.state === 'published' ? 'academic.editor.published' : 'academic.editor.pending')
        }
        if (body.action === 'withdraw') {
          if (res.state === 'withdrawn') removed(review.id)
          else success.value = t('academic.review.requestSent')
        }
        if (body.action === 'save_withdrawn' || body.action === 'republish') {
          success.value = t(body.action === 'save_withdrawn' ? 'academic.review.savedWithdrawal'
            : res.state === 'published' ? 'academic.editor.published' : 'academic.editor.pending')
        }
        if (body.action === 'report') success.value = t('academic.review.reportSent')
        if (body.action.startsWith('request') || body.action === 'appeal')
          success.value = t('academic.review.requestSent')
      } else {
        updated(await api.edit(review.short_code, body))
      }
      panel.value = ''
      confirming.value = false
      await api.invalidate(!('action' in body) || body.action === 'withdraw' || body.action === 'republish')
    },
  )
  const voting = useScopedMutation<-1 | 0 | 1>(async (_, vote) => {
    const review = props.review
    const result = await api.vote(review.short_code, vote)
    updated({
      ...review,
      upvotes: result.upvotes,
      downvotes: result.downvotes,
      my_vote: result.vote,
      folded: review.state === 'published' &&
        result.upvotes - result.downvotes <= review.low_score_fold_threshold,
    })
    await api.invalidate()
  })
  type Panel = 'edit' | 'appeal' | '' | 'report' | 'edit_request' | 'delete_request'
  const panel = ref<Panel>('')
  const confirming = ref(false)
  const { reason, reasonText, reasonTooLong, reasonCounter, reasonCounterId } = useModerationReason()
  const category = ref<ViolationCategory | ''>('')
  const proposed = ref('')
  const appendBody = ref('')
  const success = ref('')

  const locked = computed(() => write.isPending.value || voting.isPending.value)
  const now = useNow(
    1000,
    () => !!props.review.edit_until && Date.parse(props.review.edit_until) > now.value,
  )
  const remainingSeconds = computed(() =>
    props.review.edit_until
      ? Math.max(0, Math.ceil((Date.parse(props.review.edit_until) - now.value) / 1000))
      : 0,
  )
  const error = computed(() => (write.error.value ? errorCode(write.error.value) : ''))
  const editCountdownText = computed(() => {
    if (!remainingSeconds.value) return ''
    const mins = Math.floor(remainingSeconds.value / 60)
    const secs = String(remainingSeconds.value % 60).padStart(2, '0')
    return t('academic.review.editWindowRemaining', { time: `${mins}:${secs}` })
  })
  function act(action: Schema['ReviewAction']) {
    success.value = ''
    write.mutate({ ...action, expected_revision: props.review.revision })
  }
  function confirm() {
    act({ action: 'withdraw' })
  }

  function openPanel(next: Panel) {
    panel.value = panel.value === next ? '' : next
    reason.value = ''
    category.value = ''
    write.reset()
    proposed.value = next === 'edit' || next === 'edit_request' ? props.review.body : ''
    success.value = ''
  }

  function submitTask() {
    const kind = panel.value
    if (!kind) return
    if (kind === 'edit') {
      if (!proposed.value.trim()) return
      if (props.review.state === 'withdrawn')
        act({ action: 'save_withdrawn', input: { body: proposed.value } })
      else
        write.mutate({ body: proposed.value, expected_revision: props.review.revision })
      return
    }
    if (!reasonText.value || reasonTooLong.value || (kind === 'report' && !category.value)) return
    act({
      action:
        kind === 'edit_request' ? 'request_edit' : kind === 'delete_request' ? 'request_delete' : kind,
      reason: reasonText.value,
      category: kind === 'report' ? category.value : undefined,
      body: kind === 'edit_request' ? proposed.value : undefined,
    })
  }
  return {
    write,
    readingGateSlug,
    voting,
    vote: voting.mutate,
    panel,
    confirming,
    reason,
    reasonText,
    reasonTooLong,
    reasonCounter,
    reasonCounterId,
    category,
    proposed,
    appendBody,
    success,
    locked,
    error,
    editCountdownText,
    act,
    confirm,
    openPanel,
    submitTask,
  }
}
