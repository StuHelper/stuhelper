// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { RouterView } from 'vue-router'
import { afterEach, expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { deferred } from '../../../../packages/test-utils/deferred'
import { createWebApp } from '../index'
import PagedState from '../shared/ui/PagedState.vue'
import ReadingGateModal from './legal/ReadingGateModal.vue'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
const componentCSS = readFileSync(join(import.meta.dirname, '../styles/components.css'), 'utf8')
const drawerCSS = readFileSync(join(import.meta.dirname, '../styles/browse.css'), 'utf8')

const zh = messages.initial['zh-CN']
const student = { id: 'alice', username: 'alice', display_name: 'Alice', permissions: [], grants: [] }
const stamp = '2026-12-22T00:00:00Z'
const tickets = ['alpha', 'bravo'].map(id => ({ id, subject: id, ticket_no: id, category: 'general', state: 'new', updated_at: stamp, messages: [] }))
const denied = () => Response.json({ code: 'eligibility_required' }, { status: 403 })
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
const button = (key: string, root: ParentNode = document) =>
  [...root.querySelectorAll<HTMLButtonElement>('button')].find((btn) => btn.textContent?.trim() === zh[key])!
async function mount(path: string, respond: (endpoint: string, req: Request, url: URL) => Response | Promise<Response> | undefined, component?: ReturnType<typeof defineComponent>) {
  vi.stubGlobal('scrollTo', vi.fn())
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
    if (p === 'system/capabilities') return Response.json({ enabled: ['feedback', 'community', 'favorites', 'resources', 'wiki', 'catalog', 'reviews', 'legal', 'open_platform'] })
    if (p === 'profile/me') return Response.json({ ...student, preferred_school: 'east', privacy_settings: {} })
    if (p === 'schools') return Response.json([{ slug: 'east', name: 'East', campuses: [] }])
    if (p.endsWith('/wiki/tree')) return Response.json({ sections: [], pages: [] })
    if (p === 'me/feedback/tickets') return Response.json({ items: tickets })
    if (p.startsWith('me/feedback/tickets/')) return Response.json(tickets.find(t => p.endsWith(t.id)))
    if (p.endsWith('/terms')) return Response.json([])
    if (p.endsWith('/community/meta')) return Response.json({ posts_enabled: true, allow_anonymous: true })
    return Response.json({ items: [] })
  })
  const host = document.createElement('div')
  document.body.append(host)
  const app = component
    ? createShell(defineComponent(() => () => h(RouterView)), [{ path: '/', component, meta: { title: 'common.home' } }], messages, {})
    : createWebApp()
  stop = () => { app.unmount(); host.remove() }
  app.mount(host)
  const runtime = app.runWithContext(useRuntime)
  await runtime.router.isReady()
  return { host, runtime }
}

it.each([true, false])('E01-025 distinguishes a failed page from an auxiliary request with a cursor, append=%s', async (appendError) => {
  const retry = vi.fn(), more = vi.fn()
  const { host } = await mount('/', () => undefined, defineComponent(() => () =>
    h(PagedState, { status: 'error', count: 1, error: 'internal', next: 'cursor', appending: false, appendError, onRetry: retry, onMore: more })))
  host.querySelector<HTMLButtonElement>('[role=alert] button')!.click()
  expect(more).toHaveBeenCalledTimes(appendError ? 1 : 0)
  expect(retry).toHaveBeenCalledTimes(appendError ? 0 : 1)
})

