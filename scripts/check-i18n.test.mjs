import assert from 'node:assert/strict'
import test from 'node:test'
import { inTier, checkBareHan, checkStaticKeys, extractStaticKeys, stripComments } from './check-i18n.mjs'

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
