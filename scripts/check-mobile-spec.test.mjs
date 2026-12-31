import assert from 'node:assert/strict'
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import {
  AGENTS_MAX_BYTES,
  checkGenericOpenCoreBoundary,
  checkMobileSpec,
  collectMiniProgramPages,
  collectOpenCoreScannedFiles,
  extractMarkdownHeadingSlugs,
  matchesWorkflowPathList,
  parseWorkflowEventPaths,
  validateMarkdownLinksAndAnchors,
} from './check-mobile-spec.mjs'

const repoRoot = fileURLToPath(new URL('..', import.meta.url))

function copyRequiredTree(destRoot) {
  const dirsToCopy = ['docs/mobile', 'spec/mobile', 'apps/miniprogram/src', '.github/workflows']
  const filesToCopy = [
    '.flutter-version',
    'CODE_OF_CONDUCT.md',
    'LICENSE',
    'SECURITY.md',
    'apps/native/test/fonts/LICENSE',
    'README.md',
    'CONTRIBUTING.md',
    'AGENTS.md',
    'THIRD_PARTY_NOTICES.md',
    'Makefile',
    'apps/native/test/delivery_test.dart',
    'apps/native/test/platform_bridge_test.dart',
    'apps/native/test/push_lifecycle_test.dart',
    'backend/pkg/app/delivery_test.go',
    'backend/pkg/app/push_test.go',
    'backend/pkg/app/resources_test.go',
    'scripts/check-android-push.py',
    'scripts/check-mobile-artifacts.mjs',
    'scripts/check-mobile-artifacts.test.mjs',
    'scripts/check-platform-bridge.mjs',
    'docs/architecture.md',
    'docs/workflow.md',
    'apps/native/docs/openharmony.md',
    'apps/native/README.md',
    'apps/miniprogram/README.md',
    'apps/native/test/scoped_image_test.dart',
    'crates/stuhelper-core-wasm/examples/validate-mvp.rs',
    'scripts/build-core-wasm.mjs',
    'scripts/build-core-wasm.test.mjs',
    'scripts/check-rust-core.mjs',
    'scripts/check-mobile-spec.mjs',
    'scripts/check-mobile-spec.test.mjs',
    'scripts/open-core.test.mjs',
    'scripts/wasm-budget.test.mjs',
    'scripts/check-miniprogram.mjs',
    'apps/native/test/rust_core_ffi_test.dart',
    'backend/internal/domains/wiki/kernel_vectors_test.go',
    'crates/stuhelper-core-ffi/src/lib.rs',
    'crates/stuhelper-core-rs/tests/golden.rs',
    'crates/stuhelper-core-rs/tests/wiki_vectors.json',
    'packages/client-core/src/core-wasm.test.ts',
    'scripts/miniprogram-rendering.mjs',
    'scripts/miniprogram-rendering.test.mjs',
    'scripts/check-weapp-globals.mjs',
    'scripts/p01-weapp-globals.test.mjs',
    'scripts/generate-client.mjs',
    'scripts/prepare-flutter-api.mjs',
    'scripts/sync-flutter-l10n.mjs',
    'eslint.config.mjs',
    'apps/native/test/architecture_test.dart',
    'apps/native/test/client_test.dart',
    'apps/native/test/p05_runtime_scope_test.dart',
    'apps/native/test/wiki_test.dart',
    'apps/miniprogram/src/subpackages/wiki/ast.test.ts',
    'apps/web/src/features/wiki/wiki.test.ts',
  ]
  for (const rel of dirsToCopy) {
    cpSync(join(repoRoot, rel), join(destRoot, rel), { recursive: true })
  }
  for (const rel of filesToCopy) {
    cpSync(join(repoRoot, rel), join(destRoot, rel), { recursive: true })
  }
}

