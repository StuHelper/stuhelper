import assert from 'node:assert/strict'
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import {
  ANDROID,
  OHOS,
  buildInputs,
  auditElf,
  auditXCFramework,
  symbols,
  retentionFlags,
} from './check-mobile-artifacts.mjs'

// AArch64 ET_DYN with a load segment, a dynamic segment and linked
// .dynsym/.dynstr sections. No cross compiler is needed by routine tests.
function elf({ target = ANDROID, align = 16384, libc = 'libc.so', exports = symbols } = {}) {
  const b = Buffer.alloc(4096)
  const u16 = (p, v) => b.writeUInt16LE(v, p)
  const u32 = (p, v) => b.writeUInt32LE(v, p)
  const u64 = (p, v) => b.writeBigUInt64LE(BigInt(v), p)
  b.set([127, 69, 76, 70, 2, 1, 1])
  u16(16, 3)
  u16(18, 183)
  u32(20, 1)
  u64(32, 64)
  u64(40, 3072)
  u16(52, 64)
  u16(54, 56)
  u16(56, 2)
  u16(58, 64)
  u16(60, 7)
  u16(62, 1)
  function segment(p, type, start, length, alignment) {
    u32(p, type)
    u32(p + 4, 5)
    u64(p + 8, start)
    u64(p + 16, start)
    u64(p + 32, length)
    u64(p + 40, length)
    u64(p + 48, alignment)
  }
  segment(64, 1, 0, b.length, align)
  segment(120, 2, 2048, 64, 8)
  let next = 257
  function section(index, name, type, start, size, link = 0, step = 0) {
    const p = 3072 + 64 * index
    u32(p, next - 256)
    next += b.write(name + '\0', next)
    u32(p + 4, type)
    u64(p + 8, name === '.text' ? 6 : 2)
    u64(p + 16, start)
    u64(p + 24, start)
    u64(p + 32, size)
    u32(p + 40, link)
    u64(p + 56, step)
  }
  section(1, '.shstrtab', 3, 256, 256)
  let offset = 513
  offset += b.write(libc + '\0', offset)
  for (const [i, name] of exports.entries()) {
    const p = 1536 + (i + 1) * 24
    u32(p, offset - 512)
    b[p + 4] = 0x12
    u16(p + 6, 6)
    u64(p + 8, 2304)
    offset += b.write(name + '\0', offset)
  }
  section(2, '.dynstr', 3, 512, offset - 512)
  section(3, '.dynsym', 11, 1536, (exports.length + 1) * 24, 2, 24)
  section(4, '.dynamic', 6, 2048, 64, 2, 16)
  u64(2048, 1)
  u64(2056, 1)
  u64(2064, 5)
  u64(2072, 512)
  u64(2080, 6)
  u64(2088, 1536)
  if (target === ANDROID) {
    section(5, '.note.android.ident', 7, 2176, 24)
    u32(2176, 8)
    u32(2180, 4)
    u32(2184, 1)
    b.write('Android\0', 2188)
    u32(2196, 24)
  } else {
    section(5, '.stuhelper.target', 1, 2176, target.length)
    b.write(target, 2176)
  }
  section(6, '.text', 1, 2304, 128)
  return b
}

test('Android requires all PT_LOAD segments to be 16 KiB aligned and API compatible', () => {
  assert.equal(auditElf(elf(), ANDROID).minSdk, 24)
  assert.throws(() => auditElf(elf({ align: 4096 }), ANDROID), /16 KiB/)
  const bad = elf()
  bad.writeBigUInt64LE(1n, 80)
  assert.throws(() => auditElf(bad, ANDROID), /alignment/)
  const newer = elf()
  newer.writeUInt32LE(35, 2196)
  assert.throws(() => auditElf(newer, ANDROID), /API/)
})

test('OHOS requires target marker, musl only and the complete dynamic ABI', () => {
  assert.deepEqual(auditElf(elf({ target: OHOS }), OHOS).needed, ['libc.so'])
  for (const bad of [
    { target: 'aarch64-unknown-linux-gnu', libc: 'libc.so.6' },
    { target: 'aarch64-unknown-linux-musl' },
    { target: ANDROID },
    { target: OHOS, libc: 'libc.so.6' },
    { target: OHOS, libc: 'libstdc++.so' },
    { target: OHOS, exports: symbols.slice(1) },
    { target: OHOS, exports: [...symbols, 'sh_extra'] },
  ])
    assert.throws(() => auditElf(elf(bad), OHOS))
  const hidden = elf({ target: OHOS })
  hidden[1536 + 24 + 5] = 2
  assert.throws(() => auditElf(hidden, OHOS))
  const undefinedSymbol = elf({ target: OHOS })
  undefinedSymbol.writeUInt16LE(0, 1536 + 24 + 6)
  assert.throws(() => auditElf(undefinedSymbol, OHOS))
})

