import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

export const AGENTS_MAX_BYTES = 4096
export const ALLOWED_SPEC_STATUSES = new Set([
  'current',
  'required',
  'experimental',
  'deferred',
])
export const ALLOWED_PHASES = new Set([
  'Phase 0A',
  'Phase 0B',
  'Phase 1A',
  'Phase 1B',
  'Phase 2',
])
export const ALLOWED_METRIC_KINDS = new Set([
  'target',
  'baseline',
  'enforced_limit',
])
export const ALLOWED_RENDERERS = new Set(['webview', 'skyline'])

export const REQUIRED_MOBILE_DOCS = [
  'README.md',
  'runtime.md',
  'rendering.md',
  'kernel.md',
  'abi.md',
  'wasm.md',
  'toolchain.md',
  'decisions.md',
  'acceptance.md',
]

export const REQUIRED_MOBILE_SPECS = [
  'gates.json',
  'performance.json',
  'renderers.json',
  'platforms.json',
  'kernel.json',
  'abi.json',
  'wasm.json',
  'artifacts.json',
]

export const LINK_CHECKED_DOCS = [
  'README.md',
  'CONTRIBUTING.md',
  'AGENTS.md',
  'THIRD_PARTY_NOTICES.md',
  'docs/architecture.md',
  'docs/workflow.md',
  'apps/native/docs/openharmony.md',
  'apps/native/README.md',
  'apps/miniprogram/README.md',
]

export const OPEN_CORE_EXTRA_SCANNED_FILES = [
  'scripts/check-mobile-spec.mjs',
  'scripts/check-mobile-spec.test.mjs',
  'Makefile',
  '.github/workflows/ci.yml',
  '.github/workflows/mobile-spec.yml',
]

export function isPathInsideRoot(root, candidate) {
  const rel = relative(resolve(root), resolve(candidate))
  return rel === '' || (rel !== '..' && !rel.startsWith(`..${sep}`) && !isAbsolute(rel))
}

function stripFencedCodeBlocks(markdown) {
  return markdown
    .replace(/^```[\s\S]*?^```/gm, '')
    .replace(/^~~~[\s\S]*?^~~~/gm, '')
}

function stripCodeFromMarkdown(markdown) {
  return stripFencedCodeBlocks(markdown).replace(/`[^`\n]*`/g, '')
}

export function extractMarkdownLinks(markdown) {
  const cleaned = stripCodeFromMarkdown(markdown)
  const links = []

  for (const match of cleaned.matchAll(
    /!?\[[^\]]*\]\(\s*(?:<([^>\n]+)>|([^)\s]+))(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)/g,
  )) {
    const raw = (match[1] ?? match[2] ?? '').trim()
    if (raw) links.push(raw)
  }

  for (const match of cleaned.matchAll(
    /^[ \t]{0,3}\[[^\]]+\]:[ \t]*(?:<([^>\n]+)>|(\S+))/gm,
  )) {
    const raw = (match[1] ?? match[2] ?? '').trim()
    if (raw) links.push(raw)
  }

  return links
}

function stripMarkdownEmphasisOutsideCode(text) {
  const codeSpans = []
  const withPlaceholders = text.replace(/`([^`]*)`/g, (_, code) => {
    const idx = codeSpans.push(code) - 1
    return `@@SHCODESPAN${idx}@@`
  })

  let out = withPlaceholders
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/<[^>]+>/g, '')

  let prev
  do {
    prev = out
    out = out
      .replace(/(\*{1,3}|~~)(?=\S)(.+?)(?<=\S)\1/g, '$2')
      .replace(
        /(^|[^\p{L}\p{N}_])(_{1,3})(?=\S)(.+?)(?<=\S)\2(?=$|[^\p{L}\p{N}_])/gu,
        '$1$3',
      )
  } while (out !== prev)

  return out.replace(/@@SHCODESPAN(\d+)@@/g, (_, idx) => codeSpans[Number(idx)])
}

function normalizeHeadingForSlug(rawHeading) {
  return stripMarkdownEmphasisOutsideCode(rawHeading)
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\p{M} _-]/gu, '')
    .replace(/ /g, '-')
}

export function extractMarkdownHeadingSlugs(markdown) {
  const withoutFences = stripFencedCodeBlocks(markdown)
  const slugs = new Set()
  const counts = new Map()

  for (const match of withoutFences.matchAll(/^#{1,6}[ \t]+(.+?)[ \t]*#*[ \t]*$/gm)) {
    const base = normalizeHeadingForSlug(match[1])
    if (!base) continue
    const seen = counts.get(base) ?? 0
    counts.set(base, seen + 1)
    slugs.add(seen === 0 ? base : `${base}-${seen}`)
  }

  return slugs
}

export function walkFiles(dir, out = []) {
  if (!existsSync(dir)) return out
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name)
    if (entry.isDirectory()) {
      walkFiles(full, out)
    } else {
      out.push(full)
    }
  }
  return out
}

function decodeLinkSegment(segment) {
  try {
    return decodeURIComponent(segment)
  } catch {
    return segment
  }
}

export function validateMarkdownLinksAndAnchors(root, docRelPaths) {
  const headingCache = new Map()
  const getSlugs = (absFile) => {
    if (!headingCache.has(absFile)) {
      headingCache.set(absFile, extractMarkdownHeadingSlugs(readFileSync(absFile, 'utf8')))
    }
    return headingCache.get(absFile)
  }

  let checkedLinks = 0
  let checkedAnchors = 0

  for (const relDoc of docRelPaths) {
    const absDoc = join(root, relDoc)
    assert(existsSync(absDoc) && statSync(absDoc).isFile(), `Missing referenced document: ${relDoc}`)
    const content = readFileSync(absDoc, 'utf8')
    const selfSlugs = getSlugs(absDoc)

    for (const rawTarget of extractMarkdownLinks(content)) {
      if (
        rawTarget.startsWith('http://') ||
        rawTarget.startsWith('https://') ||
        rawTarget.startsWith('mailto:') ||
        rawTarget.startsWith('tel:')
      ) {
        continue
      }

      const hashIndex = rawTarget.indexOf('#')
      const pathPartRaw = hashIndex >= 0 ? rawTarget.slice(0, hashIndex) : rawTarget
      const anchorRaw = hashIndex >= 0 ? rawTarget.slice(hashIndex + 1) : ''
      const cleanPathPart = decodeLinkSegment(pathPartRaw.split('?')[0])
      const anchor = decodeLinkSegment(anchorRaw).trim().toLowerCase()

      if (!cleanPathPart) {
        assert(
          anchor.length > 0 && selfSlugs.has(anchor),
          `Broken Markdown heading anchor in ${relDoc}: "#${anchorRaw}"`,
        )
        checkedLinks++
        checkedAnchors++
        continue
      }

      const resolved = resolve(dirname(absDoc), cleanPathPart)
      assert(
        isPathInsideRoot(root, resolved),
        `Repository-escaping Markdown link in ${relDoc}: "${rawTarget}"`,
      )
      assert(
        existsSync(resolved),
        `Broken Markdown link in ${relDoc}: "${rawTarget}" -> ${relative(root, resolved)}`,
      )
      checkedLinks++

      if (anchor.length > 0) {
        assert(
          statSync(resolved).isFile() && resolved.endsWith('.md'),
          `Markdown anchor link in ${relDoc} does not target a Markdown file: "${rawTarget}"`,
        )
        const targetSlugs = getSlugs(resolved)
        assert(
          targetSlugs.has(anchor),
          `Broken cross-file Markdown anchor in ${relDoc}: "${rawTarget}" (missing heading "#${anchor}" in ${relative(root, resolved)})`,
        )
        checkedAnchors++
      }
    }
  }

  return { checkedLinks, checkedAnchors }
}

