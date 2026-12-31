import assert from 'node:assert/strict'
import test from 'node:test'
import {
  checkBareEnglish,
  checkBareHan,
  checkLocale,
  checkModerationKeys,
  checkNotificationKeys,
  checkOrphanKeys,
  checkStaticKeys,
  checkWxmlBindings,
  localeKeys,
  extractStaticKeys,
  inTier,
  quickModuleKeys,
  stripComments,
} from './check-i18n.mjs'
import { read, root, tiers } from './i18n-diff.mjs'

test('ignore comments in scripts, templates and styles', () => {
  for (const [path, code] of [
    ['app.js', '// 注释\nconst url = "https://example.org" /* 说明 */'],
    ['page.ts', 'const x: number = 1 /* 说明 */ // 注释'],
    ['theme.css', '.icon { /* 注释 */ color: red }'],
    ['index.html', '<!-- 注释 --><div>OK</div>'],
    ['nested.html', '<html><head><style>/* 注释 */</style></head><body><script>// 注释\n</script></body></html>'],
    ['page.vue', `<script setup lang="ts">// 注释
      const x = 1 /* 说明 */
    </script><template><!-- 说明 -->{{ x /* 注释 */ }}</template>
    <style scoped>/* 注释 */ .icon { color: red }</style>`],
  ]) assert.doesNotThrow(() => checkBareHan(code, path))
})

test('comment markers inside literals and visible text do not hide Han characters', () => {
  for (const [path, code] of [
    ['page.js', "const title = '中文'"],
    ['page.ts', 'const text = "https://example.org/中文"'],
    ['page.ts', 'const text = `/* 中文 */ ${name}`'],
    ['page.tsx', 'const app = <div>中文</div>'],
    ['index.html', '<script type="application/json">{"text":"// 中文"}</script>'],
    ['theme.css', '.icon::before { content: "/* 中文 */" }'],
    ['page.vue', '<template><span>中文</span></template>'],
    ['page.vue', '<template><span>// 中文</span></template>'],
  ]) assert.throws(() => checkBareHan(code, path), /contains untranslated text/)
  const literal = 'const text = `https://example.org/${name}/* keep */`'
  assert.equal(stripComments(literal), literal)
})

test('check calls and route metadata against the dictionary, including multiline keys', () => {
  for (const code of [
    "$t('missing.key')",
    "t(\n  'missing.key', params)",
    "tr('missing.key')",
    ...['label', 'title', 'tab', 'shortcut'].map((field) => "({ " + field + ": 'missing.key' })"),
  ]) {
    const keys = extractStaticKeys(stripComments(code + " // t('ignored.key')"))
    const sources = [{ path: 'page.ts', keys }]
    assert.throws(() => checkStaticKeys(sources, new Set(), 'en-US'), /missing missing.key/)
    checkStaticKeys(sources, new Set(['missing.key']), 'en-US')
  }
})

test('share package keys and isolate admin from all user clients', () => {
  for (const tier of ['admin', 'user']) {
    assert(inTier('packages/ui/src/index.ts', tier))
    for (const app of ['web','miniprogram','native','admin']) {
      assert.equal(inTier('apps/' + app + '/src/view.ts', tier), (tier === 'admin') === (app === 'admin'))
    }
  }
})

test('native markup and styles ignore only comments and verify static keys', () => {
  for (const [path, comment, visible] of [
    ['page.wxml', "<!-- 中文 {{msg['ignored.key']}} -->", '<view>中文</view>'],
    ['app.wxss', '/* 中文 */', '.row { content: "/* 中文 */" }'],
  ]) {
    assert.throws(() => checkBareHan(comment + visible, path), /contains untranslated text/)
    const source = checkBareHan(comment + "{{msg['quick.title']}} {{t('common.retry')}}", path)
    assert.deepEqual([...extractStaticKeys(source)], ['quick.title', 'common.retry'])
  }
})

test('Dart raw strings ending in a backslash do not swallow the following comment', () => {
  const code = String.raw`const slash = r'\'; // tr('ignore') 中文
    context.tr('common.retry');`
  assert.deepEqual([...extractStaticKeys(checkBareHan(code, 'view.dart'))], ['common.retry'])
})