it('E02-020 F07-003 keeps reply drafts with the ticket, including a late send receipt', async () => {
  const response = deferred<Response>()
  let writes = 0
  const { host, runtime } = await mount('/me/feedback?ticket=alpha', (p, req) => {
    if (req.method === 'POST' && p.endsWith('alpha/messages')) { writes++; return response.promise }
  })
  const reply = () => document.querySelector<HTMLTextAreaElement>('.sheet textarea')!
  await vi.waitFor(() => expect(reply()).toBeTruthy())
  input(reply(), 'first reply')
  await runtime.router.replace('/me/feedback?ticket=bravo')
  await vi.waitFor(() => expect(reply()?.value).toBe(''))
  expect(button('feedback.sendReply').disabled).toBe(true)
  input(reply(), 'second reply')
  await runtime.router.replace('/me/feedback?ticket=alpha')
  await vi.waitFor(() => expect(reply()?.value).toBe('first reply'))
  button('feedback.sendReply').click()
  await vi.waitFor(() => expect(writes).toBe(1))
  await runtime.router.replace('/me/feedback?ticket=bravo')
  await vi.waitFor(() => expect(reply()?.value).toBe('second reply'))
  response.resolve(Response.json({ id: 'm' }))
  await vi.waitFor(() => expect(runtime.client.isMutating()).toBe(0))
  expect(reply()?.value).toBe('second reply')
  expect(host.querySelectorAll('.ticket-btn')).toHaveLength(2)
})

it('E02-021 blocks changes to the new ticket and attachment fields until the receipt arrives', async () => {
  const response = deferred<Response>()
  const { host } = await mount('/me/feedback', (p) => p === 'feedback/tickets' ? response.promise : undefined)
  await vi.waitFor(() => expect(button('feedback.newTicket', host)).toBeTruthy())
  button('feedback.newTicket', host).click()
  await vi.waitFor(() => expect(document.querySelector('[name=subject]')).toBeTruthy())
  input(document.querySelector('[name=subject]')!, 'issue')
  input(document.querySelector('textarea[name=body]')!, 'draft')
  await nextTick()
  button('common.submit').click()
  await vi.waitFor(() => expect(document.querySelector('.create-fields:disabled')).toBeTruthy())
  expect(document.querySelector('input[type=file]:disabled')).toBeTruthy()
  expect(document.querySelector('[name=body]:disabled')).toBeTruthy()
  response.resolve(Response.json(tickets[0]))
  await vi.waitFor(() => expect(document.querySelector('.sheet-title')?.textContent).toBe('alpha'))
})

it.each([false, true])('E02-027 exposes the existing closure control and keeps the rest gated, active=%s', async (active) => {
  const { host } = await mount('/me/profile', (p) => {
    if (p === 'auth/session') return Response.json({ ...student, consent_required: true, closure_effective_at: active ? stamp : null })
    if (p === 'auth/consents') return Response.json({ documents: [] })
  })
  await vi.waitFor(() => expect(host.querySelector('.consent-gate #security-closure')).toBeTruthy())
  expect(button(active ? 'security.closure.cancel' : 'security.closure.request', host)).toBeTruthy()
  expect(host.querySelector('.profile-form')).toBeNull()
})

it('E02-028 retries reading start and uses its version before allowing confirmation', async () => {
  let starts = 0
  const docs: string[] = []
  await mount('/', (p) => {
    if (p.endsWith('/start')) return ++starts === 1 ? Response.json({ code: 'internal' }, { status: 500 })
      : Response.json({ version: 'v3', digest: 'abc', available_at: '2020-01-01T00:00:00Z' })
    if (p.startsWith('legal/documents/')) {
      docs.push(p)
      return Response.json({ title: 'Test', html: '<p>Text</p>', version: 'v3', digest: 'abc' })
    }
  }, defineComponent(() => () => h(ReadingGateModal, { open: true, slug: 'review-faq' })))
  await vi.waitFor(() => expect(button('common.retry')).toBeTruthy())
  button('common.retry').click()
  await vi.waitFor(() => expect(document.querySelector('[data-testid=reading-gate-confirm]:enabled')).toBeTruthy())
  expect(starts).toBe(2)
  expect(docs).toEqual(['legal/documents/review-faq/versions/v3'])
})

