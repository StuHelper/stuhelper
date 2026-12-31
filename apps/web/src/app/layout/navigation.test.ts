// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { Blocks } from 'lucide-vue-next'
import { deferred } from '../../../../../packages/test-utils/deferred'
import { createWebApp } from '../../index'
import { pendingTitle } from '../../shared/ui/pendingTitle'

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  Reflect.deleteProperty(document, 'startViewTransition')
  Reflect.deleteProperty(navigator, 'maxTouchPoints')
  vi.unstubAllGlobals()
  localStorage.clear()
  history.replaceState({}, '', '/')
})

async function mountWeb(path: string, respond?: (url: URL) => Response | Promise<Response> | undefined) {
  history.replaceState({}, '', path)
  vi.stubGlobal('scrollTo', vi.fn())
  const scrollBy = HTMLElement.prototype.scrollBy
  HTMLElement.prototype.scrollBy = vi.fn()
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    const custom = respond?.(url)
    if (custom) return custom
    const endpoint = url.pathname.replace('/api/v1/', '')
    if (endpoint === 'auth/session')
      return Response.json({ id: 'member', display_name: 'Student', permissions: [], grants: [] })
    if (endpoint === 'system/capabilities')
      return Response.json({
        enabled: ['catalog', 'search', 'reviews', 'resources', 'wiki', 'community', 'favorites', 'legal'],
      })
    if (endpoint === 'profile/me')
      return Response.json({ display_name: 'Student', username: 'member', preferred_school: 'east' })
    if (endpoint === 'schools') return Response.json([{ slug: 'east', name: 'East', campuses: [] }])
    if (endpoint === 'schools/east') return Response.json({ departments: [] })
    if (endpoint === 'schools/east/resources/meta') return Response.json({ categories: [] })
    if (endpoint === 'me/recent-courses') return Response.json([])
    if (endpoint === 'schools/east/search/popular') return Response.json({ items: [] })
    if (endpoint === 'me/next-class-day') return Response.json({ state: 'empty' })
    return Response.json({ items: [] })
  })
  const host = document.createElement('div')
  document.body.append(host)
  const component = defineComponent(() => () => h('section', 'Extension'))
  const app = createWebApp({
    extensions: [{
      id: 'sample',
      routes: [
        {
          path: '/me/example',
          component,
          meta: {
            title: 'me.title', section: 'me', layout: 'me', product: 'home', menu: true,
            member: true, tab: 'me.title', shortcut: 'me.title', icon: Blocks,
          },
        },
        {
          path: '/elsewhere',
          component,
          meta: { title: 'nav.products', section: 'other', menu: true, tab: 'nav.products', icon: Blocks },
        },
      ],
      meNavItems: [{ to: '/me/example', label: 'me.title' }, { to: '/me/campus', label: 'nav.campus' }],
      meOverviewSections: [{ id: 'sample', component }],
    }],
  })
  stop = () => {
    app.unmount()
    host.remove()
    HTMLElement.prototype.scrollBy = scrollBy
  }
  app.mount(host)
  const router = app.config.globalProperties.$router
  await router.isReady()
  const links = (selector: string) =>
    [...host.querySelectorAll<HTMLAnchorElement>(selector)].map((link) => link.pathname)
  return { host, router, links }
}

it('keeps personal extensions out of campus navigation and wraps their content once', async () => {
  const { host, router, links } = await mountWeb('/me/example')
  await vi.waitFor(() => expect(host.querySelector('.me-content')?.textContent).toContain('Extension'))
  expect(host.querySelectorAll('main')).toHaveLength(1)
  expect(host.querySelector('.subnav')).toBeNull()
  expect(links('.me-nav [aria-current="page"]')).toEqual(['/me/example'])
  expect(links('.me-content .page-back')).toEqual(['/me'])
  expect(links('.tabbar [aria-current="page"]')).toEqual(['/me'])
  expect(links('.tabbar a')).toEqual(['/campus', '/courses', '/teachers', '/resources', '/me'])
  expect(links('.footer-links a')).toEqual(expect.arrayContaining(['/legal/terms', '/legal/privacy']))
  for (const section of ['courses', 'teachers', 'reviews', 'resources']) {
    expect(router.resolve('/' + section + '/1234567890').meta.protectedContent).toBe(true)
  }
  expect(router.resolve('/resources/new').meta.protectedContent).toBeUndefined()
  await router.push('/campus')
  await vi.waitFor(() => expect(links('.shortcuts a')).toEqual(['/wiki', '/community', '/search', '/me/favorites']))
  expect(links('.subnav-row a')).toEqual(['/campus', '/courses', '/teachers', '/resources', '/wiki', '/community'])
  expect(links('.shortcuts a.phone-only')).toEqual(['/wiki', '/community'])
})