test('Dart strings, route metadata and static calls are checked for every user locale', () => {
  const path = 'apps/native/lib/view.dart'
  for (const string of ["'https://s/中文'", "r'// 中文'", '"""/* 中文 */"""']) {
    assert.throws(() => checkBareHan('Text(' + string + ')', path), /untranslated/)
  }
  const source = checkBareHan(`// tr('ignore') 中文
    /* 中文 */ AppRouteMeta(titleKey: 'nav.me'); context.tr(
      'common.retry');`, path)
  assert.deepEqual([...extractStaticKeys(source)], ['nav.me', 'common.retry'])
  assert.throws(() => checkStaticKeys([{ path, keys: extractStaticKeys(source) }], new Set(['nav.me']), 'ar-EG'), /missing common.retry/)
})

test('a ternary fallback is not a route tab, while real route tabs are checked', () => {
  const source = "const v = enabled ? tab : 'first'; const meta = { tab: 'nav.second' }"
  assert.deepEqual([...extractStaticKeys(source)], ['nav.second'])
})

test('all six translation targets reject copied labels, sentences and placeholder variants', () => {
  for (const locale of tiers.user.slice(2)) {
    for (const [value, en] of [
      ['Submit', 'Submit'],
      ['Please try again.', 'Please try again.'],
      ['Submit {count} requests!', 'Submit {count} requests'],
      ['  SAVE… ', 'Save'],
      ['StuHelper API is unavailable', 'StuHelper API is unavailable'],
      ['Manual General', 'Manual General'],
    ]) {
      assert.throws(
        () => checkBareEnglish(locale, { button: value }, { button: en }),
        /untranslated English in button/,
        locale,
      )
    }
    const invariant = { brand: 'StuHelper', unit: '{count} GiB', format: 'CSV / ICS', code: '404' }
    checkBareEnglish(locale, invariant, invariant)
  }
})

test('non-Latin translations need their own script even if the English source changed', () => {
  for (const [locale, label] of Object.entries({
    'ja-JP': '保存',
    'ko-KR': '저장',
    'ru-RU': 'Сохранить',
    'ar-EG': 'حفظ',
  })) {
    const english = { button: 'Save {count} changes' }
    for (const button of ['Submit {count} changes', 'Download {count}', 'HTTP request failed']) {
      assert.throws(() => checkBareEnglish(locale, { button }, english), /untranslated English/)
    }
    checkBareEnglish(locale, { button: label + ' {count}' }, english)
  }
})

test('identical cognates are approved per language and only as single words', () => {
  const sample = { label: 'General' }
  checkBareEnglish('es-ES', sample, sample)
  assert.throws(() => checkBareEnglish('fr-FR', sample, sample), /untranslated English/)
  const french = { label: 'Module : {module}' }
  checkBareEnglish('fr-FR', french, { label: 'Module: {module}' })
  assert.throws(() => checkBareEnglish('es-ES', french, french), /untranslated English/)
})

test('moderation module labels follow server exports and literal Flutter mappings', () => {
  const keys = quickModuleKeys(['page.moderation.modules.example', 'page.moderation.categories.other'])
  assert.deepEqual(keys, ['quick.modules.example'])
  assert.throws(() => quickModuleKeys([]), /No moderation modules/)
  const dart = extractStaticKeys("final keys = {'example': 'quick.modules.example'};")
  assert.deepEqual([...dart], keys)
  const sources = [{ path: 'moderation', keys }]
  assert.throws(() => checkStaticKeys(sources, new Set(), 'zh-CN'), /missing quick.modules.example/)
  const exported = read('packages/i18n/dynamic-i18n-keys.gen.json')
  for (const locale of tiers.user) {
    const bundle = read(root + '/user/' + locale + '/moderation.json')
    for (const key of quickModuleKeys(exported.moderation)) assert(bundle[key], locale + ' ' + key)
  }
})

test('the English timetable hint explains the Chinese schedule accepted by the parser', () => {
  const key = 'page.timetable.offerings.timeText'
  const hint = read(root + '/admin/en-US/timetable.json')[key]
  assert.match(hint, /weekday.*periods.*weeks.*Chinese/i)
  assert(hint.includes('周一 第1-2节 第1-16周'))
})

