// @vitest-environment jsdom
import { defineComponent, h, nextTick, shallowRef } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createCoreWasmClient, type CoreWasmExports, type WikiStructureNodeInput } from '@stuhelper/client-core/core-wasm'
import { instantiateWiki } from '../../../../../packages/client-core/test/wiki-wasm'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import type { Schema } from '../../shared/school'
import { wikiTree } from './api'
import { wikiFeedback, wikiPath } from './paths'
import WikiAstRenderer from './WikiAstRenderer.vue'
import WikiImage from './WikiImage.vue'
import WikiTreeNav from './WikiTreeNav.vue'

// jsdom has no Worker. Only replace the message transport, using the real WASM.
vi.mock('./wiki.worker?worker', () => ({
  default: class {
    onmessage!: (event: { data: unknown }) => void
    async postMessage(nodes: WikiStructureNodeInput[]) {
      const { instance } = await instantiateWiki()
      const core = createCoreWasmClient(instance.exports as unknown as CoreWasmExports)
      try {
        this.onmessage({ data: core.indexWiki(nodes) })
      } catch {
        this.onmessage({ data: null })
      }
    }
    terminate() {}
  },
}))

type Node = Schema['WikiNode']
type Page = Schema['WikiPage']
const asset = '12345678-1234-4123-8123-123456789012'
const revision = '45678901-1234-4123-8123-123456789012'
const school = 'east'
const code = '1234567890'
const path = `/api/v1/schools/east/wiki/pages/${code}/revisions/${revision}/images/${asset}`
const markup = '<script>alert("text")</script>'
function fixture(): Page {
  const nodes: Node[] = []
  function add(type: Node['type'], parent_index = 0, attrs: Partial<Node> = {}) {
    const index = nodes.length
    nodes.push({ index, parent_index, type, ...attrs })
    return index
  }
  const text = (parent: number, text: string) => add('text', parent, { text })
  add('document', -1)
  for (let level = 1; level <= 6; level++)
    text(add('heading', 0, { level, anchor: 'part-' + level }), 'Part ' + level)
  const paragraph = add('paragraph', add('blockquote'))
  text(add('emphasis', paragraph), 'italic')
  text(add('strong', paragraph), 'bold')
  text(add('strikethrough', paragraph), 'old')
  text(paragraph, markup)
  add('link', paragraph, { href: 'https://example.org/', text: 'AutoLink' })
  text(add('link', paragraph, { href: 'http://example.org/' }), 'ordinary')
  add('link', paragraph, { href: 'mailto:test@example.org', text: 'mail' })
  for (const href of ['javascript:alert(1)', 'data:text/html,test', '//example.org', 'mailto:a%0aBcc:b', 'https://u:p@example.org'])
    add('link', paragraph, { href, text: 'plain' })
  text(add('wiki_link', paragraph, { short_code: code, fragment: '目录' }), 'visible')
  const unavailable = add('wiki_link', paragraph, { short_code: '2234567890' })
  text(add('strong', unavailable), 'unavailable')
  add('image', unavailable, { asset_id: asset, alt: 'label only' })
  add('wiki_link', paragraph, { short_code: '3234567890' })
  const item = add('list_item', add('list', 0, { ordered: true, start: 4 }))
  add('task', item, { checked: true })
  add('image', add('paragraph', item), { asset_id: asset, alt: 'nested' })
  add('image', 0, { asset_id: asset, alt: 'block' })
  add('code', add('list_item', add('list')), { text: markup })
  add('code_block', 0, { language: 'html', text: markup })
  add('rule')
  const table = add('table')
  text(add('table_cell', add('table_header', table), { align: 'left' }), 'column')
  const row = add('table_row', table)
  const cell = add('table_cell', row, { align: 'center' })
  text(cell, 'one')
  add('line_break', cell)
  text(cell, 'two')
  text(add('table_cell', row, { align: 'right' }), 'end')
  return {
    school, short_code: code, id: 'page', protection: 'open', ai_hold: false,
    campus: '', breadcrumbs: [], toc: [], nodes,
    section: { id: 'a', slug: 'section', names: {}, nav_group: '', sort_order: 0 },
    revision: { id: revision, title: 'Page', slug: 'guide', version_no: 1, summary: '', origin: 'import', published_at: '' },
    images: [{ asset_id: asset, url: path, mime_type: 'image/png', filename: 'map.png', size_bytes: 12 }],
    resolved_links: [
      { short_code: code, available: true, slug: 'guide' },
      { short_code: '2234567890', available: false, title: 'redacted' },
    ],
  }
}

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  localStorage.clear()
})
function mount(content: () => ReturnType<typeof h>) {
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    return content
  })
  const app = createShell(root, [
    { path: '/:pathMatch(.*)*', component: root, meta: { title: 'wiki.title' } },
  ], messages, {})
  const host = document.createElement('div')
  app.mount(host)
  stop = () => app.unmount()
  return { host, rt }
}
function renderPage(uploads?: Map<string, string>) {
  let count = 0
  const revoke = vi.fn()
  vi.stubGlobal('URL', class extends URL {
    static createObjectURL = () => 'blob:preview-' + ++count
    static revokeObjectURL = revoke
  })
  const transport = vi.fn(async (request: Request) => {
    if (request.url.endsWith('/auth/session')) return new Response(null, { status: 401 })
    return new Response('png', { headers: { 'Content-Type': 'image/png' } })
  })
  vi.stubGlobal('fetch', transport)
  const page = shallowRef(fixture())
  return { ...mount(() => h(WikiAstRenderer, { page: page.value, uploads })), page, transport, revoke }
}

