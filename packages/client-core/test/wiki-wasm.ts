import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const bytes = readFileSync(join(import.meta.dirname, '../../../target/stuhelper-wasm/wiki.wasm'))

export function instantiateWiki() {
  return WebAssembly.instantiate(new Uint8Array(bytes), {})
}
