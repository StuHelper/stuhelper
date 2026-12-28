import { HttpError } from '@stuhelper/client-core'
import {
  createCoreWasmClient,
  type CoreWasmClient,
  type CoreWasmExports,
} from '@stuhelper/client-core/core-wasm'

const WASM_ASSET_PATH = '/subpackages/core-wasm/wiki.wasm.br'

interface WechatWasmNamespace {
  instantiate(
    path: string,
    imports?: Record<string, unknown>,
  ): Promise<{ instance?: { exports?: unknown }; exports?: unknown }>
}

declare const WXWebAssembly: WechatWasmNamespace | undefined

let inflight: Promise<CoreWasmClient> | null = null

export function resetCoreWasmLoader(): void {
  inflight = null
}

function getWxWasm(): WechatWasmNamespace {
  if (
    typeof WXWebAssembly !== 'object' ||
    WXWebAssembly === null ||
    typeof WXWebAssembly.instantiate !== 'function'
  ) {
    throw new HttpError(0, 'wechat_wasm_unavailable')
  }
  return WXWebAssembly
}

export function loadCoreWasm(): Promise<CoreWasmClient> {
  if (inflight) return inflight
  const pending = (async () => {
    const host = getWxWasm()
    const raw = await host.instantiate(WASM_ASSET_PATH, {})
    // Normalize both WeChat `{ instance }` and direct `instance` return shapes.
    const instance = (raw && typeof raw === 'object' && 'instance' in raw && raw.instance
      ? raw.instance
      : raw) as { exports?: unknown } | null
    const exportsObj = instance?.exports as CoreWasmExports | undefined
    if (!exportsObj || typeof exportsObj.sh_core_abi_version !== 'function') {
      throw new Error('Invalid core WASM exports')
    }
    return createCoreWasmClient(exportsObj, () => {
      if (inflight === pending) inflight = null
    })
  })()

  inflight = pending
  void pending.catch(() => {
    if (inflight === pending) inflight = null
  })
  return pending
}