function withTempPublicCopy(fn) {
  const dir = mkdtempSync(join(tmpdir(), 'stuhelper-mobile-spec-'))
  try {
    copyRequiredTree(dir)
    return fn(dir)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

function mutateJson(root, relPath, mutator) {
  const abs = join(root, relPath)
  const data = JSON.parse(readFileSync(abs, 'utf8'))
  mutator(data)
  writeFileSync(abs, JSON.stringify(data, null, 2) + '\n')
}

test('passes baseline checkMobileSpec on repository and covers all 31 Open-Core files', () => {
  const summary = checkMobileSpec(repoRoot)
  assert(summary.agentsBytes <= AGENTS_MAX_BYTES)
  assert.equal(summary.checkedDocs, 18)
  assert.equal(summary.specCount, 8)
  assert.equal(summary.pageCount, 43)
  assert.equal(summary.scannedOpenCoreFiles, 31)

  const scanned = new Set(collectOpenCoreScannedFiles(repoRoot))
  for (const required of ['README.md', 'CONTRIBUTING.md', '.github/workflows/ci.yml']) {
    assert(scanned.has(required), `Missing ${required} from Open-Core scan list`)
  }
})

test('Android manifest audit covers native, plugin and build inputs on push and PR (MOB-PUSH-01)', () => {
  const workflow = join(repoRoot, '.github/workflows/rust-mobile-artifacts.yml')
  const paths = parseWorkflowEventPaths(readFileSync(workflow, 'utf8'))
  for (const event of ['push', 'pull_request']) {
    for (const file of [
      'apps/native/android/app/src/main/AndroidManifest.xml',
      'apps/native/pubspec.yaml',
      'apps/native/pubspec.lock',
      'apps/native/ffigen.yaml',
      '.flutter-version',
      'scripts/build-core-wasm.mjs',
      'scripts/check-android-push.py',
      'Makefile',
    ]) {
      assert(matchesWorkflowPathList(paths[event], file), `${event} misses ${file}`)
    }
  }
})

test('rejects AGENTS.md exceeding byte budget', () => {
  withTempPublicCopy((dir) => {
    writeFileSync(join(dir, 'AGENTS.md'), 'a'.repeat(AGENTS_MAX_BYTES + 1))
    assert.throws(() => checkMobileSpec(dir), /exceeds 4096 byte budget/)
  })
})

test('rejects broken same-file and cross-file Markdown heading anchors', () => {
  const slugs = extractMarkdownHeadingSlugs('## `memory_only`\n\n### _Emphasized_ Heading\n')
  assert(slugs.has('memory_only'))
  assert(!slugs.has('memoryonly'))
  assert(slugs.has('emphasized-heading'))

  withTempPublicCopy((dir) => {
    const readme = join(dir, 'README.md')
    writeFileSync(readme, readFileSync(readme, 'utf8') + '\n[broken](#nonexistent-anchor)\n')
    assert.throws(() => checkMobileSpec(dir), /Broken Markdown heading anchor/)
  })

  withTempPublicCopy((dir) => {
    const doc = join(dir, 'docs/mobile/README.md')
    writeFileSync(doc, readFileSync(doc, 'utf8') + '\n[broken](./abi.md#missing-heading)\n')
    assert.throws(
      () => validateMarkdownLinksAndAnchors(dir, ['docs/mobile/README.md']),
      /Broken cross-file Markdown anchor/,
    )
  })
})

test('rejects directory verifiers and unanchored current gates (DOC-MOB-02)', () => {
  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/gates.json', (spec) => {
      const gate = spec.gates.find((g) => g.id === 'MOB-OC-01')
      gate.verifier = ['scripts']
      gate.verifierAnchors = { scripts: ['anything'] }
    })
    assert.throws(() => checkMobileSpec(dir), /must be a regular file, not a directory/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/gates.json', (spec) => {
      const gate = spec.gates.find((g) => g.id === 'MOB-CACHE-02')
      gate.status = 'current'
      gate.plannedVerifier = null
      gate.verifier = ['apps/native/test/client_test.dart']
      gate.verifierAnchors = { 'apps/native/test/client_test.dart': ['NONEXISTENT_ANCHOR_XYZ'] }
    })
    assert.throws(() => checkMobileSpec(dir), /anchor .* not found/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/gates.json', (spec) => {
      const gate = spec.gates.find((g) => g.id === 'MOB-CACHE-01')
      gate.plannedVerifiers = ['apps/native/test/client_test.dart']
    })
    assert.throws(() => checkMobileSpec(dir), /must not carry plannedVerifiers/)
  })
})

