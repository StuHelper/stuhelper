import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { checkWeappGlobals, runWeappModes } from './check-weapp-globals.mjs'
import { MINIPROGRAM_CODE_SPLITTING, MINIPROGRAM_GLOBAL_DEFINE } from './miniprogram-define.mjs'

function fixture(t, files) {
  const dist = mkdtempSync(join(tmpdir(), 'weapp-'))
  t.after(() => rmSync(dist, { recursive: true }))
  for (const [name, source] of Object.entries(files)) {
    const file = join(dist, name)
    mkdirSync(dirname(file), { recursive: true })
    writeFileSync(file, source)
  }
  return dist
}

test('the main package shares only display and content helpers on POSIX and Windows', () => {
  for (const separator of ['/', '\\']) {
    for (const file of ['display', 'content', 'textDiff', 'core-wasm', 'display.test']) {
      const path = ['project', 'packages', 'client-core', 'src', file + '.ts'].join(separator)
      const shared = MINIPROGRAM_CODE_SPLITTING.groups.some(group => group.test.test(path))
      assert.equal(shared, file === 'display' || file === 'content', path)
    }
  }
})

test('the WeChat preset qualifies both constructors and global', () => {
  assert.deepEqual(MINIPROGRAM_GLOBAL_DEFINE, {
    global: 'globalThis',
    URL: 'globalThis.URL',
    URLSearchParams: 'globalThis.URLSearchParams',
  })
})

for (const [expression, name, column] of [
  ['WebAssembly.instantiate()', 'WebAssembly', 1],
  ['typeof WebAssembly', 'WebAssembly', 8],
  ['new URL(path)', 'URL', 5],
  ['new URLSearchParams()', 'URLSearchParams', 5],
  ['const X = URL', 'URL', 11],
  ['const X = URLSearchParams', 'URLSearchParams', 11],
  ['URLSearchParams.prototype', 'URLSearchParams', 1],
  ['typeof URL', 'URL', 8],
  ['URL(path)', 'URL', 1],
  ['({ URL })', 'URL', 4],
  ['({ URLSearchParams })', 'URLSearchParams', 4],
  ['({ [URL]: 1 })', 'URL', 5],
  ['obj[URLSearchParams]', 'URLSearchParams', 5],
  ['({ URL: URL })', 'URL', 9],
  ['URL = value', 'URL', 1],
  ['function f(x = URL) { var URL }', 'URL', 16],
]) {
  test('rejects the free value in ' + expression, (t) => {
    const dist = fixture(t, {
      'app.js': 'function f(URL) {}\n{ let URLSearchParams }\n' + expression,
    })
    assert.throws(() => checkWeappGlobals(dist), {
      message: new RegExp('app\\.js:3:' + column + ' free ' + name + '\\b'),
    })
  })
}

test('installing a global property does not bind a local constructor', (t) => {
  const dist = fixture(t, {
    'app.js': `
      globalThis.URL = Polyfill
      Object.defineProperty(globalThis, 'URLSearchParams', { value: Params })
      new URL(path)
      const x = { URLSearchParams }
    `,
    'other.js': 'this.URL = Polyfill; URL()',
  })
  assert.throws(() => checkWeappGlobals(dist), /URL=2 URLSearchParams=1/)
})

test('keeps local values, declarations and non-computed names intact', (t) => {
  const dist = fixture(t, {
    'app.js': `
      // new URL(path)
      const self = function URL() { return URL }
      function parser() { class URLSearchParams {} return new URLSearchParams() }
      const text = "URLSearchParams.prototype"
      /* typeof URL */
      const obj = { URL: 1, URLSearchParams() {}, get URL() { return globalThis.URL } }
      const { URL: alias } = obj
      class Item { URL = globalThis.URLSearchParams; URLSearchParams() {} }
      function parse(URL, URLSearchParams) {
        return { URL, [URL]: new URLSearchParams(), URLSearchParams }
      }
      try {} catch (URL) { URL() }
      URL: while (false) break URL
      globalThis?.URLSearchParams
    `,
    'miniprogram_npm/core-js/index.js': `
      function init() {
        var URL = globalThis.URL, URLSearchParams = module.exports.URLSearchParams
        return [new URL(), URLSearchParams.prototype]
      }
    `,
    'subpackages/local.js':
      'const { URL, URLSearchParams } = globalThis; use({ URL, URLSearchParams })',
  })
  assert.deepEqual(checkWeappGlobals(dist), { files: 3, URL: 0, URLSearchParams: 0, WebAssembly: 0, asyncEdges: [] })
})

test('checks every chunk independently including npm, subpackages and unused dependencies', (t) => {
  const dist = fixture(t, {
    'app.js': 'var URL, URLSearchParams',
    'miniprogram_npm/core-js/index.js': 'URLSearchParams.prototype',
    'node_modules/openapi-fetch/index.js': 'new URLSearchParams()',
    'subpackages/pages/a.js': 'const a = URL',
    'weapp-vendors/b.js': '({ URL })',
    'ignored.txt': 'new URL()',
  })
  assert.throws(() => checkWeappGlobals(dist), (error) => {
    for (const location of [
      'miniprogram_npm/core-js/index.js:1:1 free URLSearchParams',
      'node_modules/openapi-fetch/index.js:1:5 free URLSearchParams',
      'subpackages/pages/a.js:1:11 free URL',
      'weapp-vendors/b.js:1:4 free URL',
    ]) assert(error.message.includes(location), error.message)
    assert.match(error.message, /URL=2 URLSearchParams=2/)
    return true
  })
})