export function assertNonEmptyString(value, message) {
  assert(typeof value === 'string' && value.trim().length > 0, message)
}

export function assertNonEmptyArray(value, message) {
  assert(Array.isArray(value) && value.length > 0, message)
}

export function assertPositiveInteger(value, message) {
  assert(Number.isInteger(value) && value > 0, message)
}

export function assertNonNegativeInteger(value, message) {
  assert(Number.isInteger(value) && value >= 0, message)
}

export function assertValidStatus(value, label) {
  assert(
    typeof value === 'string' && ALLOWED_SPEC_STATUSES.has(value),
    `${label} has invalid status "${String(value)}"`,
  )
}

export function assertValidPhase(value, label) {
  assert(
    typeof value === 'string' && ALLOWED_PHASES.has(value),
    `${label} has invalid phase "${String(value)}"`,
  )
}

export function assertStatusAndPhase(obj, label, { requirePhase = true } = {}) {
  assert(obj && typeof obj === 'object' && !Array.isArray(obj), `${label} must be an object`)
  assertValidStatus(obj.status, `${label}.status`)
  if (requirePhase || obj.status !== 'current') {
    assertValidPhase(obj.phase, `${label}.phase`)
  }
}

export function validateStatusesRecursive(value, fileLabel, pointer) {
  if (Array.isArray(value)) {
    value.forEach((item, index) => validateStatusesRecursive(item, fileLabel, `${pointer}[${index}]`))
    return
  }
  if (!value || typeof value !== 'object') return

  for (const [key, child] of Object.entries(value)) {
    const childPath = `${pointer}.${key}`
    if (key === 'status' || key === 'skylineStatus') {
      assertValidStatus(child, `${fileLabel} ${childPath}`)
      continue
    }
    validateStatusesRecursive(child, fileLabel, childPath)
  }
}

export function validateGateAuthenticity(root, gatesSpec, fileLabel) {
  assertValidStatus(gatesSpec.status, `${fileLabel} $.status`)
  assertNonEmptyArray(gatesSpec.allowedStatuses, `${fileLabel} missing allowedStatuses`)
  assert.deepEqual(
    [...gatesSpec.allowedStatuses].sort(),
    [...ALLOWED_SPEC_STATUSES].sort(),
    `${fileLabel} allowedStatuses must match canonical 4 statuses`,
  )
  assertNonEmptyArray(gatesSpec.gates, `${fileLabel} must declare at least one gate`)

  const seenGateIds = new Set()
  const gatesById = new Map()
  const currentVerifierPaths = new Set()
  let currentGateCount = 0

  for (let index = 0; index < gatesSpec.gates.length; index++) {
    const gate = gatesSpec.gates[index]
    const prefix = `${fileLabel} gates[${index}]`
    assert(gate && typeof gate === 'object', `${prefix} must be an object`)
    assertNonEmptyString(gate.id, `${prefix} missing string id`)
    assert(!seenGateIds.has(gate.id), `${fileLabel} duplicate gate id: ${gate.id}`)
    seenGateIds.add(gate.id)
    gatesById.set(gate.id, gate)

    assertValidStatus(gate.status, `${fileLabel} gate ${gate.id}.status`)
    assertValidPhase(gate.phase, `${fileLabel} gate ${gate.id}.phase`)
    assertNonEmptyString(gate.doc, `${fileLabel} gate ${gate.id} missing doc`)
    const absDoc = resolve(root, gate.doc)
    assert(
      isPathInsideRoot(root, absDoc) && existsSync(absDoc) && statSync(absDoc).isFile(),
      `${fileLabel} gate ${gate.id} references missing or non-file doc: ${gate.doc}`,
    )
    assertNonEmptyString(gate.summary, `${fileLabel} gate ${gate.id} missing summary`)
    assertNonEmptyString(gate.negativeCase, `${fileLabel} gate ${gate.id} missing negativeCase`)

    if (gate.status === 'current') {
      currentGateCount++
      assert(
        gate.plannedVerifier === undefined || gate.plannedVerifier === null,
        `${fileLabel} gate ${gate.id} is marked current and must not carry plannedVerifier`,
      )
      assert(
        gate.plannedVerifiers === undefined || gate.plannedVerifiers === null,
        `${fileLabel} gate ${gate.id} is marked current and must not carry plannedVerifiers`,
      )
      assert(
        Array.isArray(gate.verifier) && gate.verifier.length > 0,
        `Gate ${gate.id} is marked current but declares no verifier array`,
      )
      assert(
        gate.verifierAnchors &&
          typeof gate.verifierAnchors === 'object' &&
          !Array.isArray(gate.verifierAnchors),
        `Gate ${gate.id} is marked current but missing verifierAnchors map`,
      )

      const anchorKeys = Object.keys(gate.verifierAnchors).sort()
      const verifierKeys = [...new Set(gate.verifier)].sort()
      assert.equal(verifierKeys.length, gate.verifier.length, `Gate ${gate.id} declares duplicate verifier paths`)
      assert.deepEqual(
        anchorKeys,
        verifierKeys,
        `Gate ${gate.id} verifierAnchors keys must match verifier paths exactly`,
      )

      for (const verifierPath of gate.verifier) {
        assertNonEmptyString(verifierPath, `Gate ${gate.id} has empty verifier path`)
        const absVerifier = resolve(root, verifierPath)
        assert(
          isPathInsideRoot(root, absVerifier),
          `Gate ${gate.id} verifier escapes repository root: ${verifierPath}`,
        )
        assert(
          existsSync(absVerifier),
          `Gate ${gate.id} is marked current but verifier does not exist: ${verifierPath}`,
        )
        assert(
          statSync(absVerifier).isFile(),
          `Gate ${gate.id} verifier must be a regular file, not a directory: ${verifierPath}`,
        )
        currentVerifierPaths.add(verifierPath)

        const anchors = gate.verifierAnchors[verifierPath]
        assertNonEmptyArray(
          anchors,
          `Gate ${gate.id} must declare at least one anchor for verifier ${verifierPath}`,
        )
        const sourceText = readFileSync(absVerifier, 'utf8')
        for (const anchor of anchors) {
          assertNonEmptyString(anchor, `Gate ${gate.id} has empty anchor for ${verifierPath}`)
          assert(
            sourceText.includes(anchor),
            `Gate ${gate.id} anchor "${anchor}" not found in ${verifierPath}`,
          )
        }
      }
    } else {
      assert.equal(gate.verifier, null, `Non-current gate ${gate.id} must set verifier to null`)
      assert(
        gate.verifierAnchors === undefined,
        `Non-current gate ${gate.id} must not declare verifierAnchors`,
      )
      const hasPlanned =
        (typeof gate.plannedVerifier === 'string' && gate.plannedVerifier.trim().length > 0) ||
        (Array.isArray(gate.plannedVerifiers) &&
          gate.plannedVerifiers.length > 0 &&
          gate.plannedVerifiers.every((item) => typeof item === 'string' && item.trim().length > 0))
      assert(
        hasPlanned,
        `Non-current gate ${gate.id} must declare plannedVerifier or plannedVerifiers`,
      )
    }
  }

  assert(currentGateCount > 0, `${fileLabel} expected at least one current gate`)
  return {
    gateCount: gatesSpec.gates.length,
    currentGateCount,
    gateIds: seenGateIds,
    gatesById,
    currentVerifierPaths,
  }
}

