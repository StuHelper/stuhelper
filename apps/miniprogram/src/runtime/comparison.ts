import { compareText, type DiffBlock } from '@stuhelper/client-core/text-diff'
import type { t } from './i18n'
import type { View } from './page'

const budget = 63 * 1024
const encoder = new TextEncoder()
const bytes = (row: unknown) => encoder.encode(JSON.stringify(row)).byteLength + 1
const part = (item: { text: string; changed: boolean }, index: number) => ({ ...item, index })

// Oversized replacements come from compareText's linear, single-part fallback.
// Split by code point, then account for JSON escapes and metadata on each page.
function rows(block: DiffBlock, index: number, expanded: boolean, translate: typeof t) {
  if (block.kind === 'context') {
    const caption = block.hidden ? translate('wiki.unchanged', { count: block.hidden }) : ''
    const row = { ...block, index, caption, text: block.hidden && !expanded ? '' : block.text }
    if (bytes(row) <= budget) return [row]
    return row.text.match(/[\s\S]{1,10000}/gu)!.map((text) => ({ ...row, text }))
  }
  const row = { kind: block.kind, index, left: block.left.map(part), right: block.right.map(part) }
  if (bytes(row) <= budget) return [row]
  const split = (side: typeof row.left) => side.flatMap((item) =>
    (item.text.match(/[\s\S]{1,5000}/gu) ?? []).map((text) => [{ ...item, text }]))
  const left = split(row.left), right = split(row.right)
  return Array.from({ length: Math.max(left.length, right.length) }, (_, i) =>
    ({ ...row, left: left[i] ?? [], right: right[i] ?? [] }))
}

export function comparison(v: View, translate: typeof t) {
  let blocks: DiffBlock[] = []
  const expanded = new Set<number>()
  let pages: ReturnType<typeof rows>[number][][] = []
  let page = 0
  function show(index: number) {
    page = Math.max(0, Math.min(index, pages.length - 1))
    v.set({ diff: pages[page] ?? [], diffPage: page, diffCount: pages.length })
  }
  function project() {
    pages = []
    let size = 0
    blocks.forEach((block, index) => {
      for (const row of rows(block, index, expanded.has(index), translate)) {
        const length = bytes(row)
        const last = pages[pages.length - 1]
        if (!size || size + length > budget || last[last.length - 1].index === index) {
          pages.push([])
          size = 0
        }
        pages[pages.length - 1].push(row)
        size += length
      }
    })
    show(page)
  }
  function reset() {
    blocks = []
    pages = []
    expanded.clear()
    page = 0
  }
  v.signal.addEventListener('abort', reset)
  return {
    render(before: string, after: string) {
      reset()
      blocks = compareText({ before, after })
      project()
    },
    clear() { reset(); show(0) },
    project,
    actions: {
      expand({ index }: Record<string, string>) {
        const i = Number(index)
        if (blocks[i]?.kind !== 'context') return
        if (expanded.has(i)) expanded.delete(i)
        else expanded.add(i)
        project()
      },
      diffPage({ index }: Record<string, string>, scroll = true) {
        const i = Number(index)
        if (!Number.isInteger(i) || i < 0 || i >= pages.length) return
        show(i)
        if (scroll) v.scroll.revealAnchor('wiki-diff', -96)
      },
    },
  }
}
