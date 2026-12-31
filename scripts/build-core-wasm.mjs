import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, copyFileSync, globSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { brotliCompressSync, constants as zlibConstants } from 'node:zlib'

const repoRoot = fileURLToPath(new URL('..', import.meta.url))

export function validateWasmBinaryStrictMvp(
  wasmBytes,
  {
    expectedExports,
    env = process.env,
    maxInitialPages = 16,
    maxPages = 128,
    maxRawBytes = 393216,
  } = {},
) {
  const buf = Buffer.isBuffer(wasmBytes) ? wasmBytes : Buffer.from(wasmBytes)
  assert(buf.length >= 8, 'WASM binary too short')
  assert.equal(buf.subarray(0, 4).toString('hex'), '0061736d', 'Invalid WASM magic')
  assert.equal(buf.readUInt32LE(4), 1, 'Unsupported WASM binary version')
  assert(
    buf.length <= maxRawBytes,
    `WASM raw size ${buf.length} exceeds budget ${maxRawBytes}`,
  )

  const limits = execFileSync(
    'cargo',
    ['run', '--quiet', '--locked', '-p', 'stuhelper-core-wasm', '--example', 'validate-mvp'],
    { cwd: repoRoot, env, input: buf, encoding: 'utf8', stdio: 'pipe' },
  )
  const [min, max] = limits.trim().split(' ').map(Number)
  assert(min <= maxInitialPages, 'WASM initial memory exceeds budget')
  assert(max <= maxPages, 'WASM maximum memory exceeds budget')
  const mod = new WebAssembly.Module(buf)
  assert.equal(WebAssembly.Module.imports(mod).length, 0, 'WASM module must have 0 imports')
  const exports = WebAssembly.Module.exports(mod).map((e) => e.name).sort()
  if (expectedExports) {
    assert.deepEqual(exports, [...expectedExports].sort(), 'WASM export list drifted from ABI')
  }
  return { rawBytes: buf.length, memoryLimits: { min, max }, exports }
}

export function wasmBuildSettings(env) {
  return Object.entries(env)
    .filter(([name]) => /^(?:CARGO_(?:TARGET_.*|PROFILE_.*|BUILD_.*|ENCODED_RUSTFLAGS|HOME)|RUSTUP_TOOLCHAIN|RUSTC(?:_.*)?|RUSTFLAGS|CC|AR|CFLAGS|LDFLAGS|LINKER)$/.test(name))
    .sort(([a], [b]) => a.localeCompare(b))
}

export function wasmArtifact(messages) {
  const outputs = messages.trim().split('\n').filter(line => line.startsWith('{')).map(line => JSON.parse(line))
    .filter(m => m.reason === 'compiler-artifact' && m.target.name === 'stuhelper_core_wasm')
    .flatMap(m => m.filenames.filter(name => name.endsWith('.wasm')))
  assert.equal(outputs.length, 1, 'Expected one core WASM artifact from Cargo')
  return outputs[0]
}

