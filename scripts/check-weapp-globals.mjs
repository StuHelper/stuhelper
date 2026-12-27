import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { createContext, runInContext } from 'node:vm'
import ts from 'typescript'

const compilerOptions = {
  target: ts.ScriptTarget.Latest,
  moduleDetection: ts.ModuleDetectionKind.Force,
  noLib: true,
  types: [],
  allowJs: true,
  noResolve: true,
}

// JS property writes such as globalThis.URL = polyfill and this.URL = polyfill
// can create TypeScript symbols. Only lexical declarations bind a free name.
function isBinding(declaration) {
  return (
    ts.isVariableDeclaration(declaration) ||
    ts.isParameter(declaration) ||
    ts.isBindingElement(declaration) ||
    ts.isFunctionDeclaration(declaration) ||
    ts.isFunctionExpression(declaration) ||
    ts.isClassLike(declaration) ||
    ts.isImportClause(declaration) ||
    ts.isImportSpecifier(declaration) ||
    ts.isNamespaceImport(declaration)
  )
}

function isFreeValue(node, checker) {
  const parent = node.parent
  // A shorthand declares a property even when its value has no binding.
  const shorthand = ts.isShorthandPropertyAssignment(parent) && parent.name === node
  if (ts.isExportSpecifier(parent)) {
    if (parent.parent.parent.moduleSpecifier || (parent.propertyName ?? parent.name) !== node)
      return false
  } else if (
    !shorthand &&
    (parent.name === node || parent.propertyName === node || parent.label === node)
  ) {
    return false
  }
  const symbol = shorthand
    ? checker.getShorthandAssignmentValueSymbol(parent)
    : checker.resolveName(node.text, node, ts.SymbolFlags.Value, true)
  return !symbol?.declarations?.some(isBinding)
}

// Each chunk is its own CommonJS scope. Never share a Program across files,
// even for scripts that contain no imports or exports.
export function checkWeappGlobals(dist, entries = []) {
  const files = readdirSync(dist, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile() && entry.name.endsWith('.js'))
    .map((entry) => relative(dist, join(entry.parentPath, entry.name)))
    .sort()
  assert(files.length, 'empty WeChat JS output')
  const required = new Set(['app.js', ...entries])
  for (const name of required) assert(files.includes(name), name + ':1:1 missing entry')

  const errors = []
  const counts = { files: files.length, URL: 0, URLSearchParams: 0 }
  for (const name of files) {
    const file = join(dist, name)
    const program = ts.createProgram([file], compilerOptions)
    const source = program.getSourceFile(file)
    assert(source, name + ':1:1 cannot read JavaScript')
    function report(position, message) {
      const { line, character } = source.getLineAndCharacterOfPosition(position)
      errors.push(`${name}:${line + 1}:${character + 1} ${message}`)
    }
    for (const diagnostic of program.getSyntacticDiagnostics(source))
      report(diagnostic.start, ts.flattenDiagnosticMessageText(diagnostic.messageText, '\n'))
    if (required.has(name) && !source.statements.length) report(0, 'empty entry')

    const checker = program.getTypeChecker()
    function visit(node) {
      if (
        ts.isIdentifier(node) &&
        (node.text === 'URL' || node.text === 'URLSearchParams') &&
        isFreeValue(node, checker)
      ) {
        counts[node.text]++
        report(node.getStart(source), 'free ' + node.text)
      }
      ts.forEachChild(node, visit)
    }
    visit(source)
  }
  const summary =
    `WeChat AST ${counts.files} JS files, free URL=${counts.URL} ` +
    `URLSearchParams=${counts.URLSearchParams}`
  if (errors.length) throw new Error([summary, ...errors].join('\n'))
  console.log(summary)
  return counts
}

// The callback receives a registered App before onLaunch. Pass subpackage root
// prefixes (with trailing slashes) to enforce synchronous import boundaries.
export async function runWeappModes(dist, check, subpackages = []) {
  for (const shadows of [[], ['URL'], ['URLSearchParams'], ['URL', 'URLSearchParams']]) {
    const mode = shadows.join('+') || 'control'
    const parameters = ['require', 'module', 'exports', ...shadows].join(',')
    const modules = new Map()
    let app
    const context = createContext({
      App(value) {
        app = value
      },
      Page() {},
      Component() {},
      wx: {
        getStorageSync() {
          return ''
        },
        setStorageSync() {},
        removeStorageSync() {},
        getDeviceInfo() {
          return { platform: 'android' }
        },
      },
      console,
      setTimeout,
      clearTimeout,
      setInterval,
      clearInterval,
    })
    function load(path) {
      const file = resolve(path)
      if (modules.has(file)) return modules.get(file).exports
      const module = { exports: {} }
      modules.set(file, module)
      const require = (path) => {
        const dependency = resolve(dirname(file), path)
        const target = relative(dist, dependency)
        const subpackage = subpackages.find((prefix) => target.startsWith(prefix))
        assert(
          !subpackage || relative(dist, file).startsWith(subpackage),
          relative(dist, file) + ' synchronously requires ' + target,
        )
        return load(dependency)
      }
      require.async = async (path) => load(resolve(dirname(file), path))
      const source = readFileSync(file, 'utf8')
      const fn = runInContext(`(function(${parameters}){${source}\n})`, context, { filename: file })
      fn(require, module, module.exports, ...shadows.map(() => undefined))
      return module.exports
    }
    load(join(dist, 'app.js'))
    assert.equal(typeof app.onLaunch, 'function')
    await check({ mode, context, modules, app, load })
  }
}