export function validatePerformanceSpec(data, fileLabel) {
  assertValidStatus(data.status, `${fileLabel} $.status`)
  assertNonEmptyString(data.note, `${fileLabel} missing note`)
  assertNonEmptyArray(data.allowedMetricKinds, `${fileLabel} missing allowedMetricKinds`)
  assert.deepEqual(
    [...data.allowedMetricKinds].sort(),
    [...ALLOWED_METRIC_KINDS].sort(),
    `${fileLabel} allowedMetricKinds must match target/baseline/enforced_limit`,
  )
  assertNonEmptyArray(data.metrics, `${fileLabel} must declare at least one metric`)

  const seenIds = new Set()
  const numericBoundKeys = [
    'max',
    'min',
    'mainstreamMax',
    'lowMemoryMax',
    'minRelativeReduction',
    'orAbsoluteMissedFrameMax',
  ]
  for (let i = 0; i < data.metrics.length; i++) {
    const m = data.metrics[i]
    const label = `${fileLabel} metrics[${i}]`
    assert(m && typeof m === 'object', `${label} must be an object`)
    assertNonEmptyString(m.id, `${label} missing id`)
    assert(!seenIds.has(m.id), `${fileLabel} duplicate metric id: ${m.id}`)
    seenIds.add(m.id)
    assertValidStatus(m.status, `${label} (${m.id}).status`)
    assert(
      typeof m.metricKind === 'string' && ALLOWED_METRIC_KINDS.has(m.metricKind),
      `${label} (${m.id}) has invalid metricKind "${String(m.metricKind)}"`,
    )
    assertValidPhase(m.phase, `${label} (${m.id}).phase`)
    assertNonEmptyString(m.unit, `${label} (${m.id}) missing unit`)
    assertNonEmptyString(m.methodology, `${label} (${m.id}) missing methodology`)
    const hasNumericBound = numericBoundKeys.some(
      (key) => typeof m[key] === 'number' && Number.isFinite(m[key]),
    )
    assert(hasNumericBound, `${label} (${m.id}) must declare at least one finite numeric bound`)
  }
}

export function validateKernelSpec(data, fileLabel, root) {
  assertValidStatus(data.status, `${fileLabel} $.status`)
  assert(data.workspace && typeof data.workspace === 'object', `${fileLabel} missing workspace`)
  assert.equal(
    data.workspace.independentWorkspace,
    true,
    `${fileLabel} workspace.independentWorkspace must be true`,
  )
  assertNonEmptyString(data.workspace.toolchainFile, `${fileLabel} missing toolchainFile`)
  assertNonEmptyString(data.workspace.lockFile, `${fileLabel} missing lockFile`)
  assertNonEmptyArray(data.workspace.crates, `${fileLabel} workspace.crates must be non-empty`)
  const seenCrates = new Set()
  for (const crate of data.workspace.crates) {
    assertNonEmptyString(crate.name, `${fileLabel} crate missing name`)
    assert(!seenCrates.has(crate.name), `${fileLabel} duplicate crate name: ${crate.name}`)
    seenCrates.add(crate.name)
    assertNonEmptyString(crate.path, `${fileLabel} crate ${crate.name} missing path`)
    assertNonEmptyString(crate.role, `${fileLabel} crate ${crate.name} missing role`)
  }
  assertNonEmptyArray(
    data.workspace.forbiddenDependencies,
    `${fileLabel} workspace.forbiddenDependencies must be non-empty`,
  )

  assertNonEmptyArray(data.modules, `${fileLabel} modules must be non-empty`)
  const seenModIds = new Set()
  for (const mod of data.modules) {
    assertNonEmptyString(mod.id, `${fileLabel} module missing id`)
    assert(!seenModIds.has(mod.id), `${fileLabel} duplicate module id: ${mod.id}`)
    seenModIds.add(mod.id)
    assertValidStatus(mod.status, `${fileLabel} module ${mod.id}.status`)
    assertValidPhase(mod.phase, `${fileLabel} module ${mod.id}.phase`)
    assertNonEmptyString(mod.doc, `${fileLabel} module ${mod.id} missing doc`)
    const absDoc = resolve(root, mod.doc)
    assert(
      isPathInsideRoot(root, absDoc) && existsSync(absDoc) && statSync(absDoc).isFile(),
      `${fileLabel} module ${mod.id} references missing doc: ${mod.doc}`,
    )
    assertNonEmptyString(mod.summary, `${fileLabel} module ${mod.id} missing summary`)
  }

  assertNonEmptyArray(data.prohibitedModules, `${fileLabel} prohibitedModules must be non-empty`)
  const seenProhibited = new Set()
  for (const item of data.prohibitedModules) {
    assertNonEmptyString(item.id, `${fileLabel} prohibitedModule missing id`)
    assert(!seenProhibited.has(item.id), `${fileLabel} duplicate prohibitedModule id: ${item.id}`)
    seenProhibited.add(item.id)
    assertNonEmptyString(item.reason, `${fileLabel} prohibitedModule ${item.id} missing reason`)
  }
}