export function buildCoreWasm(repoRoot, { copyMpDist = false, copyWebGenerated = false, env = process.env } = {}) {
  const root = resolve(repoRoot)
  const abiSpec = JSON.parse(readFileSync(join(root, 'spec/mobile/abi.json'), 'utf8'))
  const wasmSpec = JSON.parse(readFileSync(join(root, 'spec/mobile/wasm.json'), 'utf8'))
  const target = wasmSpec.compilerProfile.target
  assert.equal(target, abiSpec.wasmLinearMemoryAbi.target)
  const modSpec = wasmSpec.miniprogram.modules[0]
  const outDir = join(root, 'target/stuhelper-wasm')
  const outWasm = join(outDir, 'wiki.wasm')
  const outBr = join(outDir, 'wiki.wasm.br')
  const manifestPath = join(outDir, 'core-wasm.manifest.json')
  const digest = (bytes) => createHash('sha256').update(bytes).digest('hex')
  const inputs = [
    'Cargo.toml', 'Cargo.lock', 'rust-toolchain.toml', '.cargo/config.toml',
    'spec/mobile/abi.json', 'spec/mobile/wasm.json', 'scripts/build-core-wasm.mjs',
    ...globSync(['crates/**/*.rs', 'crates/**/Cargo.toml'], { cwd: root }).sort(),
  ]
  // Cargo merges configuration from the workspace up to the filesystem
  // root and CARGO_HOME. Never persist raw configuration or environment values.
  const configDirs = new Set([env.CARGO_HOME ?? join(homedir(), '.cargo')])
  for (let dir = root; ; dir = dirname(dir)) {
    configDirs.add(join(dir, '.cargo'))
    if (dir === dirname(dir)) break
  }
  const version = command => execFileSync(command, ['-vV'], { cwd: root, env, encoding: 'utf8' })
  const inputSha256 = digest(JSON.stringify({
    files: inputs.map((file) => [file, digest(readFileSync(join(root, file)))]),
    config: [...configDirs].flatMap(dir => ['config', 'config.toml'].map(file => resolve(root, dir, file)))
      .filter(file => existsSync(file)).map(file => digest(readFileSync(file))),
    settings: wasmBuildSettings(env),
    rustc: version(env.RUSTC || 'rustc'),
    cargo: version('cargo'),
  }))
  const cached = () => {
    if (env.FORCE_WASM_BUILD === '1') return
    try {
      const m = JSON.parse(readFileSync(manifestPath, 'utf8'))
      if (m.inputSha256 !== inputSha256 || m.schemaVersion !== 1 ||
          m.moduleId !== modSpec.id || m.abiVersion !== abiSpec.abiVersion) return
      const raw = readFileSync(outWasm)
      const br = readFileSync(outBr)
      if (raw.length !== m.rawBytes || digest(raw) !== m.rawSha256 ||
          br.length !== m.compressedBytes || digest(br) !== m.compressedSha256) return
      assert.deepEqual(m.exports, [...abiSpec.wasmLinearMemoryAbi.requiredExports].sort())
      assert.deepEqual(m.memoryLimits, { min: modSpec.initialLinearMemoryPages, max: modSpec.maxLinearMemoryPages })
      return m
    } catch {
      // Missing or incomplete output from an interrupted build.
    }
  }
  function build() {
    const messages = execFileSync(
      'cargo',
      ['build', '--locked', '--release', '--target', target, '-p', 'stuhelper-core-wasm', '--message-format=json-render-diagnostics'],
      { cwd: root, env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'], maxBuffer: 16 << 20 },
    )
    const rawPath = wasmArtifact(messages)
    const rawBytes = readFileSync(rawPath)

    const validation = validateWasmBinaryStrictMvp(rawBytes, {
      env,
      expectedExports: abiSpec.wasmLinearMemoryAbi.requiredExports,
      maxInitialPages: modSpec.initialLinearMemoryPages,
      maxPages: modSpec.maxLinearMemoryPages,
      maxRawBytes: modSpec.maxRawBytes,
    })

    assert.deepEqual(validation.memoryLimits, {
      min: modSpec.initialLinearMemoryPages,
      max: modSpec.maxLinearMemoryPages,
    })
    const compressed = brotliCompressSync(rawBytes, {
      params: { [zlibConstants.BROTLI_PARAM_QUALITY]: 11 },
    })
    assert(
      compressed.length <= modSpec.maxCompressedBytes && compressed.length <= 32 * 1024,
      `Compressed wiki.wasm.br (${compressed.length} B) exceeds budget ${modSpec.maxCompressedBytes} B`,
    )

    mkdirSync(outDir, { recursive: true })
    writeFileSync(outWasm, rawBytes)
    writeFileSync(outBr, compressed)

    const manifest = {
      schemaVersion: 1,
      inputSha256,
      moduleId: modSpec.id,
      abiVersion: abiSpec.abiVersion,
      rawBytes: rawBytes.length,
      compressedBytes: compressed.length,
      rawSha256: digest(rawBytes),
      compressedSha256: digest(compressed),
      memoryLimits: validation.memoryLimits,
      exports: validation.exports,
    }
    writeFileSync(manifestPath, JSON.stringify(manifest, null, 2) + '\n')
    return manifest
  }
  const hit = cached()
  const manifest = hit ?? build()

  if (copyMpDist) {
    const mpDest = join(root, 'apps/miniprogram/dist/subpackages/core-wasm/wiki.wasm.br')
    mkdirSync(dirname(mpDest), { recursive: true })
    copyFileSync(outBr, mpDest)
  }
  if (copyWebGenerated) {
    const webDest = join(root, 'apps/web/src/generated/wiki.wasm')
    mkdirSync(dirname(webDest), { recursive: true })
    copyFileSync(outWasm, webDest)
  }

  console.log(
    `${hit ? 'Reused' : 'Built'} core WASM OK: raw=${manifest.rawBytes}B (${(manifest.rawBytes / 1024).toFixed(2)} KiB), ` +
      `brotli=${manifest.compressedBytes}B (${(manifest.compressedBytes / 1024).toFixed(2)} KiB), ` +
      `exports=${manifest.exports.length}, imports=0, exported globals=0, MVP, pages=${manifest.memoryLimits.min}..${manifest.memoryLimits.max}.`,
  )
  return manifest
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const args = new Set(process.argv.slice(2))
  buildCoreWasm(repoRoot, {
    copyMpDist: args.has('--copy-mp-dist'),
    copyWebGenerated: args.has('--copy-web-generated'),
  })
}
