// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { deferred } from '../../../../../packages/test-utils/deferred'
import { createWebApp } from '../../index'
import { meLinks } from '../account/links'
import nextClassSource from './NextClassDay.vue?raw'

const schools = [{ slug: 'east', name: 'East Campus' }, { slug: 'west', name: 'West Campus' }]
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

async function mountWeb(path: string, respond?: (endpoint: string, url: URL) => Response | Promise<Response> | undefined) {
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
    const response = respond?.(endpoint, url)
    if (response) return response
    if (endpoint === 'auth/session') return Response.json(user)
    if (endpoint === 'system/capabilities') return Response.json({ enabled: capabilities })
    if (endpoint === 'profile/me') return Response.json({ ...user, preferred_school: 'east' })
    if (endpoint === 'schools') return Response.json(schools)
    if (/^schools\/\w+$/.test(endpoint)) return Response.json({ departments: [] })
    if (endpoint === 'me/next-class-day') return Response.json({ state: 'empty', date: null })
    if (endpoint === 'me/enrollments' || endpoint.endsWith('/offerings')) return Response.json([])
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
    .map(({ meta }) => meta.kind).sort()).toEqual(['course', 'teacher'])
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

it('keeps every allowed phone and sidebar link, scrolls focused and active links and signals overflow', async () => {
  const { host, runtime } = await mountWeb('/me')
  const allowed = [...meLinks.filter((link) => !link.capability || capabilities.includes(link.capability)), ...extra]
  const paths = (selector: string) => [...host.querySelectorAll<HTMLAnchorElement>(selector)].map((a) => a.pathname).sort()
  await vi.waitFor(() => expect(paths('.phone-menu a')).toEqual(allowed.slice(1).map((link) => link.to).sort()))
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
