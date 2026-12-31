// Pure TypeScript client for the bare linear-memory `stuhelper-core-wasm` ABI.
// Zero browser-only globals (no URL / TextEncoder / TextDecoder dependency) so
// the exact same module runs inside Web, WeChat MiniProgram JSCore, and Node VM.

export const SH_CORE_EXPECTED_ABI_VERSION = 1

export const SH_OK = 0
export const SH_ERR_CANCELLED = 1
export const SH_ERR_INVALID_ARG = 2
export const SH_ERR_LIMIT_EXCEEDED = 3
export const SH_ERR_BUFFER_TOO_SMALL = 4
export const SH_ERR_INVALID_STRUCTURE = 5
export const SH_ERR_ABI_MISMATCH = 6
export const SH_ERR_INTERNAL = 7

export interface CoreWasmExports {
  memory: { buffer: ArrayBuffer }
  sh_core_abi_version(): number
  sh_core_capabilities(): number
  sh_core_alloc(byteLen: number): number
  sh_core_free(ptr: number, byteLen: number): void
  sh_core_wiki_index_v1(
    inPtr: number,
    inLen: number,
    outPtr: number,
    outCap: number,
    outLenPtr: number,
    cancelToken: number,
  ): number
  sh_core_sha256_oneshot(inPtr: number, inLen: number, out32Ptr: number, outCap: number): number
  sh_core_sha256_stream_init(): number
  sh_core_sha256_stream_update(ctx: number, chunkPtr: number, chunkLen: number): number
  sh_core_sha256_stream_finalize(ctx: number, out32Ptr: number, outCap: number): number
  sh_core_sha256_stream_free(ctx: number): void
}

export interface WikiStructureNodeInput {
  index: number
  parent_index: number
  type: string
  level?: number | null
  anchor?: string | null
}

export interface WikiBlockSlice {
  rootNodeIndex: number
  endNodeIndex: number
  kind: number
  level: number
  flags: number
}

export interface WikiHeadingIndexEntry {
  nodeIndex: number
  blockIndex: number
  level: number
  anchor: string
}

export interface WikiStructureIndex {
  maxDepth: number
  blocks: WikiBlockSlice[]
  headings: WikiHeadingIndexEntry[]
}

const NODE_KIND_MAP: Record<string, number> = {
  document: 0,
  heading: 1,
  paragraph: 2,
  blockquote: 3,
  list: 4,
  list_item: 5,
  code_block: 6,
  rule: 7,
  table: 8,
  table_header: 9,
  table_row: 10,
  table_cell: 11,
  text: 12,
  strong: 13,
  emphasis: 14,
  strikethrough: 15,
  code: 16,
  link: 17,
  wiki_link: 18,
  image: 19,
  task: 20,
  line_break: 21,
}

export function utf8Encode(str: string): Uint8Array {
  const bytes: number[] = []
  for (let i = 0; i < str.length; i++) {
    let cp = str.codePointAt(i)!
    if (cp > 0xffff) i++
    else if (cp >= 0xd800 && cp <= 0xdfff) cp = 0xfffd
    if (cp < 0x80) {
      bytes.push(cp)
    } else if (cp < 0x800) {
      bytes.push(0xc0 | (cp >> 6), 0x80 | (cp & 0x3f))
    } else if (cp < 0x10000) {
      bytes.push(0xe0 | (cp >> 12), 0x80 | ((cp >> 6) & 0x3f), 0x80 | (cp & 0x3f))
    } else {
      bytes.push(
        0xf0 | (cp >> 18),
        0x80 | ((cp >> 12) & 0x3f),
        0x80 | ((cp >> 6) & 0x3f),
        0x80 | (cp & 0x3f),
      )
    }
  }
  return new Uint8Array(bytes)
}

