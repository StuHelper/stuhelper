import { HttpError, isTerminalDenial, formatInstant } from '@stuhelper/client-core'
import { recordCampusVisit } from '../../pages/discover-visits'
import { allowed, has } from '../../runtime/routes'
import { t, ui } from '../../runtime/i18n'
import { onClear, session, type Schema } from '../../runtime/session'
import { screen, pagination, favorite } from '../../runtime/page'
import { imageCanvas } from '../../runtime/image-canvas'
import { api, mutation } from '../../runtime/http'
import { projectStats, trends } from './ratings'
import { reviewExpansion, reviewFacts } from './actions'

function stripTags(html?: string) {
  return (html ?? '')
    .replace(/<li(?:\s[^>]*)?>/gi, '\n• ')
    .replace(/<(?:br\s*\/?|\/(?:p|div|li|h[1-6]|pre|blockquote|ul|ol))>/gi, '\n')
    .replace(/<[^>]+>/g, '')
    .replace(/&nbsp;/g, ' ').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&')
    .replace(/\n{3,}/g, '\n\n')
    .trim()
}

const initial = () => ({
  form: { assessment: '', references: '', hours: '' },
  model: {
    subject: null,
    titleKey: '',
    homepage: null,
    homepagePhoto: '',
    profileSections: [],
    profileFacts: [],
    trends: [],
    distribution: [],
    filters: [],
    media: [],
    termStats: '',
    section: '',
    links: [],
    offerings: [],
    bars: [],
    radar: [],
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
    let section = 'overview'
    let summary: Schema['ReviewSummary'] | undefined
    let currentStats: Schema['ReviewSummary'] | undefined
    let courses: Schema['Course'][] = []
    let options: Schema['Composer'] | undefined
    const sortKeys = {
      votes: 'academic.feed.upvotes',
      recent: 'academic.feed.newest',
      rating: 'browse.mostRecommended',
      replies: 'academic.replies.title',
    }
    type Sort = keyof typeof sortKeys
    let sort: Sort = 'votes'
    const selected: Record<string, string> = {}
    const teaching = () => section === 'teaching'
    const mentor = () => kind === 'teacher' && !teaching()
    const feed = () => section === 'reviews' || teaching()
    function filters() {
      const group = (field: string, label: string, rows: { id: string; name: string }[]) => ({
        field,
        label,
        active: selected[field] || '',
        choices: [
          { id: '', name: t('common.all') },
          ...rows.map(({ id, name }) => ({ id, name })),
        ],
      })
      // A teacher composer is for mentor comments. Teaching terms come from course contributions.
      const terms = teaching()
        ? (summary?.terms ?? []).map((row) => ({ id: row.term_id, name: row.term_name }))
        : (options?.terms ?? [])
      return [
        ...(!mentor() && terms.length ? [group('term', 'academic.feed.term', terms)] : []),
        ...(teaching() && courses.length ? [group('course', 'academic.course', courses)] : []),
        ...(kind === 'course' && options?.teachers.length
          ? [group('teacher', 'academic.feed.teacher', options.teachers)]
          : []),
        {
          field: 'sort',
          label: 'academic.feed.sort',
          active: sort,
          choices: Object.entries(sortKeys).map(([id, key]) => ({ id, name: t(key) })),
        },
      ]
    }
    const list = pagination(v, async (cursor) => {
      const query = {
        target_kind: mentor() ? ('teacher' as const) : ('course' as const),
        kind: mentor() ? ('mentor' as const) : ('course' as const),
        target_id: teaching() ? selected.course || undefined : id,
        teacher_id: teaching() ? id : mentor() ? undefined : selected.teacher || undefined,
        term_id: mentor() ? undefined : selected.term || undefined,
        cursor,
        sort,
      }
      const { data } = await api().GET('/api/v1/schools/{school}/reviews', {
        params: { path: { school }, query },
        signal: v.signal,
      })
      return { ...data!, items: data!.items.map((r) => ({ ...r, ...reviewFacts(r) })) }
    })
    async function loadFeed() {
      v.set({ items: [], more: false })
      if (kind === 'course' && !options) {
        const { data } = await api().GET('/api/v1/schools/{school}/reviews/composer', {
          params: { path: { school }, query: { target_kind: kind, target_id: id } },
          signal: v.signal,
        })
        if (data?.target_id === id) options = data
      }
      v.set({ filters: filters() })
      await list()
    }
    let media: Schema['HomepageBodyMediaItem'][] = []
    const portrait = imageCanvas(v, 'homepage-photo')
    const bodyImage = imageCanvas(v, 'homepage-body')
    let photoPath = ''
    let rendered = false
    function clearPhotos() {
      portrait.clear()
      bodyImage.clear()
      photoPath = ''
      v.set({ homepagePhoto: '', bodyImage: null })
    }
    async function showPhoto() {
      if (!photoPath || !rendered) return
      const current = generation
      try {
        const height = await portrait.show({ path: photoPath }, 0, { homepagePhoto: 1 })
        if (generation === current && !v.signal.aborted) v.set({ homepagePhoto: height })
      } catch {
        if (generation === current && !v.signal.aborted) v.set({ homepagePhoto: '', reloadHomepage: true })
      }
    }
    let canReveal = false
    let generation = 0
    if (kind === 'teacher') {
      // The general subject page stays mounted in the background. Invalidate
      // the response even if it resolves after the app returns to foreground.
      const off = onClear((reason) => {
        if (reason !== 'background' || v.signal.aborted) return
        generation++
        canReveal = revealContacts = false
        media = []
        clearPhotos()
        v.set({
          homepage: null,
          homepagePhoto: '',
          revealContacts: false,
          profileFacts: [],
          profileSections: [],
          media: [],
          synced: '',
          reloadHomepage: true,
        })
      })
      v.signal.addEventListener('abort', off, { once: true })
    }
    async function loadHomepage() {
      if (kind !== 'teacher' || !school || !shortCode || !session.foreground) return
      const current = ++generation
      const res = await api().GET('/api/v1/schools/{school}/teachers/{short_code}/homepage', {
        signal: v.signal,
        params: {
          path: { school, short_code: shortCode },
          query: revealContacts ? { reveal_contacts: true } : {},
        },
      })
      if (current !== generation || v.signal.aborted || !session.foreground) return
      const hp = res.data
      const profile = hp?.page_visibility === 'visible' ? hp.profile : undefined
      clearPhotos()
      const expected = '/api/v1/schools/' + school + '/teachers/' + shortCode + '/homepage/photo'
      if (profile?.photo?.url === expected) photoPath = expected
      canReveal = !!(profile && hp?.contacts_available)
      revealContacts = !!(canReveal && hp?.contacts_revealed)
      const profileFacts = profile
        ? [
            ...(['unit', 'position', 'education', 'degree', 'discipline', 'hire_date'] as const)
              .filter((field) => profile[field])
              .map((field) => ({
                label: t('teacherHomepage.fields.' + field),
                value: profile[field],
              })),
            ...(profile.extra_fields ?? []),
            ...(profile.supervisors?.length
              ? [
                  {
                    label: t('teacherHomepage.fields.supervisors'),
                    value: profile.supervisors
                      .map((s) => t('teacherHomepage.supervisors.' + s))
                      .join(' · '),
                  },
                ]
              : []),
          ]
        : []
      const profileSections = profile
        ? [
            { title: t('teacherHomepage.fields.biography'), html: profile.biography_html },
            { title: t('teacherHomepage.fields.research'), html: profile.research_html },
            ...(profile.sections ?? []),
          ]
            .map(({ title, html }) => ({ title, text: stripTags(html) }))
            .filter((s) => s.text)
        : []
      media = profile?.body_media ?? []
      v.set({
        reloadHomepage: false,
        homepage: hp
          ? {
              contacts_revealed: revealContacts,
              can_manage: hp.can_manage,
              page_visibility: hp.page_visibility,
              contacts_available: canReveal,
              profile: profile
                ? {
                    name: profile.name,
                    email: profile.email,
                    phone: profile.phone,
                    office_location: profile.office_location,
                    source_url: profile.source_url,
                  }
                : null,
            }
          : null,
        profileFacts,
        profileSections,
        media: media.map(({ id, title, link_url, asset_url }) => ({
          id,
          title,
          link_url,
          image: !!asset_url,
        })),
        synced: profile?.fetched_at
          ? t('teacherHomepage.fetchedAt', {
              time: formatInstant(profile.fetched_at, ui.loadedLocale),
            })
          : '',
        revealContacts,
      })
      await showPhoto()
    }
    let offerings: (Omit<Schema['TermOffering'], 'classes'> & {
      enrolled: boolean; classes: (Schema['CourseClass'] & { enrolled: boolean })[]
    })[] = []
    let taught: Schema['CourseItem'][] = []
    let nextTaught: string | undefined
    async function taughtCourses(more = false) {
      if (
        kind !== 'teacher' ||
        section !== 'links' ||
        !shortCode ||
        !allowed('subject', school) ||
        (more && !nextTaught)
      )
        return
      const { data } = await api().GET('/api/v1/schools/{school}/courses', {
        params: {
          path: { school },
          query: { teacher_code: shortCode, cursor: more ? nextTaught : undefined },
        },
        signal: v.signal,
      })
      taught = more ? [...taught, ...data!.items] : data!.items
      nextTaught = data!.next_cursor
      v.set({
        taught: true,
        links: taught.map(({ id, name, short_code, course_code }) => ({
          id,
          name,
          short_code,
          course_code,
        })),
        more: !!nextTaught,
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
      const enrolled = (enrRes.data ?? []).filter((e) => e.course_id === id)
      const joined = (term: string, cls = '') => enrolled.some((e) =>
        e.term_id === term && (e.class_id ?? '') === cls)
      offerings = (offRes.data ?? []).map((o: Schema['TermOffering']) => ({
        ...o,
        enrolled: joined(o.term_id),
        classes: o.classes.map((cls) => ({ ...cls, enrolled: joined(o.term_id, cls.id) })),
      }))
      v.set({ offerings })
    }
    async function loadStats() {
      const { data } = await api().GET('/api/v1/schools/{school}/reviews/summaries', {
        params: { path: { school }, query: { target_kind: kind, ids: id } },
        signal: v.signal,
      })
      summary = data!.items.find(
        (row) => row.target_id === id && (!row.target_kind || row.target_kind === kind),
      )
      currentStats = summary
      v.set({ ...projectStats(summary), trends: trends(summary), termStats: '' })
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
      editable = !!(
        data?.can_edit &&
        data.editable_teacher_id &&
        !session.principal?.closure_effective_at
      )
      const mine = data?.items.find((n) => n.mine && n.teacher_id === data.editable_teacher_id)
      v.set({ teacherNotes: data?.items ?? [], editable, hasNote: !!mine })
      v.fill({
        assessment: mine?.assessment || '',
        references: mine?.references_text || '',
        hours: mine?.office_hours || '',
      })
    }
    let retrySections: (() => Promise<void>)[] = []
    async function supplemental(reads: (() => Promise<void>)[]) {
      retrySections = []
      const outcomes = await Promise.allSettled(reads.map((read) => read()))
      for (const [i, result] of outcomes.entries()) {
        if (result.status !== 'rejected') continue
        if (isTerminalDenial(result.reason)) throw result.reason
        retrySections.push(reads[i])
      }
      v.signal.throwIfAborted()
      v.set({ sectionError: !!retrySections.length })
    }
    return {
      retrySections: () => supplemental(retrySections),
      rendered() {
        rendered = true
        void showPhoto()
      },
      project() {
        if (summary) v.set({ ...projectStats(currentStats), trends: trends(summary) })
        if (feed()) v.set({ filters: filters() })
      },
      async section({ value }) {
        if (!id || !['reviews', 'teaching', 'links', 'overview', 'resources'].includes(value))
          return
        if (value === 'resources' && (kind !== 'course' || !allowed('resources', school))) return
        if (value === 'teaching' && kind !== 'teacher') return
        if ((value === 'teaching' || value === 'reviews') && !allowed('review', school)) return
        section = value
        if (value !== 'overview') portrait.clear()
        v.set({ section, more: value === 'links' && !!nextTaught }, () => {
          if (value === 'overview' && !v.signal.aborted) void showPhoto()
        })
        if (value === 'resources') await resources()
        if (feed()) await loadFeed()
      },
      async filter({ field, value }) {
        if (!feed() || !allowed('review', school)) return
        const row = filters().find((row) => row.field === field)
        if (!row?.choices.some((o) => o.id === value)) return
        if (field === 'sort') sort = value as Sort
        else selected[field] = value
        await loadFeed()
      },
      async termStats({ value }) {
        if (!summary || !allowed('review', school)) return
        if (!value) {
          currentStats = summary
          return v.set({ ...projectStats(summary), termStats: '' })
        }
        if (!summary.terms.some((row) => row.term_id === value)) return
        const { data } = await api().GET('/api/v1/schools/{school}/reviews/summary', {
          params: {
            path: { school },
            query: { target_kind: kind, target_id: id, term_id: value },
          },
          signal: v.signal,
        })
        if (data?.target_id === id && data.target_kind === kind) {
          currentStats = data
          v.set({ ...projectStats(data), termStats: value })
        }
      },
      async media({ id }) {
        const item = media.find((m) => m.id === id)
        const expected =
          '/api/v1/schools/' +
          encodeURIComponent(school) +
          '/teachers/' +
          encodeURIComponent(shortCode) +
          '/homepage/images/'
        if (item?.asset_url?.startsWith(expected) && item.kind === 'image') {
          const current = generation
          bodyImage.clear()
          try {
            const height = await bodyImage.show({ path: item.asset_url }, 0, { bodyImage: { id, height: 1 } })
            if (current === generation && !v.signal.aborted) v.set({ bodyImage: { id, height } })
          } catch (error) {
            if (current !== generation || v.signal.aborted) return
            v.set({ bodyImage: null })
            throw error
          }
        }
      },
      offerings() {
        section = 'overview'
        v.set({ section, more: false }, () => v.scroll.revealAnchor('offerings', -110, 200))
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
        if (v.query.kind && v.query.kind !== 'course' && v.query.kind !== 'teacher')
          throw new HttpError(422, 'invalid')
        section = 'overview'
        offerings = []
        taught = []
        nextTaught = undefined
        editable = false
        options = undefined
        summary = undefined
        media = []
        canReveal = false
        rendered = false
        clearPhotos()
        for (const field of Object.keys(selected)) delete selected[field]
        v.set({
          homepage: null,
          homepagePhoto: '',
          profileSections: [],
          profileFacts: [],
          media: [],
          items: [],
          trends: [],
          samples: '',
          teacherNotes: [],
          editable: false,
        })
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
        courses = 'courses' in data ? data.courses : []
        const facts = [
          data.campus?.name,
          'course' in data ? data.category?.name : undefined,
          'course' in data ? data.nature?.name : undefined,
          'course' in data && data.course.credits != null
            ? t('academic.subject.credits', { credits: data.course.credits })
            : undefined,
          'course' in data && data.course.hours != null
            ? t('academic.subject.hours') + ' · ' + data.course.hours
            : undefined,
          'course' in data ? data.course.english_name : data.teacher.homepage_url,
          subject.aliases?.length
            ? t('academic.subject.aliases') + ' · ' + subject.aliases.join(' · ')
            : undefined,
          'course' in data && data.course.former_names?.length
            ? t('academic.subject.formerNames') + ' · ' + data.course.former_names.join(' · ')
            : undefined,
          'course' in data && data.course.former_codes?.length
            ? t('academic.subject.formerCodes') + ' · ' + data.course.former_codes.join(' · ')
            : undefined,
        ].filter(Boolean)
        if (kind === 'course' && !session.principal?.closure_effective_at) {
          void api()
            .POST('/api/v1/schools/{school}/courses/{short_code}/visit', {
              params: { path: { school, short_code: shortCode }, ...mutation() },
              signal: v.signal,
            })
            .catch((error) => {
              if (!isTerminalDenial(error) && !v.signal.aborted) console.warn('Course visit failed', error)
            })
        }
        v.set({
          kind,
          section: 'overview',
          more: false,
          department: data.department?.name,
          facts,
          redirected: !!data.redirected_from,
          bars: [],
          radar: [],
          methods: [],
          subject,
          school: data.school,
          offerings: [],
          homepage: null,
          homepagePhoto: '',
          taught: false,
          links: 'course' in data ? data.teachers : data.courses,
        })
        recordCampusVisit({ school, kind, code: shortCode, title: subject.name })
        await supplemental([
          loadOfferings, loadHomepage,
          ...(has('reviews') ? [loadStats] : []),
          ...(kind === 'course' && has('reviews') ? [() => loadNotes()] : []),
        ])
      },
      more: () => (feed() && allowed('review', school) ? list(true) : taughtCourses(true)),
      taughtCourses: () => taughtCourses(),
      toggleReview: reviewExpansion(v),
      reloadHomepage: loadHomepage,
      async toggleContacts() {
        if (!canReveal) return
        if (revealContacts) v.set({ homepage: null, revealContacts: false })
        revealContacts = !revealContacts
        await loadHomepage()
      },
      async enroll({ term, cls }) {
        if (
          kind !== 'course' ||
          !school ||
          !term ||
          !id ||
          session.principal?.closure_effective_at
        )
          return
        const offering = offerings.find((row) => row.term_id === term && (cls ? row.classes.some((c) => c.id === cls) : !row.enrolled))
        const section = offering?.classes.find((item) => item.id === cls)
        if (!offering || section?.enrolled || (!section && (cls || offering.classes.length))) return
        await api().POST('/api/v1/me/enrollments', {
          params: mutation(),
          signal: v.signal,
          body: {
            school,
            term_id: term,
            course_id: id,
            class_id: section?.id,
            teacher_ids: section?.teachers.map((t) => t.id),
          },
        })
        if (section) section.enrolled = true
        else offering.enrolled = true
        v.done('academic.offerings.added')
        await loadOfferings()
      },
      async save() {
        if (!id || !has('favorites') || session.principal?.closure_effective_at) return
        await favorite(v, kind, id)
      },
    }
  }, { initial }),
)