// Only the WeChat bridge is simulated. Requests still pass through the emitted
// openapi-fetch serializers, bearer client and WeChat transport.
function serve(wx, respond) {
  wx.request = (options) => {
    const [statusCode, body] = respond(options, new URL(options.url))
    const data = body === undefined
      ? new ArrayBuffer(0)
      : new TextEncoder().encode(JSON.stringify(body)).buffer
    queueMicrotask(() =>
      options.success({ statusCode, header: { 'Content-Type': 'application/json' }, data }),
    )
    return { abort() {} }
  }
}

const schools = '/api/v1/schools'
const capabilities = '/api/v1/system/capabilities'
const refresh = '/api/v1/auth/tokens/refresh'

async function launch(app, wx, runtime, enabled) {
  const requests = []
  const origins = new Set()
  serve(wx, ({ method }, url) => {
    origins.add(url.origin)
    requests.push(method + ' ' + url.pathname)
    if (url.pathname === schools) return [200, [{ slug: 'east', name: 'East', status: 'active' }]]
    if (url.pathname === capabilities) return [200, { enabled }]
    assert.fail('Unexpected startup request ' + url.pathname)
  })
  await app.onLaunch()
  // The public chunk keeps boot.ready private. A real screen awaits it before
  // running its load handler, and renders an error if the promise rejects.
  const page = await new Promise((resolve, reject) => {
    const screen = runtime.screen('discover', () => ({ load: () => resolve(screen) }))
    screen.setData = ({ error }) => {
      if (error) reject(new Error('WeChat boot failed: ' + error))
    }
    screen.onLoad({})
    screen.onShow()
  })
  assert.deepEqual(requests.sort(), ['GET ' + schools, 'GET ' + capabilities])
  assert.equal(runtime.session.school, 'east')
  assert.deepEqual([...runtime.session.capabilities], enabled)
  assert.equal(origins.size, 1)
  return { page, origin: [...origins][0] }
}

async function checkSerialization(context, runtime) {
  const { wx } = context
  const q = 'a b + العربية'
  const display_name = 'Δ · العربية'
  let navigation
  wx.navigateTo = ({ url }) => {
    navigation = url
  }
  runtime.go('auth', { q })
  assert.equal(navigation, '/pages/auth?q=' + encodeURIComponent(q) + '&school=east')
  assert.equal(new context.URL(navigation, 'https://example.test').searchParams.get('q'), q)

  serve(wx, ({ method, header, data }, url) => {
    if (url.pathname === '/api/v1/search') {
      assert.equal(method, 'GET')
      assert.equal(url.searchParams.get('q'), q)
      return [200, { q: url.searchParams.get('q') }]
    }
    assert.equal(method, 'POST')
    if (url.pathname === '/api/v1/auth/sessions/revoke-others') {
      assert.equal(data, undefined)
      return [204]
    }
    const body = new TextDecoder().decode(data)
    if (url.pathname === '/api/v1/profile/me') {
      assert.equal(header['X-HTTP-Method-Override'], 'PATCH')
      assert.deepEqual(JSON.parse(body), { display_name })
      return [200, JSON.parse(body)]
    }
    assert.equal(url.pathname, '/api/v1/auth/tokens/exchange')
    assert.equal(header['content-type'], 'application/x-www-form-urlencoded')
    assert.equal(body, 'q=' + encodeURIComponent(q).replaceAll('%20', '+'))
    return [200, { q: new context.URLSearchParams(body).get('q') }]
  })
  const api = runtime.api()
  const search = await api.GET('/api/v1/search', { params: { query: { q } } })
  assert.equal(search.data.q, q)
  const profile = await api.PATCH('/api/v1/profile/me', { body: { display_name } })
  assert.equal(profile.data.display_name, display_name)
  const form = await api.POST('/api/v1/auth/tokens/exchange', {
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: { q },
  })
  assert.equal(form.data.q, q)
  await api.POST('/api/v1/auth/sessions/revoke-others')
}

