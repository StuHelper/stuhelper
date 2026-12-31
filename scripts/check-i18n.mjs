import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import ts from 'typescript-eslint'
import compiler from 'typescript'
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

// Read finite branches from syntax nodes, never from display text that
// happens to contain an example call. Dynamic branches remain dynamic.
function expressionKeys(source, keys, bindingsOnly = false) {
  const ast = compiler.createSourceFile('source.ts', source, compiler.ScriptTarget.Latest)
  function collect(node, requireDot = false) {
    if (!node) return
    if (compiler.isStringLiteralLike(node)) {
      if (/^[\w.-]+$/.test(node.text) && !node.text.endsWith('.') && (!requireDot || node.text.includes('.'))) keys.add(node.text)
    } else if (compiler.isConditionalExpression(node)) {
      collect(node.whenTrue, requireDot)
      collect(node.whenFalse, requireDot)
    } else if (compiler.isBinaryExpression(node) &&
      [compiler.SyntaxKind.QuestionQuestionToken, compiler.SyntaxKind.BarBarToken].includes(node.operatorToken.kind)) {
      collect(node.left, requireDot)
      collect(node.right, requireDot)
    } else if (compiler.isParenthesizedExpression(node) || compiler.isAsExpression(node) ||
      compiler.isNonNullExpression(node) || compiler.isSatisfiesExpression(node)) collect(node.expression, requireDot)
  }
  function visit(node) {
    if (compiler.isElementAccessExpression(node) && ['i18n', 'msg'].includes(node.expression.name?.text ?? node.expression.text))
      collect(node.argumentExpression)
    if (!bindingsOnly && compiler.isCallExpression(node) && ['t', '$t', 'tr'].includes(node.expression.name?.text ?? node.expression.text))
      collect(node.arguments[0])
    if (!bindingsOnly && compiler.isPropertyAssignment(node) && compiler.isIdentifier(node.name) &&
        ['titleKey', 'title', 'tab', 'shortcut', 'label'].includes(node.name.text)) collect(node.initializer, true)
    compiler.forEachChild(node, visit)
  }
  visit(ast)
}

function templateKeys(source, keys, bindingsOnly = false) {
  for (const [, expression] of source.matchAll(/\{\{([\s\S]*?)\}\}/g))
    expressionKeys('(' + expression + ')', keys, bindingsOnly)
}

