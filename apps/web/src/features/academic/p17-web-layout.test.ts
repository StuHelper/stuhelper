// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { deferred } from '../../../../../packages/test-utils/deferred'
import { createWebApp } from '../../index'
import { meLinks } from '../account/links'
import nextClassSource from './NextClassDay.vue?raw'

const schools = [{ slug: 'east', name: 'East Campus', my_schedule_enabled: true }, { slug: 'west', name: 'West Campus', my_schedule_enabled: true }]
const user = { id: 'member', username: 'member', display_name: 'Student', permissions: [], grants: [] }
const capabilities = ['catalog', 'reviews', 'resources']
const extra = Array.from({ length: 10 }, (_, i) => ({
  to: '/me/item-' + i, label: 'me.title',
}))
const page = defineComponent(() => () => h('section', 'Test page'))
const denied = () => Response.json({ code: 'eligibility_required' }, { status: 403 })
let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  localStorage.clear()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  history.replaceState({}, '', '/')
})

async function mountWeb(path: string, respond?: (endpoint: string, url: URL, request: Request) => Response | Promise<Response> | undefined) {
  history.replaceState({}, '', path)
  document.cookie = 'stuhelper_csrf=test; Path=/'
  vi.stubGlobal('scrollTo', vi.fn())
  const scrollBy = HTMLElement.prototype.scrollBy
  HTMLElement.prototype.scrollBy = vi.fn()
  const requests: URL[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    requests.push(url)
    const endpoint = url.pathname.slice('/api/v1/'.length)
    const response = respond?.(endpoint, url, request)
    if (response) return response
    if (endpoint === 'auth/session') return Response.json(user)
    if (endpoint === 'system/capabilities') return Response.json({ enabled: capabilities })
    if (endpoint === 'profile/me') return Response.json({ ...user, preferred_school: 'east' })
    if (endpoint === 'schools') return Response.json(schools)
    if (/^schools\/\w+$/.test(endpoint)) return Response.json({ departments: [] })
    if (endpoint === 'me/next-class-day') return Response.json({ state: 'empty', date: null })
    if (endpoint === 'me/enrollments') return Response.json([])
    if (endpoint.endsWith('/reviews/summary'))
      return Response.json({ review_count: 0, recommendation: 'unrated', averages: {}, terms: [] })
    if (endpoint.endsWith('/reviews/composer'))
      return Response.json({ eligible: true, terms: [], teachers: [], term_teacher_ids: {} })
    return Response.json({ items: [] })
  })
  const host = document.createElement('div')
  document.body.append(host)
  const app = createWebApp({
    extensions: [{
      id: 'sample',
      i18nBundles: { 'zh-CN': {
        'home.schoolDirectoryUnavailable': 'Directory unavailable',
        'academic.draft.context': 'Source {school} / {target}',
        'academic.draft.targetUnavailable': 'Target unavailable',
      } },
      'me.shortcuts': ['/me/blocked', extra[1].to, extra[2].to],
      meNavItems: [...extra, { to: '/me/blocked', label: 'me.title' }],
      routes: [
        ...extra.map(({ to }) => ({
          path: to, component: page, meta: { title: 'me.title', layout: 'me' as const, member: true },
        })),
        { path: '/me/blocked', component: page, meta: { title: 'me.title', permission: 'sample.read' } },
        { path: '/sample/:code', component: page, meta: { title: 'nav.courses', product: 'home', section: 'courses' } },
      ],
    }],
  })
  stop = () => {
    app.unmount()
    host.remove()
    HTMLElement.prototype.scrollBy = scrollBy
  }
  app.mount(host)
  const runtime = app.runWithContext(useRuntime)
  await runtime.router.isReady()
  return { host, runtime, requests }
}

it('keeps the same loaded directory when only the school changes', async () => {
  const { host, runtime, requests } = await mountWeb('/campus?school=east')
  const selected = () => host.querySelector('.school-picker button')?.textContent
  await vi.waitFor(() => expect(selected()).toContain('East Campus'))
  const reads = () => requests.filter((url) => url.pathname === '/api/v1/schools').length
  const initial = reads()
  await runtime.router.replace('/campus?school=west')
  await vi.waitFor(() => expect(selected()).toContain('West Campus'))
  await vi.waitFor(() => expect(runtime.client.isFetching()).toBe(0))
  expect(reads()).toBe(initial)
})

