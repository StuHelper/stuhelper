import { HttpError } from '@stuhelper/client-core'
import { computed, ref, watch } from 'vue'
import { useLeaveGuard } from '../../shared/composables/leave'
import { askConfirm } from '../../shared/ui/confirm'
import { useReviewAPI, levels, type Grade, type AssessmentMethod, type Review, type Schema } from './api'
import { errorCode, useScopedMutation } from '@stuhelper/vue-core'
import { useNow } from '../../shared/composables/clock'
import type { ViolationCategory } from '../moderation/categories'
import { useModerationReason } from '../moderation/reason'
import { useI18n } from 'vue-i18n'

export function reviewCourseFields(grade: Grade | undefined, assessment: AssessmentMethod | ''): Schema['EditReview'] {
  return {
    ...(grade ? { grade } : { clear_grade: true }),
    ...(assessment ? { assessment_method: assessment } : { clear_assessment: true }),
  }
}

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
        const saved = await api.edit(review.short_code, body)
        updated(saved)
      }
      if (!('action' in body) || body.action !== 'append') resetPanel()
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
  const title = ref('')
  const grade = ref<Grade>()
  const gradeIncomplete = ref(false)
  const assessment = ref<AssessmentMethod | ''>('')
  const ratings = ref<number[]>([])
  const signed = ref(false)
  const base = ref<Pick<Review, 'id' | 'revision'>>()
  let initial = ''
  const snapshot = () => JSON.stringify([proposed.value, title.value, grade.value, assessment.value, ratings.value, signed.value])
  const panelDirty = computed(() => !!base.value && (snapshot() !== initial || !!reason.value || !!category.value || gradeIncomplete.value))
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
    if (action.action === 'republish' && !props.review.can_republish) return
    success.value = ''
    write.mutate({ ...action, expected_revision: props.review.revision })
  }
  function confirm() {
    act({ action: 'withdraw' })
  }

  const expired = computed(() => props.review.state === 'published' && !remainingSeconds.value)
  watch(expired, (elapsed) => {
    if (elapsed && panel.value === 'edit') panel.value = 'edit_request'
  })
  useLeaveGuard(() => panelDirty.value || appendBody.value || write.isPending.value ? t('common.leaveUnsaved') : '', {
    query: ['tab', 'term', 'teacher', 'course', 'sort', 'review', 'reply', 'write', 'school'],
  })
  function resetPanel() {
    panel.value = ''
    base.value = undefined
    reason.value = category.value = ''
    gradeIncomplete.value = false
  }
  async function openPanel(next: Panel) {
    if (locked.value || (next && next === panel.value)) return
    if (panelDirty.value && !await askConfirm(t('common.leaveUnsaved'))) return
    resetPanel()
    write.reset()
    if (!next) return
    const review = props.review
    base.value = { id: review.id, revision: review.revision }
    panel.value = next
    proposed.value = review.body
    title.value = review.title
    grade.value = review.grade
    assessment.value = review.assessment_method ?? ''
    ratings.value = levels(review.ratings)
    signed.value = review.signed
    initial = snapshot()
    success.value = ''
  }

  function submitTask(republish = false) {
    const kind = panel.value
    const review = props.review
    if (!kind || locked.value || !base.value || review.id !== base.value.id) return
    if (kind === 'edit') {
      if (!proposed.value.trim() || gradeIncomplete.value) return
      if (expired.value) {
        panel.value = 'edit_request'
        return
      }
      const [recommendation, quality, difficulty, workload, grading] = ratings.value
      const input: Schema['EditReview'] = {
        body: proposed.value,
        ...(review.kind !== 'reply' && { title: title.value }),
        ...(!review.teacher_reply && { signed: signed.value }),
        ...(review.kind === 'course' && reviewCourseFields(grade.value, assessment.value)),
        ...(review.kind === 'course' && ratings.value.every(Boolean) && {
          ratings: { recommendation: recommendation!, quality: quality!, difficulty: difficulty!, workload: workload!, grading: grading! },
        }),
      }
      const expected_revision = base.value.revision
      if (review.state === 'withdrawn') {
        if (review.can_republish) write.mutate({ action: republish ? 'republish' : 'save_withdrawn', input, expected_revision })
      } else write.mutate({ ...input, expected_revision })
      return
    }
    if (!reasonText.value || reasonTooLong.value || (kind === 'report' && !category.value)) return
    write.mutate({
      expected_revision: base.value.revision,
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
    proposed, title, grade, assessment, gradeIncomplete, ratings, signed,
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
