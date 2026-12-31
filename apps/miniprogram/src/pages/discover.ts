import { isTerminalDenial, wechatErrorCode } from '@stuhelper/client-core'
import { screen } from '../runtime/page'
import { api } from '../runtime/http'
import { enabled, has, homeServices } from '../runtime/routes'
import { session, type Schema } from '../runtime/session'
import { t, ui } from '../runtime/i18n'
import { resourceSummary, reviewSummary } from '../runtime/shared-display'
import { columns, hash31 } from '../runtime/gradients'
import { postPhotos } from '../runtime/image-canvas'
import { note, toggleLike, type VisiblePost } from './notes'
import { channels } from './feed.targets'

export function courseTone(code: string) {
  return (hash31(code) & 7) + 1
}

export function classDays(day: Schema['NextClassDay'], now = Date.now()) {
  if (day.state === 'unavailable' || !day.time_zone) return []
  const clock = new Intl.DateTimeFormat(ui.loadedLocale, {
    timeZone: day.time_zone,
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  })
  const rows = (items: Schema['NextLesson'][]) =>
    items.map((lesson) => ({
      ...lesson,
      tone: courseTone(lesson.course_short_code || lesson.course_id),
      periods: t('schedule.periodsRange', { start: lesson.start_period, end: lesson.end_period }),
      clock: clock.format(Date.parse(lesson.starts_at)),
      end: clock.format(Date.parse(lesson.ends_at)),
      teachers: lesson.teachers.map((teacher) => teacher.name).join(' · '),
      finished: Date.parse(lesson.ends_at) <= now,
      ongoing: Date.parse(lesson.starts_at) <= now && Date.parse(lesson.ends_at) > now,
      key: lesson.course_id + lesson.starts_at + lesson.location,
    }))
  const days = [
    { label: t('home.today'), date: day.today_date, items: rows(day.today_items) },
    { label: t('home.tomorrow'), date: day.tomorrow_date, items: rows(day.tomorrow_items) },
  ]
  if (day.date && day.date !== day.today_date && day.date !== day.tomorrow_date)
    days.push({
      label: t('home.nextDay', { date: day.date }),
      date: day.date,
      items: rows(day.items),
    })
  return days
}

// The 403 handler rebuilds this model before resolving the extension action.
// Read the localized banner title and CTA from screen's errorAction in the template.
function publicModel(dayData?: Schema['NextClassDay']) {
  const capabilities = [
    ...(session.principal && enabled('schedule') ? [{ key: 'schedule', icon: 'calendarDays' }] : []),
    ...(has('catalog') ? [{ key: 'courses', icon: session.principal ? 'star' : 'graduationCap' }] : []),
    ...(has('resources') ? [{ key: 'resources', icon: 'fileText' }] : []),
    ...(has('community') ? [{ key: 'square', icon: 'messagesSquare' }] : []),
  ]
  return {
    links: homeServices().slice(0, 4),
    capabilities: capabilities.map((row, i) => ({ ...row, tone: ['blue', 'orange', 'green', 'purple'][i] })),
    date: new Intl.DateTimeFormat(ui.loadedLocale, {
      month: 'short', day: 'numeric', weekday: 'short',
      timeZone: dayData?.today_date ? 'UTC' : dayData?.time_zone || 'Asia/Shanghai',
    }).format(dayData?.today_date ? Date.parse(dayData.today_date) : Date.now()),
  }
}

// Clearing the view may abort the other sections before the 403 body is decoded.
// Keep the original error, including its denial token, for screen's generation check.
function priority(error: unknown) {
  if (isTerminalDenial(error) && error.status === 403) {
    const meta = error.meta
    if (meta?.eligibilityMissing?.length || meta?.readingSlug || meta?.entitlementFeature) return 0
  }
  return isTerminalDenial(error) ? 1 : 2
}

const initial = () => ({
  form: { explore: '', channel: 'all' },
  model: {
    links: [],
    capabilities: [],
    days: [],
    day: 0,
    state: '',
    courses: [],
    resources: [],
    items: [], columns: [], images: {},
  },
})

