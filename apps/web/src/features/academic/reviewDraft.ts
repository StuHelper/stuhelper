import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useScopedMutation, errorCode } from '@stuhelper/vue-core'
import { HttpError } from '@stuhelper/client-core'
import { useDraftExpiry } from './draftExpiry'
import { useI18n } from 'vue-i18n'
import { useFormat } from '@stuhelper/vue-core'
import { useLeaveGuard } from '../../shared/composables/leave'
import {
  dimensions,
  levels,
  useComposer,
  useReviewAPI,
  type Draft,
  type Grade,
  type Review,
  type ReviewKind,
  type Schema,
} from './api'
import { askConfirm } from '../../shared/ui/confirm'

export interface ReviewEditorProps {
  kind: ReviewKind
  targetId: string
  schoolId: string
  parentId?: string
  rootCode?: string
  targetKind?: Schema['Review']['target_kind']
  draft?: Draft
  initialTermId?: string
  initialTeacherIds?: readonly string[]
  leaveQuery?: readonly string[]
  inline?: boolean
  placeholder?: string
}

export function useReviewDraft(
  props: ReviewEditorProps,
  submitted: (result: Review) => void,
  cancelled: () => void,
) {
  const { t } = useI18n()
  const { now, remaining } = useDraftExpiry()
  const format = useFormat()
  const api = useReviewAPI()
  const kind = props.targetKind ?? (props.kind === 'mentor' ? 'teacher' : 'course')
  const context = useComposer(
    () => props.schoolId,
    kind,
    () => props.targetId,
  )
  const termChoices = computed(
    () => context.data.value?.terms.map((item) => ({ value: item.id, label: item.name })) ?? [],
  )
  const teacherChoices = computed(
    () => context.data.value?.teachers.map((item) => ({ value: item.id, label: item.name })) ?? [],
  )
  const teacherPlaceholder = computed(() => {
    if (!term.value) return 'academic.editor.teachersPending'
    if (context.isError.value) return 'academic.editor.teachersUnavailable'
    return context.data.value ? 'academic.editor.noTeachers' : 'academic.editor.teachersLoading'
  })
  const original = props.draft?.payload
  const title = ref(original?.title ?? '')
  // New course and mentor reviews start from an editable template. Text that is only
  // the untouched template does not count as written content.
  const template =
    props.kind === 'mentor'
      ? t('academic.editor.mentorTemplate')
      : props.kind === 'course'
        ? t('academic.editor.courseTemplate')
        : ''
  const body = ref(original?.body ?? template)
  const bodyWritten = computed(() => !!body.value.trim() && body.value.trim() !== template.trim())
  const term = ref(original?.term_id ?? props.initialTermId ?? '')
  const teachers = ref<string[]>(
    original?.teacher_ids?.slice() ?? props.initialTeacherIds?.slice() ?? [],
  )
  const grade = ref<Grade | undefined>(original?.grade)
  const assessmentMethod = ref(original?.assessment_method ?? '')
  const gradeIncomplete = ref(false)
  const signed = ref(original?.signed ?? false)
  const ratings = ref<number[]>(levels(original?.ratings))
  const disclosures = ref(original?.disclosures)
  const draftId = ref(props.draft?.id ?? '')
  const revision = ref(props.draft?.revision ?? 0)
  const expires = ref(props.draft?.expires_at)
  const success = ref('')
  const latest = shallowRef<Draft>()
  const latestError = ref('')
  let restoring = false

  function input(): Schema['DraftPayload'] {
    const payload = { body: body.value, signed: signed.value }
    if (props.kind === 'reply') return payload
    return {
      ...payload,
      title: title.value,
      term_id: term.value || undefined,
      teacher_ids: teachers.value.slice(),
      ratings: Object.fromEntries(
        dimensions.flatMap((name, i) => (ratings.value[i] ? [[name, ratings.value[i]]] : [])),
      ),
      grade: grade.value,
      assessment_method: assessmentMethod.value || undefined,
      disclosures: disclosures.value,
    }
  }
  const baseline = ref(JSON.stringify(input()))
  const dirty = computed(() => JSON.stringify(input()) !== baseline.value)
  // Only replay a frozen publication. Saving and publishing a draft have separate concurrency checks.
  type Publish = (key: string) => Promise<Review>
  const pending = shallowRef<Publish>()
  const uncertain = computed(() => !!pending.value)
  function saved(draft: Draft, snapshot: string) {
    draftId.value = draft.id
    revision.value = draft.revision
    expires.value = draft.expires_at
    baseline.value = snapshot
  }
  // Pass plain creation data to useScopedMutation so uncertain retries reuse its key.
  type Write = Schema['NewDraft'] | ((key: string) => Promise<void>)
  const write = useScopedMutation<Write>(async (_, request, key) => {
    if (typeof request === 'function') return request(key)
    saved(await api.createDraft(request, key), JSON.stringify(request.payload))
    success.value = t('academic.editor.draftSaved')
    await api.invalidate()
  })
  async function publish(request: Publish, key: string) {
    let result: Review
    try {
      result = await request(key)
    } catch (err) {
      if (!(err instanceof HttpError) || err.status >= 500) pending.value = () => request(key)
      else pending.value = undefined
      throw err
    }
    pending.value = undefined
    baseline.value = JSON.stringify(input())
    submitted(result)
    await api.invalidate(props.kind !== 'reply')
  }
  function retry() {
    const request = pending.value
    if (request && !write.isPending.value) write.mutate((key) => publish(request, key))
  }
  const error = computed(() => (write.error.value ? errorCode(write.error.value) : ''))
  const expired = computed(() => !!expires.value && Date.parse(expires.value) <= now.value)
  const locked = computed(() => write.isPending.value || uncertain.value || expired.value)
  const ratingsMissing = computed(
    () => props.kind !== 'reply' && ratings.value.some((level) => !level),
  )
  const missing = computed(() => {
    const items: string[] = []
    if (props.kind !== 'reply' && !term.value) items.push(t('academic.editor.term'))
    if (ratingsMissing.value)
      items.push(
        t('academic.editor.ratingsDone', {
          done: format.value.number(ratings.value.filter((level) => level > 0).length),
          total: format.value.number(ratings.value.length),
        }),
      )
    if (gradeIncomplete.value) items.push(t('academic.grade.label'))
    if (props.kind !== 'reply' && !title.value.trim()) items.push(t('academic.editor.title'))
    if (!bodyWritten.value) items.push(t('academic.editor.body'))
    return items
  })
  const canPublish = computed(
    () =>
      !locked.value &&
      !missing.value.length &&
      (props.kind === 'reply' || !!context.data.value?.eligible),
  )

  watch(term, () => {
    if (!restoring) teachers.value = []
  })
  useLeaveGuard(
    () =>
      uncertain.value
        ? t('common.leaveUncertain')
        : dirty.value || write.isPending.value
          ? t('common.leaveUnsaved')
          : '',
    { query: props.leaveQuery },
  )

  function submit(saveDraft: boolean) {
    if (locked.value || (!saveDraft && !canPublish.value)) return
    success.value = ''
    latest.value = undefined
    const payload = input()
    const snapshot = JSON.stringify(payload)
    const target = { target_kind: kind, target_id: props.targetId }
    const parent_id = props.parentId
    if (saveDraft && !draftId.value) {
      write.mutate({
        ...target,
        kind: props.kind,
        school: props.schoolId,
        ...(props.kind === 'reply' && parent_id ? { parent_id } : {}),
        payload: JSON.parse(snapshot) as Schema['DraftPayload'],
      })
      return
    }
    write.mutate(async (key) => {
      if (draftId.value && (saveDraft || dirty.value || props.draft?.withdrawn)) {
        const draft = await api.updateDraft(draftId.value, {
          expected_revision: revision.value,
          payload,
          withdrawn: false,
        })
        saved(draft, snapshot)
        if (saveDraft) {
          success.value = t('academic.editor.draftSaved')
          await api.invalidate()
          return
        }
      }
      if (draftId.value) {
        const id = draftId.value
        const expected = revision.value
        await publish((token) => api.publishDraft(id, expected, token), key)
      } else if (props.kind === 'reply') {
        const code = props.rootCode!
        await publish(
          (token) =>
            api.reply(code, { body: payload.body!, signed: payload.signed, parent_id }, token),
          key,
        )
      } else {
        const school = props.schoolId
        const content: Schema['NewReview'] = {
          ...payload,
          ...target,
          kind: props.kind,
          body: payload.body!,
          term_id: payload.term_id!,
          ratings: payload.ratings as Schema['Ratings'],
        }
        await publish((token) => api.create(school, content, token), key)
      }
    })
  }

  async function loadLatest() {
    latestError.value = ''
    try {
      latest.value = (await api.listDrafts()).find((draft) => draft.id === draftId.value)
      if (!latest.value) latestError.value = 'not_found'
    } catch {
      latestError.value = 'unavailable'
    }
  }

  async function useLatest() {
    const data = latest.value
    if (!data) return
    restoring = true
    title.value = data.payload.title ?? ''
    body.value = data.payload.body ?? ''
    term.value = data.payload.term_id ?? ''
    teachers.value = data.payload.teacher_ids?.slice() ?? []
    grade.value = data.payload.grade
    assessmentMethod.value = data.payload.assessment_method ?? ''
    signed.value = data.payload.signed ?? false
    ratings.value = levels(data.payload.ratings)
    disclosures.value = data.payload.disclosures
    revision.value = data.revision
    expires.value = data.expires_at
    baseline.value = JSON.stringify(input())
    latest.value = undefined
    write.reset()
    await nextTick()
    restoring = false
  }

  /** Keep the text on screen and overwrite the saved copy on the next save. */
  function keepMine() {
    if (!latest.value) return
    baseline.value = JSON.stringify(latest.value.payload)
    revision.value = latest.value.revision
    expires.value = latest.value.expires_at
    latest.value = undefined
    write.reset()
  }

  async function cancel() {
    if (uncertain.value && !(await askConfirm(t('common.leaveUncertain')))) return
    if (!uncertain.value && dirty.value && !(await askConfirm(t('common.leaveUnsaved')))) return
    cancelled()
  }

  return {
    context,
    write,
    uncertain,
    retry,
    title,
    body,
    term,
    teachers,
    grade,
    assessmentMethod,
    gradeIncomplete,
    signed,
    ratings,
    draftId,
    expires,
    success,
    latest,
    latestError,
    locked,
    error,
    termChoices,
    teacherChoices,
    teacherPlaceholder,
    canPublish,
    missing,
    remaining,
    submit,
    loadLatest,
    useLatest,
    keepMine,
    cancel,
  }
}
