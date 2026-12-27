import { compareText, type DiffBlock } from '@stuhelper/client-core/text-diff'
import { t } from '../../runtime/i18n'
import type { View } from '../../runtime/page'

export function comparison(v: View) {
  let blocks: DiffBlock[] = []
  const expanded = new Set<number>()
  const pageSize = 48
  let page = 0

  function show(index: number) {
    page = index
    const offset = page * pageSize
    v.set({
      diff: blocks.slice(offset, offset + pageSize).map((block, i) => {
        const index = offset + i
        if (block.kind === 'context') return {
          kind: block.kind, hidden: block.hidden, index,
          text: block.hidden && !expanded.has(index) ? '' : block.text,
          caption: block.hidden ? t('wiki.unchanged', { count: block.hidden }) : '',
        }
        const part = (p: { text: string; changed: boolean }, index: number) => ({ ...p, index })
        return { kind: block.kind, left: block.left.map(part), right: block.right.map(part), index }
      }),
      diffPage: page,
      diffCount: Math.ceil(blocks.length / pageSize),
    })
  }
  v.signal.addEventListener('abort', () => { blocks = [] })
  return {
    render(before: string, after: string) {
      expanded.clear()
      blocks = compareText({ before, after })
      show(0)
    },
    clear() {
      blocks = []
      expanded.clear()
      show(0)
    },
    project: () => show(page),
    actions: {
      expand({ index }: Record<string, string>) {
        const i = Number(index)
        if (blocks[i]?.kind !== 'context') return
        if (expanded.has(i)) expanded.delete(i)
        else expanded.add(i)
        show(page)
      },
      diffPage({ index }: Record<string, string>) {
        const i = Number(index)
        if (!Number.isInteger(i) || i < 0 || i * pageSize >= blocks.length) return
        show(i)
        v.scroll.revealAnchor('wiki-diff', -96)
      },
    },
  }
}
