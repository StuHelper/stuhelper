import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const sha = (data) => createHash('sha256').update(data).digest('hex')
const jsonHash = (data) => sha(JSON.stringify(data))
const spec = JSON.parse(readFileSync(join(root, 'spec/mobile/abi.json')))
export const symbols = spec.cAbi.operations.map((op) => op.name).sort()
export const retentionFlags = symbols.map((s) => '-Wl,-u,_' + s)
export const ANDROID = 'aarch64-linux-android'
export const OHOS = 'aarch64-unknown-linux-ohos'
const ios = ['aarch64-apple-ios', 'aarch64-apple-ios-sim']

function files(dir) {
  return readdirSync(dir, { recursive: true, withFileTypes: true })
    .flatMap((entry) => {
      assert(!entry.isSymbolicLink(), 'Unexpected symlink: ' + entry.name)
      return entry.isFile() ? [join(entry.parentPath, entry.name)] : []
    })
    .sort()
}

// Hash relative paths and actual bytes, never the commit ID or timestamps.
export function buildInputs(base, target, env = process.env) {
  assert([ANDROID, OHOS, ...ios].includes(target))
  const read = (path) => readFileSync(join(base, path))
  const hashFiles = (paths) => jsonHash(paths.sort().map((path) => [path, sha(read(path))]))
  const abi = JSON.parse(read('spec/mobile/abi.json'))
  const sources = files(join(base, 'crates')).map((file) => relative(base, file))
  const config = files(join(base, '.cargo')).map((file) => relative(base, file))
  const settings = Object.entries(env)
    .filter(([key]) =>
      /^(?:RUSTFLAGS|RUSTC|CARGO_ENCODED_RUSTFLAGS|CARGO_TARGET_.*_(?:LINKER|RUSTFLAGS)|CARGO_PROFILE_.*|CARGO_BUILD_RUSTFLAGS|AR|CC|CFLAGS|LDFLAGS|LINKER|SDKROOT|SDK_VERSION|IPHONEOS_DEPLOYMENT_TARGET|OHOS_NATIVE_HOME|ANDROID_NDK_HOME)$/.test(
        key,
      ),
    )
    .sort(([a], [b]) => a.localeCompare(b))
  const inputs = {
    public_source_digest: hashFiles(sources),
    root_cargo_toml_digest: sha(read('Cargo.toml')),
    cargo_lock_digest: sha(read('Cargo.lock')),
    build_config_and_cargo_config_digest: hashFiles([
      ...config,
      ...sources.filter((path) => path.endsWith('build.rs')),
      'Makefile',
      'rust-toolchain.toml',
      'apps/native/ffigen.yaml',
      '.github/workflows/rust-mobile-artifacts.yml',
      'scripts/build-core-wasm.mjs',
      'scripts/check-mobile-artifacts.mjs',
    ]),
    linker_and_rustflags_digest: jsonHash([settings, retentionFlags]),
    rust_toolchain_version: read('rust-toolchain.toml')
      .toString()
      .match(/channel\s*=\s*"([^"]+)"/)[1],
    target_triple: target,
    target_features: env.TARGET_FEATURES || 'default',
    build_profile: env.BUILD_PROFILE || 'release',
    abi_version: abi.abiVersion,
    export_signature_digest: jsonHash([
      sha(read('crates/stuhelper-core-ffi/include/stuhelper_core.h')),
      abi.cAbi.operations,
      abi.wasmLinearMemoryAbi.requiredExports,
    ]),
    generator_versions: {
      cbindgen: read('Makefile')
        .toString()
        .match(/cbindgen (\d+\.\d+\.\d+)/)[1],
      ffigen: read('apps/native/pubspec.yaml')
        .toString()
        .match(/^  ffigen: (\S+)$/m)[1],
    },
    compression_parameters: env.COMPRESSION_PARAMETERS || 'none',
  }
  return { inputs, digest: jsonHash(inputs) }
}