it('F07-002 keeps an actionable denial outside the closed reports sheet', async () => {
  const { host } = await mount('/schools/east/wiki', (p) => p.endsWith('/wiki/me/reports') ? denied() : undefined)
  await vi.waitFor(() => expect(button('wiki.reports', host)).toBeTruthy())
  button('wiki.reports', host).click()
  await vi.waitFor(() => expect(host.querySelector('.page-actions [role=alert] a[href="/me"]')).toBeTruthy())
  expect(document.querySelector('[role=dialog]')).toBeNull()
})

it('F05-001 E02-004 blocks a pending edit even on a direct editor URL', async () => {
  const { host } = await mount('/resources/1234567890/edit?school=east', (p) => {
    if (p === 'me/resources') return Response.json({ items: [{ short_code: '1234567890', state: 'published', school: 'east', version: { state: 'pending' } }] })
    if (p.endsWith('/resources/meta')) return Response.json({ categories: [{ id: 'cat', names: {} }] })
  })
  await vi.waitFor(() => expect(host.textContent).toContain(zh['resources.pendingEditHint']))
  expect(host.querySelector('main form')).toBeNull()
  expect(host.querySelector('.notice a')?.getAttribute('href')).toContain('/me/resources?school=east')
})

it('F01-002 F05-005 renders a single eligibility result, without a parallel outage', async () => {
  const { host } = await mount('/resources/new?school=east', (p, req) => {
    if (p.endsWith('/resources/meta')) return denied()
    if (p.endsWith('/terms')) return new Promise<Response>((_, reject) => {
      req.signal.addEventListener('abort', () => reject(req.signal.reason))
    })
  })
  await vi.waitFor(() => expect(host.querySelector('main [role=alert] a[href="/me"]')).toBeTruthy())
  expect(host.querySelectorAll('main [role=alert]')).toHaveLength(1)
  expect(host.textContent).not.toContain(zh['error.internal'])
})

it('F06-001 E02-015 keeps the comment form on a transient detail error and opens discard above the drawer', async () => {
  let fail = false
  const { host, runtime } = await mount('/community/posts/1234567890', (p) => {
    if (p === 'community/posts/1234567890') return fail
      ? Response.json({ code: 'internal' }, { status: 503 })
      : Response.json({ id: 'p', short_code: '1234567890', zone: 'square', channel: 'campus', body: 'post', title: 'Post', mine: true, school: 'east', tags: [], images: [], created_at: stamp, revision: 3, like_count: 0, comment_count: 0 })
  })
  await vi.waitFor(() => expect(button('community.edit', host)).toBeTruthy())
  const comment = host.querySelector<HTMLTextAreaElement>('#comments textarea')!
  input(comment, 'unsaved')
  button('community.edit', host).click()
  await vi.waitFor(() => expect(document.querySelector('[name=post-title]')).toBeTruthy())
  input(document.querySelector('[name=post-title]')!, 'Changed')
  fail = true
  await runtime.client.invalidateQueries({ queryKey: ['community-detail'] })
  await vi.waitFor(() => expect(host.querySelector('main [role=alert]')).toBeTruthy())
  expect(host.querySelector('#comments textarea')).toBe(comment)
  expect(comment.value).toBe('unsaved')
  document.querySelector<HTMLButtonElement>('.d-drawer button')!.click()
  await vi.waitFor(() => expect(document.querySelector('.confirm-sheet')).toBeTruthy())
  expect(document.querySelector('.confirm-overlay')).toBeTruthy()
  const layer = (css: string, name: string) => Number(css.match(new RegExp(name + ' *[{][^}]*z-index: *(\\d+)'))?.[1])
  expect(layer(componentCSS, 'confirm-sheet')).toBeGreaterThan(layer(componentCSS, 'confirm-overlay'))
  expect(layer(componentCSS, 'confirm-overlay')).toBeGreaterThan(layer(drawerCSS, 'd-drawer'))
  button('common.cancel', document.querySelector('.confirm-sheet')!).click()
  await nextTick()
  expect(document.querySelector<HTMLInputElement>('[name=post-title]')?.value).toBe('Changed')
})

