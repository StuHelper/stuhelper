import type { paths } from '@stuhelper/client-core'
import type { Schema } from '../../runtime/session'

type Node = Schema['WikiNode']
type Article = Pick<
  Schema['WikiPage'],
  'school' | 'short_code' | 'nodes' | 'images' | 'resolved_links'
> & {
  revision: { id: string }
}
type Run = {
  index: number
  text: string
  style?: string
  action?: number
  image?: string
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

const uuid = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/
const code = /^[1-9]\d{9}$/
const imageEndpoint =
  '/api/v1/schools/{school}/wiki/pages/{short_code}/revisions/{revision_id}/images/{asset_id}' satisfies keyof paths
function revisionImage(page: Article, asset: Schema['WikiImage']) {
  const expected = imageEndpoint
    .replace('{school}', page.school)
    .replace('{short_code}', page.short_code)
    .replace('{revision_id}', page.revision.id)
    .replace('{asset_id}', asset.asset_id)
  return (
    /^[a-z0-9-]+$/.test(page.school) &&
    code.test(page.short_code) &&
    uuid.test(page.revision.id) &&
    uuid.test(asset.asset_id) &&
    asset.url === expected &&
    ['image/png', 'image/jpeg'].includes(asset.mime_type) &&
    asset.size_bytes > 0 &&
    asset.size_bytes <= 20 * 1024 * 1024
  )
}

// Only display values cross the WXML bridge. Keep URLs and original nodes out of setData.
export function article(page: Article, unavailable: string) {
  const children = new Map<number, Node[]>()
  const depth: number[] = []
  for (const n of page.nodes) {
    if (
      n.index !== depth.length ||
      n.parent_index < -1 ||
      n.parent_index >= n.index ||
      !Number.isInteger(n.parent_index) ||
      (n.parent_index === -1) !== (n.index === 0) ||
      n.index >= 20000
    )
      throw new Error('Invalid Wiki tree')
    const d = n.parent_index === -1 ? 0 : depth[n.parent_index] + 1
    if (d > 64) throw new Error('Invalid Wiki depth')
    depth.push(d)
    const group = children.get(n.parent_index) ?? []
    group.push(n)
    children.set(n.parent_index, group)
  }
  const nested = (n: Node) => children.get(n.index) ?? []
  const links = new Map(page.resolved_links.map((l) => [l.short_code, l]))
  const assets = new Map(page.images.map((i) => [i.asset_id, i]))
  const images = new Map<string, Schema['WikiImage']>()
  const actions = new Map<number, Action>()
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
              runs.push({ index: node.index, text: unavailable })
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
          if (!asset || !revisionImage(page, asset)) {
            text(node.alt ?? '')
            break
          }
          images.set(asset.asset_id, asset)
          runs.push({
            index: node.index,
            image: asset.asset_id,
            text: '',
            alt: node.alt ?? '',
            action,
          })
          break
        }
      }
    }
    return runs
  }

  function visit(node: Node, indent = 0, quote = false) {
    const sub = nested(node)
    const base = { index: node.index, indent: Math.min(indent, 6), quote }
    switch (node.type) {
      case 'document':
        for (const child of sub) visit(child, indent, quote)
        break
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
        const level = Math.max(1, Math.min(6, node.level ?? 1))
        if (node.anchor)
          headings.set(node.anchor, {
            id,
            level,
            text: runs.map((s) => s.alt || s.text).join(''),
          })
        blocks.push({ ...base, type: 'heading', runs, level, id })
        break
      }
      case 'code_block':
        blocks.push({ ...base, type: 'code_block', code: node.text, language: node.language })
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
  const root = page.nodes[0]
  if (root?.type !== 'document') throw new Error('Invalid Wiki root')
  visit(root)
  return { blocks, headings, images, actions }
}
