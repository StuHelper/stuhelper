import { afterEach, expect, it, vi } from 'vitest'
import { instantiateWiki } from '../../../../../packages/client-core/test/wiki-wasm'
import { loadCoreWasm, resetCoreWasmLoader } from '../core-wasm/loader'
import { indexWikiWithCoreWasm, resetWikiCoreWasm, sha256WithCoreWasm } from './wasm'

const tree = [{ type: 'document', index: 0, parent_index: -1 }]
afterEach(() => {
  resetCoreWasmLoader()
  resetWikiCoreWasm()
  vi.unstubAllGlobals()
})

it.each(['wrapped', 'raw'])('uses one real %s instance for concurrent tasks without browser globals', async (shape) => {
  const { instance } = await instantiateWiki()
  const instantiate = vi.fn(async () => shape === 'raw' ? instance : { instance })
  vi.stubGlobal('WXWebAssembly', { instantiate })
  for (const key of ['TextDecoder', 'TextEncoder', 'fetch', 'URL', 'WebAssembly'])
    vi.stubGlobal(key, undefined)
  const [index, digest] = await Promise.all([indexWikiWithCoreWasm(tree), sha256WithCoreWasm(Uint8Array.of(97, 98, 99))])
  expect(index.blocks).toHaveLength(0)
  expect(Array.from(digest.slice(0, 4))).toEqual([186, 120, 22, 191])
  expect(instantiate).toHaveBeenCalledExactlyOnceWith('/subpackages/core-wasm/wiki.wasm.br', {})
  expect((await loadCoreWasm()).activeAllocations()).toBe(0)
})

it('clears each rejected promise and retries only on a new call', async () => {
  vi.stubGlobal('WXWebAssembly', undefined)
  await expect(indexWikiWithCoreWasm(tree)).rejects.toThrow(/unavailable/)
  const instantiate = vi.fn(instantiateWiki).mockRejectedValueOnce(new Error('network'))
  vi.stubGlobal('WXWebAssembly', { instantiate })
  await expect(indexWikiWithCoreWasm(tree)).rejects.toThrow(/network/)
  await expect(indexWikiWithCoreWasm(tree)).resolves.toMatchObject({ blocks: [] })
  expect(instantiate).toHaveBeenCalledTimes(2)
})

it('discards a load after scope invalidation, before passing tree bytes to WASM', async () => {
  const controller = new AbortController()
  const { instance } = await instantiateWiki()
  const compute = vi.fn()
  vi.stubGlobal('WXWebAssembly', {
    async instantiate() {
      controller.abort()
      return { exports: { ...instance.exports, sh_core_wiki_index_v1: compute } }
    },
  })
  await expect(indexWikiWithCoreWasm(tree, controller.signal)).rejects.toMatchObject({ name: 'AbortError' })
  expect(compute).not.toHaveBeenCalled()
})