export function utf8Decode(bytes: Uint8Array): string {
  let out = ''
  let i = 0
  while (i < bytes.length) {
    const b0 = bytes[i++]!
    if (b0 < 0x80) {
      out += String.fromCharCode(b0)
    } else if ((b0 & 0xe0) === 0xc0 && i < bytes.length) {
      const b1 = bytes[i++]!
      out += String.fromCharCode(((b0 & 0x1f) << 6) | (b1 & 0x3f))
    } else if ((b0 & 0xf0) === 0xe0 && i + 1 < bytes.length) {
      const b1 = bytes[i++]!
      const b2 = bytes[i++]!
      out += String.fromCharCode(((b0 & 0x0f) << 12) | ((b1 & 0x3f) << 6) | (b2 & 0x3f))
    } else if ((b0 & 0xf8) === 0xf0 && i + 2 < bytes.length) {
      const b1 = bytes[i++]!
      const b2 = bytes[i++]!
      const b3 = bytes[i++]!
      const cp =
        (((b0 & 0x07) << 18) | ((b1 & 0x3f) << 12) | ((b2 & 0x3f) << 6) | (b3 & 0x3f)) - 0x10000
      out += String.fromCharCode(0xd800 + (cp >> 10), 0xdc00 + (cp & 0x3ff))
    } else {
      out += '\ufffd'
    }
  }
  return out
}

const WIKI_MAX_BYTES = 4 * 1024 * 1024

export function encodeWikiStructure(nodes: readonly WikiStructureNodeInput[]): Uint8Array {
  return prepareWikiStructure(nodes).encoded
}

function prepareWikiStructure(nodes: readonly WikiStructureNodeInput[]) {
  // Bound the wire representation before allocating. Tree limits are enforced by Rust.
  let totalBytes = 12 + nodes.length * 12
  if (totalBytes > WIKI_MAX_BYTES) throw new CoreWasmError(SH_ERR_LIMIT_EXCEEDED, 'SHWK too large')
  // SHWI v1 has a 16-byte header. A top-level heading can emit both records.
  let indexBytes = 16
  const encodedAnchors: Uint8Array[] = []
  const empty = new Uint8Array(0)
  for (let i = 0; i < nodes.length; i++) {
    const n = nodes[i]!
    // DataView setters silently truncate fractions, NaN and out-of-range numbers.
    if (!n || n.index !== (n.index >>> 0) || n.parent_index !== (n.parent_index | 0) ||
        typeof n.type !== 'string' || (n.anchor != null && typeof n.anchor !== 'string')) {
      throw new CoreWasmError(SH_ERR_INVALID_STRUCTURE, 'Invalid SHWK field')
    }
    if ((n.anchor?.length ?? 0) > 0xffff)
      throw new CoreWasmError(SH_ERR_LIMIT_EXCEEDED, 'SHWK anchor too long')
    const anchor = n.anchor ? utf8Encode(n.anchor) : empty
    totalBytes += anchor.length
    if (anchor.length > 0xffff || totalBytes > WIKI_MAX_BYTES)
      throw new CoreWasmError(SH_ERR_LIMIT_EXCEEDED, 'SHWK too large')
    if (n.parent_index === 0) indexBytes += 12
    if (n.type === 'heading' && anchor.length > 0) indexBytes += 12 + anchor.length
    encodedAnchors.push(anchor)
  }

  const out = new Uint8Array(totalBytes)
  const view = new DataView(out.buffer)
  out[0] = 0x53 // 'S'
  out[1] = 0x48 // 'H'
  out[2] = 0x57 // 'W'
  out[3] = 0x4b // 'K'
  view.setUint16(4, 1, true)
  view.setUint16(6, 0, true)
  view.setUint32(8, nodes.length >>> 0, true)

  let off = 12
  for (let i = 0; i < nodes.length; i++) {
    const n = nodes[i]!
    const anchorBytes = encodedAnchors[i]!
    view.setUint32(off, n.index >>> 0, true)
    view.setInt32(off + 4, n.parent_index | 0, true)
    out[off + 8] = Object.hasOwn(NODE_KIND_MAP, n.type) ? NODE_KIND_MAP[n.type]! : 255
    out[off + 9] = Math.max(0, Math.min(255, n.level ?? 0))
    view.setUint16(off + 10, anchorBytes.length, true)
    off += 12
    if (anchorBytes.length > 0) {
      out.set(anchorBytes, off)
      off += anchorBytes.length
    }
  }
  return { encoded: out, indexBytes }
}