test('locale entries preserve the exact placeholder multiset, including Vue literals', () => {
  const source = { context: '{school} · {target}', reply: "{'@'}{name}", total: '{count} / {count}' }
  const translated = { ...source, context: '{target} — {school}' }
  checkLocale(source, translated, 'ar-EG')
  for (const [key, value] of [
    ['context', '{school} · {name}'],
    ['context', '{school} · {target} {label}'],
    ['context', '{{school}} · {target}'],
    ['reply', '@{name}'],
    ['total', '{count}'],
  ]) {
    assert.throws(() => checkLocale(source, { ...translated, [key]: value }, 'ar-EG'), /placeholder/)
  }
  assert.throws(() => checkLocale(source, { ...translated, orphan: 'text' }, 'ar-EG'), /orphan/)
  assert.throws(() => checkLocale(source, { context: source.context }, 'ar-EG'), /missing reply/)
})

test('WXML rejects raw parameterized messages in attributes, text and conditionals', () => {
  const bundle = { 'academic.replies.placeholder': 'Reply to {name}…', 'common.ok': 'OK' }
  const raw = "msg['academic.replies.placeholder']"
  const check = (text) => checkWxmlBindings(text, bundle, 'review.wxml')
  for (const text of [
    '<input placeholder="{{' + raw + '}}"/>',
    '<text>{{ ready ? ' + raw + ' : fallback }}</text>',
    "<text>{{ i18n [\n  \"academic.replies.placeholder\" ] }}</text>",
    '<text>{{msg[\'common.ok\']}} {{ ' + raw + ' }}</text>',
  ]) assert.throws(() => check(text), /review\.wxml.*academic\.replies\.placeholder.*name/)
  check("<!-- {{" + raw + "}} --><text>{{msg['common.ok']}}</text>")
  check('<input placeholder="{{model.replyPlaceholder}}"/>')
  check("{{ t('academic.replies.placeholder', { name: displayName }) }}")
  check('{{ "' + raw + '" }}')
  check('Plain text ' + raw)
})

test('moderation keys follow exported task kinds, field aliases and closed value sets', () => {
  const dynamic = read('packages/i18n/dynamic-i18n-keys.gen.json')
  for (const [tier, required] of Object.entries({
    user: [
      'quick.taskKind.wiki_submit', 'quick.fields.wiki.version_no',
      'quick.taskKind.group_report', 'quick.fields.profiles.pending_display_name',
      'quick.fields.groups.tags', 'quick.fields.teacher_homepage.page_visibility',
      'quick.values.teacher_homepage.page_visibility.stopped', 'groups.visibilities.campus',
      'groups.joinModes.approval', 'teacherHomepage.kinds.correction', 'resources.unknown',
    ],
    admin: [
      'page.moderation.taskKind.wiki_report', 'page.moderation.fields.wiki.base_title',
      'page.moderation.taskKind.group_report', 'page.moderation.fields.community.time_hint',
      'page.moderation.fields.groups.join_mode', 'page.moderation.values.groups.kind.study',
      'page.moderation.values.groups.visibility.campus', 'page.moderation.fields.teacher_homepage.reason',
      'page.moderation.values.teacher_homepage.request_kind.supplement', 'resources.original',
    ],
  })) {
    const keys = localeKeys(root + '/' + tier + '/zh-CN')
    const check = (set) => checkModerationKeys(tier, set, dynamic.moderation, 'zh-CN')
    check(keys)
    for (const key of required) {
      const missing = new Set(keys)
      missing.delete(key)
      assert.throws(() => check(missing), (error) => error.message.includes('missing ' + key))
    }
    const prefix = tier === 'user' ? 'quick.' : 'page.moderation.'
    for (const suffix of ['taskKind.unused', 'fields.groups.unknown', 'values.groups.tags.free_text']) {
      assert.throws(() => check(new Set([...keys, prefix + suffix])), /orphan/)
    }
    const extra = [...dynamic.moderation, 'page.moderation.taskKind.new_kind']
    assert.throws(() => checkModerationKeys(tier, keys, extra, 'zh-CN'), /missing .*taskKind.new_kind/)
  }
})