it('counts every page of the personal lists and renders contributed summary cards', async () => {
  const { host } = await mountWeb('/me', (url) => {
    if (url.pathname.endsWith('/me/reviews'))
      return Response.json({ items: [{ kind: 'course' }, { kind: 'reply' }, { kind: 'mentor' }] })
    if (url.pathname.endsWith('/me/resources')) return Response.json({ items: [{}] })
    if (url.pathname.endsWith('/favorites/items'))
      return Response.json(url.searchParams.has('cursor')
        ? { items: [{}] } : { items: [{}, {}], next_cursor: 'next' })
  })
  await vi.waitFor(() =>
    expect([...host.querySelectorAll('.overview-stat strong')].map((el) => el.textContent))
      .toEqual(['2', '1', '3']),
  )
  expect(host.querySelector('.overview-stats section')?.textContent).toBe('Extension')
  expect(host.querySelector('.phone-menu a[href="/me/example"]')).not.toBeNull()
})

it('keeps a denied list mounted and only retries it on request', async () => {
  let reads = 0
  let sessions = 0
  const { host } = await mountWeb('/resources', (url) => {
    if (url.pathname.endsWith('/auth/session')) sessions++
    if (url.pathname.endsWith('/east/resources')) {
      reads++
      if (reads === 1) return Response.json({ code: 'eligibility_required' }, { status: 403 })
      return Response.json({ items: [{
        id: 'r', short_code: '1234567890', version: {
          title: 'Notes', files: [{ id: 'f', display_name: 'Notes.pdf', size_bytes: 1024 }],
        },
      }] })
    }
  })
  await vi.waitFor(() =>
    expect(host.querySelector('.columns section [role="alert"] a.btn-primary')?.getAttribute('href')).toBe('/me/campus?school=east'),
  )
  expect(reads).toBe(1)
  expect(sessions).toBe(2)
  expect(host.querySelectorAll('.columns [role="alert"]')).toHaveLength(1)
  host.querySelector<HTMLButtonElement>('.columns section [role="alert"] button')!.click()
  await vi.waitFor(() => expect(host.querySelector('article')?.textContent).toContain('Notes.pdf'))
  expect(reads).toBe(2)
  expect(host.querySelector('article input[type="checkbox"]')).toBeNull()
  const batch = host.querySelector<HTMLButtonElement>('.browse-toolbar button[aria-pressed]')!
  batch.click()
  await nextTick()
  const file = host.querySelector<HTMLInputElement>('article input[type="checkbox"]')!
  file.click()
  await nextTick()
  expect(host.querySelector('.columns .btn-primary')?.textContent).toContain('1/50')
  batch.click()
  await nextTick()
  expect(host.querySelector('.columns .btn-primary')).toBeNull()
})

it('shows an empty state when the school list is empty', async () => {
  const { host } = await mountWeb('/resources', (url) =>
    url.pathname.endsWith('/schools') ? Response.json([]) : undefined,
  )
  await vi.waitFor(() => expect(host.querySelector('.columns section .empty-state')).not.toBeNull())
  expect(host.querySelector('.columns [aria-busy="true"]')).toBeNull()
})

it('gives the search filter a keyboard-operable toggle and synchronizes its panel', async () => {
  const { host } = await mountWeb('/search?school=east')
  const selector = '.search-filters button[aria-controls="search-options"]'
  await vi.waitFor(() => expect(host.querySelector(selector)).not.toBeNull())
  const button = host.querySelector<HTMLButtonElement>(selector)!
  expect(button.getAttribute('aria-expanded')).toBe('true')
  button.click()
  await nextTick()
  expect(button.getAttribute('aria-expanded')).toBe('false')
  expect(host.querySelector<HTMLElement>('#search-options')!.style.display).toBe('none')
  expect(host.querySelectorAll('.search-filters [role="tab"]')).toHaveLength(8)
})

