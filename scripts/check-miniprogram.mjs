import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createContext, runInContext } from 'node:vm'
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
  ['main', main, 2],
  ['total', total, 20],
]) {
  console.log(name, size, 'bytes', (size / 1024).toFixed(2), 'KiB /', limit, 'MiB')
  assert(size > 0 && size < limit * 1024 * 1024, name + ' exceeds budget')
}
assert(!app.style && app.darkmode && app.lazyCodeLoading === 'requiredComponents')
assert.equal(app.window.navigationStyle, 'custom')
assert.equal(app.tabBar.list.length, 4)
const paths = [
  ...app.pages,
  ...app.subPackages.flatMap((p) => p.pages.map((page) => p.root + '/' + page)),
]
for (const path of paths) {
  const file = join(dist, path)
  const config = JSON.parse(read(file + '.json'))
  const markup = read(file + '.wxml')
  assert.match(markup, /direction: {{dir}}/)
  assert.doesNotMatch(markup, /<(?:button|input|textarea|radio|checkbox|switch|picker|form)\b/)
  for (const [, name] of markup.matchAll(/<(t-[\w-]+)/g)) {
    const component = config.usingComponents[name]
    assert(component?.includes('miniprogram_npm/tdesign-miniprogram/'), path + ' missing ' + name)
    statSync(resolve(dirname(file), component + '.js'))
  }
}
// Execute the emitted CommonJS graph without Node's Fetch, URL, or Abort
// globals. Catch unresolvable chunks, cold-start failures and hoisted locales.
const modules = new Map()
let appInstance
const context = createContext({
  App(value) {
    appInstance = value
  },
  Page() {},
  Component() {},
  wx: {
    getStorageSync() {
      return ''
    },
    setStorageSync() {},
    removeStorageSync() {},
  },
  console,
  setTimeout,
  clearTimeout,
})
function load(file) {
  if (modules.has(file)) return modules.get(file).exports
  const module = { exports: {} }
  modules.set(file, module)
  const require = (path) => load(resolve(dirname(file), path))
  require.async = async (path) => require(path)
  const fn = runInContext('(function(require,module,exports){' + read(file) + '\n})', context, {
    filename: file,
  })
  fn(require, module, module.exports)
  return module.exports
}
load(join(dist, 'app.js'))
assert.equal(typeof appInstance.onLaunch, 'function')
for (const path of paths) load(join(dist, path + '.js'))
const runtime = load(join(dist, 'common.js'))
assert.equal(runtime.ui.loadedLocale, 'zh-CN')
assert(![...modules.keys()].some((file) => file.includes('/subpackages/locales/')))
assert.equal((read(join(dist, 'common.js')).match(/require\.async\(/g) || []).length, 7)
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
console.log('Native startup, component resolution and lazy locale parity OK')

// Exercise request cloning and UTF-8 without a host Blob or FileReader.
context.wx.request = (options) => {
  assert.equal(options.method, 'POST')
  assert.equal(options.header['X-HTTP-Method-Override'], 'PATCH')
  const value = JSON.parse(new TextDecoder().decode(options.data))
  assert.equal(value.display_name, 'Δ · العربية')
  queueMicrotask(() =>
    options.success({
      header: { 'Content-Type': 'application/json' },
      statusCode: 200,
      data: options.data,
    }),
  )
  return { abort() {} }
}
const result = await runtime
  .api()
  .PATCH('/api/v1/profile/me', { body: { display_name: 'Δ · العربية' } })
assert.equal(result.data.display_name, 'Δ · العربية')
context.wx.request = (options) => {
  assert.equal(options.data, undefined)
  queueMicrotask(() => options.success({ header: {}, statusCode: 204, data: new ArrayBuffer(0) }))
  return { abort() {} }
}
await runtime.api().POST('/api/v1/auth/sessions/revoke-others')