test('malformed ELF headers, absent loads, bad offsets and truncation fail closed', () => {
  for (const offset of [0, 4, 5, 16, 18, 54, 56, 58, 60, 62, 64, 120]) {
    const input = elf()
    input[offset] = 0
    assert.throws(() => auditElf(input, ANDROID), String(offset))
  }
  const out = elf()
  out.writeBigUInt64LE(0xffffffffffffffffn, 40)
  assert.throws(() => auditElf(out, ANDROID))
  assert.throws(() => auditElf(elf().subarray(0, 200), ANDROID))
  assert.throws(() => auditElf(elf(), 'aarch64-unknown-linux-gnu'))
})

test('XCFramework requires independent iOS arm64 device and simulator archives with retained symbols', () => {
  const device = {
    LibraryIdentifier: 'ios-arm64',
    LibraryPath: 'libstuhelper_core.a',
    SupportedPlatform: 'ios',
    SupportedArchitectures: ['arm64'],
  }
  const sim = { ...device, LibraryIdentifier: 'ios-arm64-simulator', SupportedPlatformVariant: 'simulator' }
  const complete = symbols.map((s) => '_' + s)
  const audit = (slices, read = () => complete) => auditXCFramework({ AvailableLibraries: slices }, read)
  assert.equal(audit([device, sim]).length, 2)
  assert.throws(() => audit([device]))
  assert.throws(() => audit([device, device]))
  assert.throws(() => audit([device, { ...sim, SupportedPlatform: 'macos' }]))
  assert.throws(() => audit([device, { ...sim, LibraryPath: '../../rogue.a' }]))
  assert.throws(() =>
    audit([device, sim], (_, variant) => (variant === 'simulator' ? complete.slice(1) : complete)),
  )
  for (const symbol of symbols) assert(retentionFlags.includes('-Wl,-u,_' + symbol))
})

test('content digest covers uncommitted sources, root config, linker, ABI and generator inputs', () => {
  const dir = mkdtempSync(join(tmpdir(), 'sh-artifacts-'))
  try {
    for (const path of [
      'crates',
      '.cargo',
      'Cargo.toml',
      'Cargo.lock',
      'rust-toolchain.toml',
      'Makefile',
      'apps/native/pubspec.yaml',
      'apps/native/ffigen.yaml',
      'spec/mobile/abi.json',
      'scripts/check-mobile-artifacts.mjs',
      'scripts/build-core-wasm.mjs',
      '.github/workflows/rust-mobile-artifacts.yml',
    ]) {
      cpSync(path, join(dir, path), { recursive: true })
    }
    const inputs = (env = {}, target = ANDROID) => buildInputs(dir, target, env)
    const baseline = inputs()
    assert.equal(baseline.digest, inputs().digest)
    assert.notEqual(baseline.digest, inputs({}, OHOS).digest)
    for (const key of [
      'RUSTFLAGS',
      'CARGO_ENCODED_RUSTFLAGS',
      'CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER',
      'CARGO_TARGET_AARCH64_LINUX_ANDROID_RUSTFLAGS',
      'CARGO_PROFILE_RELEASE_LTO',
      'TARGET_FEATURES',
      'BUILD_PROFILE',
      'COMPRESSION_PARAMETERS',
    ]) {
      assert.notEqual(baseline.digest, inputs({ [key]: 'changed' }).digest, key)
    }
    let previous = baseline
    for (const file of [
      'crates/added.rs',
      'Cargo.toml',
      'Cargo.lock',
      '.cargo/config.toml',
      'crates/stuhelper-core-ffi/include/stuhelper_core.h',
      'scripts/build-core-wasm.mjs',
    ]) {
      writeFileSync(join(dir, file), 'changed', { flag: 'a' })
      const current = inputs()
      assert.notEqual(current.digest, previous.digest, file)
      previous = current
    }
    for (const [path, from, to] of [
      ['Makefile', 'cbindgen 0.29.4', 'cbindgen 1.0.0'],
      ['apps/native/pubspec.yaml', 'ffigen: 20.1.1', 'ffigen: 21.0.0'],
      ['spec/mobile/abi.json', '"abiVersion": 1', '"abiVersion": 2'],
      ['spec/mobile/abi.json', '"sh_core_wiki_index_v1"', '"sh_core_wiki_index_v2"'],
      ['rust-toolchain.toml', 'channel = "', 'channel = "modified-'],
    ]) {
      const file = join(dir, path)
      writeFileSync(file, readFileSync(file, 'utf8').replaceAll(from, to))
      const current = inputs()
      assert.notEqual(current.digest, previous.digest, path)
      previous = current
    }
    assert.equal(Object.keys(baseline.inputs).length, 13)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('every native export needs a file-backed executable mapping', () => {
  for (const target of [ANDROID, OHOS]) {
    const readonly = elf({ target })
    readonly.writeUInt32LE(4, 68)
    assert.throws(() => auditElf(readonly, target), /executable PT_LOAD/)
    const data = elf({ target })
    data.writeBigUInt64LE(2n, 3072 + 64 * 6 + 8)
    assert.throws(() => auditElf(data, target), /executable section/)
    const truncated = elf({ target })
    truncated.writeBigUInt64LE(2304n, 96)
    assert.throws(() => auditElf(truncated, target), /executable PT_LOAD/)
  }
})