it('recovers one public directory after a sibling 403 and lets the user switch back', async () => {
  const interrupted = deferred<Response>()
  const check = deferred<Response>()
  let checking = false
  let sessions = 0
  let reads = 0
  let rejected = 0
  const { host, runtime } = await mountWeb('/campus?school=east', (endpoint, url) => {
    if (endpoint === 'auth/session' && ++sessions > 1) return check.promise
    if (endpoint === 'schools' && checking && ++reads === 1) return interrupted.promise
    if (endpoint === 'me/next-class-day' && url.searchParams.get('school') === 'west') {
      rejected++
      return denied()
    }
  })
  const selected = () => host.querySelector('.school-picker button')?.textContent
  await vi.waitFor(() => expect(selected()).toContain('East Campus'))
  checking = true
  const pending = runtime.client.refetchQueries({ queryKey: ['schools'] })
  await vi.waitFor(() => expect(reads).toBe(1))
  await runtime.router.replace('/campus?school=west')
  await vi.waitFor(() => expect(sessions).toBe(2))
  expect(reads).toBe(1)
  check.resolve(Response.json(user))
  await vi.waitFor(() => expect(selected()).toContain('West Campus'))
  interrupted.resolve(Response.json([]))
  await pending
  const directory = runtime.client.getQueryCache().findAll({ queryKey: ['schools'] })
  expect(directory).toHaveLength(1)
  expect(directory[0].queryKey[2]).toEqual({ principal: user.id, locale: 'zh-CN' })
  expect(directory[0].state.data).toEqual(schools)
  await runtime.router.replace('/campus?school=east')
  await vi.waitFor(() => expect(selected()).toContain('East Campus'))
  expect({ reads, sessions, rejected }).toEqual({ reads: 2, sessions: 2, rejected: 1 })
})

it.each(['403', 'offline'])('offers a local directory retry after %s without inventing options', async (failure) => {
  let reads = 0
  const { host, runtime } = await mountWeb('/campus?school=west', (endpoint) => {
    if (endpoint === 'schools' && ++reads === 1) {
      if (failure === 'offline') throw new TypeError('offline')
      return denied()
    }
  })
  if (failure === '403') await vi.waitFor(() => expect(runtime.authSeq.value).toBeGreaterThan(1))
  const alert = () => host.querySelector('main header [role="alert"]')
  await vi.waitFor(() => expect(alert()?.textContent).toContain('Directory unavailable'))
  expect(host.querySelector('.school-picker [role="combobox"]')).toBeNull()
  expect(reads).toBe(1)
  const retry = alert()!.querySelector('button')!
  expect(retry.textContent).toBe(messages.initial['zh-CN']['common.retry'])
  retry.click()
  await vi.waitFor(() => expect(host.querySelector('.school-picker button')?.textContent).toContain('West Campus'))
  expect(alert()).toBeNull()
  expect(reads).toBe(2)
})