Page(
  screen(
    'discover',
    (v) => {
      const { signal } = v
      const params = { path: { school: v.school } }
      let dayData: Schema['NextClassDay'] | undefined
      let selectedDay = 0
      function project() {
        v.set({
          ...publicModel(dayData),
          ...(dayData ? { days: classDays(dayData), day: selectedDay, state: dayData.state } : {}),
        })
      }
      // Keep the live indicator current while the same root remains on screen.
      const timer = setInterval(() => {
        if (dayData && !signal.aborted) v.set({ days: classDays(dayData) })
      }, 60000)
      signal.addEventListener('abort', () => clearInterval(timer), { once: true })
      async function schedule() {
        const { data } = await api().GET('/api/v1/me/next-class-day', {
          params: { query: { school: v.school } },
          signal,
        })
        dayData = data
        selectedDay = 0
        project()
      }
      async function courses() {
        const { data } = await api().GET('/api/v1/schools/{school}/courses', {
          params: { ...params, query: { limit: 3, sort: has('reviews') ? 'reviews' : 'recent' } },
          signal,
        })
        v.set({
          courses: data!.items.map((course) => {
            const { id, name, course_code, short_code, credits, teachers } = course
            return {
              ...reviewSummary(course),
              id,
              name,
              course_code,
              details: [
                course_code,
                credits != null ? t('academic.subject.credits', { credits }) : '',
                teachers?.map((teacher) => teacher.name).join(' · '),
              ].filter(Boolean).join(' · '),
              short_code,
            }
          }),
        })
      }
      async function resources() {
        const { data } = await api().GET('/api/v1/schools/{school}/resources', {
          params: { ...params, query: { limit: 2, sort: 'recent' } },
          signal,
        })
        v.set({ resources: data!.items.map(resourceSummary) })
      }
      const photos = postPhotos(v, true)
      let posts: VisiblePost[] = []
      let cursor: string | undefined
      let specs: Schema['CommunityChannelSpec'][] | undefined
      let rendered = false
      function projectPosts() {
        const labels = channels(specs ?? [], '')
        const items = posts.map(note)
        v.set({
          items,
          columns: columns(items, !v.form.explore),
          channels: [{ value: 'all', label: t('common.all') }, ...labels],
          channelLabels: Object.fromEntries(labels.map((c) => [c.value, c.label])),
          more: !!v.form.explore && !!cursor,
        })
      }
      async function square(more = false) {
        if (!more) {
          photos.clear()
          posts = []
          cursor = undefined
          projectPosts()
        }
        if (!available('posts')) return
        if (v.form.explore && !specs) {
          const meta = await api().GET('/api/v1/schools/{school}/community/meta', { params, signal })
          signal.throwIfAborted()
          specs = meta.data!.extension_channels
        }
        const channel = v.form.explore ? channels(specs ?? [], '').find((c) => c.value === v.form.channel)?.value : undefined
        const { data } = await api().GET('/api/v1/schools/{school}/community/posts', {
          params: { ...params, query: { limit: v.form.explore ? 20 : 2, channel, cursor } },
          signal,
        })
        signal.throwIfAborted()
        const rows = data!.items.filter((post) => 'body' in post)
        posts.push(...rows)
        cursor = data!.next_cursor
        projectPosts()
        if (rendered) photos.mount(rows)
      }
      const sections = { schedule, courses, resources, posts: square }
      type Section = keyof typeof sections
      function available(name: Section) {
        if (!session.principal || !v.school) return false
        if (name === 'schedule') return enabled('schedule')
        return has(name === 'courses' ? 'catalog' : name === 'posts' ? 'community' : 'resources')
      }
      async function readSection(name: Section) {
        if (!available(name)) return
        const key = name + 'Error'
        v.set({ [key]: '' })
        try {
          await sections[name]()
        } catch (error) {
          if (signal.aborted || isTerminalDenial(error)) throw error
          v.set({ [key]: t('error.' + wechatErrorCode(error)) })
        }
      }
      return {
        project() {
          project()
          projectPosts()
        },
        async load() {
          dayData = undefined
          rendered = false
          specs = undefined
          if (!available('posts')) {
            posts = []
            cursor = undefined
            photos.clear()
            projectPosts()
          }
          v.set({
            days: [], state: '', courses: [], resources: [],
            scheduleError: '', coursesError: '', resourcesError: '', postsError: '',
          })
          project()
          const names = Object.keys(sections) as Section[]
          const results = await Promise.allSettled(names.map(readSection))
          const failures = results.filter((result) => result.status === 'rejected')
          failures.sort((a, b) => priority(a.reason) - priority(b.reason))
          if (failures.length) throw failures[0].reason
        },
        rendered() {
          rendered = true
          photos.mount(posts)
        },
        async mode({ value }) {
          const explore = value === 'explore' && has('community') ? '1' : ''
          if (explore === v.form.explore) return
          v.fill({ explore, channel: 'all' })
          v.scroll.scrollToTop()
          await readSection('posts')
        },
        async channel({ value }) {
          if (!v.form.explore || value === v.form.channel) return
          v.fill({ channel: value })
          await readSection('posts')
        },
        more() {
          if (v.form.explore && cursor) return square(true)
        },
        retryCover: photos.retry,
        async like({ id }) {
          if (!available('posts') || session.principal?.closure_effective_at) return
          const post = posts.find((row) => row.id === id && row.state === 'published' && !row.unavailable_reason)
          if (!post) return
          await toggleLike(post, signal)
          projectPosts()
        },
        retrySection({ section }) {
          if (Object.hasOwn(sections, section)) return readSection(section as Section)
        },
        day({ index }) {
          if (!dayData || !/^[0-2]$/.test(index) || !classDays(dayData)[Number(index)]) return
          selectedDay = Number(index)
          v.set({ day: selectedDay })
        },
      }
    },
    { initial, publicModel, diffItems: true },
  ),
)