async function checkFiles(wx, runtime, view, origin) {
  const { files, signal } = view
  const archive = '/api/v1/schools/east/resources/packages/bundle/download'
  const ticket = archive + '?ticket=ok'
  const preview = '/api/v1/admin/resources/versions/a/files/b/preview'
  const downloads = []
  wx.downloadFile = ({ url, header, success, complete }) => {
    downloads.push(url)
    assert.equal(header.Authorization, 'Bearer old')
    queueMicrotask(() => {
      success({ statusCode: 200, tempFilePath: 'temp' })
      complete()
    })
    return { abort() {} }
  }
  wx.getFileSystemManager = () => ({ unlink() {} })
  wx.shareFileMessage = ({ fileName }) => assert.equal(fileName, 'StuHelper.zip')
  await files.archive(ticket, 'east', 'bundle')
  const image = await files.open(preview, 'image/png', 1, { inline: true })
  assert.equal(image.image, 'temp')
  assert.deepEqual(downloads, [origin + ticket, origin + preview])

  const base = new URL(origin)
  const protocol = base.protocol === 'https:' ? 'http:' : 'https:'
  const port = base.port === '8443' ? '9443' : '8443'
  const foreign = [
    'https://other.invalid',
    protocol + '//' + base.host,
    base.protocol + '//' + base.hostname + ':' + port,
  ]
  const invalid = { status: 400, code: 'invalid' }
  const requests = []
  serve(wx, (_, url) => {
    requests.push(url.pathname)
    return [200, {}]
  })
  for (const baseUrl of foreign) {
    await assert.rejects(runtime.api().GET(schools, { baseUrl }), /Cross-origin API request/)
    await assert.rejects(files.archive(baseUrl + ticket, 'east', 'bundle'), invalid)
  }
  for (const path of [
    ...foreign.map((url) => url + preview),
    preview.replace('/files/', '/other/'),
    preview.replace('/files/', '/extra/../files/'),
    preview + '?ticket=x',
    preview + '#fragment',
  ]) {
    await assert.rejects(files.open(path, 'image/png', 1), invalid)
    await assert.rejects(runtime.http.preview(path, signal), invalid)
  }
  const resource = '/api/v1/resources/a/files/b/download'
  for (const query of ['?wrong=x', '?ticket=x&ticket=y', '?ticket=x&extra=y']) {
    await assert.rejects(files.open(resource + query, 'image/png', 1), invalid)
  }
  for (const path of [
    archive,
    archive + '?ticket=',
    archive + '?wrong=x',
    ticket + '&ticket=y',
    ticket + '&extra=x',
    ticket + '#fragment',
    ticket.replace('/east/', '/west/'),
    ticket.replace('/bundle/', '/other/'),
  ]) {
    await assert.rejects(files.archive(path, 'east', 'bundle'), invalid)
  }
  assert.equal(downloads.length, 2)
  assert.deepEqual(requests, [])
  // The shared HTTP preview must also reach transport for a valid path.
  // Reject the JSON response as an unsupported file before constructing Blob.
  await assert.rejects(runtime.http.preview(preview, signal), { status: 415 })
  assert.deepEqual(requests, [preview])
}

async function checkRefresh(wx, runtime) {
  const { session } = runtime
  const attempts = []
  serve(wx, ({ method, header, data }, url) => {
    attempts.push([url.pathname, header.authorization])
    if (url.pathname === refresh) {
      assert.equal(method, 'POST')
      assert.deepEqual(JSON.parse(new TextDecoder().decode(data)), { refresh_token: 'rotate' })
      return [200, { access_token: 'fresh', refresh_token: 'rotated' }]
    }
    if (header.authorization === 'Bearer old') return [401, { code: 'unauthorized' }]
    return [200, { ok: true }]
  })
  const reads = [schools, capabilities]
  const results = await Promise.all(reads.map((path) => runtime.api().GET(path)))
  for (const result of results) assert.equal(result.data.ok, true)
  assert.deepEqual(attempts, [
    ...reads.map((path) => [path, 'Bearer old']),
    [refresh, 'Bearer old'],
    ...reads.map((path) => [path, 'Bearer fresh']),
  ])
  assert.equal(session.refresh, 'rotated')

  const denied = []
  serve(wx, (_, url) => {
    denied.push(url.pathname)
    return [401, { code: 'unauthorized' }]
  })
  const unauthorized = { status: 401, code: 'unauthorized' }
  await assert.rejects(runtime.api().GET(schools), unauthorized)
  assert.deepEqual(denied, [schools, refresh])
  assert.equal(session.access, '')
  assert.equal(session.refresh, '')

  // Even with a refresh credential, a token endpoint must never refresh itself.
  session.refresh = 'expired'
  const revoke = '/api/v1/auth/tokens/revoke'
  await assert.rejects(
    runtime.api().POST(revoke, { body: { refresh_token: session.refresh } }),
    unauthorized,
  )
  assert.deepEqual(denied, [schools, refresh, revoke])
  assert.equal(session.access, '')
  assert.equal(session.refresh, '')
}

// For split bundles, collect screen, api, go, session and http from their
// respective module exports. The probe runs once per VM and owns onLaunch.
export async function checkWeappRuntime({ app, context }, runtime, enabled = ['catalog']) {
  const { wx } = context
  const { page, origin } = await launch(app, wx, runtime, enabled)
  assert.equal(typeof context.URL, 'function')
  assert.equal(typeof context.URLSearchParams, 'function')
  await checkSerialization(context, runtime)
  Object.assign(runtime.session, { access: 'old', refresh: 'rotate' })
  await checkFiles(wx, runtime, page.context, origin)
  page.onUnload()
  await checkRefresh(wx, runtime)
}
