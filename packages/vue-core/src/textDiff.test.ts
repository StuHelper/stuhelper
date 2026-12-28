// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { createShell } from './index'
import TextDiffView from './TextDiffView.vue'
import { compareText, type DiffBlock } from '@stuhelper/client-core/text-diff'

function side(blocks: DiffBlock[], name: 'left' | 'right') {
  return blocks
    .map((block) => (block.kind === 'context' ? block.text : block[name].map((part) => part.text).join('')))
    .join('')
}
it.each([
  ['', ''],
  ['', 'insert'],
  ['remove', ''],
  ['one\ntwo\n', 'one\nthree\n'],
  ['red and blue', 'green and white'],
  ['😀条目\n', '😀词条'],
  ['a\n'.repeat(5000), 'b\n'.repeat(5000)],
  ['x'.repeat(250000), 'x'.repeat(240000)],
])('preserves both documents exactly, including blank and large changes %#', (before, after) => {
  const blocks = compareText({ before, after })
  expect(side(blocks, 'left')).toBe(before)
  expect(side(blocks, 'right')).toBe(after)
})
it('uses short inline highlights inside line replacements', () => {
  const [shared, change] = compareText({ before: 'same\nABC', after: 'same\nADC' })
  expect(shared).toEqual({ kind: 'context', text: 'same\n' })
  expect(change).toMatchObject({
    kind: 'change',
    left: [
      { text: 'A', changed: false },
      { text: 'B', changed: true },
      { text: 'C', changed: false },
    ],
  })
})
let cleanup: (() => void) | undefined
afterEach(() => {
  cleanup?.()
  cleanup = undefined
  vi.useRealTimers()
  vi.unstubAllGlobals()
})
function mount(before: string, after: string, editing = false) {
  const value = ref(after)
  const root = defineComponent(() => () => h(TextDiffView, { before, after: value.value, editing }))
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'diff' } }],
    { 'zh-CN': { 'wiki.unchanged': '{count} lines', 'wiki.comparing': 'Comparing' } },
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  cleanup = () => app.unmount()
  return { host, value }
}
it('folds and expands context and treats all input as text', () => {
  const lines = 'shared\n'.repeat(15)
  const { host } = mount(lines + 'original', lines + '<script>alert(1)</script>')
  const details = host.querySelector('details')!
  expect(details.open).toBe(false)
  details.querySelector('summary')!.click()
  expect(details.open).toBe(true)
  expect(details.querySelector('pre')?.textContent).toBe('shared\n'.repeat(9))
  expect(host.querySelector('script')).toBeNull()
  expect(host.querySelector('ins')?.textContent).toBe('<script>alert(1)</script>')
})
it('debounces edits and retains the previous result until the next worker reply', async () => {
  vi.useFakeTimers()
  const postMessage = vi.fn()
  let reply!: (id: number, text: string) => void
  vi.stubGlobal('Worker', class {
    onmessage!: (event: { data: unknown }) => void
    postMessage = postMessage
    constructor() {
      reply = (id, text) => this.onmessage({ data: { id, blocks: [{ kind: 'context', text }] } })
    }
    terminate() {}
  })
  const { host, value } = mount('base', 'first', true)
  reply(1, 'first')
  value.value = 'draft'
  await nextTick()
  vi.advanceTimersByTime(200)
  value.value = 'final'
  await nextTick()
  vi.advanceTimersByTime(249)
  expect(postMessage).toHaveBeenCalledOnce()
  vi.advanceTimersByTime(1)
  expect(postMessage).toHaveBeenLastCalledWith({ id: 2, before: 'base', after: 'final' })
  expect(host.textContent).toBe('first')
  reply(2, 'final')
  await nextTick()
  expect(host.textContent).toBe('final')
})
it('ignores late worker replies and terminates on disposal', async () => {
  const terminate = vi.fn()
  let receive!: (data: unknown) => void
  vi.stubGlobal(
    'Worker',
    class {
      onmessage!: (event: { data: unknown }) => void
      postMessage() {
        receive = (data) => this.onmessage({ data })
      }
      terminate = terminate
    },
  )
  const { host, value } = mount('a', 'old')
  value.value = 'new'
  await nextTick()
  receive({ id: 2, blocks: [{ kind: 'context', text: 'new' }] })
  receive({ id: 1, blocks: [{ kind: 'context', text: 'old' }] })
  await nextTick()
  expect(host.textContent).toBe('new')
  cleanup!()
  cleanup = undefined
  expect(terminate).toHaveBeenCalledOnce()
})
it('collapses unchanged context again when switching comparisons in place', async () => {
  const lines = 'same\n'.repeat(12)
  const { host, value } = mount(lines + 'before', lines + 'first')
  host.querySelector('details')!.open = true
  value.value = lines + 'second'
  await nextTick()
  expect(host.querySelector('ins')?.textContent).toBe('second')
  expect(host.querySelector('details')?.open).toBe(false)
})
it('falls back to a local comparison if the worker reply cannot be decoded', async () => {
  const terminate = vi.fn()
  vi.stubGlobal(
    'Worker',
    class {
      onmessageerror?: () => void
      postMessage() {
        this.onmessageerror?.()
      }
      terminate = terminate
    },
  )
  const { host } = mount('before', 'after')
  await nextTick()
  expect(host.querySelector('del')?.textContent).toBe('before')
  expect(host.querySelector('ins')?.textContent).toBe('after')
  expect(terminate).toHaveBeenCalledOnce()
})
