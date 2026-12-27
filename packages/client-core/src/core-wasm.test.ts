import { createHash } from 'node:crypto'
import { expect, it, vi } from 'vitest'
import { instantiateWiki } from '../test/wiki-wasm'
import {
  createCoreWasmClient, decodeWikiIndex, encodeWikiStructure,
  SH_ERR_ABI_MISMATCH, SH_ERR_INVALID_STRUCTURE, SH_ERR_LIMIT_EXCEEDED,
  type CoreWasmExports, type WikiStructureNodeInput,
} from './core-wasm'

const root = { index: 0, parent_index: -1, type: 'document' }
const anchor = 'Intro-Δ-العربية-🌍'
const article = [
  root,
  { index: 1, parent_index: 0, type: 'heading', level: 2, anchor },
  { index: 2, parent_index: 1, type: 'text' },
  { index: 3, parent_index: 0, type: 'paragraph' },
  { index: 4, parent_index: 3, type: 'text' },
]
async function core() {
  const { instance } = await instantiateWiki()
  return instance.exports as unknown as CoreWasmExports
}

it('executes real SHA-256 and SHWK -> SHWI, wiping every allocation before free', async () => {
  const wasm = await core()
  const outstanding = new Map<number, number>()
  const client = createCoreWasmClient({
    ...wasm,
    sh_core_alloc(len) {
      const ptr = wasm.sh_core_alloc(len)
      expect(outstanding.has(ptr)).toBe(false)
      outstanding.set(ptr, len)
      return ptr
    },
    sh_core_free(ptr, len) {
      expect(outstanding.get(ptr)).toBe(len)
      expect(new Uint8Array(wasm.memory.buffer, ptr, len).some(Boolean)).toBe(false)
      outstanding.delete(ptr)
      wasm.sh_core_free(ptr, len)
    },
    sh_core_wiki_index_v1(...args) {
      const [input, , output] = args
      expect(Buffer.from(wasm.memory.buffer, input, 4).toString()).toBe('SHWK')
      const rc = wasm.sh_core_wiki_index_v1(...args)
      if (!rc) expect(Buffer.from(wasm.memory.buffer, output, 4).toString()).toBe('SHWI')
      return rc
    },
  })
  expect(client.abiVersion).toBe(1)
  expect(client.capabilities).toBe(3)
  for (const input of [new Uint8Array(), new TextEncoder().encode('abc'), new Uint8Array(1200000)]) {
    expect(Buffer.from(client.sha256(input)).toString('hex')).toBe(createHash('sha256').update(input).digest('hex'))
  }
  expect(client.indexWiki(article)).toMatchObject({
    maxDepth: 2,
    blocks: [{ rootNodeIndex: 1, endNodeIndex: 3 }, { rootNodeIndex: 3, endNodeIndex: 5 }],
    headings: [{ nodeIndex: 1, blockIndex: 0, level: 2, anchor }],
  })
  const large = anchor.repeat(64)
  expect(client.indexWiki([root, { ...article[1], anchor: large }]).headings[0].anchor).toBe(large)
  expect(() => client.indexWiki([root, { ...root, index: 1, parent_index: 0 }])).toThrow()
  expect(client.activeAllocations()).toBe(0)
  expect(outstanding.size).toBe(0)
  expect(Buffer.from(wasm.memory.buffer).includes(anchor)).toBe(false)
})

it('accepts exactly 20,000 nodes, depth 64 and 20,000 expanded cells, rejects the next', async () => {
  const client = createCoreWasmClient(await core())
  const wide = [root]
  while (wide.length < 20000) wide.push({ type: 'rule', parent_index: 0, index: wide.length })
  const deep = [root]
  while (deep.length <= 64) deep.push({ type: 'blockquote', parent_index: deep.length - 1, index: deep.length })
  const table = [root, { index: 1, parent_index: 0, type: 'table' }]
  for (let row = 0; row < 100; row++) {
    const index = table.length
    table.push({ index, type: 'table_row', parent_index: 1 })
    for (let i = 0; i < (row ? 1 : 200); i++)
      table.push({ index: table.length, type: 'table_cell', parent_index: index })
  }
  expect(client.indexWiki(wide).blocks).toHaveLength(19999)
  expect(client.indexWiki(deep).maxDepth).toBe(64)
  expect(client.indexWiki(table).blocks).toHaveLength(1)
  for (const [nodes, type, parent_index] of [
    [wide, 'rule', 0], [deep, 'blockquote', 64], [table, 'table_row', 1],
  ] as const) {
    const extra = { type, parent_index, index: nodes.length }
    expect(() => client.indexWiki([...nodes, extra])).toThrow(expect.objectContaining({ code: SH_ERR_LIMIT_EXCEEDED }))
    expect(client.activeAllocations()).toBe(0)
  }
})

it('rejects malformed roots, out-of-order children and lossy wire fields', async () => {
  const client = createCoreWasmClient(await core())
  const bad: WikiStructureNodeInput[][] = [
    [], [{ ...root, type: 'paragraph' }], [root, { ...article[1], type: 'document' }],
    [root, { ...article[1], index: 2 ** 32 + 1 }], [root, { ...article[1], parent_index: 0.5 }],
    [...article, { index: 5, parent_index: 1, type: 'text' }],
  ]
  for (const nodes of bad)
    expect(() => client.indexWiki(nodes)).toThrow(expect.objectContaining({ code: SH_ERR_INVALID_STRUCTURE }))
  expect(() => decodeWikiIndex(encodeWikiStructure(article))).toThrow(/SHWI/)
  expect(() => encodeWikiStructure([{ ...root, anchor: 'x'.repeat(65536) }])).toThrow(/anchor/)
  expect(client.activeAllocations()).toBe(0)
})

it('rejects wrong ABI and releases memory on traps and failed allocation', async () => {
  const wasm = await core()
  expect(() => createCoreWasmClient({ ...wasm, sh_core_abi_version: () => 99 }))
    .toThrow(expect.objectContaining({ code: SH_ERR_ABI_MISMATCH }))
  const discard = vi.fn()
  const trapped = createCoreWasmClient({
    ...wasm,
    sh_core_wiki_index_v1() { throw new WebAssembly.RuntimeError('trap') },
  }, discard)
  expect(() => trapped.indexWiki(article)).toThrow(/trap/)
  expect(trapped.activeAllocations()).toBe(0)
  const exhausted = createCoreWasmClient({
    ...wasm,
    sh_core_alloc: (size) => size === 32 ? 0 : wasm.sh_core_alloc(size),
  }, discard)
  expect(() => exhausted.sha256(Uint8Array.of(1))).toThrow(/alloc/)
  expect(exhausted.activeAllocations()).toBe(0)
  expect(discard).toHaveBeenCalledTimes(2)
})