it.each(['course', 'teacher'])('keeps only the targeted mobile action on %s detail', async (kind) => {
  vi.stubGlobal('innerWidth', 375)
  vi.stubGlobal('innerHeight', 812)
  const code = '1234567890'
  const subject = { id: kind + '-id', name: 'Subject '.repeat(14), short_code: code, aliases: [] }
  const { host, runtime, requests } = await mountWeb('/' + kind + 's/' + code, (endpoint) => {
    if (endpoint === 'catalog/' + kind + 's/' + code)
      return Response.json({ [kind]: subject, school: schools[1], courses: [], teachers: [] })
  })
  await vi.waitFor(() => expect(host.querySelector('.page-actions .write')).not.toBeNull())
  expect(runtime.router.currentRoute.value.meta.hasLocalComposeAction).toBe(true)
  expect(host.querySelector('.launcher-fab, .has-review-launcher')).toBeNull()
  expect(host.querySelector('.launcher-bar.launcher-secondary')).not.toBeNull()
  const resources = host.querySelectorAll<HTMLAnchorElement>('main a[href^="/resources"]')
  expect(resources).toHaveLength(kind === 'course' ? 1 : 0)
  if (kind === 'course') {
    expect(resources[0].closest('.page-header .page-actions')).not.toBeNull()
    expect(Object.fromEntries(new URL(resources[0].href).searchParams))
      .toEqual({ course_id: subject.id, school: 'west' })
  }
  host.querySelector<HTMLButtonElement>('.page-actions .write')!.click()
  await vi.waitFor(() => expect(host.querySelector('form.editor')).not.toBeNull())
  const heading = kind === 'course' ? 'academic.editor.heading.course' : 'academic.editor.heading.mentor'
  expect(host.querySelector('form.editor h2')?.textContent).toBe(messages.initial['zh-CN'][heading])
  const composers = requests.filter((url) => url.pathname.endsWith('/reviews/composer'))
  expect(composers.length).toBeGreaterThan(0)
  for (const url of composers) {
    expect(url.pathname).toBe('/api/v1/schools/west/reviews/composer')
    expect(url.searchParams.get('target_id')).toBe(subject.id)
    expect(url.searchParams.get('target_kind')).toBe(kind)
  }
})

it('retains the mobile launcher even on other routes with a code', async () => {
  const { host, runtime } = await mountWeb('/campus')
  await vi.waitFor(() => expect(host.querySelector('.launcher-fab')).not.toBeNull())
  await runtime.router.push('/sample/1234567890')
  await vi.waitFor(() => expect(host.querySelector('main')?.textContent).toContain('Test page'))
  expect(host.querySelector('.has-review-launcher .launcher-fab')).not.toBeNull()
  expect(host.querySelector('.launcher-secondary')).toBeNull()
  expect(runtime.router.getRoutes().filter(({ meta }) => meta.hasLocalComposeAction)
    .map(({ meta }) => meta.kind ?? meta.section).sort()).toEqual(['community', 'course', 'teacher'])
})

it.each([[320, 'en-US'], [375, 'ar-EG']] as const)('separates lesson fields at %ipx and formats the school date in %s', async (width, locale) => {
  vi.stubGlobal('innerWidth', width)
  localStorage.setItem('locale', locale)
  const lesson = {
    course_id: 'c', course_name: 'Course'.repeat(19), location: 'Building'.repeat(18),
    starts_at: '2026-12-28T01:30:00Z', ends_at: '2026-12-28T03:00:00Z',
  }
  const timeZone = 'America/Los_Angeles'
  const { host, runtime } = await mountWeb('/campus', (endpoint) => {
    if (endpoint === 'me/next-class-day')
      return Response.json({ state: 'available', date: '2026-12-27', time_zone: timeZone, items: [lesson] })
  })
  await vi.waitFor(() => expect(runtime.loadedLocale.value).toBe(locale))
  await vi.waitFor(() => expect(host.textContent).toContain(lesson.course_name))
  const date = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' })
  expect(host.querySelector('h2 time')?.textContent).toBe(date.format(Date.UTC(2026, 11, 27)))
  const time = new Intl.DateTimeFormat(locale, { timeStyle: 'short', timeZone })
  const row = host.querySelector('.lesson')!
  expect([...row.children].map((el) => el.textContent?.trim())).toEqual([
    time.format(new Date(lesson.starts_at)) + ' – ' + time.format(new Date(lesson.ends_at)),
    lesson.course_name, lesson.location,
  ])
  // jsdom has no layout engine. Check the phone grid constraints alongside the rendered fields.
  expect(nextClassSource).toMatch(/\.lesson\s*\{[^}]*grid-template-columns:\s*minmax\(0,\s*1fr\);/)
  expect(nextClassSource).toMatch(/\.lesson\s*\{[^}]*overflow-wrap:\s*anywhere/)
})

