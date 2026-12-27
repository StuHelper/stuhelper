import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { checkWeappGlobals, checkWeappRuntime, createWXWebAssembly, runWeappModes } from './check-weapp-globals.mjs'
import { assertAppJsonRendererConstraints, collectMiniProgramPagePackages, validateMiniProgramRenderers } from './check-mobile-spec.mjs'
import { checkPageRenderer, checkWxml, checkWxss } from './miniprogram-rendering.mjs'
import { tiers } from './i18n-diff.mjs'

const root = fileURLToPath(new URL('../apps/miniprogram/', import.meta.url))
const dist = join(root, 'dist')
const read = (file) => readFileSync(file, 'utf8')
const app = JSON.parse(read(join(dist, 'app.json')))
const subpackages = app.subPackages.map((p) => p.root + '/')
const spec = JSON.parse(read(join(root, '../../spec/mobile/wasm.json'))).miniprogram.modules[0]
const manifest = JSON.parse(read(join(root, '../../target/stuhelper-wasm/core-wasm.manifest.json')))
const wasmFile = spec.packageAssetPath.slice(1)
const assets = { [spec.packageAssetPath]: { ...spec, ...manifest } }
const binaries = []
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
    const binary = /\.wasm(?:\.br)?$/i.test(path)
    const source = binary ? '' : read(file)
    assert(!/wevu/i.test(path) && !/wevu/i.test(source), file + ' uses a non-native framework')
    if (path.startsWith('..')) continue
    const size = statSync(file).size
    total += size
    if (binary) binaries.push(path)
    if (path.endsWith('.js')) assert.doesNotMatch(source, /data:application\/wasm|AGFzbQEAAA/)
    if (!subpackages.some((prefix) => path.startsWith(prefix))) {
      assert(!binary, 'main package cannot contain WASM')
      if (path.endsWith('.js')) {
        assert.doesNotMatch(source, /WXWebAssembly|sh_core_|core-wasm|createCoreWasmClient/)
      }
      main += size
    }
  }
}
scan(root)
assert.deepEqual(binaries, [wasmFile])
const size = statSync(join(dist, wasmFile)).size
assert(size > 0 && size <= 32 * 1024 && size <= spec.maxCompressedBytes)
assert.equal(size, manifest.compressedBytes)
assert.equal(manifest.abiVersion, spec.abiVersion)
assert.equal(manifest.moduleId, spec.id)
const project = JSON.parse(read(join(root, 'project.config.json')))
assert(project.packOptions.include.some((item) => item.type === 'file' && item.value === wasmFile))
console.log('WASM main=0 B,', wasmFile, size, 'bytes')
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
const renderers = JSON.parse(read(join(root, '../../spec/mobile/renderers.json')))
const srcRoot = join(root, 'src')
for (const name of readdirSync(srcRoot, { recursive: true })) {
  const path = join(srcRoot, name)
  if (name.endsWith('.wxml')) checkWxml(read(path), name)
  if (name.endsWith('.ts') && !name.endsWith('.test.ts')) {
    if (name !== 'runtime/scroll-host.ts') assert.doesNotMatch(read(path), /wx\.(pageScrollTo|stopPullDownRefresh)\b/, name + ' bypasses ScrollHost')
    assert.doesNotMatch(read(path), /\bstyleIsolation\s*:/, name + ' must declare styleIsolation in JSON')
  }
}
const runtimeSource = read(join(srcRoot, 'runtime/page.ts'))
assert.match(runtimeSource, /new ScrollHost\(/)
for (const method of ['readPosition', 'restorePosition', 'scrollToTop', 'startRefresh', 'requestNextPage'])
  assert(runtimeSource.includes('.scroll.' + method + '('), 'missing ScrollHost.' + method)
assert.match(read(join(srcRoot, 'subpackages/wiki/page.ts')), /v\.scroll\.revealAnchor\(/)
assert.match(read(join(srcRoot, 'pages/catalog.ts')), /v\.scroll\.restorePosition\(/)
for (const entry of renderers.pages)
  assert.match(read(join(srcRoot, entry.path + '.ts')), /\bscreen\s*\(/, entry.path + ' must use screen()')

const componentPath = (name) => '/components/' + name + '/index'
for (const [file, manifest] of [
  ['src/app.json', JSON.parse(read(join(root, 'src/app.json')))],
  ['dist/app.json', app],
]) {
  assertAppJsonRendererConstraints(manifest, file)
  assert(!Object.hasOwn(manifest, 'disableABTest'), file + ' must not set global disableABTest')
  const base = dirname(join(root, file))
  const config = (path) => JSON.parse(read(join(base, path + '.json')))
  validateMiniProgramRenderers(renderers, collectMiniProgramPagePackages(manifest),
    manifest.renderer, config, file, 'page manifest drift')
  checkWxss(read(join(base, 'app.wxss')), file + ' global stylesheet')
  for (const entry of renderers.pages) {
    const path = join(base, entry.path)
    const settings = config(entry.path)
    checkPageRenderer(settings, entry, checkWxml(read(path + '.wxml'), path),
      tabs.includes(entry.path), renderers.skylineTdesignAllowlist)
    if (settings.renderer === 'skyline' && existsSync(path + '.wxss')) {
      checkWxss(read(path + '.wxss'), path + '.wxss')
    }
  }
  const core = manifest.subPackages.find((pkg) => pkg.root === spec.subpackageRoot)
  assert.deepEqual(core?.pages, [])
  assert(!core.independent)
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
const { asyncEdges } = checkWeappGlobals(dist, ['common.js', ...entries])
assert.deepEqual(asyncEdges.sort(), [
  ...tiers.user.slice(1).map((locale) => ['common.js', './subpackages/locales/' + locale + '.js']),
  ['subpackages/wiki/common.js', '../core-wasm/loader.js'],
 ['subpackages/resources/upload.js', '../core-wasm/loader.js'],
].sort())
const failedLoads = new Set()
const options = {
  wasm: { assets },
  beforeRequireAsync(target, mode) {
    if (target === spec.loaderPath && !failedLoads.has(mode)) {
      failedLoads.add(mode)
      throw new Error('offline')
    }
  },
}
await runWeappModes(dist, async (vm) => {
  const { mode, load, modules } = vm
  const runtime = load(join(dist, 'common.js'))
  await checkWeappRuntime(vm, runtime)
  assert.deepEqual(vm.instantiations, [])
  assert.deepEqual(vm.asyncLoads, [])
  assert.equal(vm.context.WebAssembly, undefined)
  for (const entry of entries) load(join(dist, entry))
  assert.equal(runtime.ui.loadedLocale, 'zh-CN')
  assert(![...modules.keys()].some((file) => file.includes('/subpackages/locales/')))
  await checkWikiWasm(vm, runtime)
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
    `WeChat VM [${mode}] startup, components, locales, navigation, UTF-8, form, 401, files and WASM matrix OK`,
  )
}, subpackages, options)

// Exercise the emitted screen and its own request, cancellation and retry paths.
async function checkWikiWasm(vm, runtime) {
  const { context, loadedPackages, asyncLoads, instantiations } = vm
  const host = context.WXWebAssembly
  const asset = spec.packageAssetPath
  await assert.rejects(host.instantiate(asset, {}), /not loaded/)
  assert(!loadedPackages.has(spec.subpackageRoot))
  const config = vm.pages.get('wikiPage')
  assert(config)
  Object.assign(runtime.session, {
    access: 'test', school: 'east', capabilities: ['wiki', 'favorites'],
    principal: { id: 'member', permissions: [], grants: [] },
  })
  const nodes = [
    { type: 'document', index: 0, parent_index: -1 },
    { type: 'heading', index: 1, parent_index: 0, level: 2, anchor: 'intro' },
    { type: 'text', index: 2, parent_index: 1, text: 'Title' },
  ]
  const article = {
    school: 'east', short_code: '1234567890', id: 'entry',
    revision: { id: 'r', title: 'Article', version_no: 1, published_at: '2026-01-01T00:00:00Z', summary: '' },
    section: { id: 'section', slug: 'guide', names: {} },
    breadcrumbs: [], protection: 'open', nodes, toc: [{ anchor: 'intro' }], images: [], resolved_links: [],
  }
  vm.serve((_, url) => [200, url.pathname.endsWith('/1234567890') ? article : { items: [] }])
  function open() {
    const { promise, resolve, reject } = Promise.withResolvers()
    const state = {}
    const page = {
      ...config,
      setData(patch, ready) {
        Object.assign(state, patch)
        ready?.()
      },
      perform(action) {
        return config.perform.call(this, action).then(resolve, reject)
      },
    }
    page.onLoad({ school: 'east', code: article.short_code })
    page.onShow()
    return { page, state, finished: promise }
  }
  async function checkPage(expectSuccess) {
    const { page, state, finished } = open()
    await finished
    assert.equal(state.loadState, expectSuccess ? 'ready' : 'error')
    assert.equal(state['model.blocks'].length, expectSuccess ? 1 : 0)
    if (expectSuccess) assert.equal(state['model.toc'][0].text, 'Title')
    else assert(state.error && !state['model.title'])
    page.onUnload()
    assert.equal(page.context, undefined)
  }

  await checkPage(false)
  assert.deepEqual(asyncLoads, [spec.loaderPath])
  assert.equal(instantiations.length, 0)
  assert(!loadedPackages.has(spec.subpackageRoot))
  await Promise.all([checkPage(true), checkPage(true)])
  assert.deepEqual(asyncLoads, [spec.loaderPath, spec.loaderPath])
  assert.deepEqual(instantiations, [asset])
  const loader = vm.load(join(dist, spec.loaderPath))
  const real = await loader.loadCoreWasm()
  assert.equal(real.activeAllocations(), 0)
  for (let i = 0; i < 5; i++) {
    await checkPage(true)
    assert.equal(real.activeAllocations(), 0)
  }

  // All failures must leave the page empty, with the rejected singleton cleared.
  loader.resetCoreWasmLoader()
  const makeHost = (options) => createWXWebAssembly(dist, { loadedPackages, assets, ...options })
  for (const failed of [
    undefined,
    {},
    makeHost({ beforeInstantiate() { throw new Error('policy blocked') } }),
    makeHost({ transformBytes: () => Buffer.from('broken') }),
    makeHost({ transformBytes: () => Buffer.alloc(spec.maxCompressedBytes + 1) }),
    makeHost({ transformInstance: (instance) => ({
      exports: { ...instance.exports, sh_core_abi_version: () => 99 },
    }) }),
  ]) {
    context.WXWebAssembly = failed
    await checkPage(false)
  }
  context.WXWebAssembly = makeHost({ returnShape: 'raw' })
  await checkPage(true)
  const client = await loader.loadCoreWasm()
  assert.notEqual(client, real)
  assert.throws(() => client.indexWiki([{ ...nodes[0], type: 'text' }]), { code: 5 })
  assert.throws(() => client.indexWiki(Array(20001).fill(nodes[0])), { code: 3 })
  assert.equal(client.activeAllocations(), 0)

  loader.resetCoreWasmLoader()
  const started = Promise.withResolvers()
  const resume = Promise.withResolvers()
  context.WXWebAssembly = makeHost({
    beforeInstantiate() { started.resolve(); return resume.promise },
  })
  const late = open()
  await started.promise
  late.page.onUnload()
  resume.resolve()
  await late.finished
  assert.equal(late.state['model.blocks'].length, 0)
  assert.equal(late.page.context, undefined)
  assert.equal((await loader.loadCoreWasm()).activeAllocations(), 0)
  context.WXWebAssembly = host
}