it('E02-038 intersects the previous OAuth selection on refresh, even after unchecking everything', async () => {
  const query = new URLSearchParams({
    client_id: 'client', state: 'state-123', redirect_uri: 'https://example.org/cb',
    code_challenge: 'a'.repeat(43), response_type: 'code', code_challenge_method: 'S256', scope: 'profile:read catalog:read',
  })
  let reads = 0
  const { host, runtime } = await mount('/oauth/authorize?' + query, (p) => p.endsWith('/authorize/preview')
    ? Response.json({ name: 'App', redirect_uri: 'https://example.org/cb', requested_scopes: ++reads === 1
      ? ['profile:read'] : ['profile:read', 'catalog:read'] }) : undefined)
  await vi.waitFor(() => expect(host.querySelector('.op-check-row input:checked')).toBeTruthy())
  host.querySelector<HTMLInputElement>('.op-check-row input')!.click()
  await nextTick()
  await runtime.client.invalidateQueries({ queryKey: ['openplatform-authorize-preview'] })
  await vi.waitFor(() => expect(host.querySelectorAll('.op-check-row input')).toHaveLength(2))
  expect(host.querySelectorAll('.op-check-row input:checked')).toHaveLength(0)
  expect(button('openPlatform.authorize.approve').disabled).toBe(true)
})

