import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { HttpError } from '@stuhelper/client-core'
import {
  useRuntime,
  useScopedMutation,
  useScopedQuery,
  errorCode,
  isUncertainMutation,
  useFormat,
  jsonValue,
} from '@stuhelper/vue-core'
import { useDraftExpiry } from './draftExpiry'
import { useI18n } from 'vue-i18n'
import { useLeaveGuard } from '../../shared/composables/leave'
import {
  dimensions,
  levels,
  useComposer,
  useReviewAPI,
  type AssessmentMethod,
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
  canTeacherReply?: boolean
  rootCode?: string
  targetKind?: Schema['Review']['target_kind']
  draft?: Draft
  initialTermId?: string
  initialTeacherIds?: readonly string[]
  leaveQuery?: readonly string[]
  inline?: boolean
  placeholder?: string
}

export const teacherDisclosureFields = [
  'real_name',
  'department',
  'gender',
  'teacher',
  'organization',
] as const
export type TeacherDisclosureField = (typeof teacherDisclosureFields)[number]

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
  const { sessionEpoch, extensions } = useRuntime()
  const teacherReply = computed(() => props.kind === 'reply' && props.canTeacherReply === true)
  const context = useComposer(
    () => props.schoolId,
    kind,
    () => props.targetId,
    () => teacherReply.value,
  )
  const syncedContext = shallowRef<NonNullable<typeof context.data.value>>()
  watch(
    [sessionEpoch, () => props.schoolId, () => props.targetId],
    () => {
      syncedContext.value = undefined
    },
    { flush: 'sync' },
  )
  watch(
    context.data,
    (value) => {
      if (value) syncedContext.value = value
    },
    { immediate: true },
  )
  const activeContext = computed(() => context.data.value ?? syncedContext.value)
  const termChoices = computed(
    () => activeContext.value?.terms.map((item) => ({ value: item.id, label: item.name })) ?? [],
  )
  const teacherChoices = computed(() => {
    const composer = activeContext.value
    const allowed = new Set(composer?.term_teacher_ids[term.value])
    return composer?.teachers
      .filter((item) => allowed.has(item.id))
      .map((item) => ({
        value: item.id,
        label: composer.enrolled_term_id === term.value && composer.enrolled_teacher_ids?.includes(item.id)
          ? item.name + ' · ' + t('academic.enrollment.badge.verified')
          : item.name,
      })) ?? []
  })
  const teacherPlaceholder = computed(() => {
    if (!term.value) return 'academic.editor.teachersPending'
    if (context.isError.value) return 'academic.editor.teachersUnavailable'
    return activeContext.value ? 'academic.editor.noTeachers' : 'academic.editor.teachersLoading'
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
  const assessmentMethod = ref<AssessmentMethod | ''>(original?.assessment_method ?? '')
  const enrollmentStatus = ref<'enrolled' | 'not_enrolled' | 'unknown'>(
    original?.enrollment_status ?? 'unknown',
  )
  const enrollmentPrefilled = ref(false)
  const matchesEnrollment = computed(() => !activeContext.value?.enrolled_term_id || activeContext.value.enrolled_term_id === term.value)
  const enrollmentVerified = computed(() => matchesEnrollment.value && !!activeContext.value?.enrollment_verified)
  const enrollmentSyncActive = computed(() => !!activeContext.value?.enrollment_sync_active)
  const canClaimEnrolled = computed(
    () =>
      matchesEnrollment.value && (activeContext.value?.enrollment_status === 'enrolled' ||
      !!activeContext.value?.enrolled_term_id),
  )
  const gradeIncomplete = ref(false)
  const signed = ref(original?.signed ?? false)
  const readingGateSlug = ref('')
  const ratings = ref<number[]>(levels(original?.ratings))
  const disclosures = ref(original?.disclosures)
  const teacherDisclosureProvider = computed(
    () => extensions.find((ext) => ext.teacherDisclosures)?.teacherDisclosures,
  )
  const teacherDisclosuresQuery = useScopedQuery(
    'teacher-disclosures',
    async (queryApi) =>
      teacherDisclosureProvider.value && props.schoolId
        ? await teacherDisclosureProvider.value(queryApi, props.schoolId)
        : [],
    () => [props.schoolId, !!teacherDisclosureProvider.value],
  )
  const activeDisclosures = computed<TeacherDisclosureField[]>(() => {
    const raw = disclosures.value?.length
      ? disclosures.value
      : (teacherDisclosuresQuery.data.value ?? [])
    return teacherDisclosureFields.filter((field) => raw.includes(field))
  })
  const draftId = ref(props.draft?.id ?? '')
  const revision = ref(props.draft?.revision ?? 0)
  const withdrawn = ref(props.draft?.withdrawn)
  const expires = ref(props.draft?.expires_at)
  const success = ref('')
  const latest = shallowRef<Draft>()
  const latestError = ref('')
  let restoring = false

  function input(): Schema['DraftPayload'] {
    const payload = { body: body.value, signed: signed.value }
    if (props.kind === 'reply') return payload
    const review = { ...payload, title: title.value, disclosures: disclosures.value }
    if (props.kind === 'mentor') return review
    return {
      ...review,
      term_id: term.value || undefined,
      teacher_ids: teachers.value.slice(),
      ratings: Object.fromEntries(
        dimensions.flatMap((name, i) => (ratings.value[i] ? [[name, ratings.value[i]]] : [])),
      ),
      grade: grade.value,
      assessment_method: assessmentMethod.value || undefined,
      enrollment_status: enrollmentStatus.value,
    }
  }
  const serialize = (value: Schema['DraftPayload']) => JSON.stringify(jsonValue(value))
  const baseline = ref(serialize(input()))
  let baselineTeachers = teachers.value.slice()
  const sameTeachers = (a: readonly string[], b: readonly string[]) =>
    a.length === b.length && a.every((id, i) => id === b[i])
  const dirty = computed(() => serialize(input()) !== baseline.value)
  let prefillApplied = !!props.draft
  watch(activeContext, (ctx) => {
    if (!ctx || props.kind !== 'course' || prefillApplied) return
    prefillApplied = true
    // Merge only untouched automatic fields into the original, ordered payload.
    const initial = JSON.parse(baseline.value) as Schema['DraftPayload']
    if (!term.value && ctx.enrolled_term_id && !initial.term_id) {
      restoring = true
      initial.term_id = term.value = ctx.enrolled_term_id
      enrollmentPrefilled.value = true
      if (!teachers.value.length && ctx.enrolled_teacher_ids?.length) {
        teachers.value = ctx.enrolled_teacher_ids.slice()
        initial.teacher_ids = baselineTeachers = teachers.value.slice()
      }
      void nextTick(() => { restoring = false })
    }
    if (ctx.enrollment_status && enrollmentStatus.value === initial.enrollment_status &&
      (!ctx.enrolled_term_id || ctx.enrolled_term_id === term.value)) {
      initial.enrollment_status = enrollmentStatus.value = ctx.enrollment_status
    }
    baseline.value = serialize(initial)
  }, { immediate: true })
  // Only replay a frozen publication. Saving and publishing a draft have separate concurrency checks.
  type Publish =
    | { action: 'publish'; id: string; body: Schema['ExpectedRevision'] }
    | { action: 'reply'; code: string; body: Schema['ReviewReply'] }
    | { action: 'review'; school: string; body: Schema['NewReview'] }
  type Write =
    | Publish
    | { action: 'create'; body: Schema['NewDraft'] }
    | { action: 'update'; id: string; body: Schema['EditDraftInputBody']; publish: boolean }
  const pending = shallowRef<Publish | Extract<Write, { action: 'create' }>>()
  const uncertain = computed(() => !!pending.value)
  function saved(draft: Draft, snapshot: Schema['DraftPayload']) {
    draftId.value = draft.id
    revision.value = draft.revision
    withdrawn.value = draft.withdrawn
    expires.value = draft.expires_at
    if (snapshot.teacher_ids) {
      teachers.value = draft.payload.teacher_ids?.slice() ?? []
      snapshot = { ...snapshot, teacher_ids: teachers.value }
    }
    baselineTeachers = teachers.value.slice()
    baseline.value = serialize(snapshot)
  }
  const write = useScopedMutation<Write>(async (http, request, key) => {
    const signal = http.binarySignal
    if (request.action === 'create' || request.action === 'update') {
      const draft =
        request.action === 'create'
          ? await api.createDraft(request.body, key).catch((err: unknown) => {
            pending.value = isUncertainMutation(err) ? request : undefined
            throw err
          })
          : await api.updateDraft(request.id, request.body)
      signal.throwIfAborted()
      pending.value = undefined
      saved(draft, request.body.payload!)
      if (request.action === 'update' && request.publish) {
        await publish.mutateAsync({ action: 'publish', id: draft.id, body: { expected_revision: draft.revision } })
        return
      }
      success.value = t('academic.editor.draftSaved')
      await api.invalidate()
      return
    }
    await publish.mutateAsync(request)
  })
  // Publication has its own key so a retry never repeats a successful draft update.
  const publish = useScopedMutation<Publish>(async (http, request, key) => {
    const signal = http.binarySignal
    let result: Review
    try {
      if (request.action === 'publish')
        result = await api.publishDraft(request.id, request.body, key)
      else if (request.action === 'reply') result = await api.reply(request.code, request.body, key)
      else result = await api.create(request.school, request.body, key)
    } catch (err) {
      pending.value = isUncertainMutation(err) ? request : undefined
      if (props.kind === 'course' && err instanceof HttpError && err.code === 'reading_required') {
        readingGateSlug.value = err.meta?.readingSlug ?? 'review-faq'
      }
      throw err
    }
    signal.throwIfAborted()
    pending.value = undefined
    baselineTeachers = teachers.value.slice()
    baseline.value = serialize(input())
    submitted(result)
    await api.invalidate(props.kind !== 'reply')
  })
  function retry() {
    if (pending.value && !write.isPending.value) write.mutate(pending.value)
  }
  const error = computed(() => (write.error.value ? errorCode(write.error.value) : ''))
  const expired = computed(() => !!expires.value && Date.parse(expires.value) <= now.value)
  const locked = computed(() => write.isPending.value || uncertain.value || (expired.value && !!withdrawn.value))
  const ratingsMissing = computed(
    () => props.kind === 'course' && ratings.value.some((level) => !level),
  )
  const missing = computed(() => {
    const items: string[] = []
    if (props.kind === 'course' && !term.value) items.push(t('academic.editor.term'))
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
      (props.kind === 'reply' || !!activeContext.value?.eligible),
  )

  watch(term, () => {
    if (restoring) return
    teachers.value = []
    enrollmentPrefilled.value = false
    enrollmentStatus.value = matchesEnrollment.value ? activeContext.value?.enrollment_status ?? 'unknown' : 'unknown'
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
    if (saveDraft && pending.value?.action === 'create') return retry()
    if (locked.value || (!saveDraft && !canPublish.value)) return
    success.value = ''
    latest.value = undefined
    const payload: Schema['DraftPayload'] = JSON.parse(JSON.stringify(input()))
    const target = { target_kind: kind, target_id: props.targetId }
    const parent_id = props.parentId
    const id = expired.value ? undefined : draftId.value
    if (saveDraft && !id) {
      write.mutate({
        action: 'create',
        body: {
          ...target,
          kind: props.kind,
          school: props.schoolId,
          ...(props.kind === 'reply' && parent_id ? { parent_id } : {}),
          payload,
        },
      })
    } else if (id && (saveDraft || dirty.value || withdrawn.value)) {
      write.mutate({
        action: 'update',
        id,
        publish: !saveDraft,
        body: { expected_revision: revision.value, payload, withdrawn: false },
      })
    } else if (id) {
      write.mutate({ action: 'publish', id, body: { expected_revision: revision.value } })
    } else if (props.kind === 'reply') {
      write.mutate({
        action: 'reply',
        code: props.rootCode!,
        body: {
          body: payload.body!,
          signed: teacherReply.value ? true : payload.signed,
          ...(teacherReply.value ? { teacher_reply: true } : {}),
          parent_id,
        },
      })
    } else {
      write.mutate({
        action: 'review',
        school: props.schoolId,
        body: {
          ...payload,
          ...target,
          kind: props.kind,
          body: payload.body!,
          ratings: payload.ratings as Schema['NewReview']['ratings'],
        },
      })
    }
  }

  async function loadLatest() {
    latestError.value = ''
    latest.value = undefined
    try {
      latest.value = await api.getDraft(draftId.value)
    } catch (err) {
      latestError.value = errorCode(err)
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
    enrollmentStatus.value = data.payload.enrollment_status ?? 'unknown'
    enrollmentPrefilled.value = false
    signed.value = data.payload.signed ?? false
    ratings.value = levels(data.payload.ratings)
    disclosures.value = data.payload.disclosures
    revision.value = data.revision
    withdrawn.value = data.withdrawn
    expires.value = data.expires_at
    baselineTeachers = teachers.value.slice()
    baseline.value = serialize(input())
    latest.value = undefined
    write.reset()
    await nextTick()
    restoring = false
  }

  /** Keep the text on screen and overwrite the saved copy on the next save. */
  function keepMine() {
    if (!latest.value) return
    const remoteTeachers = latest.value.payload.teacher_ids
    if (remoteTeachers && sameTeachers(teachers.value, baselineTeachers)) {
      teachers.value = remoteTeachers.slice()
    }
    baselineTeachers = remoteTeachers?.slice() ?? []
    baseline.value = serialize(latest.value.payload)
    revision.value = latest.value.revision
    withdrawn.value = latest.value.withdrawn
    expires.value = latest.value.expires_at
    latest.value = undefined
    write.reset()
  }

  async function cancel() {
    if (uncertain.value && !(await askConfirm(t('common.leaveUncertain')))) return
    if (!uncertain.value && dirty.value && !(await askConfirm(t('common.leaveUnsaved')))) return
    cancelled()
  }

  function onReadingConfirmed() {
    readingGateSlug.value = ''
    write.reset()
    submit(false)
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
    enrollmentStatus,
    enrollmentPrefilled,
    enrollmentVerified,
    enrollmentSyncActive,
    canClaimEnrolled,
    gradeIncomplete,
    signed,
    teacherReply,
    activeDisclosures,
    readingGateSlug,
    onReadingConfirmed,
    ratings,
    draftId,
    expires,
    success: computed(() => dirty.value || write.isPending.value ? '' : success.value),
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
