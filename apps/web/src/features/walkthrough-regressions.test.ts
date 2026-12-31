// @vitest-environment jsdom
import { effectScope, nextTick, ref } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { createWebApp } from '../index'
import { hasLeaveWarning } from '../shared/composables/leave'
import { createCompareStore } from './compare/state'

const zh = messages.initial['zh-CN']
const student = { id: 'alice', username: 'alice', display_name: 'Alice', permissions: [], grants: [] }
const schools = [
  { slug: 'east', name: 'East Campus', campuses: [] },
  { slug: 'north', name: 'North Campus', campuses: [] },
  { slug: 'south', name: 'South Campus', campuses: [] },
]
const stamp = '2026-12-30T12:00:00Z'
const sampleCourse = {
  id: '01950000-0000-7000-8000-000000000001',
  short_code: '4254374081',
  name: 'Calculus I',
  course_code: 'MATH101',
  credits: 4,
  review_count: 1,
  recommendation: 'recommended',
  aliases: [],
  former_names: [],
  former_codes: [],
}
const sampleReview = {
  id: '01950000-0000-7000-8000-000000000010',
  short_code: '7294150783',
  school: 'east',
  school_id: 'school-east',
  kind: 'course',
  target_kind: 'course',
  target_id: sampleCourse.id,
  target_short_code: sampleCourse.short_code,
  target_name: sampleCourse.name,
  title: 'Great course',
  body: 'Clear lectures and helpful labs.',
  state: 'published',
  published_at: stamp,
  term_name: 'Spring 2026',
  teacher_names: ['Prof. Zhang'],
  teacher_ids: ['t1'],
  upvotes: 0,
  downvotes: 0,
  my_vote: 0,
  reply_count: 0,
  revision: 1,
  mine: false,
  folded: false,
  featured: false,
  signed: false,
  appends: [],
}

let stop: (() => void) | undefined
const scroll = HTMLElement.prototype.scrollIntoView
const scrollBy = HTMLElement.prototype.scrollBy

afterEach(() => {
  stop?.()
  stop = undefined
  HTMLElement.prototype.scrollIntoView = scroll
  HTMLElement.prototype.scrollBy = scrollBy
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  localStorage.clear()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  history.replaceState({}, '', '/')
})

function input(el: HTMLInputElement | HTMLTextAreaElement, text: string) {
  el.value = text
  el.dispatchEvent(new Event('input', { bubbles: true }))
}

async function mountApp(
  path: string,
  respond: (endpoint: string, req: Request, url: URL) => Response | Promise<Response> | undefined,
) {
  vi.stubGlobal('scrollTo', vi.fn())
  vi.stubGlobal('matchMedia', () => ({
    matches: false,
    media: '',
    onchange: null,
    addEventListener() {},
    removeEventListener() {},
    addListener() {},
    removeListener() {},
    dispatchEvent: () => false,
  }))
  HTMLElement.prototype.scrollIntoView = vi.fn()
  HTMLElement.prototype.scrollBy = vi.fn()
  history.replaceState({}, '', path)
  document.cookie = 'stuhelper_csrf=test; Path=/'
  vi.stubGlobal('fetch', async (req: Request) => {
    const url = new URL(req.url)
    const p = url.pathname.replace('/api/v1/', '')
    const custom = respond(p, req, url)
    if (custom) return custom
    if (p === 'auth/session') return Response.json(student)
    if (p === 'system/capabilities') {
      return Response.json({
        enabled: ['catalog', 'reviews', 'resources', 'wiki', 'community', 'groups', 'favorites'],
      })
    }
    if (p === 'profile/me') {
      return Response.json({ ...student, preferred_school: 'east', privacy_settings: {} })
    }
    if (p === 'schools') return Response.json(schools)
    if (p === 'schools/east') {
      return Response.json({ slug: 'east', name: 'East Campus', campuses: [], departments: [], categories: [], natures: [] })
    }
    if (p === `catalog/courses/${sampleCourse.short_code}`) {
      return Response.json({
        school: { slug: 'east', name: 'East Campus' },
        course: sampleCourse,
        teachers: [],
      })
    }
    if (p === 'schools/east/reviews/summary') {
      return Response.json({
        review_count: 1,
        rated_count: 1,
        recommendation: 'recommended',
        averages: { recommendation: 4, quality: 4, difficulty: 3, workload: 3, grading: 4 },
        distribution: { recommendation: [0, 0, 0, 1, 0] },
        terms: [],
        assessment_methods: {},
      })
    }
    if (p === 'schools/east/reviews/composer') {
      return Response.json({ terms: [], teachers: [] })
    }
    if (p === 'schools/east/reviews') {
      return Response.json({ items: [sampleReview], next_cursor: '' })
    }
    if (p.endsWith('/teacher-notes')) {
      return Response.json({ items: [], can_edit: false })
    }
    if (p.endsWith('/offerings') || p.endsWith('/enrollments') || p.endsWith('/terms')) {
      return Response.json([])
    }
    if (p.endsWith('/visit')) return new Response(null, { status: 204 })
    if (p === 'me/next-class-day') return Response.json({ has_class: false })
    if (p === 'schools/east/courses') return Response.json({ items: [sampleCourse], next_cursor: '' })
    return Response.json({ items: [] })
  })
  const host = document.createElement('div')
  document.body.append(host)
  const app = createWebApp()
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)
  const runtime = app.runWithContext(useRuntime)
  await runtime.router.isReady()
  return { host, runtime }
}