it('renders every Wiki node via a fixed element set, including both link shapes and nested images', async () => {
  const { host, transport } = renderPage()
  await vi.waitFor(() => expect(host.querySelectorAll('img')).toHaveLength(2))
  for (let level = 1; level <= 6; level++)
    expect(host.querySelector(`h${level}#part-${level} a`)?.getAttribute('href')).toContain('#part-' + level)
  expect(host.querySelector('blockquote p em')?.textContent).toBe('italic')
  expect(host.querySelector('strong')?.textContent).toBe('bold')
  expect(host.querySelector('del')?.textContent).toBe('old')
  expect(host.querySelector('ol[start="4"] li input:disabled:checked')).toBeTruthy()
  expect(host.querySelector('ol li p img')?.getAttribute('alt')).toBe('nested')
  expect(host.querySelector('.wiki-body > img')?.getAttribute('alt')).toBe('block')
  for (const [request] of transport.mock.calls) {
    expect(new URL(request.url).pathname).toBe(path)
    expect(request.credentials).toBe('same-origin')
    expect(request.cache).toBe('no-store')
  }
  expect(host.querySelector('ul li code')?.textContent).toBe(markup)
  expect(host.querySelector('pre small')?.textContent).toBe('html')
  expect(host.querySelector('pre code')?.textContent).toBe(markup)
  expect(host.querySelector('blockquote')?.textContent).toContain(markup)
  expect(host.querySelector('script')).toBeNull()
  expect(host.querySelector('hr')).toBeTruthy()
  expect(host.querySelector('.wide table thead tr th')?.textContent).toBe('column')
  expect(host.querySelector('tbody td br')).toBeTruthy()
  expect([...host.querySelectorAll<HTMLElement>('th,td')].map((c) => c.style.textAlign)).toEqual(['left', 'center', 'right'])
  const links = host.querySelectorAll('blockquote a')
  expect([...links].map((a) => a.textContent)).toEqual(['AutoLink', 'ordinary', 'mail', 'visible'])
  for (const link of [...links].slice(0, 3)) {
    expect(link.getAttribute('target')).toBe('_blank')
    expect(link.getAttribute('rel')).toBe('noopener noreferrer')
  }
  expect(decodeURI(links[3].getAttribute('href')!)).toBe('/schools/east/wiki/p/1234567890/guide#目录')
  expect(host.textContent).toContain('unavailablelabel only')
  expect(host.querySelectorAll('strong')).toHaveLength(1)
  expect(host.querySelector('img[alt="label only"]')).toBeNull()
  expect(host.textContent).not.toContain('redacted')
  expect(host.querySelectorAll('[href^="javascript:"]')).toHaveLength(0)
})

function observeImages() {
  const callbacks: (() => void)[] = []
  vi.stubGlobal('IntersectionObserver', class {
    constructor(callback: (entries: { isIntersecting: boolean }[]) => void, options: IntersectionObserverInit) {
      expect(options.rootMargin).toBe('300px')
      callbacks.push(() => callback([{ isIntersecting: true }]))
    }
    observe() {}
    disconnect() {}
  })
  return callbacks
}

