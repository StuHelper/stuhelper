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