it('U1-01 keeps reply editor open, preserves draft, and shows inline error when reply returns 403', async () => {
  const { host } = await mountApp(`/courses/${sampleCourse.short_code}?school=east`, (p, req) => {
    if (req.method === 'POST' && p === `reviews/${sampleReview.short_code}/replies`) {
      return Response.json({ code: 'eligibility_required' }, { status: 403 })
    }
  })
  await vi.waitFor(() => expect(host.querySelector('.reply-action')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('.reply-action')!.click()
  await vi.waitFor(() => expect(host.querySelector('.thread-composer textarea')).toBeTruthy())
  const textarea = host.querySelector<HTMLTextAreaElement>('.thread-composer textarea')!
  input(textarea, 'My careful reply draft')
  await nextTick()
  const submitBtn = host.querySelector<HTMLButtonElement>('.thread-composer button[type="submit"]')!
  submitBtn.click()
  await vi.waitFor(() =>
    expect(host.querySelector('.thread-composer [role="alert"]')).toBeTruthy(),
  )
  expect(host.querySelector<HTMLTextAreaElement>('.thread-composer textarea')?.value).toBe(
    'My careful reply draft',
  )
})

it('U1-05 keeps the sole review card mounted and displays the newly submitted reply immediately', async () => {
  const createdReply = {
    ...sampleReview,
    id: '01950000-0000-7000-8000-000000000099',
    short_code: '7294150799',
    kind: 'reply',
    root_id: sampleReview.id,
    parent_id: sampleReview.id,
    title: '',
    body: 'When are office hours?',
    mine: true,
  }
  const replies: (typeof createdReply)[] = []
  const { host } = await mountApp(`/courses/${sampleCourse.short_code}?school=east`, (p, req) => {
    if (req.method === 'POST' && p === `reviews/${sampleReview.short_code}/replies`) {
      replies.push(createdReply)
      return Response.json(createdReply)
    }
    if (req.method === 'GET' && p === `reviews/${sampleReview.short_code}`) {
      return Response.json({ ...sampleReview, reply_count: replies.length, replies })
    }
    if (req.method === 'GET' && p === 'schools/east/reviews') {
      return Response.json({
        items: [{ ...sampleReview, reply_count: replies.length }],
        next_cursor: '',
      })
    }
  })
  await vi.waitFor(() => expect(host.querySelector('.reply-action')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('.reply-action')!.click()
  await vi.waitFor(() => expect(host.querySelector('.thread-composer textarea')).toBeTruthy())
  input(host.querySelector<HTMLTextAreaElement>('.thread-composer textarea')!, 'When are office hours?')
  await nextTick()
  host.querySelector<HTMLButtonElement>('.thread-composer button[type="submit"]')!.click()
  await vi.waitFor(() => expect(host.textContent).toContain('When are office hours?'))
  expect(host.textContent).toContain('Clear lectures and helpful labs.')
})

it('U1-02 preserves CampusDirectory and SchoolPicker after switching school on /courses (403) and navigating to /campus', async () => {
  const { host, runtime } = await mountApp('/courses?school=north', (p, _req, url) => {
    if (p.startsWith('schools/north') || url.searchParams.get('school') === 'north') {
      return Response.json({ code: 'eligibility_required' }, { status: 403 })
    }
  })
  await vi.waitFor(() => expect(host.querySelector('[role="alert"]')).toBeTruthy())
  await runtime.router.push('/campus?school=north')
  await vi.waitFor(() => expect(host.querySelector('.school-picker button')?.textContent).toContain('North Campus'))
  expect(host.querySelector('h1.hello')).toBeTruthy()
})

it('U1-03 ends Wiki loading skeleton on 403 and renders eligibility notice in main pane with school name and switch back link', async () => {
  const { host, runtime } = await mountApp('/campus?school=east', (p) => {
    if (p.startsWith('schools/south/wiki/')) {
      return Response.json({ code: 'eligibility_required' }, { status: 403 })
    }
  })
  await vi.waitFor(() => expect(host.querySelector('.school-picker button')?.textContent).toContain('East Campus'))
  await runtime.router.push('/schools/south/wiki')
  await vi.waitFor(() =>
    expect(host.querySelector('.wiki-layout > .stack-lg [role="alert"]')).toBeTruthy(),
  )
  const mainAlert = host.querySelector('.wiki-layout > .stack-lg [role="alert"]')!
  expect(mainAlert.textContent).toContain('South Campus')
  expect(mainAlert.textContent).toContain('East Campus')
  expect(host.querySelector('.wiki-layout > .stack-lg .skeleton')).toBeNull()
})

it('U1-04 exposes Campus Groups shortcut in mobile Discover shortcuts', async () => {
  const { host } = await mountApp('/campus?school=east', () => undefined)
  await vi.waitFor(() =>
    expect(
      [...host.querySelectorAll<HTMLAnchorElement>('.shortcuts a')].some(
        (link) => link.getAttribute('href')?.startsWith('/groups') && link.textContent?.includes(zh['groups.title']),
      ),
    ).toBe(true),
  )
})

it('U1-07 preserves Course compare tray when selecting course tab after adding a teacher', () => {
  const scope = effectScope()
  const user = ref<string | undefined>('alice')
  const epoch = ref(1)
  const store = scope.run(() => createCompareStore(() => user.value, () => epoch.value))!
  store.toggle({ kind: 'course', school: 'east', short_code: '1001', id: 'c1', name: 'Calculus' })
  store.toggle({ kind: 'course', school: 'east', short_code: '1002', id: 'c2', name: 'Linear Algebra' })
  store.toggle({ kind: 'teacher', school: 'east', short_code: '2001', id: 't1', name: 'Prof. Li' })
  expect(store.entries.value.map((e) => e.id)).toEqual(['t1'])
  store.selectKind('course')
  expect(store.entries.value.map((e) => e.id)).toEqual(['c1', 'c2'])
  scope.stop()
})

it('U1-09 does not fire leave-page warning on read-only pending-review resource screen', async () => {
  const { host } = await mountApp('/resources/1234567890/edit?school=east', (p) => {
    if (p === 'me/resources') {
      return Response.json({
        items: [
          {
            short_code: '1234567890',
            state: 'published',
            school: 'east',
            version: { state: 'pending' },
          },
        ],
      })
    }
    if (p.endsWith('/resources/meta')) {
      return Response.json({ upload_enabled: true, categories: [{ id: 'cat', names: { 'zh-CN': 'Notes' } }] })
    }
  })
  await vi.waitFor(() => expect(host.textContent).toContain(zh['resources.pendingEditHint']))
  expect(hasLeaveWarning()).toBe(false)
})

it('previews only the public signature supplied to the official reply editor', async () => {
  const { host } = await mountApp('/courses/' + sampleCourse.short_code + '?school=east', (p, _, url) => {
    if (p === 'schools/east/reviews') return Response.json({ items: [{ ...sampleReview, can_teacher_reply: true }] })
    if (p.endsWith('/reviews/composer') && url.searchParams.get('teacher_reply') === 'true')
      return Response.json({ terms: [], teachers: [], teacher_reply_signature: 'Faculty A · Mathematics' })
  })
  await vi.waitFor(() => expect(host.querySelector('.reply-action')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('.reply-action')!.click()
  await vi.waitFor(() =>
    expect(host.querySelector('.thread-composer .form-actions')?.textContent).toContain('Faculty A · Mathematics'),
  )
  expect(document.querySelector('.confirm-sheet')).toBeNull()
})

it('resumes the course draft from the composer without replacing it with a new review', async () => {
  const { host } = await mountApp('/courses/' + sampleCourse.short_code + '?school=east', (p) => {
    if (p.endsWith('/reviews/composer'))
      return Response.json({ terms: [], teachers: [], draft_ids: ['d1'], term_teacher_ids: {} })
    if (p === 'me/review-drafts/d1')
      return Response.json({ id: 'd1', school: 'east', target_id: sampleCourse.id, revision: 4,
        kind: 'course', payload: { title: 'My saved draft', body: 'Continue here' } })
  })
  await vi.waitFor(() => expect(host.querySelector('.resume-draft')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('.resume-draft')!.click()
  await vi.waitFor(() =>
    expect(host.querySelector<HTMLTextAreaElement>('form.editor textarea')?.value).toBe('Continue here'),
  )
})
