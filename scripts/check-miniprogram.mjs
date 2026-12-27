import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { checkWeappGlobals, checkWeappRuntime, runWeappModes } from './check-weapp-globals.mjs'
import { tiers } from './i18n-diff.mjs'

const root = fileURLToPath(new URL('../apps/miniprogram/', import.meta.url))
const dist = join(root, 'dist')
const read = (file) => readFileSync(file, 'utf8')
const app = JSON.parse(read(join(dist, 'app.json')))
const subpackages = app.subPackages.map((p) => p.root + '/')
let main = 0,
  total = 0
function scan(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', '.weapp-vite'].includes(entry.name)) continue
    const file = join(dir, entry.name)
    if (entry.isDirectory()) {
      scan(file)
      continue
    }
    const path = relative(dist, file)
    assert(!/wevu/i.test(path) && !/wevu/i.test(read(file)), file + ' uses a non-native framework')
    if (path.startsWith('..')) continue
    const size = statSync(file).size
    total += size
    if (!subpackages.some((prefix) => path.startsWith(prefix))) main += size
  }
}
scan(root)
for (const [name, size, limit] of [
  ['main', main, 1.2],
  ['total', total, 20],
]) {
  console.log(name, size, 'bytes', (size / 1024).toFixed(2), 'KiB /', limit, 'MiB')
  assert(size > 0 && size < limit * 1024 * 1024, name + ' exceeds budget')
}
const headroom = Math.floor(1.2 * 1024 * 1024) - main
console.log('Main headroom', headroom, 'bytes', (headroom / 1024).toFixed(2), 'KiB')
assert(
  headroom >= 100 * 1024,
  'Inline resource list needs at least 100 KiB of main package headroom',
)
assert(!app.style && app.darkmode && app.lazyCodeLoading === 'requiredComponents')
assert.equal(app.window.navigationStyle, 'custom')
assert.equal(app.tabBar.custom, true)
const tabs = ['pages/discover', 'pages/catalog', 'pages/feed', 'pages/me']
assert.deepEqual(
  app.tabBar.list.map((item) => item.pagePath),
  tabs,
)
const sheets = ['sh-compose-sheet', 'sh-school-sheet']
const componentPath = (name) => '/components/' + name + '/index'
for (const [file, manifest] of [
  ['src/app.json', JSON.parse(read(join(root, 'src/app.json')))],
  ['dist/app.json', app],
]) {
  for (const name of sheets) {
    assert(!Object.hasOwn(manifest.usingComponents, name), file + ' globally registers ' + name)
  }
  for (const name of ['sh-navbar', 'sh-mod-action', 'sh-page-overlay']) {
    assert.equal(manifest.usingComponents[name], componentPath(name), file + ' must register ' + name)
  }
  for (const tab of tabs) assert(manifest.pages.includes(tab), file + ' missing ' + tab)
}
const paths = [
  ...app.pages,
  ...app.subPackages.flatMap((p) => p.pages.map((page) => p.root + '/' + page)),
]
const shell = [
  'custom-tab-bar/index',
  ...Object.values(app.usingComponents).map((path) => path.slice(1)),
  ...sheets.map((name) => componentPath(name).slice(1)),
]
function markupWithIncludes(file) {
  return read(file + '.wxml').replace(/<include src="([^"]+)\.wxml"\s*\/>/g, (_, src) =>
    markupWithIncludes(resolve(dirname(file), src)),
  )
}
for (const path of [...paths, ...shell]) {
  const file = join(dist, path)
  const config = JSON.parse(read(file + '.json'))
  const markup = markupWithIncludes(file)
  const source = JSON.parse(read(join(root, 'src', path + '.json')))
  if (tabs.includes(path)) {
    assert.equal(config.enablePullDownRefresh, true)
    for (const name of sheets) {
      const expected = componentPath(name)
      assert.equal(source.usingComponents?.[name], expected, 'src/' + path + ' must register ' + name)
      assert.equal(config.usingComponents?.[name], expected, 'dist/' + path + ' must register ' + name)
    }
    for (const name of ['sh-navbar', ...sheets, 'sh-page-overlay']) {
      assert(markup.includes('<' + name), path + ' missing ' + name)
    }
  }
  assert.match(markup, /direction: {{dir}}/)
  assert.doesNotMatch(markup, /<(?:button|input|textarea|radio|checkbox|switch|picker|form)\b/)
  for (const [, name] of markup.matchAll(/<(t-[\w-]+)/g)) {
    assert(
      source.usingComponents?.[name]?.startsWith('tdesign-miniprogram/'),
      path + ' missing source registration for ' + name,
    )
    const component = config.usingComponents[name]
    assert(component?.includes('miniprogram_npm/tdesign-miniprogram/'), path + ' missing ' + name)
    statSync(resolve(dirname(file), component + '.js'))
  }
}
const entries = [...paths, ...shell].map((path) => path + '.js')
checkWeappGlobals(dist, ['common.js', ...entries])
assert.equal((read(join(dist, 'common.js')).match(/require\.async\(/g) || []).length, 7)
await runWeappModes(dist, async (vm) => {
  const { mode, load, modules } = vm
  const runtime = load(join(dist, 'common.js'))
  await checkWeappRuntime(vm, runtime)
  for (const entry of entries) load(join(dist, entry))
  assert.equal(runtime.ui.loadedLocale, 'zh-CN')
  assert(![...modules.keys()].some((file) => file.includes('/subpackages/locales/')))
  for (const locale of tiers.user.slice(1)) {
    await runtime.setLocale(locale)
    const folder = join(root, '../../packages/i18n/locales/user', locale)
    const source = Object.assign(
      {},
      ...readdirSync(folder).map((name) => JSON.parse(read(join(folder, name)))),
    )
    assert.deepEqual({ ...runtime.ui.msg }, source)
    assert.equal(runtime.ui.dir, locale === 'ar-EG' ? 'rtl' : 'ltr')
  }
  console.log(
    `WeChat VM [${mode}] startup, components, locales, navigation, UTF-8, form, 401 and files OK`,
  )
}, subpackages)
