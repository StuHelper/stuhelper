import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import {
  checkGenericOpenCoreBoundary,
  matchesWorkflowPathList,
  parseWorkflowEventPaths,
} from './check-mobile-spec.mjs'

const deleted = new Set(execFileSync('git', ['ls-files', '-z', '--deleted'], { encoding: 'utf8' }).split('\0'))
const tracked = execFileSync('git', ['ls-files', '-z'], { encoding: 'utf8' }).split('\0').filter(file => file && !deleted.has(file))
const inputs = tracked.filter(file =>
  /(?:^|\/)(?:package\.json|pubspec\.yaml|pnpm-workspace\.yaml|vite(?:st)?\.config\.[^/]+|tsconfig[^/]*\.json)$/.test(file) ||
  file.startsWith('.github/workflows/'),
)

test('public manifests, build configurations and workflows respect Open-Core boundaries', () => {
  const paths = parseWorkflowEventPaths(readFileSync('.github/workflows/mobile-spec.yml', 'utf8'))
  for (const file of ['package.json', 'pnpm-workspace.yaml', 'apps/native/pubspec.yaml',
    'apps/web/vite.config.ts', 'tsconfig.json', 'packages/vue-core/tsconfig.json',
    'packages/client-core/package.json', '.github/workflows/security.yml'])
    assert(inputs.includes(file), 'unscanned input ' + file)
  for (const event of ['push', 'pull_request'])
    for (const file of inputs)
      assert(matchesWorkflowPathList(paths[event], file), event + ' misses ' + file)
  checkGenericOpenCoreBoundary(process.cwd(), inputs)
  console.log('Open-Core build inputs checked', inputs.length)
})