// ELF64 little-endian AArch64 shared objects. Read the actual dynamic table
// and linked string/symbol sections, not printable strings or file names.
export function auditElf(b, target) {
  assert(target === ANDROID || target === OHOS, 'Unsupported target')
  function bounds(offset, length) {
    assert(
      Number.isSafeInteger(offset) &&
        Number.isSafeInteger(length) &&
        offset >= 0 &&
        length >= 0 &&
        offset <= b.length - length,
      'ELF range outside file',
    )
  }
  const u16 = (p) => b.readUInt16LE(p)
  const u32 = (p) => b.readUInt32LE(p)
  const u64 = (p) => {
    const n = Number(b.readBigUInt64LE(p))
    assert(Number.isSafeInteger(n), 'ELF field exceeds safe integer range')
    return n
  }
  bounds(0, 64)
  assert.equal(b.subarray(0, 7).toString('hex'), '7f454c46020101')
  assert(u16(16) === 3 && u16(18) === 183 && u32(20) === 1, 'Expected AArch64 ET_DYN')
  assert(u16(52) === 64 && u16(54) === 56 && u16(58) === 64)
  const ph = u64(32),
    sh = u64(40),
    nph = u16(56),
    nsh = u16(60)
  bounds(ph, nph * 56)
  bounds(sh, nsh * 64)
  const loads = []
  let dynamic
  for (let i = 0; i < nph; i++) {
    const p = ph + 56 * i
    const type = u32(p),
      offset = u64(p + 8),
      va = u64(p + 16)
    const size = u64(p + 32),
      align = u64(p + 48)
    bounds(offset, size)
    assert(type !== 3, 'Unexpected ELF interpreter')
    if (type === 2) {
      assert(!dynamic)
      dynamic = { offset, size }
    }
    if (type !== 1) continue
    assert(size <= u64(p + 40))
    if (target === ANDROID) assert(align >= 16384, 'Android PT_LOAD must use 16 KiB pages')
    assert(
      align > 0 && Number.isInteger(Math.log2(align)) && offset % align === va % align,
      'Invalid PT_LOAD alignment',
    )
    loads.push({ offset, va, size, align, flags: u32(p + 4) })
  }
  assert(loads.length > 0 && dynamic, 'Missing PT_LOAD or PT_DYNAMIC')
  function section(i) {
    assert(i > 0 && i < nsh, 'Invalid section index')
    const p = sh + i * 64
    const s = {
      i,
      name: u32(p),
      type: u32(p + 4),
      flags: u64(p + 8),
      va: u64(p + 16),
      offset: u64(p + 24),
      size: u64(p + 32),
      link: u32(p + 40),
      step: u64(p + 56),
    }
    if (s.type !== 8) bounds(s.offset, s.size)
    return s
  }
  function string(table, n) {
    assert(table.type === 3 && n < table.size, 'Invalid string offset')
    const end = b.indexOf(0, table.offset + n)
    assert(end >= 0 && end < table.offset + table.size, 'Unterminated ELF string')
    return b.toString('utf8', table.offset + n, end)
  }
  const names = section(u16(62))
  const sections = new Map()
  for (let i = 1; i < nsh; i++) {
    const s = section(i)
    const name = string(names, s.name)
    assert(!sections.has(name), 'Duplicate section: ' + name)
    sections.set(name, s)
  }
  function loaded(name, type) {
    const s = sections.get(name)
    assert(s && s.type === type && s.size > 0, 'Missing section: ' + name)
    assert(
      loads.some(
        (l) =>
          s.offset >= l.offset &&
          s.offset - l.offset === s.va - l.va &&
          s.offset + s.size <= l.offset + l.size,
      ),
      'Section not mapped: ' + name,
    )
    return s
  }
  const dyn = loaded('.dynamic', 6)
  const strs = loaded('.dynstr', 3)
  const syms = loaded('.dynsym', 11)
  assert(
    dyn.offset === dynamic.offset &&
      dyn.size === dynamic.size &&
      dyn.step === 16 &&
      dyn.size % 16 === 0 &&
      dyn.link === strs.i &&
      syms.link === strs.i &&
      syms.step === 24 &&
      syms.size % 24 === 0,
    'Invalid dynamic table layout',
  )
  const needed = []
  const tags = new Map()
  for (let p = dyn.offset; p < dyn.offset + dyn.size; p += 16) {
    const tag = u64(p),
      v = u64(p + 8)
    tags.set(tag, v)
    if (tag === 0) break
    if (tag === 1) needed.push(string(strs, v))
  }
  assert(tags.has(0) && tags.get(5) === strs.va && tags.get(6) === syms.va, 'Invalid dynamic pointers')
  const exported = []
  for (let p = syms.offset; p < syms.offset + syms.size; p += 24) {
    const info = b[p + 4],
      index = u16(p + 6)
    if (!index || info >> 4 === 0 || (b[p + 5] & 3) !== 0) continue
    const name = string(strs, u32(p))
    if (name.startsWith('sh_') || (info & 15) === 2) {
      const code = section(index)
      assert(
        info === 0x12 && code.type === 1 && u64(p + 8) >= code.va && u64(p + 8) < code.va + code.size,
        'ABI export is not a defined global function',
      )
      const address = u64(p + 8)
      const size = Math.max(1, u64(p + 16))
      assert((code.flags & 6) === 6 && size <= code.size - (address - code.va),
        'ABI function must be in an allocated executable section')
      assert(loads.some(l => (l.flags & 1) && address >= l.va &&
        size <= l.size - (address - l.va) && code.offset + (address - code.va) === l.offset + (address - l.va)),
        'ABI function lacks executable PT_LOAD mapping')
      exported.push(name)
    }
  }
  assert.deepEqual(exported.sort(), symbols, 'Unexpected dynamic ABI')
  let minSdk
  if (target === OHOS) {
    assert.deepEqual(needed, ['libc.so'], 'OHOS requires musl libc.so only')
    assert(!b.includes('GLIBC_') && !sections.has('.note.android.ident'), 'Foreign target')
    const marker = loaded('.stuhelper.target', 1)
    assert.equal(b.toString('ascii', marker.offset, marker.offset + marker.size), OHOS)
  } else {
    const note = loaded('.note.android.ident', 7)
    const p = note.offset
    assert(
      note.size >= 24 &&
        u32(p) === 8 &&
        u32(p + 4) >= 4 &&
        u32(p + 8) === 1 &&
        b.toString('ascii', p + 12, p + 20) === 'Android\0',
      'Invalid Android NDK note',
    )
    minSdk = u32(p + 20)
    assert(minSdk >= 21 && minSdk <= 24, 'Incompatible Android API level')
    assert(needed.includes('libc.so') && !needed.includes('libc.so.6'))
  }
  return { target, needed, minSdk, exported, alignments: loads.map((l) => l.align) }
}

