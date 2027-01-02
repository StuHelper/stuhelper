import { draftExpiry, reviewActions } from './actions'
import { allowed } from '../../runtime/routes'
import { screen, pagination, options } from '../../runtime/page'
import { retryable, api } from '../../runtime/http'
import { session, type Schema } from '../../runtime/session'
import { t, ui } from '../../runtime/i18n'
import { HttpError } from '@stuhelper/client-core'
function grade(form: Record<string, string>): Schema['Grade'] | undefined {
  const { scale, score } = form
  if (scale === 'withdrawn') return { scale }
  if (scale === 'percent') {
    const value = Number(score)
    if (/^\d{1,3}$/.test(score?.trim()) && Number.isInteger(value) && value >= 0 && value <= 100)
      return { scale, value }
  } else if (scale === 'two_level' && (score === 'pass' || score === 'fail'))
    return { scale, value: score }
  else if (
    scale === 'five_level' &&
    ['excellent', 'good', 'medium', 'pass', 'fail'].includes(score)
  )
    return { scale, value: score as Extract<Schema['Grade'], { scale: 'five_level' }>['value'] }
  else if (!scale || scale === 'none') return
  throw new HttpError(422, 'invalid')
}
const methods = [
  'closed_book',
  'open_book',
  'project_or_paper',
  'presentation',
  'mixed',
] as const satisfies readonly NonNullable<Schema['Review']['assessment_method']>[]
const dimensions = ['quality', 'difficulty', 'grading', 'workload', 'recommendation'] as const

const initial = () => ({
  form: {
    q: '',
    pickKind: 'course',
    title: '',
    body: '',
    term: '',
    enrollment: 'unknown',
    assessment: '',
    scale: 'none',
    score: '',
    ...Object.fromEntries(dimensions.map((k) => [k, ''])),
  },
  flags: { signed: false },
  model: {
    picker: false,
    items: [],
    more: false,
    context: '',
    unavailable: false,
    conflict: false,
    latest: null,
    expiry: '',
    edit: false,
    official: false,
    withdrawn: false,
    isCourse: false,
    canRepublish: false,
    terms: [],
    teachers: [],
    enrollmentOptions: [],
    enrollmentLocked: false,
    dimensions: [],
    assessments: [],
    scales: [],
    levels: [],
    ratingTexts: {} as Record<string, string>,
    binary: [],
  },
})

