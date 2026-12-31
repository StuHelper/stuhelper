import { indexWikiWithCoreWasm } from './wasm'
import { shortCode as code, uuid } from './identifiers'
import type { paths } from '@stuhelper/client-core'
import type { Schema } from '../../runtime/session'

type Node = Schema['WikiNode']
export type Article = Pick<
  Schema['WikiPage'],
  'school' | 'short_code' | 'nodes' | 'resolved_links'
> & {
  revision: { id: string }
  images: Schema['WikiPreviewImage'][]
  preview?: { draft?: string; staged: ReadonlyMap<string, string> }
}
export type ImageBinding =
  | { kind: 'revision'; code: string; id: string; asset: Schema['WikiPreviewImage'] }
  | { kind: 'draft'; id: string; asset: Schema['WikiPreviewImage'] }
  | { kind: 'staged'; path: string; asset: Schema['WikiPreviewImage'] }
  | { kind: 'proposal'; id: string; asset: { asset_id: string } }

type Run = {
  index: number
  text: string
  style?: string
  action?: number
  leave?: boolean
  unavailable?: boolean
  image?: string
  ratio?: string
  alt?: string
}
type Cell = { index: number; align: string; runs: Run[] }
type Block = {
  index: number
  type: 'heading' | 'paragraph' | 'rule' | 'code_block' | 'table' | 'image'
  indent: number
  quote: boolean
  marker?: string
  level?: number
  id?: string
  anchor?: string
  runs?: Run[]
  code?: string
  language?: string
  rows?: { index: number; header: boolean; cells: Cell[] }[]
}
type Action = { href: string } | { code: string; anchor: string }

