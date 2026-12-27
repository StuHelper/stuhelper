import { createCoreWasmClient, type CoreWasmExports, type WikiStructureNodeInput } from '@stuhelper/client-core/core-wasm'
import init from '../../generated/wiki.wasm?init'

// Each authorized revision owns its worker. Termination cancels both loading and computation.
self.onmessage = async ({ data }: MessageEvent<WikiStructureNodeInput[]>) => {
  try {
    const instance = await init({})
    const core = createCoreWasmClient(instance.exports as unknown as CoreWasmExports)
    self.postMessage(core.indexWiki(data))
  } catch {
    self.postMessage(null)
  }
}
