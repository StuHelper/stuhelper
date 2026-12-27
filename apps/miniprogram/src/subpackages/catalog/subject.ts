import { HttpError, isTerminalDenial, ratingLevels, ratingState } from '@stuhelper/client-core'
import { has } from '../../runtime/routes'
import { t } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'
import { screen, pagination, favorite } from '../../runtime/page'
import { api, mutation } from '../../runtime/http'
import { reviewExpansion } from './actions'

function stripTags(html?: string) {
  return (html ?? '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
}

const initial = () => ({
  form: { assessment: '', references: '', hours: '' },
  model: {
    subject: null,
    titleKey: '',
    homepage: null,
    homepagePhoto: '',
    section: '',
    links: [],
    offerings: [],
    bars: [],
    samples: '',
    insufficient: false,
    methods: [],
    teacherNotes: [],
    resources: [],
    items: [],
    expanded: {},
    more: false,
    editable: false,
  },
})

// A terminal denial can cancel the other reads before its response body settles.
async function loadSections<T extends readonly unknown[]>(tasks: T) {
  try {
    return await Promise.all(tasks)
  } catch (error) {
    if (isTerminalDenial(error)) throw error
    const results = await Promise.allSettled(tasks)
    for (const result of results) {
      if (result.status === 'rejected' && isTerminalDenial(result.reason)) throw result.reason
    }
    throw error
  }
}

Page(
  screen('subject', (v) => {
    const kind = v.query.kind === 'teacher' ? 'teacher' : 'course'
    const params = { path: { short_code: v.query.code } }
    v.set({
      titleKey:
        kind === 'teacher' ? 'academic.subject.teacherTitle' : 'academic.subject.courseTitle',
    })
    let id = '',
      school = '',
      shortCode = '',
      revealContacts = false
    const list = pagination(
      v,
      async (cursor) =>
        (
          await api().GET('/api/v1/schools/{school}/reviews', {
            signal: v.signal,
            params: { path: { school }, query: { target_kind: kind, target_id: id, cursor } },
          })
        ).data!,
    )
    async function loadHomepage() {
      if (kind !== 'teacher' || !school || !shortCode) return
      const res = await api().GET('/api/v1/schools/{school}/teachers/{short_code}/homepage', {
        signal: v.signal,
        params: {
          path: { school, short_code: shortCode },
          query: revealContacts ? { reveal_contacts: true } : {},
        },
      })
      const hp = res.data
      let photoSrc = ''
      if (hp?.profile?.photo?.url) {
        const opened = await v.files.open(hp.profile.photo.url, 'image/png', 1024, {
          inline: true,
        })
        photoSrc = opened.image ?? ''
      }
      v.set({
        homepage: hp ?? null,
        homepagePhoto: photoSrc,
        homepageBio: stripTags(hp?.profile?.biography_html),
        homepageResearch: stripTags(hp?.profile?.research_html),
        revealContacts,
      })
    }
    async function loadOfferings() {
      if (kind !== 'course' || !school || !shortCode) return
      const [offRes, enrRes] = await loadSections([
        api().GET('/api/v1/schools/{school}/courses/{short_code}/offerings', {
          params: { path: { school, short_code: shortCode } },
          signal: v.signal,
        }),
        api().GET('/api/v1/me/enrollments', { params: { query: { school } }, signal: v.signal }),
      ] as const)
      const enrolledTerms = new Set(
        (enrRes.data ?? []).filter((e) => e.course_id === id).map((e) => e.term_id),
      )
      const offerings = (offRes.data ?? []).map((o: Schema['TermOffering']) => ({
        ...o,
        enrolled: enrolledTerms.has(o.term_id),
      }))
      v.set({ offerings })
    }
    async function loadStats() {
      const { data } = await api().GET('/api/v1/schools/{school}/reviews/summaries', {
        params: { path: { school }, query: { target_kind: kind, ids: id } },
        signal: v.signal,
      })
      const summary = data!.items.find((row) => row.target_id === id)
      const levels = ratingLevels(summary)
      const bars = levels
        ? (['quality', 'difficulty', 'grading', 'workload', 'recommendation'] as const).map(
            (key) => ({
              label: t('academic.dimensions.' + key),
              percent: levels[key] * 20,
              level: t('academic.ratings.' + key + '.level' + levels[key]),
            }),
          )
        : []
      const methods = Object.entries(summary?.assessment_methods ?? {})
        .filter(([, count]) => count > 0)
        .map(([method, count]) => ({ label: t('academic.assessment.methods.' + method), count }))
      const state = summary && ratingState(summary)
      const samples = !summary
        ? t('browse.notEnoughData')
        : state === 'empty'
          ? t('browse.noReviews')
          : t('academic.stats.reviews', { count: summary.review_count })
      v.set({ bars, methods, samples, insufficient: state === 'unrated' })
    }
    async function resources() {
      const { data } = await api().GET('/api/v1/schools/{school}/resources', {
        params: { path: { school }, query: { course_id: id, limit: 5 } },
        signal: v.signal,
      })
      v.set({ resources: data!.items })
    }
    const courseParams = () => ({ path: { school, short_code: shortCode } })
    let editable = false
    async function loadNotes() {
      const { data } = await api().GET(
        '/api/v1/schools/{school}/courses/{short_code}/teacher-notes',
        { params: courseParams(), signal: v.signal },
      )
      editable = !!data?.can_edit
      const mine = data?.items.find((n) => n.mine && n.teacher_id === data.editable_teacher_id)
      v.set({ teacherNotes: data?.items ?? [], editable, hasNote: !!mine })
      v.fill({
        assessment: mine?.assessment || '',
        references: mine?.references_text || '',
        hours: mine?.office_hours || '',
      })
    }
    return {
      async section({ value }) {
        v.set({ section: value, more: false })
        if (value === 'resources') await resources()
        if (value === 'reviews') await list()
      },
      offerings() {
        v.set({ section: 'overview', more: false }, () =>
          wx.pageScrollTo({ selector: '#offerings', offsetTop: -110, duration: 200 }),
        )
      },
      async note() {
        if (!editable) return
        if (![v.form.assessment, v.form.references, v.form.hours].some((value) => value?.trim()))
          return v.done('error.invalid')
        await api().PUT('/api/v1/schools/{school}/courses/{short_code}/teacher-notes', {
          params: courseParams(),
          signal: v.signal,
          body: {
            assessment: v.form.assessment,
            references_text: v.form.references,
            office_hours: v.form.hours,
          },
        })
        v.done('academic.teacherNotes.saved')
        await loadNotes()
      },
      async deleteNote() {
        if (!editable) return
        await api().DELETE('/api/v1/schools/{school}/courses/{short_code}/teacher-notes', {
          params: courseParams(),
          signal: v.signal,
        })
        v.done('academic.teacherNotes.deleted')
        await loadNotes()
      },
      async load() {
        const data =
          kind === 'course'
            ? (
                await api().GET('/api/v1/catalog/courses/{short_code}', {
                  params,
                  signal: v.signal,
                })
              ).data!
            : (
                await api().GET('/api/v1/catalog/teachers/{short_code}', {
                  params,
                  signal: v.signal,
                })
              ).data!
        if (!data || !(kind in data)) throw new HttpError(404, 'not_found')
        const subject = 'course' in data ? data.course : data.teacher
        if (!subject?.id || !data.school?.slug) throw new HttpError(404, 'not_found')
        v.school = data.school.slug
        id = subject.id
        school = data.school.slug
        shortCode = subject.short_code
        revealContacts = false
        if (kind === 'course' && !session.principal?.closure_effective_at) {
          await api()
            .POST('/api/v1/schools/{school}/courses/{short_code}/visit', {
              params: { path: { school, short_code: shortCode }, ...mutation() },
              signal: v.signal,
            })
            .catch((error) => {
              if (isTerminalDenial(error) || v.signal.aborted) throw error
              console.warn('Course visit failed', error)
            })
        }
        v.set({
          kind,
          section: 'overview',
          more: false,
          department: data.department?.name,
          bars: [],
          methods: [],
          subject,
          school: data.school,
          offerings: [],
          homepage: null,
          homepagePhoto: '',
          links: 'course' in data ? data.teachers : data.courses,
        })
        await loadSections([
          loadOfferings(),
          loadHomepage(),
          has('reviews') ? loadStats() : undefined,
          kind === 'course' ? loadNotes() : undefined,
        ])
      },
      more: () => list(true),
      toggleReview: reviewExpansion(v),
      async toggleContacts() {
        revealContacts = !revealContacts
        await loadHomepage()
      },
      async enroll({ term, cls }) {
        if (!school || !term || !id) return
        await api().POST('/api/v1/me/enrollments', {
          params: mutation(),
          signal: v.signal,
          body: { school, term_id: term, course_id: id, class_id: cls || undefined },
        })
        v.done('academic.offerings.added')
        await loadOfferings()
      },
      async save() {
        await favorite(kind, id)
        v.done('favorites.saved')
      },
    }
  }, { initial }),
)