it('reserves image space and fetches only near the viewport, even across a late callback after denial', async () => {
  const callbacks = observeImages()
  const { page, host, transport, revoke, rt } = renderPage()
  page.value = { ...page.value, images: [{ ...page.value.images[0], width: 640, height: 360 }] }
  await vi.waitFor(() => expect(callbacks).toHaveLength(2))
  expect(host.querySelector<HTMLElement>('.wiki-body [role=status]')?.style.aspectRatio).toBe('640 / 360')
  expect(transport).not.toHaveBeenCalled()
  callbacks[0]()
  await vi.waitFor(() => expect(host.querySelector('img')?.width).toBe(640))
  expect(host.querySelector('img')?.height).toBe(360)
  transport.mockResolvedValueOnce(new Response(null, { status: 403 }))
  await expect(rt.http.api().GET('/api/v1/schools')).rejects.toMatchObject({ status: 403 })
  callbacks[1]()
  await nextTick()
  expect(transport.mock.calls.filter(([req]) => req.url.endsWith(path))).toHaveLength(1)
  expect(revoke).toHaveBeenCalledOnce()
  expect(host.querySelector('img')).toBeNull()
  const deferred = host.querySelector<HTMLElement>('.wiki-body > [role=status]')!
  expect(deferred.textContent).toContain(messages.initial['zh-CN']['wiki.imageFailed'])
  expect(deferred.textContent).not.toContain(messages.initial['zh-CN']['common.loading'])
  expect(deferred.style.aspectRatio).toBe('')
})

it('only re-arms a deferred image for its new path after a session change', async () => {
  const callbacks = observeImages()
  const transport = vi.fn<(request: Request) => Promise<Response>>(async () => new Response(null, { status: 404 }))
  vi.stubGlobal('fetch', transport)
  const source = shallowRef(path)
  const { host, rt } = mount(() => h(WikiImage, { path: source.value, alt: 'Map' }))
  rt.clearSession(false)
  await nextTick()
  expect(host.textContent).toContain(messages.initial['zh-CN']['wiki.imageFailed'])
  source.value = path.replace(revision, revision.replace('4567', '9999'))
  await nextTick()
  expect(host.textContent).toContain(messages.initial['zh-CN']['common.loading'])
  callbacks[0]()
  await nextTick()
  expect(transport).not.toHaveBeenCalled()
  callbacks[1]()
  await vi.waitFor(() => expect(transport).toHaveBeenCalledOnce())
  expect(new URL(transport.mock.calls[0][0].url).pathname).toBe(source.value)
})

it('omits zero image dimensions so the browser can use the intrinsic size', async () => {
  const { host, page } = renderPage()
  page.value = { ...page.value, images: [{ ...page.value.images[0], width: 0, height: 0 }] }
  await vi.waitFor(() => expect(host.querySelector('img')).toBeTruthy())
  expect(host.querySelector('img[width], img[height]')).toBeNull()
})

it('retains mounted preview images across text-only edits', async () => {
  const { page, host, transport, revoke } = renderPage(new Map())
  await vi.waitFor(() => expect(host.querySelectorAll('img')).toHaveLength(2))
  const first = host.querySelector('img')
  const next = fixture()
  next.nodes[2].text = 'Changed heading'
  page.value = next
  await nextTick()
  expect(host.querySelector('h1')?.textContent).toContain('Changed heading')
  expect(host.querySelector('img')).toBe(first)
  expect(revoke).not.toHaveBeenCalled()
  expect(transport).toHaveBeenCalledTimes(2)
})