test('fails on empty output, missing or empty entry points and syntax errors', (t) => {
  assert.throws(() => checkWeappGlobals(fixture(t, {})), /empty/)
  assert.throws(() => checkWeappGlobals(fixture(t, { 'other.js': 'foo()' })), /app\.js/)
  assert.throws(() => checkWeappGlobals(fixture(t, { 'app.js': '// nothing' })), /empty/)
  assert.throws(
    () => checkWeappGlobals(fixture(t, { 'app.js': 'App({})' }), ['pages/a.js']),
    /pages\/a\.js/,
  )
  const dist = fixture(t, { 'app.js': 'App({})', 'nested/bad.js': 'const x = ;' })
  assert.throws(() => checkWeappGlobals(dist), /nested\/bad\.js:1:11/)
})

test('isolates VMs and caches and shadows sync and async dependencies', async (t) => {
  const probe = `
    const values = [arguments.length, ...Array.from(arguments).slice(3)]
    try { values.push(URL) } catch (error) { values.push(error.name) }
    try { values.push(URLSearchParams) } catch (error) { values.push(error.name) }
    exports.values = values
  `
  const dist = fixture(t, {
    'app.js': probe + `
      globalThis.starts = (globalThis.starts || 0) + 1
      App({ values, sync: require('./sync.js'), async onLaunch() {
        return require.async('./sub/lazy.js')
      } })
    `,
    'sync.js': probe,
    'sub/lazy.js': probe + "exports.sync = require('../sync.js')",
  })
  const absent = 'ReferenceError'
  const expected = {
    control: [3, absent, absent],
    URL: [4, undefined, undefined, absent],
    URLSearchParams: [4, undefined, absent, undefined],
    'URL+URLSearchParams': [5, undefined, undefined, undefined, undefined],
  }
  const modes = []
  const seen = new Set()
  await runWeappModes(dist, async ({ mode, context, modules, app, load }) => {
    modes.push(mode)
    assert.equal(context.starts, 1)
    assert.equal(context.WebAssembly, undefined)
    assert.equal(typeof context.WXWebAssembly.instantiate, 'function')
    for (const name of ['URL', 'URLSearchParams', 'fetch', 'Blob', 'FileReader']) {
      assert.equal(name in context, false)
    }
    assert(!seen.has(app.sync))
    seen.add(app.sync)
    const lazy = await app.onLaunch()
    assert.equal(lazy.sync, app.sync)
    assert.equal(load(join(dist, 'sub/lazy.js')), lazy)
    assert.equal(modules.size, 3)
    for (const chunk of [app, app.sync, lazy]) assert.deepEqual([...chunk.values], expected[mode])
  }, ['sub/'])
  assert.deepEqual(modes, Object.keys(expected))
})

test('synchronous subpackage dependencies still fail', async (t) => {
  const dist = fixture(t, { 'app.js': "require('./sub/a.js')", 'sub/a.js': 'module.exports = {}' })
  await assert.rejects(
    runWeappModes(dist, () => {}, ['sub/']),
    /app\.js synchronously requires sub\/a\.js/,
  )
})

test('audits literal require.async edges even in non-entry chunks', (t) => {
  const dist = fixture(t, {
    'app.js': 'App({})',
    'sub/lazy.js': "require.async('../feature/loader.js')",
  })
  assert.deepEqual(checkWeappGlobals(dist).asyncEdges, [['sub/lazy.js', '../feature/loader.js']])
  writeFileSync(join(dist, 'sub/lazy.js'), 'require.async(moduleName)')
  assert.throws(() => checkWeappGlobals(dist), /literal relative path/)
})

test('module loading retries failed reads and compilation while preserving cycles', async t => {
  const dist = fixture(t, {
    'app.js': 'App({onLaunch(){}})',
    'a.js': "exports.ready=true; exports.b=require('./b.js')",
    'b.js': "exports.a=require('./a.js')",
  })
  await runWeappModes(dist, async ({ mode, modules, load }) => {
    const path = join(dist, mode + '.js')
    for (let attempt = 0; attempt < 2; attempt++) {
      assert.throws(() => load(path), /ENOENT/)
      assert(!modules.has(path))
    }
    writeFileSync(path, 'const broken = ;')
    assert.throws(() => load(path), /Unexpected token/)
    assert(!modules.has(path))
    writeFileSync(path, 'exports.fixed = true')
    assert(load(path).fixed)
    const a = load(join(dist, 'a.js'))
    assert.equal(a.b.a, a)
  })
})

test('async edge audit distinguishes host require from lexical bindings', t => {
  const dist = fixture(t, { 'app.js': "function f(require){require.async(path)}; require['async']('./feature.js')" })
  assert.deepEqual(checkWeappGlobals(dist).asyncEdges, [['app.js', './feature.js']])
  for (const code of ["const {async: later}=require; later('./feature.js')", "const key='async'; require[key]('./feature.js')"]) {
    writeFileSync(join(dist, 'app.js'), code)
    assert.throws(() => checkWeappGlobals(dist), /cannot be audited/)
  }
})