export function validateWasmSpec(
  data,
  fileLabel,
  { expectedAbiVersion, maxInitialMemoryPages, maxLinearMemoryPages = 128 } = {},
) {
  assertValidStatus(data.status, `${fileLabel} $.status`)
  assert.equal(
    data.duplicateTsFallbackAllowed,
    false,
    `${fileLabel} duplicateTsFallbackAllowed must be false`,
  )
  assert(data.miniprogram && typeof data.miniprogram === 'object', `${fileLabel} missing miniprogram`)
  assert.equal(
    data.miniprogram.independentSubpackageAllowed,
    false,
    `${fileLabel} miniprogram.independentSubpackageAllowed must be false`,
  )
  assert.equal(
    data.miniprogram.requirePackOptionsIncludeWasmBr,
    true,
    `${fileLabel} miniprogram.requirePackOptionsIncludeWasmBr must be true`,
  )
  assert.equal(
    data.miniprogram.mainPackageBinaryDeltaBytesMax,
    0,
    `${fileLabel} miniprogram.mainPackageBinaryDeltaBytesMax must be 0`,
  )
  assertNonEmptyArray(data.miniprogram.modules, `${fileLabel} miniprogram.modules must be non-empty`)

  const seenModuleIds = new Set()
  for (const mod of data.miniprogram.modules) {
    assertNonEmptyString(mod.id, `${fileLabel} WASM module missing id`)
    assert(!seenModuleIds.has(mod.id), `${fileLabel} duplicate WASM module id: ${mod.id}`)
    seenModuleIds.add(mod.id)
    assertValidStatus(mod.status, `${fileLabel} WASM module ${mod.id}.status`)
    assertValidPhase(mod.phase, `${fileLabel} WASM module ${mod.id}.phase`)
    assertNonEmptyString(mod.subpackageRoot, `${fileLabel} WASM module ${mod.id} missing subpackageRoot`)
    assert.equal(mod.independent, false, `${fileLabel} WASM module ${mod.id} must set independent: false`)
    assert(
      Array.isArray(mod.pages) && mod.pages.length === 0,
      `${fileLabel} WASM module ${mod.id} pages must be an empty array []`,
    )
    assert.equal(
      mod.loaderPath,
      `${mod.subpackageRoot}/loader.js`,
      `${fileLabel} WASM module ${mod.id} loaderPath must match "${mod.subpackageRoot}/loader.js"`,
    )
    assert(
      typeof mod.packageAssetPath === 'string' &&
        mod.packageAssetPath.startsWith(`/${mod.subpackageRoot}/`) &&
        mod.packageAssetPath.endsWith('.wasm.br'),
      `${fileLabel} WASM module ${mod.id} packageAssetPath must start with "/${mod.subpackageRoot}/" and end with ".wasm.br"`,
    )
    assertPositiveInteger(mod.maxCompressedBytes, `${fileLabel} ${mod.id} invalid maxCompressedBytes`)
    assertPositiveInteger(mod.maxRawBytes, `${fileLabel} ${mod.id} invalid maxRawBytes`)
    assert(mod.maxCompressedBytes <= mod.maxRawBytes, `${fileLabel} ${mod.id} maxCompressedBytes > maxRawBytes`)
    assertPositiveInteger(mod.initialLinearMemoryPages, `${fileLabel} ${mod.id} invalid initialLinearMemoryPages`)
    assertPositiveInteger(mod.maxLinearMemoryPages, `${fileLabel} ${mod.id} invalid maxLinearMemoryPages`)
    assert(
      mod.maxLinearMemoryPages <= maxLinearMemoryPages,
      `${fileLabel} ${mod.id} maxLinearMemoryPages must be <= ${maxLinearMemoryPages}`,
    )
    assert(
      mod.initialLinearMemoryPages <= mod.maxLinearMemoryPages,
      `${fileLabel} ${mod.id} initialLinearMemoryPages must be <= maxLinearMemoryPages`,
    )
    if (maxInitialMemoryPages !== undefined) {
      assert(
        mod.initialLinearMemoryPages <= maxInitialMemoryPages,
        `${fileLabel} ${mod.id} initialLinearMemoryPages exceeds abi.json budget (${maxInitialMemoryPages})`,
      )
    }
    assertPositiveInteger(mod.abiVersion, `${fileLabel} ${mod.id} invalid abiVersion`)
    if (expectedAbiVersion !== undefined) {
      assert.equal(
        mod.abiVersion,
        expectedAbiVersion,
        `${fileLabel} ${mod.id} abiVersion (${mod.abiVersion}) must equal abi.json abiVersion (${expectedAbiVersion})`,
      )
    }
  }

  assert(data.web && typeof data.web === 'object', `${fileLabel} missing web section`)
  assert(data.nodeVmGate && typeof data.nodeVmGate === 'object', `${fileLabel} missing nodeVmGate`)
  assertNonEmptyArray(
    data.nodeVmGate.requiredNegativeTests,
    `${fileLabel} nodeVmGate.requiredNegativeTests must be non-empty`,
  )
  const seenScenarios = new Set()
  for (const scenario of data.nodeVmGate.requiredNegativeTests) {
    assertNonEmptyString(scenario, `${fileLabel} requiredNegativeTests entry must be non-empty string`)
    assert(
      !seenScenarios.has(scenario),
      `${fileLabel} nodeVmGate.requiredNegativeTests contains duplicate scenario: ${scenario}`,
    )
    seenScenarios.add(scenario)
  }
}

export function validateArtifactsSpec(data, fileLabel) {
  assertValidStatus(data.status, `${fileLabel} $.status`)
  assertNonEmptyArray(data.targets, `${fileLabel} targets must be non-empty`)
  const seenTargets = new Set()
  for (const target of data.targets) {
    assertNonEmptyString(target.id, `${fileLabel} target missing id`)
    assert(!seenTargets.has(target.id), `${fileLabel} duplicate target id: ${target.id}`)
    seenTargets.add(target.id)
    assertValidStatus(target.status, `${fileLabel} target ${target.id}.status`)
    assertValidPhase(target.phase, `${fileLabel} target ${target.id}.phase`)
    assertNonEmptyString(target.triple, `${fileLabel} target ${target.id} missing triple`)
    assertNonEmptyString(target.artifactKind, `${fileLabel} target ${target.id} missing artifactKind`)
    if (target.checks !== undefined) {
      assertNonEmptyArray(target.checks, `${fileLabel} target ${target.id} checks must be non-empty`)
    }
  }
  return seenTargets
}

export function collectMiniProgramPages(appJson) {
  assert(Array.isArray(appJson.pages), 'app.json missing pages array')
  assert(Array.isArray(appJson.subPackages), 'app.json missing subPackages array')
  const pages = []
  const seenPages = new Set()
  const seenSubRoots = new Set()
  for (const page of appJson.pages) {
    assertNonEmptyString(page, 'app.json pages entry must be a non-empty string')
    assert(!seenPages.has(page), `app.json contains duplicate page path: ${page}`)
    seenPages.add(page)
    pages.push(page)
  }
  for (const sp of appJson.subPackages) {
    assertNonEmptyString(sp.root, 'subPackage missing root')
    assert(!seenSubRoots.has(sp.root), `app.json contains duplicate subPackage root: ${sp.root}`)
    seenSubRoots.add(sp.root)
    assert(Array.isArray(sp.pages), `subPackage ${sp.root} missing pages array`)
    for (const page of sp.pages) {
      assertNonEmptyString(page, `subPackage ${sp.root} page entry must be a non-empty string`)
      const fullPath = `${sp.root}/${page}`
      assert(!seenPages.has(fullPath), `app.json contains duplicate page path: ${fullPath}`)
      seenPages.add(fullPath)
      pages.push(fullPath)
    }
  }
  return pages
}