export function external(raw?: string) {
  if (!raw || /[\s\\<>\u0000-\u001f\u007f-\u009f]|%0[ad]/i.test(raw)) return
  try {
    const url = new URL(raw)
    if (url.protocol === 'mailto:' && url.pathname && !/^mailto:\/\//i.test(raw)) return url.href
    if (/^https?:\/\/[^/]/i.test(raw) && url.hostname && !url.username && !url.password)
      return url.href
  } catch {
    return
  }
}

const imageEndpoint =
  '/api/v1/schools/{school}/wiki/pages/{short_code}/revisions/{revision_id}/images/{asset_id}' satisfies keyof paths
function bindImage(page: Article, asset: Schema['WikiPreviewImage']): ImageBinding | undefined {
  if (!/^[a-z0-9][a-z0-9-]{1,47}$/.test(page.school) || !uuid.test(asset.asset_id) ||
    !['image/png', 'image/jpeg'].includes(asset.mime_type) ||
    !Number.isSafeInteger(asset.size_bytes) || asset.size_bytes <= 0 || asset.size_bytes > 20 * 1024 * 1024)
    return
  if (page.preview) {
    const path = page.preview.staged.get(asset.asset_id)
    if (path) return { kind: 'staged', path, asset }
    const id = page.preview.draft
    if (id) return uuid.test(id) ? { kind: 'draft', id, asset } : undefined
  }
  if (!code.test(page.short_code) || !uuid.test(page.revision.id)) return
  const expected = imageEndpoint
    .replace('{school}', page.school)
    .replace('{short_code}', page.short_code)
    .replace('{revision_id}', page.revision.id)
    .replace('{asset_id}', asset.asset_id)
  if ((!page.preview || 'url' in asset) && (!('url' in asset) || asset.url !== expected)) return
  return { kind: 'revision', code: page.short_code, id: page.revision.id, asset }
}

// Only display values cross the WXML bridge. Keep URLs and original nodes out of setData.
export async function article(page: Article, unavailable: string, signal?: AbortSignal) {
  const index = await indexWikiWithCoreWasm(page.nodes, signal)
  signal?.throwIfAborted()
  const children = new Map<number, Node[]>()
  for (const n of page.nodes) {
    const group = children.get(n.parent_index) ?? []
    group.push(n)
    children.set(n.parent_index, group)
  }
  const nested = (n: Node) => children.get(n.index) ?? []
  const links = new Map(page.resolved_links.map((l) => [l.short_code, l]))
  const assets = new Map(page.images.map((i) => [i.asset_id, i]))
  const images = new Map<string, ImageBinding>()
  const actions = new Map<number, Action>()
  const headingIndex = new Map(index.headings.map((entry) => [entry.nodeIndex, entry]))
  const headings = new Map<string, { id: string; level: number; text: string }>()
  const blocks: Block[] = []

  function inline(nodes: Node[], style = '', action?: number): Run[] {
    const runs: Run[] = []
    for (const node of nodes) {
      const sub = nested(node)
      const text = (value: string) => runs.push({ index: node.index, text: value, style, action })
      switch (node.type) {
        case 'text':
          text(node.text ?? '')
          break
        case 'task':
          text(node.checked ? '☑ ' : '☐ ')
          break
        case 'line_break':
          text('\n')
          break
        case 'code':
          runs.push({ index: node.index, text: node.text ?? '', style: style + ' code', action })
          break
        case 'strong':
        case 'emphasis':
        case 'strikethrough':
          runs.push(...inline(sub, style + ' ' + node.type, action))
          break
        case 'link':
        case 'wiki_link': {
          let label: string
          if (node.type === 'wiki_link') {
            const target = links.get(node.short_code ?? '')
            if (!target?.available || !code.test(target.short_code)) {
              runs.push({ index: node.index, text: unavailable, unavailable: true })
              break
            }
            actions.set(node.index, { code: target.short_code, anchor: node.fragment ?? '' })
            label = target.title || target.short_code
          } else {
            const href = external(node.href)
            if (!href) break
            actions.set(node.index, { href })
            label = node.text || href
          }
          if (sub.length) runs.push(...inline(sub, style + ' link', node.index))
          else
            runs.push({
              index: node.index,
              text: label,
              style: style + ' link',
              action: node.index,
            })
          break
        }
        case 'image': {
          const asset = assets.get(node.asset_id ?? '')
          const binding = asset && bindImage(page, asset)
          if (!binding) {
            text(node.alt ?? '')
            break
          }
          images.set(binding.asset.asset_id, binding)
          runs.push({
            index: node.index,
            image: binding.asset.asset_id,
            ratio: asset.width && asset.height ? asset.width + ' / ' + asset.height : undefined,
            text: '',
            alt: node.alt ?? '',
            action,
          })
          break
        }
      }
    }
    if (page.preview) {
      for (const run of runs) {
        const target = run.action && actions.get(run.action)
        if (target && 'code' in target && (target.code !== page.short_code || !target.anchor))
          run.leave = true
      }
    }
    return runs
  }

  function visit(node: Node, indent = 0, quote = false) {
    const sub = nested(node)
    const base = { index: node.index, indent: Math.min(indent, 6), quote }
    switch (node.type) {
      case 'blockquote':
        for (const child of sub) visit(child, indent + 1, true)
        break
      case 'list': {
        let number = node.start ?? 1
        for (const item of sub) {
          if (item.type !== 'list_item') continue
          const marker = node.ordered ? String(number++) + '.' : '•'
          const first = blocks.length
          for (const child of nested(item)) visit(child, indent + 1, quote)
          // A child list has its own marker, even when it is the only content.
          if (!blocks[first] || blocks[first].marker)
            blocks.splice(first, 0, {
              ...base,
              index: item.index,
              indent: Math.min(base.indent + 1, 6),
              type: 'paragraph',
            })
          blocks[first].marker = marker
        }
        break
      }
      case 'heading': {
        const runs = inline(sub)
        const id = 'heading-' + node.index
        const heading = headingIndex.get(node.index)
        const level = heading?.level ?? node.level ?? 1
        if (heading)
          headings.set(heading.anchor, {
            id,
            level,
            text: runs.map((s) => s.alt || s.text).join(''),
          })
        blocks.push({ ...base, type: 'heading', runs, level, id, anchor: heading?.anchor })
        break
      }
      case 'code_block':
        // A code point needs at most six JSON bytes, including escaped controls.
        for (const [i, code] of (node.text?.match(/[\s\S]{1,20000}/gu) ?? ['']).entries())
          blocks.push({ ...base, index: i ? -blocks.length - 1 : node.index, type: 'code_block', code, language: node.language })
        break
      case 'rule':
        blocks.push({ ...base, type: 'rule' })
        break
      case 'table':
        blocks.push({
          ...base,
          type: 'table',
          rows: sub
            .filter((r) => r.type === 'table_header' || r.type === 'table_row')
            .map((r) => ({
              index: r.index,
              header: r.type === 'table_header',
              cells: nested(r)
                .filter((n) => n.type === 'table_cell')
                .map((n) => {
                  const align = n.align?.toLowerCase() ?? ''
                  return {
                    index: n.index,
                    align: ['left', 'center', 'right'].includes(align) ? align : 'start',
                    runs: inline(nested(n)),
                  }
                }),
            })),
        })
        break
      case 'paragraph':
      case 'image': {
        const runs = inline(node.type === 'image' ? [node] : sub)
        blocks.push({
          ...base,
          type: runs.length === 1 && runs[0].image ? 'image' : 'paragraph',
          runs,
        })
        break
      }
    }
  }
  for (const block of index.blocks) visit(page.nodes[block.rootNodeIndex])
  const windows: { start: number; end: number; assets: Map<string, number[]> }[] = []
  const windowByHeading = new Map<string, number>()
  const encoder = new TextEncoder()
  let bytes = 0
  for (const [i, block] of blocks.entries()) {
    const size = encoder.encode(JSON.stringify(block)).byteLength + 1
    let part = windows[windows.length - 1]
    // Do not split a table or inline run. patchModel handles an oversized
    // individual structure without re-sending the rest of the document.
    if (!part || i - part.start >= 64 || bytes + size > 128 * 1024) {
      part = { start: i, end: i, assets: new Map() }
      windows.push(part)
      bytes = 0
    }
    bytes += size
    part.end = i + 1
    if (block.id) windowByHeading.set(block.id, windows.length - 1)
    const collect = (runs?: Run[]) => {
      for (const run of runs ?? []) {
        if (!run.image) continue
        const slots = part.assets.get(run.image) ?? []
        slots.push(run.index)
        part.assets.set(run.image, slots)
      }
    }
    collect(block.runs)
    for (const row of block.rows ?? []) for (const cell of row.cells) collect(cell.runs)
  }
  return { blocks, headings, images, actions, windows, windowByHeading }
}