it('adds both kinds independently and renders the selected term from the summary', async () => {
  const { host, router } = await mountWeb('/compare', (url) => {
    if (url.pathname.endsWith('/courses') || url.pathname.endsWith('/teachers')) {
      const name = url.pathname.endsWith('/courses') ? 'Calculus' : 'Taylor'
      return Response.json({ items: [{ id: name, short_code: '1234567890', name }] })
    }
    if (url.pathname.endsWith('/reviews/summary'))
      return Response.json({
        review_count: 23, rated_count: 19, recommendation: 'recommended', averages: { quality: 3.5 },
        terms: [{ term_id: 'a', term_name: 'Spring', review_count: 7, averages: { quality: 4 } }],
      })
  })
  await vi.waitFor(() => expect(host.querySelector('.empty-state a[href^="/courses"]')).not.toBeNull())
  async function add(query: string) {
    await vi.waitFor(() => expect(host.querySelector('.picker input:enabled')).not.toBeNull())
    const input = host.querySelector<HTMLInputElement>('.picker input[type="search"]')!
    input.value = query
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await vi.waitFor(() => expect(host.querySelector('.picker')?.textContent).toContain(query))
    host.querySelector<HTMLButtonElement>('.picker li button')!.click()
    await vi.waitFor(() => expect(host.querySelector('tbody td')?.textContent).toBe('19'))
  }
  await add('Calculus')
  await router.replace('/compare?term=a')
  await vi.waitFor(() => expect(host.querySelector('tbody td')?.textContent).toBe('7'))
  expect(host.querySelector('tbody')?.textContent).toContain('4.00')
  host.querySelector<HTMLButtonElement>('#compare-kind-tab-teacher')!.click()
  await vi.waitFor(() => expect(host.querySelector('.empty-state a[href^="/teachers"]')).not.toBeNull())
  await add('Taylor')
  host.querySelector<HTMLButtonElement>('#compare-kind-tab-course')!.click()
  await vi.waitFor(() => expect(host.querySelector('thead a')?.textContent).toBe('Calculus'))
})

function mockTransitions(desktop: boolean, touchPoints = 0) {
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: desktop && query.includes('(pointer: fine)') }))
  Object.defineProperty(navigator, 'maxTouchPoints', { configurable: true, value: touchPoints })
  const done = deferred<void>()
  const skip = vi.fn(() => done.resolve())
  const start = vi.fn((update: () => Promise<void>) => ({
    ready: Promise.resolve().then(update),
    finished: done.promise,
    skipTransition: skip,
  }))
  Object.defineProperty(document, 'startViewTransition', { configurable: true, value: start })
  return { start, skip, done }
}

it.each(['.tabbar', '.subnav-row'])('navigates immediately on rapid %s clicks without snapshots', async (bar) => {
  const { host, router } = await mountWeb('/campus')
  const { start } = mockTransitions(bar === '.subnav-row')
  const link = (path: string) => host.querySelector<HTMLAnchorElement>(bar + ' a[href="' + path + '"]')
  await vi.waitFor(() => expect(link('/teachers')).toBeTruthy())
  link('/teachers')!.click()
  link('/resources')!.click()
  await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/resources'))
  await router.push('/search')
  expect(start).not.toHaveBeenCalled()
})

it.each([
  { desktop: true, touchPoints: 0, morph: true },
  { desktop: false, touchPoints: 0, morph: false },
  { desktop: true, touchPoints: 5, morph: false },
])('morphs a clicked course title only on non-touch desktop (desktop=$desktop, touch=$touchPoints)', async ({ desktop, touchPoints, morph }) => {
  const detail = deferred<Response>()
  const { host, router } = await mountWeb('/courses', (url) => {
    if (url.pathname.endsWith('/catalog/courses/1234567890')) return detail.promise
    if (url.pathname.endsWith('/schools/east'))
      return Response.json({ slug: 'east', departments: [], categories: [], campuses: [], natures: [] })
    if (url.pathname.endsWith('/east/courses'))
      return Response.json({ total: 1, facets: {}, items: [
        { id: 'c', short_code: '1234567890', name: 'Calculus', course_code: 'M101', credits: 3 },
      ] })
  })
  const { start, skip } = mockTransitions(desktop, touchPoints)
  await vi.waitFor(() => expect(host.querySelector('main a.name')).toBeTruthy())
  const title = host.querySelector<HTMLAnchorElement>('main a.name')!
  title.click()
  await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/courses/1234567890'))
  expect(start).toHaveBeenCalledTimes(morph ? 1 : 0)
  expect(host.querySelector('.skeleton-title')?.textContent).toBe(morph ? 'Calculus' : undefined)
  expect(title.style.viewTransitionName).toBe('')
  await router.replace('/courses/1234567890?tab=reviews')
  expect(skip).toHaveBeenCalledTimes(morph ? 1 : 0)
  expect(pendingTitle.value).toBe('')
  await router.push('/search')
  expect(skip).toHaveBeenCalledTimes(morph ? 1 : 0)
  expect(pendingTitle.value).toBe('')
  detail.resolve(Response.json({ code: 'not_found' }, { status: 404 }))
})