export function collectMiniProgramPagePackages(appJson) {
  const map = new Map()
  const seenSubRoots = new Set()
  assert(Array.isArray(appJson.pages), 'app.json missing pages array')
  assert(Array.isArray(appJson.subPackages), 'app.json missing subPackages array')
  for (const page of appJson.pages) {
    assertNonEmptyString(page, 'app.json pages entry must be a non-empty string')
    assert(!map.has(page), `app.json contains duplicate page path: ${page}`)
    map.set(page, 'main')
  }
  for (const sp of appJson.subPackages) {
    assertNonEmptyString(sp.root, 'subPackage missing root')
    assert(!seenSubRoots.has(sp.root), `app.json contains duplicate subPackage root: ${sp.root}`)
    seenSubRoots.add(sp.root)
    assert(Array.isArray(sp.pages), `subPackage ${sp.root} missing pages array`)
    for (const page of sp.pages) {
      assertNonEmptyString(page, `subPackage ${sp.root} page entry must be a non-empty string`)
      const fullPath = `${sp.root}/${page}`
      assert(!map.has(fullPath), `app.json contains duplicate page path: ${fullPath}`)
      map.set(fullPath, sp.root)
    }
  }
  return map
}

export function assertAppJsonRendererConstraints(appJson, label) {
  assert(appJson.renderer !== 'skyline', `${label} must not set global renderer to skyline`)
  assert(
    !Object.hasOwn(appJson.rendererOptions?.skyline ?? {}, 'disableABTest'),
    `${label} must not set global rendererOptions.skyline.disableABTest`,
  )
}

export function validateMiniProgramRenderers(
  renderersSpec,
  expectedPageToPackage,
  defaultAppRenderer,
  readPageConfig,
  fileLabel,
  mismatchMessage,
) {
  assertValidStatus(renderersSpec.status, `${fileLabel} $.status`)
  assertNonEmptyArray(renderersSpec.pages, `${fileLabel} missing pages array`)

  const declaredPages = []
  const seen = new Set()
  for (let i = 0; i < renderersSpec.pages.length; i++) {
    const entry = renderersSpec.pages[i]
    const prefix = `${fileLabel} pages[${i}]`
    assert(entry && typeof entry === 'object', `${prefix} must be an object`)
    assertNonEmptyString(entry.path, `${prefix} missing path`)
    assert(!seen.has(entry.path), `${fileLabel} contains duplicate page path: ${entry.path}`)
    seen.add(entry.path)
    declaredPages.push(entry.path)

    assertNonEmptyString(entry.package, `${prefix} (${entry.path}) missing package`)
    assert(
      ALLOWED_RENDERERS.has(entry.currentRenderer),
      `${prefix} (${entry.path}) invalid currentRenderer "${String(entry.currentRenderer)}"`,
    )
    assert(
      ALLOWED_RENDERERS.has(entry.targetRenderer),
      `${prefix} (${entry.path}) invalid targetRenderer "${String(entry.targetRenderer)}"`,
    )
    assertNonEmptyString(entry.migrationStage, `${prefix} (${entry.path}) missing migrationStage`)
    assertValidStatus(entry.status, `${prefix} (${entry.path}).status`)
    assertValidStatus(entry.skylineStatus, `${prefix} (${entry.path}).skylineStatus`)

    const isRetainedWebview =
      entry.targetRenderer === 'webview' ||
      entry.migrationStage === 'webview_retained' ||
      entry.skylineStatus === 'deferred'
    if (isRetainedWebview) {
      assert.equal(
        entry.currentRenderer,
        'webview',
        `${fileLabel} retained WebView page ${entry.path} must keep currentRenderer "webview"`,
      )
    }
  }

  const expectedPages = [...expectedPageToPackage.keys()]
  assert.deepEqual([...declaredPages].sort(), [...expectedPages].sort(), mismatchMessage)

  for (const entry of renderersSpec.pages) {
    const expectedPkg = expectedPageToPackage.get(entry.path)
    assert.equal(
      entry.package,
      expectedPkg,
      `${fileLabel} page ${entry.path} package mismatch: declared "${entry.package}", actual "${expectedPkg}"`,
    )
    const pageConfig = readPageConfig(entry.path)
    const actualRenderer = pageConfig?.renderer ?? defaultAppRenderer ?? 'webview'
    assert.equal(
      entry.currentRenderer,
      actualRenderer,
      `${fileLabel} page ${entry.path} currentRenderer mismatch: declared "${entry.currentRenderer}", actual "${actualRenderer}"`,
    )
    const approvedSkyline =
      entry.currentRenderer === 'skyline' &&
      entry.targetRenderer === 'skyline' &&
      entry.skylineStatus === 'current'
    if (!approvedSkyline) {
      assert(
        !Object.hasOwn(pageConfig?.rendererOptions?.skyline ?? {}, 'disableABTest'),
        `${fileLabel} page ${entry.path} must not set rendererOptions.skyline.disableABTest unless approved for skyline`,
      )
    }
  }

  return declaredPages
}

function validateImageLongEdgeCaps(caps, label) {
  assert(caps && typeof caps === 'object', `${label} missing long-edge caps object`)
  assert(caps.mainstream && typeof caps.mainstream === 'object', `${label}.mainstream missing`)
  assert(caps.lowMemory && typeof caps.lowMemory === 'object', `${label}.lowMemory missing`)
  assertPositiveInteger(caps.mainstream.thumbnail, `${label}.mainstream.thumbnail invalid`)
  assertPositiveInteger(caps.mainstream.inline, `${label}.mainstream.inline invalid`)
  assertPositiveInteger(caps.lowMemory.thumbnail, `${label}.lowMemory.thumbnail invalid`)
  assertPositiveInteger(caps.lowMemory.inline, `${label}.lowMemory.inline invalid`)
  assert(
    caps.lowMemory.thumbnail <= caps.mainstream.thumbnail &&
      caps.lowMemory.inline <= caps.mainstream.inline &&
      caps.mainstream.thumbnail <= caps.mainstream.inline &&
      caps.lowMemory.thumbnail <= caps.lowMemory.inline,
    `${label} lowMemory caps must not exceed mainstream caps and thumbnail caps must not exceed inline caps`,
  )
}