it('shows draft origins, preserves unavailable text and opens only the original school and target', async () => {
  const draft = {
    kind: 'mentor', target_kind: 'teacher', target_id: 'teacher-1', school: 'west',
    payload: { title: 'Notes', body: 'Saved text' },
  }
  const { host, requests } = await mountWeb('/me/reviews?school=east&tab=drafts', (endpoint) => {
    if (endpoint === 'me/review-drafts') return Response.json({ items: [
      { ...draft, id: '1', target_name: 'Teacher One' },
      { ...draft, id: '2', school: 'retired', target_name: '' },
    ] })
  })
  await vi.waitFor(() => expect(host.textContent).toContain('Source West Campus / Teacher One'))
  const rows = host.querySelectorAll('.own-rows > li')
  expect(rows[1].textContent).toContain('Source retired / Target unavailable')
  expect(rows[1].textContent).toContain('Saved text')
  expect(rows[1].querySelector('button.btn-primary:enabled')).toBeNull()
  rows[0].querySelector<HTMLButtonElement>('button.btn-primary')!.click()
  await vi.waitFor(() => expect(requests.filter((url) => url.pathname.endsWith('/reviews/composer'))
    .map((url) => [url.pathname, url.searchParams.get('target_kind'), url.searchParams.get('target_id')]))
    .toEqual([['/api/v1/schools/west/reviews/composer', 'teacher', 'teacher-1']]))
})

it.each(['/me/posts', '/me/favorites', '/me/resources', '/me/apps', '/developers'])(
  'renders a single personal frame and selected destination at %s',
  async (path) => {
    const { host } = await mountWeb(path, (endpoint) => {
      if (endpoint === 'system/capabilities')
        return Response.json({ enabled: [...capabilities, 'community', 'favorites', 'open_platform'] })
      if (endpoint.includes('open-platform')) return Response.json([])
    })
    await vi.waitFor(() => {
      expect(host.querySelectorAll('nav.me-nav')).toHaveLength(1)
      expect(host.querySelectorAll('main h1')).toHaveLength(1)
      expect(host.querySelector('.me-nav [aria-current="page"]')?.getAttribute('href')).toBe(path)
    })
    if (path === '/me/favorites') expect(host.querySelector('.page-actions [data-testid="favorites-export-btn"]')).toBeTruthy()
  },
)

it('keeps every allowed phone and sidebar link, scrolls focused and active links and signals overflow', async () => {
  const { host, runtime } = await mountWeb('/me')
  const allowed = [...meLinks.filter((link) => !link.capability || capabilities.includes(link.capability)), ...extra]
  const paths = (selector: string) => [...host.querySelectorAll<HTMLAnchorElement>(selector)].map((a) => a.pathname).sort()
  await vi.waitFor(() => expect(paths('.phone-menu a')).toEqual(allowed.slice(1).map((link) => link.to).sort()))
  expect(paths('.me-shortcuts a')).toEqual(['/me/schedule', extra[1].to, extra[2].to].sort())
  expect(paths('.me-nav a')).toEqual(allowed.map((link) => link.to).sort())
  await runtime.router.push(extra[0].to)
  await vi.waitFor(() => expect(paths('.me-nav a[aria-current="page"]')).toEqual([extra[0].to]))
  const nav = host.querySelector<HTMLElement>('.me-nav')!
  const links = [...nav.querySelectorAll('a')]
  Object.defineProperties(nav, { clientHeight: { value: 160 }, scrollHeight: { value: links.length * 48 + 16 } })
  links.forEach((link, i) => Object.defineProperties(link, {
    offsetTop: { value: i * 48 }, offsetHeight: { value: 48 },
  }))
  nav.dispatchEvent(new Event('scroll'))
  await nextTick()
  expect(host.querySelector('.me-scroll-down[aria-hidden="true"]')).not.toBeNull()
  const last = links.at(-1)!
  last.focus()
  await nextTick()
  expect(nav.scrollTop + nav.clientHeight).toBeGreaterThan(last.offsetTop + last.offsetHeight)
  expect(host.querySelector('.me-scroll-down')).toBeNull()
  expect(host.querySelector('.me-scroll-up')).not.toBeNull()
  links[0].focus()
  expect(nav.scrollTop).toBe(0)
  await runtime.router.push(extra.at(-1)!.to)
  await nextTick()
  expect(last.getAttribute('aria-current')).toBe('page')
  expect(nav.scrollTop + nav.clientHeight).toBeGreaterThan(last.offsetTop + last.offsetHeight)
})

