import { screen, options } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import type { Schema } from '../../runtime/session'
import { HttpError } from '@stuhelper/client-core'
function grade(form: Record<string, string>): Schema['Grade'] | undefined {
  const { scale, score } = form
  if (scale === 'withdrawn') return { scale }
  if (scale === 'percent') {
    const value = Number(score)
    if (score?.trim() && Number.isInteger(value) && value >= 0 && value <= 100)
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
const dimensions = ['quality', 'difficulty', 'grading', 'workload', 'recommendation'] as const
Page(
  screen('editor', (v) => {
    let draft: Schema['ReviewDraft'] | undefined
    let review: Schema['Review'] | undefined
    let teachers: Schema['ReviewTeacher'][] = []
    let target_id = v.query.id
    let target_kind: 'course' | 'teacher' = v.query.kind === 'teacher' ? 'teacher' : 'course'
    let school = v.school
    const base = () => ({
      target_kind,
      target_id,
      kind: target_kind === 'course' ? ('course' as const) : ('mentor' as const),
    })
    function payload() {
      const { title, body, term } = v.form
      return {
        title,
        body,
        grade: grade(v.form),
        assessment_method: v.form.assessment,
        signed: !!v.flags.signed,
        term_id: term || undefined,
        teacher_ids: teachers.filter((t) => v.flags[t.id]).map((t) => t.id),
        ratings: Object.fromEntries(
          dimensions.filter((k) => v.form[k]).map((k) => [k, Number(v.form[k])]),
        ),
      }
    }
    async function save() {
      draft = draft
        ? (
            await api().PATCH('/api/v1/me/review-drafts/{id}', {
              params: { path: { id: draft.id } },
              body: {
                expected_revision: draft.revision,
                payload: { ...draft.payload, ...payload() },
              },
            })
          ).data!
        : (
            await api().POST('/api/v1/me/review-drafts', {
              params: mutation(),
              body: { ...base(), school, payload: payload() },
            })
          ).data!
      return draft
    }
    return {
      async load() {
        if (v.query.code)
          review = (
            await api().GET('/api/v1/reviews/{short_code}', {
              params: { path: { short_code: v.query.code } },
            })
          ).data!
        if (v.query.draft) {
          draft = (
            await api().GET('/api/v1/me/review-drafts/{id}', {
              params: { path: { id: v.query.draft } },
            })
          ).data!
          target_kind = draft.target_kind
          target_id = draft.target_id
          school = draft.school
        }
        const p = review ?? draft?.payload
        v.set({
          assessments: options('academic.assessment.methods.', [
            'closed_book',
            'open_book',
            'presentation',
            'project_or_paper',
            'mixed',
          ]),
          scales: options('academic.grade.scales.', [
            'none',
            'percent',
            'two_level',
            'five_level',
            'withdrawn',
          ]),
          levels: options('academic.grade.five.', ['excellent', 'good', 'medium', 'pass', 'fail']),
          binary: options('academic.grade.two.', ['pass', 'fail']),
        })
        v.fill({
          assessment: p?.assessment_method || '',
          scale: p?.grade?.scale || 'none',
          score: p?.grade && 'value' in p.grade ? String(p.grade.value) : '',
        })
        if (!review) {
          const { data } = await api().GET('/api/v1/schools/{school}/reviews/composer', {
            params: { path: { school }, query: { target_kind, target_id } },
          })
          teachers = target_kind === 'course' ? data!.teachers : []
          v.set({ teachers, terms: data!.terms.map((x) => ({ value: x.id, label: x.name })) })
        }
        v.fill(
          {
            title: p?.title ?? '',
            body: p?.body ?? '',
            term: p?.term_id ?? '',
            ...Object.fromEntries(dimensions.map((k) => [k, String(p?.ratings?.[k] ?? '')])),
          },
          {
            signed: !!p?.signed,
            ...Object.fromEntries((p?.teacher_ids ?? []).map((id) => [id, true])),
          },
        )
        v.set({ edit: !!review, dimensions })
      },
      scale() {
        v.fill({ score: '' })
      },
      async save() {
        await save()
        v.done('academic.editor.draftSaved')
      },
      async publish() {
        const { title, body, ratings, signed, term_id, teacher_ids, grade, assessment_method } =
          payload()
        if (!term_id || !body || dimensions.some((k) => !ratings[k]))
          throw new HttpError(422, 'invalid')
        const fields = {
          title,
          body,
          grade,
          assessment_method,
          ratings: ratings as Schema['Ratings'],
          signed,
        }
        if (review)
          await api().PATCH('/api/v1/reviews/{short_code}', {
            params: { path: { short_code: review.short_code } },
            body: { ...fields, expected_revision: review.revision },
          })
        else {
          try {
            if (draft) {
              const saved = await save()
              await api().POST('/api/v1/me/review-drafts/{id}/publish', {
                params: { path: { id: saved.id }, ...mutation() },
                body: { expected_revision: saved.revision },
              })
            } else {
              await api().POST('/api/v1/schools/{school}/reviews', {
                params: { path: { school }, ...mutation() },
                body: { ...base(), ...fields, teacher_ids, term_id },
              })
            }
          } catch (err) {
            if (err instanceof HttpError && err.code === 'reading_required') {
              const slug = err.meta?.readingSlug || 'review-faq'
              const [{ data: doc }, { data: st }] = await Promise.all([
                api().GET('/api/v1/legal/documents/{slug}', { params: { path: { slug } } }),
                api().POST('/api/v1/legal/reading/{slug}/start', { params: { path: { slug } }, body: {} }),
              ])
              v.set({
                readingGate: {
                  slug,
                  title: doc?.title || '',
                  version: doc?.version || '',
                  digest: doc?.digest || '',
                  availableAt: st?.available_at || '',
                  text: (doc?.html || '').replace(/<[^>]+>/g, ' ').trim(),
                },
              })
              return
            }
            throw err
          }
        }
        v.back()
      },
      async confirmReading({ slug, version, digest }) {
        await api().PUT('/api/v1/legal/reading/{slug}/confirm', {
          params: { path: { slug } },
          body: { version, digest, scrolled_to_end: true },
        })
        v.set({ readingGate: null })
        v.done('legal.readingGate.confirmed')
      },
    }
  }),
)