Page(
  screen('editor', (v) => {
    let draft: Schema['ReviewDraft'] | undefined
    let review: Schema['Review'] | undefined
    let composer: Schema['Composer'] | undefined
    function teachersFor(term: string) {
      const ids = new Set(composer?.term_teacher_ids[term])
      return composer?.teachers.filter((item) => ids.has(item.id)).map((item) =>
        composer?.enrolled_term_id === term && composer.enrolled_teacher_ids.includes(item.id)
          ? { ...item, name: item.name + ' · ' + t('academic.enrollment.badge.verified') }
          : item,
      ) ?? []
    }
    let target_id = v.query.id
    let target_kind: 'course' | 'teacher' = v.query.kind === 'teacher' ? 'teacher' : 'course'
    let school = v.school
    let writable = false
    let official = false
    let conflict = false
    let latest: Schema['ReviewDraft'] | undefined
    const sameDraft = (row: Schema['ReviewDraft']) =>
      !!draft &&
      row.id === draft.id &&
      row.school === school &&
      row.kind === draft.kind &&
      row.target_kind === target_kind &&
      row.target_id === target_id &&
      row.root_id === draft.root_id &&
      row.parent_id === draft.parent_id
    const publish = retryable(v.signal)
    const createDraft = retryable(v.signal)
    v.signal.addEventListener('abort', () => wx.disableAlertBeforeUnload?.({}))
    function enrollmentFor(term: string, initial?: string) {
      if (!composer) return
      const matches = term === composer.enrolled_term_id
      const locked = matches && composer.enrollment_verified
      const status = matches ? composer.enrollment_status ?? 'unknown' : 'unknown'
      const choices = matches ? ['enrolled', 'not_enrolled', 'unknown'] : ['not_enrolled', 'unknown']
      v.fill({ enrollment: !locked && initial && choices.includes(initial) ? initial : status })
      v.set({
        prefilled: matches && !!term && !draft,
        enrollmentLocked: locked,
        enrollmentOptions: options('academic.enrollment.status.', choices),
      })
    }
    let publication: { id: string; revision: number; payload: string } | undefined
    function syncTeachers(ids: string[]) {
      v.fill(
        {},
        Object.fromEntries((composer?.teachers ?? []).map(({ id }) => [id, ids.includes(id)])),
      )
      v.set({ teachers: teachersFor(v.form.term) })
    }
    function resolveConflict() {
      conflict = false
      latest = undefined
      publication = undefined
      v.set({ conflict: false, latest: null })
    }

    function draftContext(item: Schema['ReviewDraft'], unavailable = false) {
      const target = unavailable ? '' : item.target_name.trim()
      v.set({
        unavailable: !target,
        expiry: draftExpiry(item),
        context: t('academic.draft.context', {
          school: session.schools.find((s) => s.slug === item.school)?.name || item.school,
          target: target || t('academic.draft.targetUnavailable'),
        }),
      })
      if (!target) writable = false
    }
    const base = () => ({
      target_kind,
      target_id,
      kind: target_kind === 'course' ? ('course' as const) : ('mentor' as const),
    })
    const isReply = () => review?.kind === 'reply' || draft?.kind === 'reply'
    function payload(): Schema['DraftPayload'] & { body: string } {
      const { title, body, term, enrollment } = v.form
      const common = {
        title: isReply() ? undefined : title,
        body,
        signed: official || !!v.flags.signed,
      }
      if ([...title].length > 200 || [...body].length > 20000) throw new HttpError(422, 'invalid')
      if (target_kind === 'teacher' || isReply()) return common
      if (dimensions.some((k) => v.form[k] && !/^[1-5]$/.test(v.form[k])))
        throw new HttpError(422, 'invalid')
      const method = methods.find((value) => value === v.form.assessment)
      if (v.form.assessment && v.form.assessment !== 'none' && !method) throw new HttpError(422, 'invalid')
      return {
        ...common,
        grade: grade(v.form),
        assessment_method: method,
        enrollment_status:
          enrollment === 'enrolled' || enrollment === 'not_enrolled' || enrollment === 'unknown'
            ? (enrollment as 'enrolled' | 'not_enrolled' | 'unknown')
            : undefined,
        term_id: term || undefined,
        teacher_ids: teachersFor(term)
          .filter((t) => v.flags[t.id])
          .map((t) => t.id),
        ratings: Object.fromEntries(
          dimensions.filter((k) => v.form[k]).map((k) => [k, Number(v.form[k])]),
        ),
      }
    }
    async function newDraft() {
      const body = { ...base(), school, payload: payload() }
      return createDraft(body, (params) => api().POST('/api/v1/me/review-drafts', {
        signal: v.signal, params, body,
      }))
    }
    async function save(publish = false) {
      const saved = draft
        ? (
            await api().PATCH('/api/v1/me/review-drafts/{id}', {
              signal: v.signal,
              params: { path: { id: draft.id } },
              body: {
                expected_revision: draft.revision,
                withdrawn: publish && draft.withdrawn ? false : undefined,
                payload: { ...draft.payload, ...payload() },
              },
            })
          ).data!
        : (await newDraft()).data!
      v.signal.throwIfAborted()
      // The target projection may disappear between the composer read and the PATCH.
      if (
        !saved.id ||
        (draft && !sameDraft(saved)) ||
        saved.school !== school ||
        saved.target_kind !== target_kind ||
        saved.target_id !== target_id ||
        saved.kind !== (draft?.kind ?? base().kind)
      ) {
        writable = false
        if (draft) draftContext(draft, true)
        throw new HttpError(409, 'conflict')
      }
      draft = saved
      if (target_kind === 'course' && !isReply()) syncTeachers(saved.payload.teacher_ids ?? [])
      v.query.draft = saved.id
      draftContext(saved)
      return saved
    }
    let picked = ''
    const criteria = () => JSON.stringify([v.form.pickKind, v.form.q.trim()])
    function applyPayload(p: Schema['DraftPayload']) {
      v.fill(
        {
          title: p.title ?? '',
          body: p.body ?? '',
          term: p.term_id ?? '',
          assessment: p.assessment_method ?? 'none',
          enrollment: p.enrollment_status ?? composer?.enrollment_status ?? 'unknown',
          scale: p.grade?.scale ?? 'none',
          score: p.grade && 'value' in p.grade ? String(p.grade.value) : '',
          ...Object.fromEntries(dimensions.map((k) => [k, String(p.ratings?.[k] ?? '')])),
        },
        { signed: official || !!p.signed },
      )
      enrollmentFor(v.form.term, p.enrollment_status)
      syncTeachers(p.teacher_ids ?? [])
    }
    const pick = pagination<Schema['CourseItem'] | Schema['TeacherItem']>(v, async (cursor) => {
      if (!cursor) picked = criteria()
      const params = { path: { school }, query: { q: v.form.q.trim() || undefined, cursor } }
      return v.form.pickKind === 'teacher'
        ? (await api().GET('/api/v1/schools/{school}/teachers', { params, signal: v.signal }))
            .data!
        : (await api().GET('/api/v1/schools/{school}/courses', { params, signal: v.signal }))
            .data!
    })
    return {
      pick: () => pick(),
      async recent() {
        if (v.query.mode !== 'pick' || !allowed('recent', school) || v.form.pickKind !== 'course')
          return
        const { data } = await api().GET('/api/v1/me/recent-courses', {
          params: { query: { school, limit: 12 } },
          signal: v.signal,
        })
        v.set({
          recent: (data ?? [])
            .filter((r) => r.school === school)
            .map((r) => ({ id: r.course_id, name: r.name })),
          showRecent: true,
        })
      },
      more: () => pick(criteria() === picked),
      conflict() {
        if (!draft || !writable) return
        conflict = true
        latest = undefined
        publication = undefined
        v.set({ conflict: true, latest: null })
      },
      async latest() {
        if (!conflict || !draft || !writable) return
        const { data } = await api().GET('/api/v1/me/review-drafts/{id}', {
          params: { path: { id: draft.id } },
          signal: v.signal,
        })
        if (!data || !sameDraft(data) || !data.target_name.trim()) {
          draftContext(draft, true)
          resolveConflict()
          return
        }
        latest = data
        v.set({ latest: { title: data.payload.title ?? '', body: data.payload.body ?? '' } })
      },
      keepMine() {
        if (!conflict || !latest || !draft || !writable) return
        draft = latest
        draftContext(draft)
        resolveConflict()
      },
      useLatest() {
        if (!conflict || !latest || !writable) return
        draft = latest
        const p = draft.payload
        v.saved()
        applyPayload(p)
        draftContext(draft)
        resolveConflict()
      },
      async load() {
        if (conflict || writable) return
        writable = false
        composer = undefined
        if (
          (!v.query.draft &&
            !v.query.review &&
            v.query.kind &&
            !['teacher', 'course'].includes(v.query.kind)) ||
          (v.query.draft && (v.query.review || v.query.mode === 'pick'))
        )
          throw new HttpError(422, 'invalid')
        if (v.query.mode === 'pick') {
          if (!allowed('subject', school)) throw new HttpError(403, 'forbidden')
          v.set({ picker: true })
          v.fill({ pickKind: v.form.pickKind || 'course' })
          return pick()
        }
        if (v.query.review) {
          review = (
            await api().GET('/api/v1/me/reviews/{id}', {
              signal: v.signal,
              params: { path: { id: v.query.review } },
            })
          ).data!
          if ((review.id && review.id !== v.query.review) || review.mine === false)
            throw new HttpError(404, 'not_found')
          if (review.state && !reviewActions(review).edit) throw new HttpError(409, 'conflict')
          target_id = review.target_id
          target_kind = review.target_kind
          school = review.school
          if (school) v.school = school
        }
        if (v.query.draft) {
          draft = (
            await api().GET('/api/v1/me/review-drafts/{id}', {
              signal: v.signal,
              params: { path: { id: v.query.draft } },
            })
          ).data!
          if (draft.id !== v.query.draft) throw new HttpError(404, 'not_found')
          target_kind = draft.target_kind
          target_id = draft.target_id
          school = draft.school
          v.school = school
          v.query.school = school
          v.query.id = target_id
          v.query.kind = target_kind
          v.fill({ title: draft.payload.title || '', body: draft.payload.body || '' })
          if (
            !school ||
            !target_id ||
            !draft.target_name.trim() ||
            (target_kind !== 'course' && target_kind !== 'teacher') ||
            (draft.kind !== 'reply' && draft.kind !== base().kind)
          )
            return draftContext(draft, true)
          draftContext(draft)
        }
        official = review?.kind === 'reply' && !!review.can_teacher_reply
        const p = review ?? draft?.payload
        const template =
          target_kind === 'course'
            ? t('academic.editor.courseTemplate')
            : t('academic.editor.mentorTemplate')
        v.set({
          assessments: [{ value: 'none', label: t('academic.grade.scales.none') }, ...options('academic.assessment.methods.', methods)],
          canRepublish: !!review?.can_republish,
          isCourse: target_kind === 'course' && !isReply(),
          kind: review?.kind || draft?.kind || base().kind,
          official,
          withdrawn: review?.state === 'withdrawn',
          scales: options('academic.grade.scales.', [
            'none',
            'percent',
            'two_level',
            'five_level',
            'withdrawn',
          ]),
          levels: options('academic.grade.five.', [
            'excellent',
            'good',
            'medium',
            'pass',
            'fail',
          ]),
          binary: options('academic.grade.two.', ['pass', 'fail']),
        })
        v.fill({
          assessment: p?.assessment_method || 'none',
          scale: p?.grade?.scale || 'none',
          score: p?.grade && 'value' in p.grade ? String(p.grade.value) : '',
        })
        let prefillTerm = p?.term_id ?? ''
        let prefillTeachers = p?.teacher_ids ?? []
        let prefillEnrollment = p?.enrollment_status ?? 'unknown'
        let enrollmentLocked = false
        let canClaimEnrolled = false
        if (!review && !isReply()) {
          if (!school || !target_id) throw new HttpError(422, 'invalid')
          let data: Schema['Composer']
          try {
            const response = await api().GET('/api/v1/schools/{school}/reviews/composer', {
              params: { path: { school }, query: { target_kind, target_id } },
              signal: v.signal,
            })
            data = response.data!
          } catch (error) {
            if (draft && error instanceof HttpError && error.status === 404)
              return draftContext(draft, true)
            throw error
          }
          if (draft && data.target_id !== target_id) return draftContext(draft, true)
          if (data.target_id && data.target_id !== target_id)
            throw new HttpError(404, 'not_found')
          composer = data
          if (target_kind === 'course') {
            const response = await api().GET('/api/v1/schools/{school}/reviews/presentation', {
              params: { path: { school } }, signal: v.signal,
            })
            const prefix = ui.loadedLocale + '.'
            v.set({ ratingTexts: Object.fromEntries(Object.entries(response.data?.rating_texts ?? {})
              .filter(([key]) => key.startsWith(prefix)).map(([key, value]) => [key.slice(prefix.length), value])) })
          }
          if (!draft) v.set({
            context: v.query.name || target_id,
            drafts: data.draft_ids?.length ?? 0,
          })
          v.set({
            ineligible: data.eligible === false,
            prefilled: !draft && !!data.enrolled_term_id,
          })
          if (target_kind === 'course') {
            if (!draft && !prefillTerm && data.enrolled_term_id) {
              prefillTerm = data.enrolled_term_id
              if (!prefillTeachers.length && data.enrolled_teacher_ids.length) {
                prefillTeachers = data.enrolled_teacher_ids
              }
            }
            if (!p?.enrollment_status && data.enrollment_status) {
              prefillEnrollment = data.enrollment_status
            }
            enrollmentLocked = !!data.enrollment_verified
            canClaimEnrolled = data.enrollment_status === 'enrolled' || !!data.enrolled_term_id
          }
          v.set({
            teachers: teachersFor(prefillTerm),
            terms: data.terms.map((x) => ({ value: x.id, label: x.name })),
            enrollmentLocked,
            enrollmentOptions: options(
              'academic.enrollment.status.',
              canClaimEnrolled
                ? ['enrolled', 'not_enrolled', 'unknown']
                : ['not_enrolled', 'unknown'],
            ),
          })
        }
        v.fill(
          {
            title: p?.title ?? '',
            body: p?.body ?? (p ? '' : template),
            term: prefillTerm,
            enrollment: prefillEnrollment,
            ...Object.fromEntries(dimensions.map((k) => [k, String(p?.ratings?.[k] ?? '')])),
          },
          {
            signed: official || !!p?.signed,
            ...Object.fromEntries(prefillTeachers.map((id) => [id, true])),
          },
        )
        if (composer?.enrolled_term_id) enrollmentFor(prefillTerm, p?.enrollment_status)
        v.set({ edit: !!review, dimensions })
        writable = true
      },
      async removeDraft() {
        if (!draft || writable || draft.id !== v.query.draft) return
        await api().DELETE('/api/v1/me/review-drafts/{id}', {
          params: { path: { id: draft.id } },
          signal: v.signal,
        })
        v.back()
      },
      restored() {
        v.set({ teachers: teachersFor(v.form.term) })
      },
      term() {
        enrollmentFor(v.form.term)
        v.set({ teachers: teachersFor(v.form.term) })
        v.fill({}, Object.fromEntries(composer!.teachers.map(({ id }) => [id, false])))
      },
      scale() {
        v.fill({ score: '' })
      },
      async save() {
        if (!writable || review || conflict || session.principal?.closure_effective_at) return
        await save()
        v.saved()
        v.done('academic.editor.draftSaved')
      },
      async publish({ mode }) {
        if (
          !writable ||
          conflict ||
          session.principal?.closure_effective_at ||
          composer?.eligible === false
        )
          return
        if (review?.state && !reviewActions(review).edit) throw new HttpError(409, 'conflict')
        const {
          title,
          body,
          ratings,
          signed,
          term_id,
          teacher_ids,
          grade,
          assessment_method,
          enrollment_status,
        } = payload()
        if (
          !body?.trim() ||
          (!isReply() &&
            [t('academic.editor.courseTemplate'), t('academic.editor.mentorTemplate')].includes(
              body.trim(),
            ))
        )
          throw new HttpError(422, 'invalid')
        const missing = dimensions.filter((k) => !ratings?.[k])
        if (target_kind === 'course' && !isReply() && (missing.length || !term_id)) {
          const items = [
            ...(!term_id ? [t('academic.editor.term')] : []),
            ...missing.map((key) => t('academic.ratings.' + key + '.label')),
          ]
          v.set({ missing: t('academic.editor.missing', { items: items.join(', ') }) }, () =>
            v.scroll.revealAnchor(!term_id ? 'term' : 'rating-' + missing[0], -100))
        } else v.set({ missing: '' })
        if (
          target_kind === 'course' &&
          !isReply() &&
          (!term_id ||
            (composer?.terms.length && !composer.terms.some((row) => row.id === term_id)) ||
            !ratings ||
            dimensions.some((k) => !ratings[k]))
        )
          throw new HttpError(422, 'invalid')
        const fields = {
          title,
          body,
          ...(grade ? { grade } : review && target_kind === 'course' && !isReply() ? { clear_grade: true } : {}),
          ...(assessment_method ? { assessment_method } : review && target_kind === 'course' && !isReply() ? { clear_assessment: true } : {}),
          ratings: ratings as Schema['NewReview']['ratings'],
          signed,
        }
        const saveWithdrawal = review?.state === 'withdrawn' && mode === 'save'
        if (review?.state === 'withdrawn' && !saveWithdrawal && !review.can_republish)
          return v.done('error.conflict')
        if (review) {
          const path = { short_code: review.short_code }
          const expected_revision = review.revision
          if (review.state === 'withdrawn') {
            const body: Schema['ReviewAction'] = {
              action: saveWithdrawal ? 'save_withdrawn' : 'republish',
              input: fields,
              expected_revision,
            }
            await publish([path, body], (params) => api().POST('/api/v1/reviews/{short_code}/actions', {
              signal: v.signal, params: { path, ...params }, body,
            }))
          } else {
            await api().PATCH('/api/v1/reviews/{short_code}', {
              signal: v.signal,
              params: { path },
              body: { ...fields, expected_revision },
            })
          }
        } else if (draft) {
          const serialized = JSON.stringify(payload())
          if (
            !publication ||
            publication.payload !== serialized ||
            publication.id !== draft.id ||
            publication.revision !== draft.revision
          ) {
            const saved = await save(true)
            if (!writable) return
            publication = {
              id: saved.id,
              revision: saved.revision,
              payload: serialized,
            }
          }
          const { id, revision } = publication
          const body = { expected_revision: revision }
          await publish([id, body], (params) => api().POST('/api/v1/me/review-drafts/{id}/publish', {
            signal: v.signal, params: { path: { id }, ...params }, body,
          }))
        } else {
          const body = { ...base(), ...fields, enrollment_status, teacher_ids, term_id }
          await publish([school, body], (params) => api().POST('/api/v1/schools/{school}/reviews', {
            signal: v.signal, params: { path: { school }, ...params }, body,
          }))
        }
        writable = false
        v.saved()
        v.back()
      },
    }
  }, { initial, keepDraft: true }),
)