test('enforces cross-file WASM, ABI, and spec invariants', () => {
  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/wasm.json', (spec) => {
      spec.miniprogram.modules[0].independent = true
    })
    assert.throws(() => checkMobileSpec(dir), /must set independent: false/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/wasm.json', (spec) => {
      spec.miniprogram.modules[0].initialLinearMemoryPages = 129
      spec.miniprogram.modules[0].maxLinearMemoryPages = 128
    })
    assert.throws(() => checkMobileSpec(dir), /initialLinearMemoryPages must be <= maxLinearMemoryPages/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/wasm.json', (spec) => {
      spec.miniprogram.modules[0].abiVersion = 999
    })
    assert.throws(() => checkMobileSpec(dir), /abiVersion .* must equal abi\.json/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/wasm.json', (spec) => {
      spec.compilerProfile.binaryValidatorCommand = 'wasm-tools validate --features=mvp,simd'
    })
    assert.throws(() => checkMobileSpec(dir), /strictly --features=mvp/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/abi.json', (spec) => {
      spec.errorCodes = spec.errorCodes.filter((e) => e.name !== 'SH_ERR_BUFFER_TOO_SMALL')
    })
    assert.throws(() => checkMobileSpec(dir), /undefined error code SH_ERR_BUFFER_TOO_SMALL/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/abi.json', (spec) => {
      spec.cAbi.mandatoryExports = ['sh_core_nonexistent_fn']
    })
    assert.throws(() => checkMobileSpec(dir), /undefined operation/)
  })
})

test('enforces Mini Program page parity, retained WebView, and disableABTest bans', () => {
  assert.throws(
    () => collectMiniProgramPages({ pages: ['pages/discover', 'pages/discover'], subPackages: [] }),
    /duplicate page path/,
  )

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'apps/miniprogram/src/app.json', (app) => {
      app.rendererOptions = { skyline: { disableABTest: true } }
    })
    assert.throws(() => checkMobileSpec(dir), /must not set global rendererOptions\.skyline\.disableABTest/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'apps/miniprogram/src/pages/discover.json', (page) => {
      page.renderer = 'skyline'
    })
    assert.throws(() => checkMobileSpec(dir), /currentRenderer mismatch/)
  })

  withTempPublicCopy((dir) => {
    mutateJson(dir, 'spec/mobile/renderers.json', (spec) => {
      const legal = spec.pages.find((p) => p.migrationStage === 'webview_retained')
      legal.currentRenderer = 'skyline'
    })
    assert.throws(() => checkMobileSpec(dir), /retained WebView page .* must keep currentRenderer "webview"/)
  })
})

test('rejects generic Open-Core boundary escapes and non-public extension namespaces (MOB-OC-01)', () => {
  withTempPublicCopy((dir) => {
    const target = join(dir, 'docs/mobile/abi.md')
    const syntheticScope = ['@synthetic', '-ext/core-pkg'].join('')
    writeFileSync(target, readFileSync(target, 'utf8') + `\nSee ${syntheticScope}.\n`)
    assert.throws(
      () => checkGenericOpenCoreBoundary(dir, ['docs/mobile/abi.md']),
      /Open-Core boundary violation/,
    )
  })

  assert.equal(
    matchesWorkflowPathList(['apps/native/test/wiki_test.dart', '!apps/native/test/wiki_test.dart'], 'apps/native/test/wiki_test.dart'),
    false,
  )

  withTempPublicCopy((dir) => {
    const wfPath = join(dir, '.github/workflows/mobile-spec.yml')
    const raw = readFileSync(wfPath, 'utf8')
    const replaced = raw.replace("      - 'apps/native/test/wiki_test.dart'\n", '')
    assert.notEqual(replaced, raw)
    writeFileSync(wfPath, replaced)
    assert.throws(() => checkMobileSpec(dir), /on\.push\.paths does not cover required file/)
  })
})