export function auditXCFramework(plist, readSymbols) {
  const slices = plist.AvailableLibraries
  assert(Array.isArray(slices) && slices.length === 2)
  const seen = new Set()
  return slices.map((slice) => {
    const variant = slice.SupportedPlatformVariant ?? 'device'
    assert(variant === 'device' || variant === 'simulator')
    assert(!seen.has(variant) && slice.SupportedPlatform === 'ios')
    seen.add(variant)
    assert.deepEqual(slice.SupportedArchitectures, ['arm64'])
    assert.equal(slice.LibraryIdentifier, variant === 'device' ? 'ios-arm64' : 'ios-arm64-simulator')
    assert.match(slice.LibraryPath, /^libstuhelper_core(?:_ffi)?\.a$/)
    const path = join(slice.LibraryIdentifier, slice.LibraryPath)
    const exported = readSymbols(path, variant)
      .filter((s) => s.startsWith('_sh_'))
      .sort()
    assert.deepEqual(
      exported,
      symbols.map((s) => '_' + s),
      'Missing retained symbols for ' + variant,
    )
    return { variant, path, exported }
  })
}

function auditApple(dir) {
  const run = (cmd, ...args) => execFileSync(cmd, args, { encoding: 'utf8' })
  const plist = JSON.parse(run('plutil', '-convert', 'json', '-o', '-', join(dir, 'Info.plist')))
  return auditXCFramework(plist, (path, variant) => {
    const archive = join(dir, path)
    assert(existsSync(archive))
    const sdk = variant === 'device' ? 'iphoneos' : 'iphonesimulator'
    const target = 'arm64-apple-ios15.0' + (variant === 'device' ? '' : '-simulator')
    const probe = join(dir, '..', variant + '.dylib')
    // Link with the same forced references supplied to the app. Inspect the
    // final dead-stripped image, not just the unlinked archive's symbol list.
    run(
      'xcrun',
      '--sdk',
      sdk,
      'clang',
      '-target',
      target,
      '-dynamiclib',
      '-Wl,-dead_strip',
      ...retentionFlags,
      archive,
      '-framework',
      'Security',
      '-framework',
      'CoreFoundation',
      '-o',
      probe,
    )
    return run('xcrun', 'nm', '-gjU', probe).trim().split(/\s+/)
  })
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [, , target, artifact, manifest] = process.argv
  const apple = target === 'ios'
  const targets = apple ? ios : [target]
  const inputs = targets.map((triple) => buildInputs(root, triple))
  const audit = apple ? auditApple(artifact) : auditElf(readFileSync(artifact), target)
  const xcconfig = join(artifact, '..', 'StuHelperCore.xcconfig')
  if (apple) writeFileSync(xcconfig, 'OTHER_LDFLAGS = $(inherited) ' + retentionFlags.join(' ') + '\n')
  const artifacts = (apple ? [...files(artifact), xcconfig] : [artifact]).map((path) => ({
    path: relative(resolve(manifest, '..'), resolve(path)),
    sha256: sha(readFileSync(path)),
  }))
  writeFileSync(manifest, JSON.stringify({ schemaVersion: 1, inputs, audit, artifacts }, null, 2) + '\n')
}
