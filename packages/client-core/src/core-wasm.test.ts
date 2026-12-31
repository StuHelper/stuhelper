import vectors from '../../../crates/stuhelper-core-rs/tests/wiki_vectors.json'
import { createHash } from 'node:crypto'
import { expect, it, vi } from 'vitest'
import { instantiateWiki } from '../test/wiki-wasm'
import {
  createCoreWasmClient, decodeWikiIndex, encodeWikiStructure, utf8Encode,
  SH_ERR_ABI_MISMATCH, SH_ERR_INVALID_STRUCTURE, SH_ERR_LIMIT_EXCEEDED,
  SH_ERR_BUFFER_TOO_SMALL, SH_ERR_INVALID_ARG, SH_OK,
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

it.each([
  ['lone high surrogate', '\ud800'],
  ['lone low surrogate', '\udc00'],
  ['reversed pair', '\udc00\ud800'],
  ['trailing high surrogate', 'end-\udbff'],
  ['high surrogate before text', '\ud800a'],
  ['valid emoji', '\ud83c\udf0d'],
])('encodes %s like TextEncoder, including the SHWK byte length', (_, value) => {
  const expected = new TextEncoder().encode(value)
  expect(utf8Encode(value)).toEqual(expected)
  const input = encodeWikiStructure([root, { ...article[1], anchor: value }])
  // SHWK header, root and heading each occupy 12 bytes before the anchor.
  expect(new DataView(input.buffer).getUint16(34, true)).toBe(expected.length)
  expect(input.subarray(36)).toEqual(expected)
})

it('indexes 100 headings in a single real WASM call', async () => {
  const nodes: WikiStructureNodeInput[] = [root]
  for (let i = 0; i < 100; i++) {
    const index = nodes.length
    nodes.push({ index, parent_index: 0, type: 'heading', level: 2, anchor: `section-🌍-h${i}` })
    nodes.push({ index: index + 1, parent_index: index, type: 'text' })
  }
  const wasm = await core()
  const calls: { input: number; capacity: number; written: number; code: number }[] = []
  const client = createCoreWasmClient({
    ...wasm,
    sh_core_wiki_index_v1(...args) {
      const [, input, , capacity, outLen] = args
      const code = wasm.sh_core_wiki_index_v1(...args)
      const written = new DataView(wasm.memory.buffer).getUint32(outLen, true)
      calls.push({ input, capacity, written, code })
      return code
    },
  })
  const result = client.indexWiki(nodes)
  expect(calls).toEqual([{ input: 4014, capacity: 4006, written: 4006, code: SH_OK }])
  expect(result.blocks).toHaveLength(100)
  expect(result.headings).toHaveLength(100)
  expect(result.headings[99].anchor).toBe('section-🌍-h99')
  expect(client.activeAllocations()).toBe(0)
})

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

it('real wiki.wasm matches every shared Wiki and SHA-256 vector', async () => {
  const wasm = await core()
  const client = createCoreWasmClient(wasm)
  for (const vector of vectors.wiki) {
    const nodes: WikiStructureNodeInput[] = [root]
    const runs: {
      kind: number; parent: number; count?: number; step?: number; level?: number; anchor?: string
    }[] = vector.runs
    for (const run of runs) {
      for (let i = 0; i < (run.count ?? 1); i++) {
        nodes.push({
          index: nodes.length, type: vectors.kinds[run.kind],
          parent_index: run.parent + i * (run.step ?? 0),
          level: run.level, anchor: run.anchor,
        })
      }
    }
    if (vector.error) {
      expect(() => client.indexWiki(nodes), vector.name).toThrow(expect.objectContaining({ code: vector.error }))
    } else {
      const { maxDepth, blocks, headings } = client.indexWiki(nodes)
      expect({
        depth: maxDepth,
        blocks: blocks.map(b => [b.rootNodeIndex, b.endNodeIndex, b.kind, b.level, b.flags]),
        headings: headings.map(h => [h.nodeIndex, h.blockIndex, h.level, h.anchor]),
      }, vector.name).toEqual(vector.expected)
    }
    expect(client.activeAllocations()).toBe(0)
  }
  for (const { chunks, hex } of vectors.sha256) {
    expect(Buffer.from(client.sha256(Buffer.from(chunks.join('')))).toString('hex')).toBe(hex)
    const ctx = wasm.sh_core_sha256_stream_init()
    const ptr = wasm.sh_core_alloc(64)
    try {
      for (const chunk of chunks) {
        const bytes = Buffer.from(chunk)
        new Uint8Array(wasm.memory.buffer, ptr, 64).set(bytes)
        expect(wasm.sh_core_sha256_stream_update(ctx, ptr, bytes.length)).toBe(0)
      }
      expect(wasm.sh_core_sha256_stream_finalize(ctx, ptr, 32)).toBe(0)
      expect(Buffer.from(wasm.memory.buffer, ptr, 32).toString('hex')).toBe(hex)
      expect(wasm.sh_core_sha256_stream_finalize(ctx, ptr, 32)).toBe(SH_ERR_INVALID_ARG)
    } finally {
      wasm.sh_core_sha256_stream_free(ctx)
      wasm.sh_core_free(ptr, 64)
    }
  }
})

it('returns ABI errors for invalid memory ranges, lengths and malformed UTF-8 without trapping', async () => {
  const wasm = await core()
  const ptr = wasm.sh_core_alloc(256)
  const output = ptr + 128, size = ptr + 252
  const wiki = wasm.sh_core_wiki_index_v1
  const input = encodeWikiStructure([root, { ...article[1], anchor: 'x' }])
  try {
    new Uint8Array(wasm.memory.buffer, ptr, input.length).set(input)
    expect(wiki(0, 1, output, 64, size, 0)).toBe(SH_ERR_INVALID_ARG)
    expect(wiki(ptr, 0, output, 64, size, 0)).toBe(SH_ERR_INVALID_ARG)
    expect(wiki(ptr, -1, output, 64, size, 0)).toBe(SH_ERR_LIMIT_EXCEEDED)
    expect(wiki(-4, 32, output, 64, size, 0)).toBe(SH_ERR_INVALID_ARG)
    for (const bad of [0, size + 1, -4])
      expect(wiki(ptr, input.length, output, 64, bad, 0)).toBe(SH_ERR_INVALID_ARG)
    expect(wiki(ptr, input.length, -1, 64, size, 0)).toBe(SH_ERR_INVALID_ARG)
    expect(wiki(ptr, input.length, output, 1, size, 0)).toBe(SH_ERR_BUFFER_TOO_SMALL)
    expect(new DataView(wasm.memory.buffer).getUint32(size, true)).toBe(41)
    new Uint8Array(wasm.memory.buffer)[ptr + input.length - 1] = 255
    expect(wiki(ptr, input.length, output, 64, size, 0)).toBe(SH_ERR_INVALID_STRUCTURE)
    expect(wasm.sh_core_alloc(-1)).toBe(0)
    expect(wasm.sh_core_sha256_oneshot(-1, 16, output, 32)).toBe(SH_ERR_INVALID_ARG)
    expect(wasm.sh_core_sha256_oneshot(0, 0, output, 31)).toBe(SH_ERR_BUFFER_TOO_SMALL)
    expect(wasm.sh_core_sha256_stream_update(0, 0, 0)).toBe(SH_ERR_INVALID_ARG)
    expect(wasm.sh_core_sha256_stream_finalize(0, output, 32)).toBe(SH_ERR_INVALID_ARG)
    wasm.sh_core_free(0, 7)
    wasm.sh_core_sha256_stream_free(0)
  } finally {
    wasm.sh_core_free(ptr, 256)
  }
})

it('reports exhausted linear memory without aborting or poisoning the instance', async () => {
  const wasm = await core()
  const client = createCoreWasmClient(wasm)
  const huge = 'a'.repeat(65535)
  const nodes = [root, ...Array.from({ length: 63 }, (_, i) => ({
    index: i + 1, parent_index: 0, type: 'heading', level: 1, anchor: huge,
  }))]
  expect(() => client.indexWiki(nodes)).toThrow(expect.objectContaining({ code: SH_ERR_LIMIT_EXCEEDED }))
  expect(client.activeAllocations()).toBe(0)
  expect(client.indexWiki(article).blocks).toHaveLength(2)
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

it('hashes a file larger than the linear memory in bounded chunks, freeing the handle on cancellation and short reads', async () => {
  const wasm = await core()
  const release = vi.fn(wasm.sh_core_sha256_stream_free)
  const client = createCoreWasmClient({ ...wasm, sh_core_sha256_stream_free: release })
  const controller = new AbortController()
  const size = 9 * 1024 * 1024 + 17
  let next = 0
  const expected = createHash('sha256')
  const digest = await client.sha256Chunks(size, (offset, length) => {
    expect(offset).toBe(next)
    expect(length).toBeLessThanOrEqual(256 * 1024)
    const chunk = new Uint8Array(length).fill(next % 251)
    expected.update(chunk)
    next += length
    return chunk.buffer
  }, controller.signal)
  expect(next).toBe(size)
  expect(Buffer.from(digest).toString('hex')).toBe(expected.digest('hex'))
  await expect(client.sha256Chunks(13, () => new ArrayBuffer(2), controller.signal))
    .rejects.toMatchObject({ code: SH_ERR_INVALID_ARG })
  await expect(client.sha256Chunks(42, (_, n) => {
    controller.abort()
    return new ArrayBuffer(n)
  }, controller.signal)).rejects.toMatchObject({ name: 'AbortError' })
  expect(release).toHaveBeenCalledTimes(3)
  expect(client.activeAllocations()).toBe(0)
})
