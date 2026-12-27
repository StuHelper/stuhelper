import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Schema } from '../../runtime/session'
import { instantiateWiki } from '../../../../../packages/client-core/test/wiki-wasm'
import { article, external } from './ast'

beforeEach(() => { vi.stubGlobal('WXWebAssembly', { instantiate: instantiateWiki }) })
afterEach(() => { vi.unstubAllGlobals() })

type Node = Schema['WikiNode']
const asset = 'abcde123-0000-0000-0000-000000000000'
const revision = '11111111-1111-1111-1111-111111111111'
const url = '/api/v1/schools/east/wiki/pages/1234567890/revisions/' + revision + '/images/' + asset
function fixture() {
  const nodes: Node[] = []
  function add(type: Node['type'], parent_index: number, fields: Partial<Node> = {}) {
    const index = nodes.length
    nodes.push({ type, index, parent_index, ...fields })
    return index
  }
  const doc = add('document', -1)
  for (let level = 1; level <= 6; level++)
    add('text', add('heading', doc, { level, anchor: 'part' + level }), { text: 'Part ' + level })
  const p = add('paragraph', add('blockquote', doc))
  add('text', add('emphasis', add('strong', add('strikethrough', p))), { text: '<not-html>' })
  add('link', p, { href: 'https://example.org', text: 'AutoLink' })
  add('code', add('link', p, { href: 'mailto:help@example.org' }), { text: 'Mail' })
  add('wiki_link', p, { short_code: '1234567891', fragment: 'part2' })
  const hidden = add('wiki_link', p, { short_code: '1234567892' })
  add('link', hidden, { href: 'https://secret.test', text: 'secret' })
  add('link', p, { href: 'data:text/html,secret', text: 'secret' })
  const list = add('list', doc, { ordered: true, start: 4 })
  const item = add('list_item', list)
  const para = add('paragraph', item)
  add('task', para, { checked: true })
  add('text', para, { text: 'before' })
  add('image', para, { asset_id: asset, alt: 'figure' })
  add('text', para, { text: 'after' })
  add('text', add('paragraph', add('list_item', add('list', item))), { text: 'nested' })
  add('image', add('paragraph', add('list_item', list)), { asset_id: asset })
  add('code_block', doc, { text: 'let n = 0', language: 'ts' })
  add('rule', doc)
  const table = add('table', doc)
  add('text', add('table_cell', add('table_header', table), { align: 'RIGHT' }), { text: 'name' })
  const cell = add('table_cell', add('table_row', table), { align: 'center' })
  add('text', cell, { text: 'one' })
  add('line_break', cell)
  add('text', cell, { text: 'two' })
  add('image', doc, { asset_id: asset })
  return {
    school: 'east',
    short_code: '1234567890',
    revision: { id: revision },
    nodes,
    images: [{ asset_id: asset, filename: 'f.png', size_bytes: 7, mime_type: 'image/png', url }],
    resolved_links: [
      { short_code: '1234567891', available: true, title: 'visible' },
      { short_code: '1234567892', available: false, title: 'secret' },
    ],
  }
}

it('renders all 22 node kinds, six levels, safe links, nested markers and table breaks', async () => {
  const page = fixture()
  expect(new Set(page.nodes.map((n) => n.type)).size).toBe(22)
  const { blocks, actions, images, headings } = await article(page, 'unavailable')
  expect([...headings.values()].map((h) => h.level)).toEqual([1, 2, 3, 4, 5, 6])
  const quote = blocks.find((b) => b.quote)!
  expect(quote.runs?.map((r) => r.text)).toEqual([
    '<not-html>',
    'AutoLink',
    'Mail',
    'visible',
    'unavailable',
  ])
  expect(quote.runs?.[0].style).toContain('strikethrough strong emphasis')
  expect(quote.runs?.[2].style).toContain('code')
  expect([...actions.values()]).toEqual([
    { href: 'https://example.org/' },
    { href: 'mailto:help@example.org' },
    { code: '1234567891', anchor: 'part2' },
  ])
  expect(JSON.stringify(blocks)).not.toContain('secret')
  const ordered = blocks.filter((b) => b.marker)
  expect(ordered.map((b) => [b.marker, b.indent])).toEqual([
    ['4.', 1],
    ['•', 2],
    ['5.', 1],
  ])
  expect(ordered[0].runs?.map((s) => s.image ?? s.text)).toEqual(['☑ ', 'before', asset, 'after'])
  expect(ordered[2].type).toBe('image')
  expect(blocks.at(-1)?.type).toBe('image')
  expect(images.size).toBe(1)
  const rows = blocks.find((b) => b.type === 'table')!.rows!
  expect(rows[0]).toMatchObject({ header: true, cells: [{ align: 'right' }] })
  expect(rows[1].cells[0].align).toBe('center')
  expect(rows[1].cells[0].runs.map((r) => r.text).join('')).toBe('one\ntwo')
  expect(blocks).toContainEqual(expect.objectContaining({ type: 'rule' }))
  expect(blocks).toContainEqual(expect.objectContaining({ code: 'let n = 0', language: 'ts' }))
})

it('caps even placeholder markers for deeply nested lists at six levels', async () => {
  const page = fixture()
  page.nodes = [{ type: 'document', index: 0, parent_index: -1 }]
  for (let i = 1; i <= 8; i++) {
    const index = page.nodes.length
    page.nodes.push(
      { type: 'list', index, parent_index: index - 1 },
      { type: 'list_item', index: index + 1, parent_index: index },
    )
  }
  const { blocks } = await article(page, 'unavailable')
  expect(blocks.map((b) => b.indent)).toEqual([1, 2, 3, 4, 5, 6, 6, 6])
})

it('rejects unsafe schemes, credentials, injection and non-absolute external links', () => {
  for (const bad of [
    'data:image/png,abc',
    'javascript:alert(1)',
    'file:///tmp',
    '//example.org',
    'mailto:a@b.c%0aSubject:bad',
    'https://a:b@example.org',
    'https://exa mple.org',
    'http:\\evil',
  ])
    expect(external(bad)).toBeUndefined()
  expect(external('http://example.org/')).toBe('http://example.org/')
})

it('requires the current school, page, revision, asset, MIME and exact manifest path', async () => {
  for (const bad of [
    url.replace('east', 'west'),
    url.replace('1234567890', '2234567890'),
    url.replace(revision, asset),
    url.replace(asset, revision),
    'https://example.org' + url,
    url + '?ticket=x',
    url + '#a',
  ]) {
    const page = fixture()
    page.images[0].url = bad
    expect((await article(page, 'none')).images.size).toBe(0)
  }
  const page = fixture()
  page.images[0].mime_type = 'image/svg+xml'
  expect((await article(page, 'none')).images.size).toBe(0)
  page.images = []
  expect((await article(page, 'none')).images.size).toBe(0)
})

it('rejects cyclic or oversized parent chains', async () => {
  const page = fixture()
  page.nodes[2].parent_index = 2
  await expect(article(page, 'none')).rejects.toThrow()
  page.nodes = Array.from({ length: 67 }, (_, i) => ({
    type: i ? 'blockquote' : 'document',
    index: i,
    parent_index: i - 1,
  }))
  await expect(article(page, 'none')).rejects.toThrow()
})