export function decodeWikiIndex(bytes: Uint8Array): WikiStructureIndex {
  if (
    bytes.length < 16 ||
    bytes[0] !== 0x53 ||
    bytes[1] !== 0x48 ||
    bytes[2] !== 0x57 ||
    bytes[3] !== 0x49
  ) {
    throw new Error('Invalid SHWI header')
  }
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength)
  const version = view.getUint16(4, true)
  if (version !== 1) throw new Error(`Unsupported SHWI version: ${version}`)
  const maxDepth = view.getUint16(6, true)
  const blockCount = view.getUint32(8, true)
  const headingCount = view.getUint32(12, true)

  if (16 + 12 * (blockCount + headingCount) > bytes.length) throw new Error('Truncated SHWI')
  let off = 16
  const blocks: WikiBlockSlice[] = new Array(blockCount)
  for (let i = 0; i < blockCount; i++) {
    blocks[i] = {
      rootNodeIndex: view.getUint32(off, true),
      endNodeIndex: view.getUint32(off + 4, true),
      kind: bytes[off + 8]!,
      level: bytes[off + 9]!,
      flags: view.getUint16(off + 10, true),
    }
    off += 12
  }

  const headings: WikiHeadingIndexEntry[] = new Array(headingCount)
  for (let i = 0; i < headingCount; i++) {
    const nodeIndex = view.getUint32(off, true)
    const blockIndex = view.getUint32(off + 4, true)
    const level = bytes[off + 8]!
    const anchorLen = view.getUint16(off + 10, true)
    off += 12
    const anchor = utf8Decode(bytes.subarray(off, off + anchorLen))
    off += anchorLen
    headings[i] = { nodeIndex, blockIndex, level, anchor }
  }

  if (off !== bytes.length) throw new Error('Invalid SHWI length')
  return { maxDepth, blocks, headings }
}

export class CoreWasmError extends Error {
  declare readonly code: number
  constructor(code: number, message: string) {
    super(message)
    this.name = 'CoreWasmError'
    this.code = code
  }
}

export interface CoreWasmClient {
  readonly abiVersion: number
  readonly capabilities: number
  activeAllocations(): number
  sha256(input: Uint8Array): Uint8Array
  sha256Chunks(
    size: number,
    read: (offset: number, length: number) => ArrayBuffer | Promise<ArrayBuffer>,
    signal: AbortSignal,
  ): Promise<Uint8Array>
  indexWiki(nodes: readonly WikiStructureNodeInput[]): WikiStructureIndex
}

