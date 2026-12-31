import { readFileSync, readdirSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import postcss from 'postcss'
import { expect, it } from 'vitest'
import { pruneIcons } from '../tdesign-icons.mjs'

const base = fileURLToPath(new URL('../src', import.meta.url))
const read = (path) => readFileSync(path, 'utf8').replace(/<!--[\s\S]*?-->/g, '')
function attributes(source, tag, attribute) {
  const pattern = new RegExp('<' + tag + '\\b[^>]*?\\s' + attribute + '=["\']([^"\']+)["\']', 'g')
  return [...source.matchAll(pattern)].map((match) => match[1])
}
it('I01-001 resolves every WXML template in the calling file, without inherited or transitive imports', () => {
  const calls = []
  for (const file of readdirSync(base, { recursive: true }).filter((f) => f.endsWith('.wxml'))) {
    const path = resolve(base, file)
    const source = read(path)
    const direct = attributes(source, 'import', 'src').map((src) => read(resolve(dirname(path), src)))
    const names = [source, ...direct].flatMap((s) => attributes(s, 'template', 'name'))
    for (const name of attributes(source, 'template', 'is')) {
      expect(names, file).toContain(name)
      calls.push(name)
    }
  }
  expect(calls).toEqual(expect.arrayContaining(['note', 'inline']))
  for (const page of ['discover', 'feed']) {
    expect(attributes(read(resolve(base, 'pages', page + '.wxml')), 'include', 'src')).toContain('../components/notes.wxml')
  }
})
it('A02-003 retains font, component states and extension glyphs and rejects unknown dynamic names', () => {
  const css = read(fileURLToPath(new URL('../node_modules/tdesign-miniprogram/miniprogram_dist/icon/icon.wxss', import.meta.url)))
  const sheet = postcss.parse(css)
  pruneIcons(sheet, ['<t-icon name="home"/>', '<t-button icon="add"/>'])
  const result = sheet.toString()
  expect(result).toContain('@font-face')
  for (const name of ['home', 'add', 'close-circle-filled', 'check', 'star-filled', 'error-circle-filled', 'search'])
    expect(result).toContain('.t-icon-' + name + ':before')
  expect(result.length).toBeLessThan(6000)
  expect(() => pruneIcons(sheet, ['<t-icon name="{{item.icon}}"/>'])).toThrow()
})
it('E06-002 removes the home action while consent is mandatory', () => {
  expect(read(resolve(base, 'pages/consent.wxml'))).toContain('back="{{active && !consentRequired}}"')
})
it('renders note cover retry only when photo failed, gates status retry on canRetry, and keeps search inputs interactive while busy', () => {
  const note = read(resolve(base, 'components/note.wxml'))
  expect(note).toContain('wx:if="{{item.photoCount && photo && photo.failed}}"')
  expect(note).not.toContain('(!photo || photo.failed)" class="xhs-cover-chip retry-cover"')
  const status = read(resolve(base, 'components/status.wxml'))
  expect(status).toContain('wx:if="{{canRetry}}"')
  for (const file of [
    'subpackages/catalog/search.wxml',
    'subpackages/wiki/wiki.wxml',
    'subpackages/catalog/compare.wxml',
    'subpackages/resources/resources.wxml',
    'subpackages/community/groups.wxml',
  ]) {
    const searchTag = read(resolve(base, file)).match(/<t-search\b[^>]*>/)?.[0] ?? ''
    expect(searchTag, file).not.toContain('disabled="{{busy}}"')
  }
})