it.each([false, true])('E02-034 E02-035 E02-036 reads past 5000 and fails closed on repeated cursors, repeat=%s', async (repeat) => {
  let page = 0
  const download = vi.fn()
  const NativeURL = URL
  vi.stubGlobal('URL', class extends NativeURL {
    static createObjectURL = download.mockReturnValue('blob:favorites')
    static revokeObjectURL = vi.fn()
  })
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  const { host } = await mount('/me/favorites', (p) => {
    if (p !== 'favorites/export') return
    page++
    return Response.json({
      delivery_purpose: 'explicit_export', exported_at: stamp, folders: [],
      items: Array.from({ length: 100 }, (_, index) => ({ id: page + '-' + index, target_kind: 'post', current_code: '1234567890', available: true })),
      next_after_id: repeat ? 'stalled' : page < 51 ? String(page) : undefined,
    })
  })
  await vi.waitFor(() => expect(host.querySelector('[data-testid=favorites-export-btn]')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('[data-testid=favorites-export-btn]')!.click()
  if (repeat) {
    await vi.waitFor(() => expect(host.querySelector('main [role=alert]')).toBeTruthy())
    expect(page).toBe(2)
    expect(download).not.toHaveBeenCalled()
  } else {
    await vi.waitFor(() => expect(download).toHaveBeenCalledOnce(), { timeout: 4000 })
    const file = download.mock.calls[0][0] as Blob
    const data = JSON.parse(await file.text())
    expect(data.items).toHaveLength(5100)
    expect(data.items[5000].route_path).toBe('/community/posts/1234567890')
  }
})

it('F07-004 hides global saved status while unsaved profile changes remain', async () => {
  const { host, runtime } = await mount('/me/profile', (p, req) => {
    if (p === 'profile/me') return Response.json({
      ...student, profile_revision: req.method === 'GET' ? 1 : 2, bio: 'base',
      privacy_settings: { show_bio: req.method === 'GET' }, preferred_school: 'east',
    })
  })
  await vi.waitFor(() => expect(host.querySelector('input[name=display_name]')).toBeTruthy())
  expect(host.querySelector('input[name=username]')).toBeNull()
  input(host.querySelector('input[name=display_name]')!, 'changed')
  host.querySelector<HTMLInputElement>('[data-testid=show_bio]')!.click()
  await vi.waitFor(() => expect(runtime.client.isMutating()).toBe(0))
  await nextTick()
  expect(host.textContent).toContain(zh['profile.unsaved'])
  expect(host.textContent).not.toContain(zh['profile.saved'])
})

it('blocks publishing an old bio while its replacement is unsaved', async () => {
  const writes: Request[] = []
  const { host } = await mount('/me/profile', (p, req) => {
    if (p !== 'profile/me') return
    if (req.method === 'PATCH') writes.push(req)
    return Response.json({
      ...student, profile_revision: writes.length + 1, bio: writes.length ? 'New bio' : 'Old bio',
      privacy_settings: { show_bio: false }, preferred_school: 'east',
    })
  })
  await vi.waitFor(() => expect(host.querySelector('textarea[name=bio]')).toBeTruthy())
  const toggle = host.querySelector<HTMLInputElement>('[data-testid=show_bio]')!
  input(host.querySelector('textarea[name=bio]')!, 'New bio')
  await nextTick()
  expect(toggle.disabled).toBe(true)
  toggle.click()
  expect(writes).toHaveLength(0)
  expect(host.textContent).toContain(zh['profile.saveBioFirst'])
  button('profile.save', host).click()
  await vi.waitFor(() => expect(toggle.disabled).toBe(false))
  expect(await writes[0].json()).toEqual({ expected_revision: 1, bio: 'New bio' })
})

it('keeps the like unavailable until the refreshed count and icon arrive together', async () => {
  const updated = deferred<Response>()
  let likes = 0
  const post = { id: 'p', short_code: '1234567890', zone: 'square', channel: 'campus', body: 'body',
    title: 'Post', school: 'east', tags: [], images: [], created_at: stamp, revision: 1, liked: false,
    like_count: 0, comment_count: 0 }
  const { host } = await mount('/community/posts/1234567890', (p) => {
    if (p.endsWith('/like')) { likes++; return Response.json({}) }
    if (p === 'community/posts/1234567890') return likes ? updated.promise : Response.json(post)
  })
  const like = () => host.querySelector<HTMLButtonElement>('.card-foot button[aria-pressed]')!
  await vi.waitFor(() => expect(like()).toBeTruthy())
  like().click()
  await vi.waitFor(() => expect(likes).toBe(1))
  expect(like().disabled).toBe(true)
  like().click()
  updated.resolve(Response.json({ ...post, liked: true, like_count: 1 }))
  await vi.waitFor(() => expect(like().disabled).toBe(false))
  expect(like().getAttribute('aria-pressed')).toBe('true')
  expect(like().textContent?.trim()).toBe('1')
  expect(likes).toBe(1)
})

it('reloads the comment thread alongside a mutual-aid status change', async () => {
  let completed = false
  const comments = [{ id: 'c1', body: 'New answer', created_at: stamp }]
  const { host } = await mount('/community/posts/1234567890', (path) => {
    if (path.endsWith('/mutual-aid-status')) {
      completed = true
      return Response.json({})
    }
    if (path === 'community/posts/1234567890') return Response.json({
      id: 'p', short_code: '1234567890', zone: 'mutual_aid', channel: 'campus', mine: true,
      title: 'Question', body: 'Help', tags: [], images: [], created_at: stamp, school: 'east',
      mutual_aid: { status: completed ? 'completed' : 'open' }, revision: 1, like_count: 0,
      comment_count: completed ? 1 : 0,
    })
    if (path.endsWith('/comments')) return Response.json({ items: completed ? comments : [] })
  })
  await vi.waitFor(() => expect(host.querySelector('button[name=aid-status]:enabled')).toBeTruthy())
  host.querySelector('button[name=aid-status]')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await vi.waitFor(() => expect(document.querySelectorAll('.app-select-item')).toHaveLength(4))
  document.querySelectorAll('.app-select-item')[2].dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await vi.waitFor(() => expect(host.querySelector('#comments h2')?.textContent).toContain('1'))
  expect(host.querySelector('#comments article')?.textContent).toContain('New answer')
})