test('public notification labels are distinct from the event keys', () => {
  const { notifications } = read('packages/i18n/dynamic-i18n-keys.gen.json')
  const keys = localeKeys(root + '/user/zh-CN')
  checkNotificationKeys(keys, notifications, 'zh-CN')
  assert(keys.has('notifications.ownerOnlyStatus'))
  const extra = 'notifications.system.extra'
  assert.throws(() => checkNotificationKeys(new Set([...keys, extra]), notifications, 'zh-CN'), /orphan/)
  assert.throws(() => checkNotificationKeys(keys, [...notifications, extra], 'zh-CN'), /missing/)
  const duplicate = [...notifications.slice(1), notifications[1]]
  assert.throws(() => checkNotificationKeys(keys, duplicate, 'zh-CN'), /distinct/)
})

test('static or dynamic references are required even for a key present in every locale', () => {
  const sources = [{ path: 'view.ts', keys: new Set(['home.title']), literals: new Set(['home.subtitle']) }]
  const keys = new Set(['home.title', 'home.subtitle', 'home.dynamic'])
  checkOrphanKeys('user', keys, sources, ['home.dynamic'])
  keys.add('home.unused')
  assert.throws(() => checkOrphanKeys('user', keys, sources, ['home.dynamic']), /orphan home.unused/)
})

test('conditional page titles and Flutter title maps require both translated branches', () => {
  const expected = ['academic.subject.courseTitle', 'academic.subject.teacherTitle']
  for (const source of [
    "v.set({ titleKey: kind === 'teacher' ? 'academic.subject.teacherTitle' : 'academic.subject.courseTitle' })",
    "AppRouteMeta(titleKeysByKind: { 'course': 'academic.subject.courseTitle', 'teacher': 'academic.subject.teacherTitle' })",
  ]) assert.deepEqual([...extractStaticKeys(source)].sort(), expected)
  const future = "AppRouteMeta(titleKeysByKind: { 'other': 'academic.subject.newTitle' })"
  assert.deepEqual([...extractStaticKeys(future)], ['academic.subject.newTitle'])
})

test('user-facing parameters match the arguments supplied by the clients in all eight locales', () => {
  for (const locale of tiers.user) {
    const dir = root + '/user/' + locale
    const academic = read(dir + '/academic.json')
    const community = read(dir + '/community.json')
    const notifications = read(dir + '/notifications.json')
    for (const [text, names] of [
      [academic['academic.draft.context'], ['{school}', '{target}']],
      [academic['academic.replies.placeholder'], ['{name}']],
      [community['community.anonymousLabel'], ['{label}']],
      [community['community.replyPlaceholder'], []],
      [notifications['notifications.count'], ['{count}']],
      [notifications['notifications.ownerOnlyStatus'], []],
    ]) assert.deepEqual((text.match(/\{[\w.-]+\}/g) ?? []).sort(), names, locale + ' ' + text)
    assert.notEqual(notifications['notifications.ownerOnlyStatus'], notifications['notifications.ownerOnly'])
    if (locale === 'zh-CN') assert.equal(notifications['notifications.ownerOnlyStatus'], '仅本人可见')
  }
})

test('static translation calls recurse into conditional and coalescing branches only', () => {
  const code = `const sample = "t('spurious.key')"; t(ok ? 'common.ok' : (key ?? 'lost.key'))`
  assert.deepEqual([...extractStaticKeys(code)], ['common.ok', 'lost.key'])
  const vue = `<template><p>{{ t(course ? 'course.absent' : 'teacher.absent') }}</p></template>`
  assert.deepEqual([...extractStaticKeys(vue, 'subject.vue')], ['course.absent', 'teacher.absent'])
  assert.deepEqual([...extractStaticKeys("c.tr(flag ? 'first' : 'second')", 'screen.dart')], ['first', 'second'])
})

test('WXML dictionary subscripts validate every finite branch', () => {
  const expr = "{{msg[guest ? 'a' : staff ? 'b' : 'c']}}"
  assert.deepEqual([...extractStaticKeys(expr)], ['a', 'b', 'c'])
  assert.throws(() => checkWxmlBindings(expr, { a: 'ok', b: '{name}', c: 'ok' }, 'a.wxml'), /b exposes/)
  assert.throws(() => checkWxmlBindings(expr, { a: 'ok', b: 'ok' }, 'a.wxml'), /missing c/)
})

test('plain non-dotted property fallbacks are not treated as translation keys', () => {
  const code = `const state = { tab: v.form.tab || tabs.find(Boolean) || 'ledger', titleKey: ok ? 'nav.home' : 'nav.me' }`
  assert.deepEqual([...extractStaticKeys(code)], ['nav.home', 'nav.me'])
})