function validatePublicSpecsSchema(root, parsedSpecs) {
  // 1. gates.json
  const gatesSpec = parsedSpecs['gates.json']
  assert(gatesSpec.contracts && typeof gatesSpec.contracts === 'object', 'gates.json missing contracts')
  const dp = gatesSpec.contracts.deliveryPurposes
  assertStatusAndPhase(dp, 'spec/mobile/gates.json contracts.deliveryPurposes')
  assert.deepEqual(dp.enum, ['public_cacheable', 'explicit_export', 'memory_only'])
  assert.equal(dp.noStoreOverridesClientTier, true)
  assert.equal(dp.downstreamMayOnlyTighten, true)
  assert.equal(dp.compositeTakesStrictest, true)
  assert.equal(dp.explicitExportDistinctFromCacheReuse, true)

  const imgDown = gatesSpec.contracts.imageDownsampling
  assertStatusAndPhase(imgDown, 'spec/mobile/gates.json contracts.imageDownsampling')
  validateImageLongEdgeCaps(imgDown.longEdgeCapsPx, 'gates.json imageDownsampling.longEdgeCapsPx')

  const startup = gatesSpec.contracts.startupAndRelease
  assertStatusAndPhase(startup, 'spec/mobile/gates.json contracts.startupAndRelease')
  assertNonEmptyString(startup.capabilitiesEndpoint, 'gates.json startupAndRelease missing capabilitiesEndpoint')

  const gateSummary = validateGateAuthenticity(root, gatesSpec, 'spec/mobile/gates.json')

  // 2. performance.json
  const perfSpec = parsedSpecs['performance.json']
  validateImageLongEdgeCaps(perfSpec.imageDecodeLongEdgeCapsPx, 'performance.json imageDecodeLongEdgeCapsPx')
  assert.deepEqual(
    perfSpec.imageDecodeLongEdgeCapsPx,
    imgDown.longEdgeCapsPx,
    'performance.json imageDecodeLongEdgeCapsPx must match gates.json longEdgeCapsPx',
  )
  validatePerformanceSpec(perfSpec, 'spec/mobile/performance.json')

  // 3. renderers.json (verified against actual apps/miniprogram/src/app.json and every page JSON)
  const renderersSpec = parsedSpecs['renderers.json']
  assert.equal(renderersSpec.globalSkylineAllowed, false, 'renderers.json globalSkylineAllowed must be false')
  assert.equal(
    renderersSpec.globalDisableABTestAllowed,
    false,
    'renderers.json globalDisableABTestAllowed must be false',
  )
  assertStatusAndPhase(renderersSpec.globalWxssPrerequisites, 'renderers.json globalWxssPrerequisites')
  assertStatusAndPhase(renderersSpec.skylineTdesignAllowlist, 'renderers.json skylineTdesignAllowlist')

  const appJsonPath = join(root, 'apps/miniprogram/src/app.json')
  assert(existsSync(appJsonPath), 'Missing apps/miniprogram/src/app.json')
  const appJson = JSON.parse(readFileSync(appJsonPath, 'utf8'))
  assertAppJsonRendererConstraints(appJson, 'apps/miniprogram/src/app.json')
  const pagePackages = collectMiniProgramPagePackages(appJson)
  const mpSrcRoot = join(root, 'apps/miniprogram/src')
  const declaredPages = validateMiniProgramRenderers(
    renderersSpec,
    pagePackages,
    appJson.renderer ?? 'webview',
    (pagePath) => {
      const pageJsonPath = join(mpSrcRoot, `${pagePath}.json`)
      return existsSync(pageJsonPath) ? JSON.parse(readFileSync(pageJsonPath, 'utf8')) : {}
    },
    'spec/mobile/renderers.json',
    'spec/mobile/renderers.json pages must match apps/miniprogram/src/app.json exactly',
  )
  const declaredPageSet = new Set(declaredPages)
  for (const prereq of renderersSpec.skylineTdesignAllowlist.pilotPagePrerequisites ?? []) {
    assert(
      declaredPageSet.has(prereq.page),
      `spec/mobile/renderers.json pilotPagePrerequisites references unknown page: ${prereq.page}`,
    )
  }

  // 4. abi.json
  const abiSpec = parsedSpecs['abi.json']
  assertValidStatus(abiSpec.status, 'spec/mobile/abi.json $.status')
  assertPositiveInteger(abiSpec.abiVersion, 'spec/mobile/abi.json abiVersion must be a positive integer')
  assert.equal(abiSpec.symbolPrefix, 'sh_core_', 'spec/mobile/abi.json symbolPrefix must be sh_core_')
  assert(abiSpec.cAbi && typeof abiSpec.cAbi === 'object', 'spec/mobile/abi.json missing cAbi')
  assertNonEmptyArray(abiSpec.cAbi.mandatoryExports, 'spec/mobile/abi.json cAbi missing mandatoryExports')
  assertNonEmptyArray(abiSpec.cAbi.operations, 'spec/mobile/abi.json cAbi missing operations')

  assertNonEmptyArray(abiSpec.errorCodes, 'spec/mobile/abi.json missing errorCodes')
  const seenErrorCodes = new Set()
  const seenErrorNames = new Set()
  for (const err of abiSpec.errorCodes) {
    assert(Number.isInteger(err.code), 'spec/mobile/abi.json error code must be integer')
    assert(!seenErrorCodes.has(err.code), `Duplicate ABI error code: ${err.code}`)
    seenErrorCodes.add(err.code)
    assertNonEmptyString(err.name, 'spec/mobile/abi.json error missing name')
    assert(!seenErrorNames.has(err.name), `Duplicate ABI error name: ${err.name}`)
    seenErrorNames.add(err.name)
    assertNonEmptyString(err.meaning, `spec/mobile/abi.json error ${err.name} missing meaning`)
  }

  const opByName = new Map()
  for (const op of abiSpec.cAbi.operations) {
    assertNonEmptyString(op.name, 'spec/mobile/abi.json cAbi operation missing name')
    assert(
      op.name.startsWith(abiSpec.symbolPrefix),
      `spec/mobile/abi.json operation ${op.name} must start with ${abiSpec.symbolPrefix}`,
    )
    assert(!opByName.has(op.name), `spec/mobile/abi.json duplicate operation name: ${op.name}`)
    opByName.set(op.name, op)
    assert(
      Object.hasOwn(op, 'capabilityBit') &&
        (op.capabilityBit === null ||
          (Number.isInteger(op.capabilityBit) && op.capabilityBit >= 0 && op.capabilityBit < 64)),
      `spec/mobile/abi.json operation ${op.name} invalid capabilityBit`,
    )
    assert(Array.isArray(op.params), `spec/mobile/abi.json operation ${op.name} missing params array`)
    assertNonEmptyString(op.returnType, `spec/mobile/abi.json operation ${op.name} missing returnType`)
    assertNonNegativeInteger(op.maxInputBytes, `spec/mobile/abi.json ${op.name} invalid maxInputBytes`)
    assertNonNegativeInteger(op.maxOutputBytes, `spec/mobile/abi.json ${op.name} invalid maxOutputBytes`)
    assertNonEmptyString(op.errorHandling, `spec/mobile/abi.json ${op.name} missing errorHandling`)
    assertNonEmptyString(op.handleReleaseRule, `spec/mobile/abi.json ${op.name} missing handleReleaseRule`)

    for (const m of op.errorHandling.matchAll(/\bSH_ERR_[A-Z0-9_]+\b/g)) {
      assert(
        seenErrorNames.has(m[0]),
        `spec/mobile/abi.json operation ${op.name} references undefined error code ${m[0]}`,
      )
    }
  }

  for (const sym of abiSpec.cAbi.mandatoryExports) {
    assert(opByName.has(sym), `spec/mobile/abi.json cAbi.mandatoryExports references undefined operation: ${sym}`)
  }

  const wasmAbi = abiSpec.wasmLinearMemoryAbi
  assert(wasmAbi && typeof wasmAbi === 'object', 'spec/mobile/abi.json missing wasmLinearMemoryAbi')
  assert.deepEqual(wasmAbi.allowedExportValueTypes, ['i32'], 'abi.json allowedExportValueTypes must be ["i32"]')
  assert.equal(wasmAbi.importsAllowed, false, 'abi.json importsAllowed must be false')
  assert.equal(wasmAbi.exportedGlobalsAllowed, false, 'abi.json exportedGlobalsAllowed must be false')
  assertNonEmptyArray(wasmAbi.requiredExports, 'abi.json wasmLinearMemoryAbi.requiredExports missing')
  for (const sym of wasmAbi.requiredExports) {
    if (sym !== 'memory') {
      assert(opByName.has(sym), `abi.json wasmLinearMemoryAbi.requiredExports references undefined operation: ${sym}`)
    }
  }
  assertPositiveInteger(wasmAbi.initialLinearMemoryPages, 'abi.json invalid initialLinearMemoryPages')
  assertPositiveInteger(wasmAbi.maxLinearMemoryPages, 'abi.json invalid maxLinearMemoryPages')
  assert(
    wasmAbi.initialLinearMemoryPages <= 16 &&
      wasmAbi.initialLinearMemoryPages <= wasmAbi.maxLinearMemoryPages &&
      wasmAbi.maxLinearMemoryPages <= 128,
    'abi.json linear memory pages must satisfy 0 < initial <= 16 and initial <= max <= 128',
  )
  assert.equal(wasmAbi.maxLinearMemoryBytes, wasmAbi.maxLinearMemoryPages * 65536)

  // 5. wasm.json
  const wasmSpec = parsedSpecs['wasm.json']
  validateWasmSpec(wasmSpec, 'spec/mobile/wasm.json', {
    expectedAbiVersion: abiSpec.abiVersion,
    maxInitialMemoryPages: wasmAbi.initialLinearMemoryPages,
    maxLinearMemoryPages: wasmAbi.maxLinearMemoryPages,
  })
  const validatorTokens = String(wasmSpec.compilerProfile?.binaryValidatorCommand ?? '')
    .trim()
    .split(/\s+/)
  assert(
    validatorTokens[0] === 'wasm-tools' && validatorTokens[1] === 'validate',
    'spec/mobile/wasm.json binaryValidatorCommand must invoke "wasm-tools validate"',
  )
  const featureFlagTokens = validatorTokens.filter(
    (t) => t === '--features' || t.startsWith('--features=') || t === '-f' || t.startsWith('-f='),
  )
  assert.deepEqual(
    featureFlagTokens,
    ['--features=mvp'],
    'spec/mobile/wasm.json binaryValidatorCommand must pass strictly --features=mvp',
  )

  // 6. platforms.json, kernel.json, artifacts.json
  const platformsSpec = parsedSpecs['platforms.json']
  assertValidStatus(platformsSpec.status, 'spec/mobile/platforms.json $.status')
  assertNonEmptyArray(platformsSpec.platforms, 'spec/mobile/platforms.json missing platforms')
  const seenPlatforms = new Set()
  for (const plat of platformsSpec.platforms) {
    assertNonEmptyString(plat.id, 'platforms.json platform missing id')
    assert(!seenPlatforms.has(plat.id), `Duplicate platform id: ${plat.id}`)
    seenPlatforms.add(plat.id)
    assertValidStatus(plat.status, `platforms.json ${plat.id}.status`)
    if (plat.wasmPolicy) assertStatusAndPhase(plat.wasmPolicy, `platforms.json ${plat.id}.wasmPolicy`)
    if (plat.rendererPolicy) assertStatusAndPhase(plat.rendererPolicy, `platforms.json ${plat.id}.rendererPolicy`)
  }

  const kernelSpec = parsedSpecs['kernel.json']
  assert.equal(kernelSpec.workspace?.license, 'AGPL-3.0', 'kernel.json license must be AGPL-3.0')
  validateKernelSpec(kernelSpec, 'spec/mobile/kernel.json', root)

  const artifactsSpec = parsedSpecs['artifacts.json']
  assert.equal(
    artifactsSpec.binaryArtifactsInGitAllowed,
    false,
    'spec/mobile/artifacts.json binaryArtifactsInGitAllowed must be false',
  )
  assertStatusAndPhase(artifactsSpec.containerSync, 'spec/mobile/artifacts.json containerSync')
  validateArtifactsSpec(artifactsSpec, 'spec/mobile/artifacts.json')

  return {
    gateCount: gateSummary.gateCount,
    currentGateCount: gateSummary.currentGateCount,
    currentVerifierPaths: gateSummary.currentVerifierPaths,
    pageCount: declaredPages.length,
  }
}

