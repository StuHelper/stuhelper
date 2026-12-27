import { HttpError, type WikiStructureIndex, type WikiStructureNodeInput } from '@stuhelper/client-core'

let loaderPromise: Promise<typeof import('../core-wasm/loader')> | null = null

function loadCoreWasmSubpackage() {
  if (loaderPromise) return loaderPromise
  const pending = import('../core-wasm/loader').catch(() => {
    if (loaderPromise === pending) loaderPromise = null
    throw new HttpError(0, 'network')
  })
  loaderPromise = pending
  return pending
}

export async function indexWikiWithCoreWasm(
  nodes: readonly WikiStructureNodeInput[],
  signal?: AbortSignal,
): Promise<WikiStructureIndex> {
  signal?.throwIfAborted()
  const mod = await loadCoreWasmSubpackage()
  signal?.throwIfAborted()
  const client = await mod.loadCoreWasm()
  signal?.throwIfAborted()
  return client.indexWiki(nodes)
}

export async function sha256WithCoreWasm(input: Uint8Array): Promise<Uint8Array> {
  const mod = await loadCoreWasmSubpackage()
  const client = await mod.loadCoreWasm()
  return client.sha256(input)
}

export function resetWikiCoreWasm(): void {
  loaderPromise = null
}
