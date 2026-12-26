import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import ts from 'typescript-eslint'
import { parseForESLint } from 'vue-eslint-parser'
import { diff, read, root, tiers } from './i18n-diff.mjs'

// Preserve quoted CSS content, including escaped quotes and comment markers.
function stripCSS(text) {
  return text.replace(
    /"(?:\\[\s\S]|[^"\\])*"|'(?:\\[\s\S]|[^'\\])*'|\/\*[\s\S]*?\*\//g,
    (part) => (part.startsWith('/*') ? ' ' : part),
  )
}

export function stripComments(text, filePath = 'source.ts') {
  if (filePath.endsWith('.dart')) {
    // Keep raw/multiline strings and URL or comment markers inside literals.
    return text.replace(/r"""[\s\S]*?"""|r'''[\s\S]*?'''|r"[^"\n]*"|r'[^'\n]*'|("""|'{3})[\s\S]*?\1|"(?:\\[\s\S]|[^"\\])*"|'(?:\\[\s\S]|[^'\\])*'|\/\*[\s\S]*?\*\/|\/\/[^\n]*/g,
      part => part.startsWith('/') ? ' ' : part)
  }
  if (filePath.endsWith('.wxml')) return text.replace(/<!--[\s\S]*?-->/g, ' ')
  if (/\.(?:wxss|css)$/.test(filePath)) return stripCSS(text)
  const options = { filePath, sourceType: 'module', comment: true, range: true }
  // Use the same parsers as ESLint. Regexes cannot distinguish JS comments
  // from regular expressions, template interpolations or URLs in strings.
  const edits = []
  if (/\.(vue|html)$/.test(filePath)) {
    const html = filePath.endsWith('.html')
    const { ast, services } = parseForESLint(text, { ...options, parser: html ? false : ts.parser })
    const fragment = services.getDocumentFragment()
    edits.push(...ast.comments, ...fragment.comments)
    // In HTML, scripts and styles can be nested under head or body. Vue's
    // top-level scripts are already covered by the script AST above.
    function visit(node) {
      if (!node.endTag) return
      if (html && node.name === 'script') {
        const type = node.startTag.attributes.find((a) => a.key.name === 'type')?.value?.value
        if (type && !/^(?:module|(?:text|application)\/(?:java|ecma)script)$/i.test(type)) return
      }
      if (node.name === 'style' || (html && node.name === 'script')) {
        const range = [node.startTag.range[1], node.endTag.range[0]]
        const body = text.slice(...range)
        const replacement = node.name === 'style' ? stripCSS(body) : stripComments(body, 'inline.js')
        edits.push({ range, replacement })
      } else {
        node.children.forEach(visit)
      }
    }
    fragment.children.forEach(visit)
  } else {
    edits.push(...ts.parser.parseForESLint(text, options).ast.comments)
  }
  let result = ''
  let offset = 0
  edits.sort((a, b) => a.range[0] - b.range[0])
  for (const { range: [start, end], replacement = ' ' } of edits) {
    if (start < offset) continue
    result += text.slice(offset, start) + replacement
    offset = end
  }
  return result + text.slice(offset)
}

export function extractStaticKeys(source) {
  const keys = new Set()
  // A metadata field starts an argument or property, unlike the middle of a ternary.
  const pattern = /(?:\b(?:msg|i18n)\s*\[|\b(?:t|tr)\s*\(|\$t\s*\(|(?:^|[({,])\s*(?:titleKey|title|tab|shortcut|label)\s*:)\s*(['"`])([\w.-]+)\1/g
  for (const [, , key] of source.matchAll(pattern)) {
    if (!key.endsWith('.')) keys.add(key)
  }
  // Flutter stores module labels in maps and passes the selected key to tr().
  for (const [, , key] of source.matchAll(/(['"`])(quick\.modules\.[\w-]+)\1/g)) keys.add(key)
  return keys
}

export function checkBareHan(text, path) {
  const source = stripComments(text, path)
  assert(!/\p{Script=Han}/u.test(source), path + ' contains untranslated text')
  return source
}

export function* scanSources(dir) {
  for (const file of readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', 'dist', 'generated'].includes(file.name)) continue
    const path = dir + '/' + file.name
    if (dir === 'apps/native' && file.name !== 'lib') continue
    if (file.isDirectory()) yield* scanSources(path)
    else if (path.startsWith('apps/native/lib/') && path.endsWith('.dart') && !/\.(?:g|gen)\.dart$/.test(path)) {
      const source = checkBareHan(readFileSync(path, 'utf8'), path)
      yield { path, keys: extractStaticKeys(source) }
    }
    else if (/\.(?:vue|[mc]?[jt]sx?|html|css|wxml|wxss)$/.test(file.name) && !file.name.includes('.test.')) {
      const source = checkBareHan(readFileSync(path, 'utf8'), path)
      if (!path.endsWith('.css')) yield { path, keys: extractStaticKeys(source) }
    }
  }
}

const dictionaries = (path) => readdirSync(path).filter((f) => f.endsWith('.json')).sort()

function localeBundle(path, domains = dictionaries(path)) {
  assert(domains.length, 'No dictionaries in ' + path)
  assert.deepEqual(readdirSync(path).sort(), domains, path)
  const bundle = Object.create(null)
  for (const file of domains) {
    for (const [key, value] of Object.entries(read(path + '/' + file))) {
      assert(typeof value === 'string' && value.trim() && !Object.hasOwn(bundle, key), path + ' ' + key)
      bundle[key] = value
    }
  }
  return bundle
}

export function localeKeys(path, domains) {
  return new Set(Object.keys(localeBundle(path, domains)))
}

// Only exact brand names, standardized abbreviations and units can stand alone.
// A token inside a sentence never exempts the rest of that sentence.
const invariantTokens = new Set([
  'StuHelper', 'OAuth', 'OIDC', 'PKCE', 'UUID', 'CSV', 'ICS', 'JSON', 'ZIP', 'PDF',
  'URL', 'API', 'HTTP', 'HTTPS', 'SMTP', 'IMAP', 'TTL', 'RPM', 'SHA-256', 'UTC',
  'GB', 'GiB', 'MiB', 'KiB', 'ID', 'OK', 'BUAA', 'BIT', 'HIT',
])
// Single words with the same spelling and meaning in the translated UI.
const cognates = {
  'es-ES': new Set(['General', 'Manual']),
  'fr-FR': new Set([
    'Correction', 'Description', 'Discipline', 'Image', 'Interactions', 'Module',
    'Notifications', 'Points', 'Source', 'Suggestion',
  ]),
}
const scripts = {
  'ja-JP': /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}]/u,
  'ko-KR': /\p{Script=Hangul}/u,
  'ru-RU': /\p{Script=Cyrillic}/u,
  'ar-EG': /\p{Script=Arabic}/u,
}

function words(text) {
  return text.normalize('NFKC').replace(/\{[\w.-]+\}/g, ' ').match(/\p{L}[\p{L}\p{M}\d]*(?:-\d+)?/gu) ?? []
}

export function checkBareEnglish(locale, bundle, english, path = locale, extraTokens = new Set()) {
  if (locale === 'en-US' || locale === 'zh-CN') return
  const script = scripts[locale]
  assert(script || cognates[locale], 'No language check for ' + locale)
  for (const [key, value] of Object.entries(bundle)) {
    const tokens = words(value)
    if (tokens.every((token) => invariantTokens.has(token) || extraTokens.has(token))) continue
    if (tokens.length === 1 && cognates[locale]?.has(tokens[0])) continue
    const label = tokens.join(' ')
    const reference = english[key]
    assert(typeof reference === 'string', 'en-US missing ' + key)
    const unchanged = label.toLowerCase() === words(reference).join(' ').toLowerCase()
    assert(!unchanged && (!script || script.test(label)), path + ': untranslated English in ' + key)
  }
}

// The overview cards and client filters share the server's module identifiers.
function moderationModules(moderation) {
  const prefix = 'page.moderation.modules.'
  const modules = moderation.filter((key) => key.startsWith(prefix))
  assert(modules.length, 'No moderation modules exported')
  return modules.map((key) => key.slice(prefix.length))
}

export function quickModuleKeys(moderation) {
  return moderationModules(moderation).map((name) => 'quick.modules.' + name)
}

export function checkStaticKeys(sources, keys, locale) {
  for (const source of sources) {
    for (const key of source.keys) assert(keys.has(key), source.path + ': ' + locale + ' missing ' + key)
  }
}

export function inTier(path, tier) {
  const apps = tier === 'admin' ? ['admin'] : ['web', 'miniprogram', 'native']
  return path.startsWith('packages/') || apps.some((app) => path.startsWith('apps/' + app + '/'))
}

if (import.meta.main) {
  const dynamic = read('packages/i18n/dynamic-i18n-keys.gen.json')
  const sources = [...scanSources('apps'), ...scanSources('packages')]
  for (const [tier, locales] of Object.entries(tiers)) {
    const dir = root + '/' + tier
    assert.deepEqual(readdirSync(dir).sort(), [...locales].sort())
    const domains = dictionaries(dir + '/zh-CN')
    const relevant = sources.filter(({ path }) => inTier(path, tier))
    const required = [
      ...(tier === 'user'
        ? [
            ...quickModuleKeys(dynamic.moderation),
            ...'approve reject hide remove restore feature unfeature pin unpin lock unlock archive'
              .split(' ')
              .map((action) => 'quick.' + action),
            ...dynamic.notifications,
            ...dynamic.violation,
            'profile.show_avatar',
            'profile.show_bio',
            'profile.show_school',
            'search.kinds.course',
            'search.kinds.teacher',
            'search.kinds.resource',
            'search.kinds.school',
            'search.kinds.post',
            'compare.browseCourses',
            'compare.browseTeachers',
            'resources.batchDownload',
          ]
        : [
            'scope.school',
            'scope.campus',
            'scope.module',
            'scope.group_id',
            ...'academic resources community access platform operations extensions'
              .split(' ')
              .map((group) => 'shell.groups.' + group),
            ...'terms privacy review-faq sso-privacy sso-terms upload-license'
              .split(' ')
              .map((slug) => 'legal.documents.' + slug),
            ...moderationModules(dynamic.moderation).map((name) => 'overview.cards.moderation.' + name),
            'overview.cards.closures.actionable',
            'overview.cards.feedback.open',
            'overview.cards.open_platform.pending_apps',
            'overview.cards.open_platform.overdue_notices',
            'overview.cards.teacher_homepage.pending_matches',
          ]),
      ...dynamic.errors,
      ...dynamic.capabilities,
      ...(tier === 'admin'
        ? [...dynamic.moderation, ...dynamic.policies, ...dynamic.permissions]
        : []),
    ]
    const english = localeBundle(dir + '/en-US', domains)
    for (const locale of locales) {
      const path = dir + '/' + locale
      const bundle = locale === 'en-US' ? english : localeBundle(path, domains)
      checkBareEnglish(locale, bundle, english, path)
      const keys = new Set(Object.keys(bundle))
      checkStaticKeys(relevant, keys, path)
      for (const k of required) assert(keys.has(k), path + ' missing ' + k)
    }
    console.log(tier, locales.length, 'locales OK')
  }
  assert.deepEqual(diff(), [])
  console.log('Static, dynamic, placeholder, Han and English checks passed')
}
