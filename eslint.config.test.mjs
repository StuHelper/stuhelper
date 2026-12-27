import assert from 'node:assert/strict'
import test from 'node:test'
import { ESLint } from 'eslint'

test('rejects raw fetch, axios, openapi-fetch, and unwrapped vue-query hooks in apps/', async () => {
  const eslint = new ESLint()
  const code = [
    "import axios from 'axios'",
    "import createClient from 'openapi-fetch'",
    "import { useQuery } from '@tanstack/vue-query'",
    'export async function bad() {',
    "  useQuery({ queryKey: ['x'], queryFn: () => fetch('/api/v1/system/capabilities') })",
    '  return [axios, createClient]',
    '}',
    '',
  ].join('\n')
  const [result] = await eslint.lintText(code, { filePath: 'apps/web/src/bypass.ts' })
  const rules = new Set(result.messages.map((m) => m.ruleId))
  assert.ok(rules.has('no-restricted-globals'), 'expected no-restricted-globals on fetch')
  assert.ok(rules.has('no-restricted-imports'), 'expected no-restricted-imports on axios/useQuery')
  assert.equal(result.messages.filter((m) => m.ruleId === 'no-restricted-imports').length, 3)
})

test('rejects raw HTML in Wiki directories and components', async () => {
  const eslint = new ESLint()
  for (const filePath of ['apps/admin/src/features/wiki/Manage.vue', 'frontend/shared/WikiExample.vue']) {
    const [result] = await eslint.lintText('<template><div v-html="body" /></template>', { filePath })
    assert.ok(result.messages.some(m => m.ruleId === 'vue/no-v-html' && m.severity === 2), filePath)
  }
})

test('web features must use shared selection and dialog components', async () => {
  const [result] = await new ESLint().lintText('<template><dialog><select /></dialog></template>', {
    filePath: 'apps/web/src/features/fixture/Bad.vue',
  })
  assert.equal(
    result.messages.filter((m) => m.ruleId === 'vue/no-restricted-html-elements').length,
    2,
  )
})

test('moderation cannot hardcode domain prefixes or navigate to attachment tabs', async () => {
  const eslint = new ESLint()
  const code =
    "const keys = ['review_new', 'resource_edit', 'community_post', 'group_invite', 'reviews.read', 'resources.name', `community.${field}`, `groups.${field}`]"
  const dir = 'apps/admin/src/features/moderation/'
  for (const ext of ['ts', 'vue']) {
    const vue = ext === 'vue'
    const [result] = await eslint.lintText(
      vue
        ? `<script setup lang="ts">${code}</script><template><a target="_blank">{{ 'resources.' + keys[0] }}</a></template>`
        : code,
      { filePath: dir + 'Bad.' + ext },
    )
    assert.equal(result.messages.filter((m) => m.ruleId === 'no-restricted-syntax').length, 8)
    if (vue)
      assert.equal(result.messages.filter((m) => m.ruleId === 'vue/no-restricted-syntax').length, 2)
  }
})

test('moderation code cannot bypass the adapter with domain imports', async () => {
  const eslint = new ESLint()
  for (const ext of ['ts', 'vue']) {
    const imports = [
      "import '../academic/api'",
      "import '../resources/Manage.vue'",
      "import '../community/api'",
      "import 'axios'",
    ].join('\n')
    const [result] = await eslint.lintText(
      ext === 'ts' ? imports : '<script setup lang="ts">' + imports + '</script>',
      {
        filePath: 'apps/admin/src/features/moderation/Bad.' + ext,
      },
    )
    assert.equal(result.messages.filter((m) => m.ruleId === 'no-restricted-imports').length, 4)
  }
})

test('rejects browser global HTTP access, moderation popups and shared native controls', async () => {
  const eslint = new ESLint()
  const calls = ['window', 'globalThis', 'self']
    .flatMap((object) => [
      `${object}.fetch('/api')`,
      `new ${object}.XMLHttpRequest()`,
      `${object}.open('/file')`,
    ])
    .join('\n')
  for (const [filePath, count] of [
    ['apps/web/src/shared/Bad.ts', 6],
    ['apps/admin/src/features/moderation/Bad.ts', 9],
    ['apps/admin/src/features/moderation/Bad.vue', 9],
  ]) {
    const [result] = await eslint.lintText(
      filePath.endsWith('.vue') ? `<script setup lang="ts">${calls}</script>` : calls,
      { filePath },
    )
    assert.equal(
      result.messages.filter((m) => m.ruleId === 'no-restricted-properties').length,
      count,
    )
  }
  for (const filePath of [
    'apps/web/src/shared/ui/Bad.vue',
    'frontend/web-ext/src/Bad.vue',
    'frontend/prod-builds/web/src/Bad.vue',
  ]) {
    const [result] = await eslint.lintText('<template><dialog><select /></dialog></template>', {
      filePath,
    })
    assert.equal(
      result.messages.filter((m) => m.ruleId === 'vue/no-restricted-html-elements').length,
      2,
      filePath,
    )
  }
  const [adminResult] = await eslint.lintText('<template><dialog><select /></dialog></template>', {
    filePath: 'frontend/admin-ext/src/Ok.vue',
  })
  assert.equal(
    adminResult.messages.filter((m) => m.ruleId === 'vue/no-restricted-html-elements').length,
    0,
  )
})

test('checks browser globals in Vue template expressions', async () => {
  const eslint = new ESLint()
  const template = `<template><button @click="window.open(url); globalThis.fetch(url); self['XMLHttpRequest']()">Go</button></template>`
  for (const [filePath, count] of [
    ['apps/web/src/shared/Bad.vue', 2],
    ['apps/admin/src/features/moderation/Bad.vue', 3],
  ]) {
    const [result] = await eslint.lintText(template, { filePath })
    assert.equal(
      result.messages.filter((m) => m.ruleId === 'vue/no-restricted-syntax').length,
      count,
    )
  }
})

test('Mini Program network traffic stays on the shared transport and file bridge', async () => {
  const eslint = new ESLint()
  for (const code of [
    'wx.request({})', "wx['uploadFile']({})", 'wx.downloadFile({})',
    'globalThis.wx.request({})', 'const {request} = wx; request({})',
    "fetch('/')", "import axios from 'axios'; axios.get('/')",
  ]) {
    const [result] = await eslint.lintText(code, { filePath: 'apps/miniprogram/src/pages/feed.ts' })
    assert(result.messages.some((m) => m.ruleId?.startsWith('no-restricted-')), code)
  }
  for (const filePath of ['apps/miniprogram/src/runtime/files.ts', 'packages/client-core/src/miniprogram.ts']) {
    const [result] = await eslint.lintText('wx.downloadFile({})', { filePath })
    assert.equal(result.errorCount, 0)
  }
})