const zh = messages.initial['zh-CN']
const chooseButton = (root: ParentNode, key: string) =>
  [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === zh[key])!
function typeInto(input: HTMLInputElement | HTMLTextAreaElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
}
const catalogCode = '1234567890'
const courseFixture = {
  course: { id: 'c1', name: 'Systems', short_code: catalogCode, aliases: [] },
  school: schools[1], teachers: [],
}
const coursePath = '/courses/' + catalogCode + '?school=west'

it('never requests teaching classes or enrollments from the course page', async () => {
  const { host, requests } = await mountWeb(coursePath, (endpoint) => {
    if (endpoint === 'catalog/courses/' + catalogCode) return Response.json(courseFixture)
  })
  await vi.waitFor(() => expect(host.textContent).toContain(courseFixture.course.name))
  expect(host.querySelector('.offerings-panel')).toBeNull()
  expect(requests.some((u) => /\/(offerings|enrollments)$/.test(u.pathname))).toBe(false)
})

it.each([['/me/courses', '/me'], ['/classes/x', '/courses'], ['/offerings/x', '/courses'], ['/me/developer', '/developers']])('redirects %s directly and keeps school', async (from, to) => {
  const { runtime } = await mountWeb(from + '?school=west')
  await vi.waitFor(() => expect(runtime.router.currentRoute.value.fullPath).toBe(to + '?school=west'))
  expect(runtime.router.currentRoute.value.redirectedFrom?.path).toBe(from)
})

it('hides disabled schedules and preserves the school on personal links', async () => {
  const { host, requests } = await mountWeb('/me?school=west', (endpoint) =>
    endpoint === 'schools' ? Response.json(schools.map(s => ({ ...s, my_schedule_enabled: s.slug === 'east' }))) : undefined,
  )
  await vi.waitFor(() => expect(host.querySelector('a[href="/me/resources?school=west"]')).toBeTruthy())
  expect(host.querySelector('a[href^="/me/schedule"]')).toBeNull()
  expect(requests.some(r => r.pathname.includes('schedule') || r.pathname.endsWith('next-class-day'))).toBe(false)
})

it('F02-003 E01-031 retries the failed term request, not a schedule for an empty term', async () => {
  let terms = 0
  const { host, requests } = await mountWeb('/me/schedule?school=west', (endpoint) => {
    if (endpoint === 'schools/west/terms') return ++terms === 1
      ? Response.json({ code: 'invalid' }, { status: 422 })
      : Response.json([{ id: 'spring', name: 'Spring' }])
    if (endpoint === 'me/schedule') return Response.json({ items: [] })
  })
  await vi.waitFor(() => expect(host.querySelector('main [role=alert] button')).toBeTruthy())
  expect(terms).toBe(1)
  host.querySelector<HTMLButtonElement>('main [role=alert] button')!.click()
  await vi.waitFor(() => expect(requests.some((u) => u.pathname.endsWith('/me/schedule') && u.searchParams.get('term_id') === 'spring')).toBe(true))
  expect(terms).toBe(2)
  expect(chooseButton(host, 'schedule.exportIcs').disabled).toBe(true)
})