it('releases previews on revision changes, unmount and session loss, and rejects mismatched assets', async () => {
  const { page, host, rt, revoke, transport } = renderPage()
  await vi.waitFor(() => expect(host.querySelectorAll('img')).toHaveLength(2))
  const next = revision.replace('4567', '9999')
  page.value = { ...page.value, revision: { ...page.value.revision, id: next } }
  await nextTick()
  expect(revoke).toHaveBeenCalledTimes(2)
  expect(host.querySelector('img')).toBeNull()
  await vi.waitFor(() => expect(host.textContent).toContain('图片加载失败'))
  expect(transport).toHaveBeenCalledTimes(2)
  page.value = fixture()
  await vi.waitFor(() => expect(host.querySelectorAll('img')).toHaveLength(2))
  rt.http.revokeBinaries()
  await nextTick()
  expect(revoke).toHaveBeenCalledTimes(4)
  expect(host.querySelector('img')).toBeNull()
  page.value = { ...fixture(), images: [] }
  await nextTick()
  page.value = fixture()
  await vi.waitFor(() => expect(host.querySelectorAll('img')).toHaveLength(2))
  await expect(rt.http.api().GET('/api/v1/auth/session')).rejects.toMatchObject({ status: 401 })
  expect(revoke).toHaveBeenCalledTimes(6)
  page.value = { ...fixture(), nodes: [] }
  await nextTick()
  page.value = fixture()
  await vi.waitFor(() => expect(host.querySelectorAll('img')).toHaveLength(2))
  stop?.()
  stop = undefined
  expect(revoke).toHaveBeenCalledTimes(8)
})

it('revokes Wiki images on a scoped denial without waiting for a session change', async () => {
  const { host, rt, revoke, transport } = renderPage()
  await vi.waitFor(() => expect(host.querySelectorAll('img')).toHaveLength(2))
  transport.mockResolvedValueOnce(new Response(null, { status: 403 }))
  await expect(rt.http.api().GET('/api/v1/schools')).rejects.toMatchObject({ status: 403 })
  expect(revoke).toHaveBeenCalledTimes(2)
  expect(host.querySelector('img')).toBeNull()
})

it('links a cross-section child regardless of sort order and lifts it when its parent is absent', () => {
  const entry = { school, short_code: code, id: 'root', campus: '', section_id: 's1', sort_order: 1,
    title: 'Root', slug: 'root', published_at: '' }
  const child = { ...entry, id: 'child', parent_id: 'root', title: 'Child', slug: 'child', short_code: '2234567890', section_id: 's2' }
  const branches = wikiTree([child, entry])
  const { host } = mount(() => h(WikiTreeNav, { branches, school, current: child.short_code }))
  expect(host.querySelector('li li a')?.textContent).toBe('Child')
  expect(host.querySelector('[aria-current="page"]')?.getAttribute('href')).toBe(wikiPath(school, child.short_code, child.slug))
  expect(wikiTree([child])).toEqual([{ page: child, children: [] }])
})

it('accepts only a single well-formed school, code and version for a suggestion', () => {
  const query = { category: 'suggestion', wikiSchool: school, wikiCode: code, wikiVersion: '12' }
  expect(wikiFeedback({ ...query, subject: markup, body: markup })).toEqual({ school, code, version: '12' })
  for (const bad of [{ wikiSchool: '../west' }, { wikiCode: [code, code] }, { wikiCode: '0234567890' },
    { wikiVersion: '0' }, { category: 'abuse' }, { wikiVersion: markup }])
    expect(wikiFeedback({ ...query, ...bad })).toBeUndefined()
  expect(wikiFeedback({})).toBeUndefined()
})

it('never mounts an invalid or stale Wiki revision and accepts a later valid one', async () => {
  const { page, host, transport } = renderPage()
  const invalid = fixture()
  invalid.nodes[0].type = 'paragraph'
  page.value = invalid
  await vi.waitFor(() => expect(host.querySelector('[role=alert]')).toBeTruthy())
  expect(host.querySelector('.wiki-body')).toBeNull()
  expect(transport).not.toHaveBeenCalled()
  page.value = fixture()
  await vi.waitFor(() => expect(host.querySelector('h1#part-1')).toBeTruthy())
})

it('F07-001 keeps the requested historical revision while following a section anchor', async () => {
  const { host, rt } = renderPage()
  await rt.router.replace({ path: '/schools/east/wiki/p/' + code + '/history', query: { revision } })
  await vi.waitFor(() => expect(host.querySelector('a.anchor')).toBeTruthy())
  const anchor = host.querySelector<HTMLAnchorElement>('a.anchor')!
  expect(new URL(anchor.href).searchParams.get('revision')).toBe(revision)
  expect(anchor.hash).toBe('#part-1')
  await rt.router.push(anchor.pathname + anchor.search + anchor.hash)
  expect(rt.router.currentRoute.value.query.revision).toBe(revision)
  expect(host.querySelector('#part-1')).toBeTruthy()
})