export function extractStaticKeys(source, path = 'source.ts') {
  const keys = new Set()
  if (path.endsWith('.vue') || path.endsWith('.html')) {
    const { ast } = parseForESLint(source, { filePath: path, parser: ts.parser, sourceType: 'module' })
    for (const statement of ast.body) expressionKeys(source.slice(...statement.range), keys)
    // Vue expressions are already parsed and decoded by vue-eslint-parser.
    function visit(node) {
      if (!node || typeof node !== 'object') return
      if (node.type === 'VExpressionContainer' && node.expression) {
        expressionKeys('(' + source.slice(...node.expression.range) + ')', keys)
        return
      }
      if (node.type === 'VElement') {
        node.startTag.attributes.forEach(a => visit(a.value))
        node.children.forEach(visit)
      }
    }
    visit(ast.templateBody)
  } else if (path.endsWith('.wxml') || source.trimStart().startsWith('{{')) {
    templateKeys(source, keys)
  } else {
    // Dart's raw string prefix is not part of the quoted literal in TS.
    const dart = path.endsWith('.dart') || /AppRouteMeta\(|\br['"]/.test(source)
    if (dart) {
      for (const [, , key] of source.matchAll(/\b(?:titleKey|title|tab|shortcut|label)\s*:\s*(['"])([\w.-]+)\1/g)) keys.add(key)
    }
    expressionKeys(dart ? source.replace(/\br'[^'\n]*'|\br"[^"\n]*"/g, "''") : source, keys)
  }
  // Route metadata may select the title in a conditional or a Dart map.
  for (const [, choices] of source.matchAll(/\btitleKeysByKind\s*:\s*\{([^{}]*)\}/g)) {
    for (const [, , key] of choices.matchAll(/:\s*(['"])([\w.-]+)\1/g)) keys.add(key)
  }
  const titles = /\btitleKey\s*:[^,;{}?]*\?\s*(['"`])([\w.-]+)\1\s*:\s*(['"`])([\w.-]+)\3/g
  for (const [, , yes, , no] of source.matchAll(titles)) keys.add(yes).add(no)
  // Flutter stores module labels in maps and passes the selected key to tr().
  for (const [, , key] of source.matchAll(/(['"`])(quick\.modules\.[\w-]+)\1/g)) keys.add(key)
  return keys
}

export function checkBareHan(text, path) {
  const source = stripComments(text, path)
  assert(!/\p{Script=Han}/u.test(source), path + ' contains untranslated text')
  return source
}

// Match the formatter's named parameters and Vue's escaped literals (e.g. {'@'}).
function placeholders(value, path) {
  const tokens = /\{(?:[\w.-]+|'[^'{}]*')\}/g
  assert(!/[{}]/.test(value.replace(tokens, '')), path + ': malformed placeholder')
  return (value.match(tokens) ?? []).sort()
}

export function checkLocale(source, translated, path) {
  for (const [key, value] of Object.entries(source)) {
    assert(Object.hasOwn(translated, key), path + ' missing ' + key)
    const where = path + ' ' + key
    assert.deepEqual(
      placeholders(translated[key], where),
      placeholders(value, 'zh-CN ' + key),
      where + ': placeholder mismatch',
    )
  }
  for (const key of Object.keys(translated)) assert(Object.hasOwn(source, key), path + ' orphan ' + key)
}

export function checkWxmlBindings(text, bundle, path) {
  const source = stripComments(text, path)
  const keys = new Set()
  templateKeys(source, keys, true)
  for (const key of keys) {
    assert(Object.hasOwn(bundle, key), path + ': missing ' + key)
    const token = bundle[key].match(/\{[\w.-]+\}/)?.[0]
    assert(!token, path + ': raw WXML binding ' + key + ' exposes ' + token)
  }
}

function sourceReferences(path, source) {
  // Include keys held in maps, ternaries and callbacks as possible references,
  // but don't treat arbitrary quoted strings as required translations.
  const literals = new Set()
  const prefixes = new Set()
  for (const [, , key] of source.matchAll(/(['"`])([\w.*-]+)(?=\1|\$)/g)) {
    if (key.endsWith('.') && /^\w+\.\w+\./.test(key)) prefixes.add(key)
    else if (key.includes('.')) literals.add(key)
  }
  const wxml = path.endsWith('.wxml') ? source : undefined
  return { path, keys: extractStaticKeys(source, path), literals, prefixes, wxml }
}

export function* scanSources(dir) {
  for (const file of readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', 'dist', 'generated'].includes(file.name)) continue
    const path = dir + '/' + file.name
    if (dir === 'apps/native' && file.name !== 'lib') continue
    if (file.isDirectory()) yield* scanSources(path)
    else if (path.startsWith('apps/native/lib/') && path.endsWith('.dart') && !/\.(?:g|gen)\.dart$/.test(path)) {
      const source = checkBareHan(readFileSync(path, 'utf8'), path)
      yield sourceReferences(path, source)
    }
    else if (/\.(?:vue|[mc]?[jt]sx?|html|css|wxml|wxss)$/.test(file.name) && !file.name.includes('.test.')) {
      const source = checkBareHan(readFileSync(path, 'utf8'), path)
      if (!path.endsWith('.css')) yield sourceReferences(path, source)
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

function checkClosedKeys(keys, expected, matches, path) {
  for (const key of expected) assert(keys.has(key), path + ' missing ' + key)
  for (const key of keys) {
    if (matches(key)) assert(expected.has(key), path + ' orphan ' + key)
  }
}

export function checkNotificationKeys(keys, notifications, path) {
  const events = new Set(notifications)
  const isEvent = (key) => /^notifications\.(?!boxes\.|preferences\.)[^.]+\./.test(key)
  assert(
    notifications.length === events.size && notifications.every(isEvent),
    'Expected distinct public notification events',
  )
  checkClosedKeys(keys, events, isEvent, path)
}

function family(prefix, names) {
  return names.split(' ').map((name) => prefix + '.' + name)
}

// moderationCase and Flutter reuse existing labels for fields and enums.
// Only the module and task kind sets come from the server's dynamic key export.
export function checkModerationKeys(tier, keys, moderation, path) {
  const quick = tier === 'user'
  const prefix = quick ? 'quick' : 'page.moderation'
  const kinds = moderation.filter((key) => key.startsWith('page.moderation.taskKind.'))
  assert(kinds.length, 'No moderation task kinds exported')
  const fields = prefix + '.fields.'
  const values = prefix + '.values.'
  const expected = new Set([
    ...moderationModules(moderation).map((name) => prefix + '.modules.' + name),
    ...kinds.map((key) => key.replace('page.moderation', prefix)),
    ...family(fields + 'profiles', 'current_display_name pending_display_name'),
    ...family(fields + 'groups', 'kind join_mode visibility tags'),
    ...family(fields + 'wiki', 'base_title base_slug slug added_lines removed_lines category reason version_no'),
    fields + 'teacher_homepage.page_visibility',
    ...family(values + 'teacher_homepage.page_visibility', 'visible hidden stopped'),
    ...family(quick ? 'groups.kinds' : values + 'groups.kind', 'study club course project interest'),
    ...family(quick ? 'groups.joinModes' : values + 'groups.join_mode', 'open approval invite_only'),
    ...family(quick ? 'groups.visibilities' : values + 'groups.visibility', 'school members_only campus'),
    ...family(quick ? 'teacherHomepage.kinds' : values + 'teacher_homepage.request_kind', 'hide correction supplement'),
    ...family('resources', 'original known unknown'),
    'auth.username',
    prefix + '.originalCategory',
    ...(quick ? [
      ...family('community', 'location time contact'),
      ...family('resources', 'origin source author license tags'),
      'academic.course', 'teacherHomepage.requestKind', 'teacherHomepage.reason',
    ] : [
      ...family(fields + 'community', 'tags location time_hint contact_hint'),
      ...family(fields + 'resources', 'course origin source author license tags'),
      ...family(fields + 'teacher_homepage', 'request_kind reason'),
    ]),
  ])
  const closed = [fields, values, prefix + '.modules.', prefix + '.taskKind.']
  if (quick) closed.push('groups.kinds.', 'groups.joinModes.', 'groups.visibilities.', 'teacherHomepage.kinds.')
  checkClosedKeys(keys, expected, (key) => closed.some((start) => key.startsWith(start)), path)
  return expected
}

// Reverse lookup is only conclusive in families whose dynamic consumers are
// known. Never infer that all keys are used just because code builds "quick.".
const auditedFamilies = {
  user: /^(?:(?:home|groups|community|notifications|quick|compare|wiki)\.|academic\.(?:draft|author|subject)\.|schedule\.weekday)/,
  admin: /^(?:page\.moderation|wiki)\./,
}

export function checkOrphanKeys(tier, keys, sources, required) {
  const used = new Set(required)
  const dynamic = new Set()
  for (const source of sources) {
    for (const key of source.keys) used.add(key)
    for (const key of source.literals ?? []) used.add(key)
    for (const prefix of source.prefixes ?? []) dynamic.add(prefix)
  }
  const prefixes = [...dynamic]
  const roots = new Set([...used].map((key) => key.split('.')[0]))
  for (const key of keys) {
    if (!auditedFamilies[tier].test(key) && roots.has(key.split('.')[0])) continue
    assert(used.has(key) || prefixes.some((prefix) => key.startsWith(prefix)), tier + ' orphan ' + key)
  }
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
            ...'approve reject hide remove restore feature unfeature pin unpin lock unlock archive'
              .split(' ')
              .map((action) => 'quick.' + action),
            ...dynamic.notifications,
            ...dynamic.violation,
            ...family('community', 'course resource campus market team errand agency open in_progress completed closed'),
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
      ...family('wiki', 'open trusted reviewers'),
      ...(tier === 'user' ? family('wiki', 'read_only review_required trusted_publish heading bold italic inline block table link') : family('wiki', 'active archived')),
      ...dynamic.errors,
      ...dynamic.capabilities,
      ...(tier === 'admin'
        ? [...dynamic.moderation, ...dynamic.policies, ...dynamic.permissions]
        : []),
    ]
    const base = localeBundle(dir + '/zh-CN', domains)
    const keys = new Set(Object.keys(base))
    const origins = new Set(family('wiki.origin', 'import review trusted rollback'))
    checkClosedKeys(keys, origins, (key) => key.startsWith('wiki.origin.'), dir + '/zh-CN')
    const moderation = checkModerationKeys(tier, keys, dynamic.moderation, dir + '/zh-CN')
    if (tier === 'user') checkNotificationKeys(keys, dynamic.notifications, dir + '/zh-CN')
    checkStaticKeys(relevant, keys, dir + '/zh-CN')
    for (const k of required) assert(keys.has(k), dir + '/zh-CN missing ' + k)
    for (const source of relevant) {
      if (source.wxml) checkWxmlBindings(source.wxml, base, source.path)
    }
    checkOrphanKeys(tier, keys, relevant, [...required, ...moderation])
    const english = localeBundle(dir + '/en-US', domains)
    for (const locale of locales.slice(1)) {
      const path = dir + '/' + locale
      const bundle = locale === 'en-US' ? english : localeBundle(path, domains)
      checkLocale(base, bundle, path)
      checkBareEnglish(locale, bundle, english, path)
    }
    console.log(tier, locales.length, 'locales OK')
  }
  assert.deepEqual(diff(), [])
  console.log('Static, dynamic, orphan, placeholder, WXML, Han and English checks passed')
}