it('F02-004 E01-032 invalidates both selections while the empty search is pending', async () => {
  const empty = deferred<Response>()
  const { host, requests } = await mountWeb('/me/schedule?school=west', (endpoint, url) => {
    if (endpoint.endsWith('/terms')) return Response.json([{ id: 'spring', name: 'Spring' }])
    if (endpoint === 'me/schedule') return Response.json({ items: [] })
    if (endpoint.endsWith('/courses')) return url.searchParams.get('q') ? empty.promise : Response.json({ items: [courseFixture.course] })
  })
  await vi.waitFor(() => expect(chooseButton(host, 'schedule.addCourse')?.disabled).toBe(false))
  chooseButton(host, 'schedule.addCourse').click()
  await vi.waitFor(() => expect(document.querySelector('.pick-item')).toBeTruthy())
  document.querySelector<HTMLButtonElement>('.pick-item')!.click()
  await vi.waitFor(() => expect(chooseButton(document, 'schedule.enroll').disabled).toBe(false))
  typeInto(document.querySelector('.sheet input[type=search]')!, 'missing')
  await nextTick()
  expect(chooseButton(document, 'schedule.enroll').disabled).toBe(true)
  empty.resolve(Response.json({ items: [] }))
  await vi.waitFor(() => expect(document.querySelector('.sheet')?.textContent).toContain(zh['search.noMatch']))
  expect(chooseButton(document, 'schedule.enroll').disabled).toBe(true)
  expect(requests.some((u) => u.pathname.endsWith('/enrollments'))).toBe(false)
})

it('F02-005 clears stale feedback and ignores an enrollment result after changing school', async () => {
  const result = deferred<Response>()
  let writes = 0
  const { host, runtime } = await mountWeb('/me/schedule?school=west', (endpoint) => {
    if (endpoint.endsWith('/terms')) return Response.json([{ id: 'spring', name: 'Spring' }])
    if (endpoint === 'me/schedule') return Response.json({ items: [] })
    if (endpoint.endsWith('/courses')) return Response.json({ items: [courseFixture.course] })
    if (endpoint === 'me/enrollments') { writes++; return result.promise }
  })
  await vi.waitFor(() => expect(chooseButton(host, 'schedule.addCourse')?.disabled).toBe(false))
  chooseButton(host, 'schedule.addCourse').click()
  await vi.waitFor(() => expect(document.querySelector('.pick-item')).toBeTruthy())
  document.querySelector<HTMLButtonElement>('.pick-item')!.click()
  await vi.waitFor(() => expect(chooseButton(document, 'schedule.enroll').disabled).toBe(false))
  chooseButton(document, 'schedule.enroll').click()
  await vi.waitFor(() => expect(writes).toBe(1))
  await runtime.router.replace('/me/schedule?school=east')
  result.resolve(Response.json({ id: 'new' }))
  await vi.waitFor(() => expect(runtime.client.isMutating()).toBe(0))
  expect(host.textContent).not.toContain(zh['academic.offerings.added'])
  expect(document.querySelector('.pick-list')).toBeNull()
})

it('F03-001 E01-018 F03-002 F03-003 F01-004 scopes the tray and keeps the mobile launcher inside navigation', async () => {
  localStorage.setItem('stuhelper.compare.v1', JSON.stringify([{ ...courseFixture.course, kind: 'course', school: 'west' }]))
  const { host, runtime } = await mountWeb(coursePath, (endpoint) => {
    if (endpoint === 'catalog/courses/' + catalogCode) return Response.json(courseFixture)
  })
  await vi.waitFor(() => expect(chooseButton(host, 'compare.add')).toBeTruthy())
  expect(host.querySelector('.compare-tray')).toBeNull()
  chooseButton(host, 'compare.add').click()
  await nextTick()
  expect(host.querySelector('main > .compare-tray')?.textContent).toContain('Systems')
  await runtime.router.push('/search?school=west')
  await vi.waitFor(() => expect(host.querySelector('.tabbar .launcher-fab')).toBeTruthy())
  expect(host.querySelector('.compare-tray .tray-x')?.getAttribute('aria-label')).toContain('Systems')
  runtime.confirmSession({ ...runtime.principal.value!, id: 'second' }, runtime.csrf())
  await nextTick()
  expect(host.querySelector('.compare-tray')).toBeNull()
  expect(localStorage.getItem('stuhelper.compare.v1')).not.toContain('Systems')
})

