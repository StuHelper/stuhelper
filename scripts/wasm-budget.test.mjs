import assert from 'node:assert/strict'
import { readFileSync, statSync } from 'node:fs'
import { dirname, join, normalize } from 'node:path'
import { test } from 'node:test'
import { checkWeappGlobals } from './check-weapp-globals.mjs'

const read = file => JSON.parse(readFileSync(file, 'utf8'))
const metric = read('spec/mobile/performance.json').metrics.find(
  entry => entry.id === 'wasm.miniprogram.main_package_loader_glue_kib',
)
assert.equal(metric.unit, 'KiB')
const limit = metric.max * 1024
const loaders = new Set(read('spec/mobile/wasm.json').miniprogram.modules.map(m => m.loaderPath))

// A main-package loader must fit as an independently measurable output chunk.
// Charge its final bytes once, even when it imports several lazy modules.
function checkBudget(edges, subpackages, size) {
  const chunks = new Set()
  for (const [from, specifier] of edges) {
    if (subpackages.some(root => from.startsWith(root + '/'))) continue
    if (loaders.has(normalize(join(dirname(from), specifier)))) chunks.add(from)
  }
  const total = [...chunks].reduce((sum, file) => sum + size(file), 0)
  assert(total <= limit, 'Main package WASM glue exceeds budget: ' + total + ' > ' + limit)
  return total
}

test('loader limit includes the last byte and rejects one byte more', () => {
  const edges = [['glue.js', './' + [...loaders][0]]]
  assert.equal(checkBudget([...edges, ...edges], [], () => limit), limit)
  assert.throws(() => checkBudget(edges, [], () => limit + 1), /exceeds budget/)
})

test('measure final main-package WASM glue from the actual async edges', () => {
  const dist = 'apps/miniprogram/dist'
  const roots = read(join(dist, 'app.json')).subPackages.map(p => p.root)
  const { asyncEdges } = checkWeappGlobals(dist)
  const total = checkBudget(asyncEdges, roots, file => statSync(join(dist, file)).size)
  console.log('Main package WASM loader bytes', total, 'limit', limit)
})
