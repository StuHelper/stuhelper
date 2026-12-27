// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { Blocks } from 'lucide-vue-next'
import { createWebApp } from '../../index'

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  localStorage.clear()
  history.replaceState({}, '', '/')
})

async function mountWeb(path: string, respond?: (url: URL) => Response | undefined) {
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
      meNavItems: [{ to: '/me/example', label: 'me.title' }],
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
  await vi.waitFor(() => expect(host.querySelector('.columns section [role="alert"] a[href="/me"]')).not.toBeNull())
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
        review_count: 19, averages: { quality: 3.5 },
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