it('F01-003 F04-002 passes school to the launcher and consumes a write intent after permissions resolve', async () => {
  const { host, runtime } = await mountWeb('/search?school=west', (endpoint) => {
    if (endpoint === 'catalog/courses/' + catalogCode) return Response.json(courseFixture)
  })
  await vi.waitFor(() => expect(host.querySelector('.launcher-fab')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('.launcher-fab')!.click()
  await vi.waitFor(() => expect(document.querySelector('.launcher a')?.getAttribute('href')).toContain('school=west'))
  await runtime.router.push(coursePath + '&write=1')
  await vi.waitFor(() => expect(host.querySelector('form.editor')).toBeTruthy())
  expect(runtime.router.currentRoute.value.query).toEqual({ school: 'west' })
})

it('E01-039 E01-040 freezes teacher correction inputs until the original receipt arrives', async () => {
  const receipt = deferred<Response>()
  let submissions = 0
  const { host, runtime } = await mountWeb('/me/teacher-homepage/' + catalogCode, (endpoint, _url, request) => {
    if (endpoint.startsWith('catalog/teachers/')) return Response.json({
      teacher: { ...courseFixture.course, short_code: endpoint.split('/').at(-1) }, school: schools[1], courses: [],
    })
    if (endpoint.endsWith('/homepage')) return Response.json({ can_manage: true })
    if (request.method === 'GET' && endpoint.endsWith('/homepage/requests')) return Response.json([])
    if (endpoint.endsWith('/requests')) { submissions++; return receipt.promise }
  })
  await vi.waitFor(() => expect(host.querySelector('.rule-row input.input')).toBeTruthy())
  typeInto(host.querySelector('textarea')!, 'correction')
  host.querySelector('main form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await nextTick()
  expect(submissions).toBe(0)
  typeInto(host.querySelector('.rule-row input.input')!, 'lecturer')
  host.querySelector('main form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await nextTick()
  expect(host.querySelector('main fieldset:disabled')).toBeTruthy()
  await vi.waitFor(() => expect(submissions).toBe(1))
  receipt.resolve(Response.json({ id: 'receipt' }))
  await vi.waitFor(() => expect(runtime.client.isMutating()).toBe(0))
  expect(host.querySelector('main fieldset:disabled')).toBeNull()
  expect(host.textContent).toContain(zh['teacherHomepage.requestSubmitted'])
})

it('keeps a selected term and even week on back, with a term-wide list', async () => {
  const { host, runtime } = await mountWeb('/me/schedule?school=west&term=spring', (endpoint) => {
    if (endpoint === 'schools/west/terms') return Response.json([
      { id: 'fall', name: 'Fall' }, { id: 'spring', name: 'Spring' },
    ])
    if (endpoint === 'me/schedule') return Response.json({ items: [{
      enrollment: { id: 'e', course_id: 'c1', teachers: [], source: 'synced' },
      course_short_code: catalogCode, course_name: 'Systems',
      meetings: [{ id: 'm', weekday: 1, start_period: 1, end_period: 2, weeks: [2] }],
    }] })
    if (endpoint === 'catalog/courses/' + catalogCode) return Response.json(courseFixture)
  })
  const { router } = runtime
  await vi.waitFor(() => expect(router.currentRoute.value.query.week).toBe('1'))
  host.querySelectorAll<HTMLButtonElement>('.week-stepper button')[1].click()
  await vi.waitFor(() => expect(host.querySelector('.week a')).toBeTruthy())
  await router.push(coursePath)
  router.back()
  await vi.waitFor(() => expect(host.querySelector('.week a')?.textContent).toContain('Systems'))
  expect(router.currentRoute.value.query).toMatchObject({ school: 'west', term: 'spring', view: 'grid', week: '2' })
  chooseButton(host, 'schedule.viewList').click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['schedule.allTerm']))
  expect(host.querySelector('.week-stepper')).toBeNull()
  expect(router.currentRoute.value.query).toMatchObject({ view: 'list', week: '2' })
})

it('does not request private history or render the correction form for an unbound teacher', async () => {
  const { host, requests } = await mountWeb('/me/teacher-homepage/' + catalogCode, (endpoint) => {
    if (endpoint.startsWith('catalog/teachers/')) return Response.json({
      teacher: courseFixture.course, school: schools[1], courses: [],
    })
    if (endpoint.endsWith('/homepage')) return Response.json({ can_manage: false })
  })
  await vi.waitFor(() => expect(host.textContent).toContain(zh['teacherHomepage.bindingRequired']))
  expect(host.querySelector('.rule-row, main fieldset')).toBeNull()
  expect(requests.some((url) => url.pathname.endsWith('/homepage/requests'))).toBe(false)
})

it('does not replay a kept-alive restricted search under the next school', async () => {
  const searches: Request[] = []
  const pending = deferred<Response>()
  const { host, runtime } = await mountWeb('/search?school=west&q=old', (endpoint, url, request) => {
    if (endpoint === 'system/capabilities') return Response.json({ enabled: [...capabilities, 'search'] })
    if (endpoint === 'search') {
      searches.push(request)
      return pending.promise
    }
    if (endpoint === 'schools/west/courses') return denied()
    if (endpoint === 'schools/east') return Response.json({ departments: [{ id: 'dept', name: 'Sciences' }] })
    if (endpoint === 'schools/east/courses') return Response.json({ items: [courseFixture.course] })
  })
  await vi.waitFor(() => expect(searches.length).toBe(1))
  await runtime.router.push('/campus?school=west')
  await vi.waitFor(() => expect(host.querySelector('main .access-notice')).toBeTruthy())
  expect(host.textContent).not.toContain(zh['academic.directory.empty'])
  await runtime.router.replace('/campus?school=east')
  pending.resolve(denied())
  await vi.waitFor(() => {
    expect(host.textContent).toContain('Systems')
    expect(host.textContent).toContain('Sciences')
  })
  expect(searches).toHaveLength(1)
  expect(host.querySelector('main [role=alert]')).toBeNull()
})

it('returns keyboard focus to the course that opened the quick view', async () => {
  const { host } = await mountWeb('/courses?school=west', (endpoint) => {
    if (endpoint === 'schools/west') return Response.json({ slug: 'west', departments: [], categories: [], natures: [], campuses: [] })
    if (endpoint === 'schools/west/courses') return Response.json({
      items: [{ ...courseFixture.course, course_code: 'CS101', credits: 2 }], total: 1,
      facets: { departments: [], categories: [] },
    })
    if (endpoint === 'catalog/courses/' + catalogCode) return Response.json(courseFixture)
  })
  await vi.waitFor(() => expect(host.querySelector('.peek')).toBeTruthy())
  const opener = host.querySelector<HTMLButtonElement>('.peek')!
  opener.focus()
  opener.click()
  await vi.waitFor(() => expect(document.querySelector('.d-drawer')).toBeTruthy())
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
  await vi.waitFor(() => expect(document.querySelector('.d-drawer')).toBeNull())
  await vi.waitFor(() => expect(document.activeElement).toBe(opener))
})

it('shows one explanation in place of empty rating bars', async () => {
  const { host } = await mountWeb(coursePath, (endpoint) => {
    if (endpoint === 'catalog/courses/' + catalogCode) return Response.json(courseFixture)
    if (endpoint.endsWith('/reviews/summary')) return Response.json({
      recommendation: 'unrated', review_count: 1, rated_count: 1, averages: {}, terms: [],
    })
  })
  await vi.waitFor(() => expect(host.querySelector('.stats')?.textContent).toContain(zh['academic.stats.fewData']))
  expect(host.querySelectorAll('.band-bar')).toHaveLength(0)
  expect(host.querySelector('.stats')?.textContent).not.toContain(zh['academic.ratings.insufficient'])
})

it('preserves the selected school on the account overview edit profile link', async () => {
  const { host } = await mountWeb('/me?school=west')
  await vi.waitFor(() => expect(host.querySelector('.profile-head a.btn')).toBeTruthy())
  expect(host.querySelector<HTMLAnchorElement>('.profile-head a.btn')?.getAttribute('href')).toBe('/me/profile?school=west')
})