export function collectOpenCoreScannedFiles(root) {
  const relSet = new Set([
    ...LINK_CHECKED_DOCS,
    ...OPEN_CORE_EXTRA_SCANNED_FILES,
    ...walkFiles(join(root, 'docs/mobile')).map((file) => relative(root, file)),
    ...walkFiles(join(root, 'spec/mobile')).map((file) => relative(root, file)),
  ])
  return [...relSet].sort()
}

const NON_PUBLIC_EXT_SCOPE_RE = /@[a-z0-9-]+-ext\/[a-z0-9._-]+|@stuhelper-[a-z0-9-]+\/[a-z0-9._-]+/i
const SIBLING_REPO_URL_RE = /github\.com\/StuHelper\/stuhelper-[a-z0-9-]+/i
const PRIVATE_METADATA_RE = /"(?:scope"\s*:\s*"private-extension|upstreamSpec|upstreamManifest)"/
const RELATIVE_PARENT_PATH_RE = /(?<![A-Za-z0-9_.-])((?:\.\.\/)+[A-Za-z0-9._@/-]+)/g

export function checkGenericOpenCoreBoundary(root, relFiles) {
  for (const rel of relFiles) {
    const absFile = join(root, rel)
    assert(existsSync(absFile) && statSync(absFile).isFile(), `Missing Open-Core scanned file: ${rel}`)
    const content = readFileSync(absFile, 'utf8')

    const fileDir = dirname(absFile)
    for (const match of content.matchAll(RELATIVE_PARENT_PATH_RE)) {
      const candidatePath = match[1].replace(/[),.;:'"`]+$/, '')
      const resolved = resolve(fileDir, candidatePath)
      assert(
        isPathInsideRoot(root, resolved),
        `Open-Core boundary violation in ${rel}: external sibling path "${candidatePath}" escapes repository root`,
      )
    }

    const nsMatch = content.match(NON_PUBLIC_EXT_SCOPE_RE)
    assert(
      !nsMatch,
      `Open-Core boundary violation in ${rel}: non-public extension namespace "${nsMatch?.[0]}"`,
    )

    const repoMatch = content.match(SIBLING_REPO_URL_RE)
    assert(
      !repoMatch,
      `Open-Core boundary violation in ${rel}: downstream repository URL "${repoMatch?.[0]}"`,
    )

    const metaMatch = content.match(PRIVATE_METADATA_RE)
    assert(
      !metaMatch,
      `Open-Core boundary violation in ${rel}: downstream extension metadata "${metaMatch?.[0]}"`,
    )
  }
}

export function parseWorkflowEventPaths(yamlText) {
  const lines = yamlText.split(/\r?\n/)
  const eventPaths = {}
  let inOn = false
  let currentEvent = null
  let inPaths = false

  for (const rawLine of lines) {
    const trimmed = rawLine.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const indent = rawLine.length - rawLine.trimStart().length

    if (indent === 0) {
      inOn = /^on\s*:/.test(trimmed)
      currentEvent = null
      inPaths = false
      continue
    }
    if (!inOn) continue

    if (indent === 2) {
      const m = trimmed.match(/^([A-Za-z0-9_-]+)\s*:/)
      currentEvent = m ? m[1] : null
      inPaths = false
      continue
    }

    if (indent === 4 && currentEvent) {
      inPaths = /^paths\s*:/.test(trimmed)
      if (inPaths && !eventPaths[currentEvent]) eventPaths[currentEvent] = []
      continue
    }

    if (inPaths && currentEvent && indent >= 6) {
      const m = trimmed.match(/^-\s*(?:'([^']+)'|"([^"]+)"|([^\s#]+))/)
      if (m) eventPaths[currentEvent].push(m[1] ?? m[2] ?? m[3])
    }
  }

  return eventPaths
}

export function matchesWorkflowGlob(pattern, filePath) {
  let regexStr = '^'
  for (let i = 0; i < pattern.length; i++) {
    const ch = pattern[i]
    if (ch === '*') {
      if (pattern[i + 1] === '*') {
        if (pattern[i + 2] === '/') {
          regexStr += '(?:.*/)?'
          i += 2
        } else {
          regexStr += '.*'
          i += 1
        }
      } else {
        regexStr += '[^/]*'
      }
    } else if (ch === '?') {
      regexStr += '[^/]'
    } else if (/[.+^${}()|[\]\\]/.test(ch)) {
      regexStr += '\\' + ch
    } else {
      regexStr += ch
    }
  }
  regexStr += '$'
  return new RegExp(regexStr).test(filePath)
}

export function matchesWorkflowPathList(patterns, filePath) {
  let matched = false
  for (const rawPattern of patterns) {
    if (rawPattern.startsWith('!')) {
      if (matchesWorkflowGlob(rawPattern.slice(1), filePath)) matched = false
    } else if (matchesWorkflowGlob(rawPattern, filePath)) {
      matched = true
    }
  }
  return matched
}

export function validateMobileSpecWorkflowTriggers(root, currentVerifierPaths = new Set()) {
  const workflowRel = '.github/workflows/mobile-spec.yml'
  const workflowAbs = join(root, workflowRel)
  assert(existsSync(workflowAbs) && statSync(workflowAbs).isFile(), `Missing ${workflowRel}`)

  const eventPaths = parseWorkflowEventPaths(readFileSync(workflowAbs, 'utf8'))
  const requiredFiles = new Set([...collectOpenCoreScannedFiles(root), ...currentVerifierPaths])

  for (const eventName of ['push', 'pull_request']) {
    const patterns = eventPaths[eventName]
    assertNonEmptyArray(patterns, `${workflowRel} missing non-empty on.${eventName}.paths list`)
    for (const relFile of [...requiredFiles].sort()) {
      assert(
        matchesWorkflowPathList(patterns, relFile),
        `${workflowRel} on.${eventName}.paths does not cover required file ${relFile}`,
      )
    }
  }
  return eventPaths
}

export function checkMobileSpec(repoRoot) {
  const root = resolve(repoRoot)

  const agentsPath = join(root, 'AGENTS.md')
  assert(existsSync(agentsPath), 'Missing AGENTS.md')
  const agentsBytes = statSync(agentsPath).size
  assert(
    agentsBytes <= AGENTS_MAX_BYTES,
    `AGENTS.md exceeds ${AGENTS_MAX_BYTES} byte budget: ${agentsBytes} bytes`,
  )

  const mobileDocsDir = join(root, 'docs/mobile')
  assert(existsSync(mobileDocsDir), 'Missing docs/mobile directory')
  for (const docName of REQUIRED_MOBILE_DOCS) {
    const abs = join(mobileDocsDir, docName)
    assert(existsSync(abs) && statSync(abs).isFile(), `Missing docs/mobile/${docName}`)
  }

  const mobileDocRelPaths = walkFiles(mobileDocsDir)
    .filter((file) => file.endsWith('.md'))
    .map((file) => relative(root, file))
    .sort()
  const docsToCheckLinks = [...LINK_CHECKED_DOCS, ...mobileDocRelPaths]
  const { checkedLinks, checkedAnchors } = validateMarkdownLinksAndAnchors(root, docsToCheckLinks)

  const mobileSpecDir = join(root, 'spec/mobile')
  assert(existsSync(mobileSpecDir), 'Missing spec/mobile directory')
  for (const specName of REQUIRED_MOBILE_SPECS) {
    const abs = join(mobileSpecDir, specName)
    assert(existsSync(abs) && statSync(abs).isFile(), `Missing spec/mobile/${specName}`)
  }

  const parsedSpecs = {}
  for (const specName of REQUIRED_MOBILE_SPECS) {
    const relSpec = `spec/mobile/${specName}`
    const data = JSON.parse(readFileSync(join(root, relSpec), 'utf8'))
    assert.equal(data.schemaVersion, 1, `${relSpec} schemaVersion must be 1`)
    assert.equal(data.scope, 'public-core', `${relSpec} scope must be public-core`)
    validateStatusesRecursive(data, relSpec, '$')
    parsedSpecs[specName] = data
  }

  const { gateCount, currentGateCount, currentVerifierPaths, pageCount } =
    validatePublicSpecsSchema(root, parsedSpecs)

  const scannedOpenCoreFiles = collectOpenCoreScannedFiles(root)
  checkGenericOpenCoreBoundary(root, scannedOpenCoreFiles)
  validateMobileSpecWorkflowTriggers(root, currentVerifierPaths)

  return {
    agentsBytes,
    checkedDocs: docsToCheckLinks.length,
    checkedLinks,
    checkedAnchors,
    specCount: REQUIRED_MOBILE_SPECS.length,
    gateCount,
    currentGateCount,
    pageCount,
    scannedOpenCoreFiles: scannedOpenCoreFiles.length,
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const repoRoot = fileURLToPath(new URL('..', import.meta.url))
  const summary = checkMobileSpec(repoRoot)
  console.log(
    `Mobile spec check OK: AGENTS.md=${summary.agentsBytes}/${AGENTS_MAX_BYTES}B, ` +
      `${summary.checkedDocs} docs (${summary.checkedLinks} links, ${summary.checkedAnchors} anchors), ` +
      `${summary.specCount} specs, ${summary.gateCount} gates (${summary.currentGateCount} current), ` +
      `${summary.pageCount} Mini Program pages, ${summary.scannedOpenCoreFiles} Open-Core files scanned.`,
  )
}
