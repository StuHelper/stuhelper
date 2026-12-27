import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const read = (name) => readFileSync(join(root, name), 'utf8')
const run = (command, ...args) => execFileSync(command, args, { cwd: root, encoding: 'utf8' })
const kernel = JSON.parse(read('spec/mobile/kernel.json'))
const abi = JSON.parse(read('spec/mobile/abi.json'))
const metadata = JSON.parse(run('cargo', 'metadata', '--locked', '--no-deps', '--format-version', '1'))
assert.deepEqual(
  metadata.packages.map((pkg) => pkg.name).sort(),
  kernel.workspace.crates.map((c) => c.name).sort(),
)
for (const pkg of metadata.packages) {
  assert.equal(pkg.license, 'AGPL-3.0-only')
  assert.equal(relative(root, pkg.manifest_path), 'crates/' + pkg.name + '/Cargo.toml')
  for (const dep of pkg.dependencies) {
    if (dep.path) assert(!relative(root, dep.path).startsWith('..'), 'nonlocal path: ' + dep.name)
  }
}
for (const [, name] of read('Cargo.lock').matchAll(/^name = "([^"]+)"/gm)) {
  assert(!kernel.workspace.forbiddenDependencies.includes(name), 'Forbidden Rust dependency: ' + name)
}
const tree = run('cargo', 'tree', '--locked', '-p', 'stuhelper-core-ffi', '-e', 'features')
assert.doesNotMatch(tree, /stuhelper-core-rs feature "(default|ffi-exports)"/)
const lib = join(metadata.target_directory, 'release', 'libstuhelper_core_ffi.so')
const names = run('nm', '-D', '--defined-only', lib)
  .trim()
  .split('\n')
  .map((line) => line.split(' ').at(-1))
assert.deepEqual(names.sort(), abi.cAbi.operations.map((op) => op.name).sort())

const header = read('crates/stuhelper-core-ffi/include/stuhelper_core.h')
const bindings = read('apps/native/lib/ffi/core_bindings.gen.dart')
const loader = read('apps/native/lib/core/rust_core_ffi.dart')
const cancellation = read('crates/stuhelper-core-rs/src/cancel.rs')
assert.equal(abi.cAbi.operations.length, 13)
const normalize = (signature) => signature.replace(/\s+/g, '')
const expected = abi.cAbi.operations.map(({ name, returnType, params }) =>
  normalize(`${returnType} ${name}(${params.join(',') || 'void'});`),
)
const declarations = header.match(/^[\w ]+\*?sh_core_\w+\([^;]*\);/gm) ?? []
assert.deepEqual(declarations.map(normalize), expected, 'C ABI declaration drift')
assert.deepEqual([...bindings.matchAll(/'(sh_core_\w+)'/g)].map((m) => m[1]).sort(), names)
// Validate the actual NativeFunction signatures even on a machine that
// consumes the checked-in bindings without running libclang.
function ffiType(type) {
  const base = type.replace(/^const /, '').replace(/\*$/, '')
  const native = {
    uint8_t: 'ffi.Uint8',
    uint32_t: 'ffi.Uint32',
    uint64_t: 'ffi.Uint64',
    int32_t: 'ffi.Int32',
    void: 'ffi.Void',
    ShCancelToken: 'ShCancelToken',
    ShSha256Ctx: 'ShSha256Ctx',
  }[base]
  assert(native, 'Unexpected ABI type: ' + type)
  return type.endsWith('*') ? `ffi.Pointer<${native}>` : native
}
const lookups = normalize(bindings).replaceAll(',)', ')')
for (const { name, returnType, params } of abi.cAbi.operations) {
  const args = params.map((param) => ffiType(param.slice(0, param.lastIndexOf(' ')))).join(',')
  const signature = `${ffiType(returnType)}Function(${args})`
  assert(
    lookups.includes(`_lookup<ffi.NativeFunction<${signature}>>('${name}')`),
    'Dart ABI drift: ' + name,
  )
}
for (const { name, code } of abi.errorCodes) {
  assert(header.includes(`${name} = ${code}`))
  assert(bindings.includes(`${name}(${code})`))
}
assert(loader.includes(`shCoreExpectedAbiVersion = ${abi.abiVersion};`))
assert(
  read('crates/stuhelper-core-rs/src/lib.rs').includes(`SH_CORE_ABI_VERSION: u32 = ${abi.abiVersion};`),
)
assert.match(
  loader,
  /final ver = _bindings\.sh_core_abi_version\(\);\s*if \(ver != shCoreExpectedAbiVersion\)/,
)
for (const handle of ['ShCancelToken', 'ShSha256Ctx']) {
  assert(header.includes(`typedef struct ${handle} ${handle};`))
  assert(bindings.includes(`final class ${handle} extends ffi.Opaque {}`))
}
assert.match(cancellation, /flag: AtomicU32/)
assert.match(cancellation, /store\(1, Ordering::Release\)/)
assert.match(cancellation, /load\(Ordering::Acquire\)/)
assert.doesNotMatch(cancellation + read('crates/stuhelper-core-ffi/src/lib.rs'), /AtomicBool/)
assert.doesNotMatch(loader + bindings, /isLeaf\s*:\s*true/)
assert.doesNotMatch(
  read('apps/native/pubspec.lock') + read('Cargo.lock'),
  /flutter_rust_bridge|wasm-bindgen/,
)

console.log(
  'Verified Rust features, C signatures, opaque handles, Dart bindings and',
  names.length,
  'Linux symbols',
)
