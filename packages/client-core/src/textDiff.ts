import { diffChars, diffLines } from 'diff'

export type Comparison = { before: string; after: string }
type Part = { text: string; changed: boolean }
export type DiffBlock =
  | { kind: 'context'; text: string; hidden?: number }
  | { kind: 'change'; left: Part[]; right: Part[] }

function change(before: string, after: string): DiffBlock {
  // Keep very large replacements linear, including a single long Markdown line.
  const parts =
    before && after && before.length + after.length <= 1500
      ? diffChars(before, after, { maxEditLength: 200 })
      : undefined
  return {
    kind: 'change',
    left: parts?.filter((p) => !p.added).map((p) => ({ text: p.value, changed: p.removed })) ?? [
      { text: before, changed: true },
    ],
    right: parts?.filter((p) => !p.removed).map((p) => ({ text: p.value, changed: p.added })) ?? [
      { text: after, changed: true },
    ],
  }
}

export function compareText({ before, after }: Comparison): DiffBlock[] {
  const runs = diffLines(before, after, { maxEditLength: 1600, timeout: 500 })
  if (!runs) return [change(before, after)]
  const blocks: DiffBlock[] = []
  for (let i = 0; i < runs.length; i++) {
    const run = runs[i]
    if (run.removed || run.added) {
      const next = runs[i + 1]
      const pair = run.removed && next?.added
      blocks.push(change(run.removed ? run.value : '', pair ? next.value : run.added ? run.value : ''))
      if (pair) i++
      continue
    }
    const lines = run.value.match(/[^\n]*\n|[^\n]+$/g) ?? []
    if (lines.length <= 8) blocks.push({ kind: 'context', text: run.value })
    else {
      blocks.push(
        { kind: 'context', text: lines.slice(0, 3).join('') },
        { kind: 'context', text: lines.slice(3, -3).join(''), hidden: lines.length - 6 },
        { kind: 'context', text: lines.slice(-3).join('') },
      )
    }
  }
  return blocks
}
