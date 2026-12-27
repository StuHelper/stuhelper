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
assert.deepEqual(metadata.packages.map((pkg) => pkg.name).sort(), kernel.workspace.crates.map((c) => c.name).sort())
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
const names = run('nm', '-D', '--defined-only', lib).trim().split('\n').map((line) => line.split(' ').at(-1))
assert.deepEqual(names.sort(), abi.cAbi.operations.map((op) => op.name).sort())
console.log('Rust workspace, FFI features and', names.length, 'Linux symbols OK')