export function createCoreWasmClient(
  exports: CoreWasmExports,
  onTrap?: () => void,
): CoreWasmClient {
  const abiVersion = exports.sh_core_abi_version() >>> 0
  if (abiVersion !== SH_CORE_EXPECTED_ABI_VERSION) {
    throw new CoreWasmError(
      SH_ERR_ABI_MISMATCH,
      `Core WASM ABI mismatch: expected ${SH_CORE_EXPECTED_ABI_VERSION}, got ${abiVersion}`,
    )
  }
  const capabilities = exports.sh_core_capabilities() >>> 0
  if ((capabilities & 3) !== 3 || !exports.memory?.buffer)
    throw new CoreWasmError(SH_ERR_ABI_MISMATCH, 'Missing core WASM capabilities')
  let liveAllocs = 0

  function alloc(len: number): number {
    const ptr = exports.sh_core_alloc(len) >>> 0
    if (ptr === 0) {
      onTrap?.()
      throw new CoreWasmError(SH_ERR_LIMIT_EXCEEDED, `WASM alloc failed (${len}B)`)
    }
    liveAllocs++
    return ptr
  }

  function freeZeroed(ptr: number, len: number): void {
    if (ptr === 0 || len <= 0) return
    try {
      // Re-acquire fresh view after any memory.grow and wipe before freeing.
      new Uint8Array(exports.memory.buffer, ptr, len).fill(0)
      exports.sh_core_free(ptr, len)
    } finally {
      liveAllocs = Math.max(0, liveAllocs - 1)
    }
  }

  function runGuarded<T>(fn: () => T): T {
    try {
      return fn()
    } catch (err) {
      if (!(err instanceof CoreWasmError)) onTrap?.()
      throw err
    }
  }

  return {
    abiVersion,
    capabilities,
    activeAllocations: () => liveAllocs,

    sha256(input: Uint8Array): Uint8Array {
      return runGuarded(() => {
        let inPtr = 0
        let outPtr = 0
        try {
          if (input.length > 0) {
            inPtr = alloc(input.length)
            new Uint8Array(exports.memory.buffer, inPtr, input.length).set(input)
          }
          outPtr = alloc(32)
          const rc = exports.sh_core_sha256_oneshot(inPtr, input.length, outPtr, 32)
          if (rc !== SH_OK) throw new CoreWasmError(rc, `sh_core_sha256_oneshot failed (${rc})`)
          return new Uint8Array(exports.memory.buffer, outPtr, 32).slice()
        } finally {
          freeZeroed(outPtr, 32)
          if (input.length > 0) freeZeroed(inPtr, input.length)
        }
      })
    },

    async sha256Chunks(size, read, signal) {
      signal.throwIfAborted()
      if (!Number.isSafeInteger(size) || size < 0)
        throw new CoreWasmError(SH_ERR_INVALID_ARG, 'Invalid file size')
      const stride = Math.max(32, Math.min(size, 256 * 1024))
      const ctx = runGuarded(() => exports.sh_core_sha256_stream_init() >>> 0)
      if (!ctx) throw new CoreWasmError(SH_ERR_LIMIT_EXCEEDED, 'No hash handle available')
      let ptr = 0
      try {
        ptr = runGuarded(() => alloc(stride))
        for (let offset = 0; offset < size; offset += stride) {
          // Yield between local file reads so the user can cancel large transfers.
          if (offset) await new Promise<void>((resolve) => setTimeout(resolve, 0))
          signal.throwIfAborted()
          const length = Math.min(size - offset, stride)
          const bytes = await read(offset, length)
          signal.throwIfAborted()
          if (!(bytes instanceof ArrayBuffer) || bytes.byteLength !== length)
            throw new CoreWasmError(SH_ERR_INVALID_ARG, 'Incomplete file read')
          runGuarded(() => {
            new Uint8Array(exports.memory.buffer, ptr, length).set(new Uint8Array(bytes))
            const rc = exports.sh_core_sha256_stream_update(ctx, ptr, length)
            if (rc !== SH_OK) throw new CoreWasmError(rc, 'Hash update failed')
            new Uint8Array(exports.memory.buffer, ptr, length).fill(0)
          })
        }
        return runGuarded(() => {
          const rc = exports.sh_core_sha256_stream_finalize(ctx, ptr, 32)
          if (rc !== SH_OK) throw new CoreWasmError(rc, 'Hash finalization failed')
          return new Uint8Array(exports.memory.buffer, ptr, 32).slice()
        })
      } finally {
        try {
          freeZeroed(ptr, stride)
        } finally {
          exports.sh_core_sha256_stream_free(ctx)
        }
      }
    },

    indexWiki(nodes: readonly WikiStructureNodeInput[]): WikiStructureIndex {
      return runGuarded(() => {
        const { encoded, indexBytes } = prepareWikiStructure(nodes)
        let inPtr = 0
        let outLenPtr = 0
        let outPtr = 0
        let outCap = Math.min(indexBytes, WIKI_MAX_BYTES)
        try {
          inPtr = alloc(encoded.length)
          new Uint8Array(exports.memory.buffer, inPtr, encoded.length).set(encoded)
          outLenPtr = alloc(4)
          outPtr = alloc(outCap)

          let rc = exports.sh_core_wiki_index_v1(inPtr, encoded.length, outPtr, outCap, outLenPtr, 0)
          if (rc === SH_ERR_BUFFER_TOO_SMALL) {
            const needed = new DataView(exports.memory.buffer, outLenPtr, 4).getUint32(0, true)
            if (needed <= outCap || needed > WIKI_MAX_BYTES) throw new Error('Invalid SHWI capacity')
            freeZeroed(outPtr, outCap)
            outPtr = 0
            outCap = needed
            outPtr = alloc(outCap)
            rc = exports.sh_core_wiki_index_v1(inPtr, encoded.length, outPtr, outCap, outLenPtr, 0)
          }
          if (rc !== SH_OK) {
            throw new CoreWasmError(rc, `sh_core_wiki_index_v1 failed (${rc})`)
          }
          const actualLen = new DataView(exports.memory.buffer, outLenPtr, 4).getUint32(0, true)
          if (actualLen > outCap) throw new Error('Invalid SHWI output length')
          return decodeWikiIndex(new Uint8Array(exports.memory.buffer, outPtr, actualLen))
        } finally {
          encoded.fill(0)
          freeZeroed(outPtr, outCap)
          freeZeroed(outLenPtr, 4)
          freeZeroed(inPtr, encoded.length)
        }
      })
    },
  }
}