it('keeps the circular theme reveal on phones', async () => {
  const { host } = await mountWeb('/campus')
  const { start, done } = mockTransitions(false)
  const button = host.querySelector<HTMLButtonElement>('.footer-settings button.theme')!
  button.getBoundingClientRect = () => new DOMRect(10, 20, 30, 40)
  button.click()
  const root = document.documentElement
  expect(start).toHaveBeenCalledOnce()
  expect(root.classList.contains('theme-switching')).toBe(true)
  expect(root.style.getPropertyValue('--theme-x')).toBe('25px')
  expect(root.style.getPropertyValue('--theme-y')).toBe('40px')
  await start.mock.results[0]!.value.ready
  expect(root.dataset.theme).toBe('dark')
  done.resolve()
  await vi.waitFor(() => expect(root.classList.contains('theme-switching')).toBe(false))
})

it('waits for async content before restoring scroll and cancels an obsolete restoration', async () => {
  const { router } = await mountWeb('/me')
  const scroll = router.options.scrollBehavior!
  const route = router.currentRoute.value
  const saved = { left: 0, top: 1250 }
  let changed!: () => void
  const disconnect = vi.fn()
  vi.stubGlobal('ResizeObserver', class {
    constructor(onChange: () => void) { changed = onChange }
    observe() {}
    disconnect = disconnect
  })
  const height = vi.spyOn(document.documentElement, 'scrollHeight', 'get').mockReturnValue(600)
  try {
    const pending = scroll(route, route, saved)
    expect(pending).toBeInstanceOf(Promise)
    height.mockReturnValue(3400)
    changed()
    expect(await pending).toEqual(saved)
    height.mockReturnValue(600)
    const obsolete = scroll(route, route, saved)
    scroll(route, route, null)
    expect(await obsolete).toBe(false)
    expect(disconnect).toHaveBeenCalledTimes(2)
  } finally {
    height.mockRestore()
  }
})

it('puts the preferred school first while verification keeps the restricted school', async () => {
  const { host, router } = await mountWeb('/campus?school=east', (url) => {
    if (url.pathname.endsWith('/schools')) return Response.json([
      { slug: 'east', name: 'East', campuses: [] }, { slug: 'west', name: 'West', campuses: [] },
    ])
    if (url.pathname.endsWith('/west/courses'))
      return Response.json({ code: 'eligibility_required' }, { status: 403 })
    if (url.pathname.endsWith('/schools/west')) return Response.json({ departments: [] })
  })
  await vi.waitFor(() => expect(host.querySelector('.school-picker')?.textContent).toContain('East'))
  await router.replace('/campus?school=west')
  await vi.waitFor(() => expect(host.querySelector('.access-notice .btn-primary')?.getAttribute('href')).toBe('/campus?school=east'))
  expect(host.querySelector('.access-notice a:not(.btn-primary)')?.getAttribute('href')).toBe('/me/campus?school=west')
})

it('keeps the guest search text in the sign-in return route', async () => {
  const { host, router } = await mountWeb('/campus', (url) => {
    if (url.pathname.endsWith('/auth/session')) return Response.json({ code: 'unauthorized' }, { status: 401 })
  })
  await vi.waitFor(() => expect(host.querySelector('[data-testid=search-trigger]')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('[data-testid=search-trigger]')!.click()
  await vi.waitFor(() => expect(document.querySelector('.palette input')).toBeTruthy())
  const field = document.querySelector<HTMLInputElement>('.palette input')!
  field.value = 'A & B'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await vi.waitFor(() => expect(document.querySelector('.palette .hint button')).toBeTruthy())
  document.querySelector<HTMLButtonElement>('.palette .hint button')!.click()
  await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/search'))
  expect(router.currentRoute.value.query.q).toBe('A & B')
  expect(host.querySelector('.sign-in')).toBeTruthy()
})
