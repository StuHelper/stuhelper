import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { validateWasmBinaryStrictMvp, wasmArtifact, wasmBuildSettings } from './build-core-wasm.mjs'

// Tiny valid V8 modules with the same bounded memory, but different proposals.
const header = '0061736d01000000'
const memory = '05050101108001'
const functionType = '0105016000017f03020100'
const simple = header + functionType + memory
const validate = (hex) => validateWasmBinaryStrictMvp(Buffer.from(hex, 'hex'))

test('validates a bounded MVP module', () => {
  const result = validate(simple + '0a0601040041010b')
  assert.deepEqual(result.memoryLimits, { min: 16, max: 128 })
})

test('stream allocation returns zero at the WASM memory limit and recovers after free', async () => {
  const bytes = readFileSync(new URL('../target/stuhelper-wasm/wiki.wasm', import.meta.url))
  const { instance } = await WebAssembly.instantiate(bytes)
  const { sh_core_sha256_stream_init: init, sh_core_sha256_stream_free: free } = instance.exports
  const first = init()
  assert.notEqual(first, 0)
  const handles = new Set([first])
  // Each SHA-256 context needs at least its 64-byte block buffer.
  for (let n = 0; n <= (128 * 65536) / 64; n++) {
    const handle = init()
    if (!handle) break
    assert(!handles.has(handle), 'allocator returned an already-live handle')
    handles.add(handle)
  }
  assert.equal(init(), 0)
  free(first)
  assert.notEqual(init(), 0)
})

for (const [name, hex] of [
  ['DataCount', header + memory + '0c0100'],
  ['i32.extend8_s', simple + '0a070105004101c00b'],
  ['exported global', header + memory + '0606017f0041000b07050101670300'],
  ['non-i32 function', header + '0105016000017e03020100' + memory + '070501016600000a0601040042010b'],
  ['import', header + '010401600000020701016d01660000' + memory],
  ['unbounded memory', header + '0503010010'],
]) {
  test('rejects ' + name + ' even when V8 accepts it', () => {
    assert(WebAssembly.validate(Buffer.from(hex, 'hex')))
    assert.throws(() => validate(hex))
  })
}

test('WASM cache follows Cargo build settings and the exact compiler output', () => {
  for (const key of ['CARGO_PROFILE_RELEASE_OPT_LEVEL', 'CARGO_TARGET_DIR', 'CARGO_TARGET_WASM32_UNKNOWN_UNKNOWN_RUSTFLAGS', 'RUSTUP_TOOLCHAIN']) {
    assert.notDeepEqual(wasmBuildSettings({}), wasmBuildSettings({ [key]: 'changed' }))
  }
  const file = '/alternate/wasm32-unknown-unknown/release/stuhelper_core_wasm.wasm'
  const artifact = JSON.stringify({ reason: 'compiler-artifact', target: { name: 'stuhelper_core_wasm' }, filenames: [file] })
  assert.equal(wasmArtifact(artifact), file)
  assert.throws(() => wasmArtifact('{}'))
})
