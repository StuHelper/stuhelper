import { HttpError, wechatErrorCode } from '@stuhelper/client-core'
import { upload } from '../../runtime/files'
import { api } from '../../runtime/http'
import type { Binding, View } from '../../runtime/page'
import { shortCode, uuid } from './identifiers'
import { privateApi } from './common'
import { reader } from './reader'

const tools = [
  { key: 'heading', prefix: '## ' },
  { key: 'bold', prefix: '**', suffix: '**' },
  { key: 'italic', prefix: '*', suffix: '*' },
  { key: 'inline', prefix: '`', suffix: '`' },
  { key: 'block', prefix: '\n```\n', suffix: '\n```\n' },
  { key: 'table', prefix: '\n| A | B |\n| --- | --- |\n|   |   |\n' },
  { key: 'link', prefix: '[', suffix: '](https://)' },
]
type Input = WechatMiniprogram.CustomEvent<{ value: string; cursor: number }>
export const markdownEvents = {
  inputMarkdown(this: Binding, event: Input) {
    if (this.busy) return
    this.handlers?.input({ value: event.detail.value, cursor: String(event.detail.cursor) })
  },
  blurMarkdown(this: Binding, event: Input) {
    this.handlers?.cursor({ cursor: String(event.detail.cursor) })
  },
  cancelUpload(this: Binding) {
    this.handlers?.cancelUpload({})
  },
}

export function validMarkdown(text: string) {
  return !text.includes('\0') && text.length <= 262144 && new TextEncoder().encode(text).byteLength <= 262144
}

type Scope = { code: string; draft?: string; revision?: string; editable: boolean }
export function markdown(v: View, scope: () => Scope, changed: () => void, edited: () => void) {
  const body = reader(v)
  const staged = new Map<string, string>()
  const path = { school: v.school }
  let cursor = -1
  let timer: ReturnType<typeof setTimeout> | undefined
  let request: AbortController | undefined
  let sending: AbortController | undefined
  let suggestions: { short_code: string; title: string }[] = []
  let completion: { from: number; to: number; text: string } | undefined

  function abort() {
    clearTimeout(timer)
    request?.abort()
    request = undefined
    suggestions = []
    completion = undefined
  }
  v.signal.addEventListener('abort', () => {
    abort()
    staged.clear()
    sending?.abort()
  })
  v.set({ tools: tools.map((item) => item.key), cursor: -1, editorSize: { minHeight: 200, maxHeight: 380 } })

  function reset() {
    abort()
    body.clear()
    v.set({ suggestions: [], previewError: '', previewing: false })
  }
  async function suggest(text: string, signal: AbortSignal) {
    const match = text.slice(0, cursor).match(/\[\[[^\]\n[]{0,150}$/)
    if (!match) return
    const to = cursor
    const q = match[0].slice(2).trim()
    try {
      const { data } = q
        ? await api().GET('/api/v1/schools/{school}/wiki/search', {
            params: { path, query: { q, limit: 12 } }, signal,
          })
        : await api().GET('/api/v1/schools/{school}/wiki/recent', {
            params: { path, query: { limit: 12 } }, signal,
          })
      if (signal.aborted || v.signal.aborted || v.form.markdown !== text || cursor !== to) return
      completion = { text, to, from: to - match[0].length }
      suggestions = data!.items.filter((item) => shortCode.test(item.short_code))
        .map(({ short_code, title }) => ({ short_code, title }))
      v.set({ suggestions })
    } catch {
      // Completion is optional and must not block ordinary typing or preview.
    }
  }

  async function preview() {
    reset()
    const { code, draft, revision, editable } = scope()
    const text = v.form.markdown
    if (!editable || !text?.trim()) return
    if (!validMarkdown(text)) return v.set({ previewError: 'error.invalid' })
    request = new AbortController()
    const { signal } = request
    v.set({ previewing: true })
    void suggest(text, signal)
    try {
      const { data } = await privateApi().POST('/api/v1/schools/{school}/wiki/preview', {
        params: { path }, body: { markdown: text, short_code: code || undefined }, signal,
      })
      signal.throwIfAborted()
      v.signal.throwIfAborted()
      if (text !== v.form.markdown) return
      await body.render({
        ...data!, ...path, short_code: code, revision: { id: revision || '' }, preview: { draft, staged },
      }, '', signal)
    } catch (error) {
      if (!signal.aborted && !v.signal.aborted)
        v.set({ previewError: 'error.' + wechatErrorCode(error) })
    } finally {
      if (!signal.aborted && !v.signal.aborted) v.set({ previewing: false })
    }
  }

  function schedule() {
    reset()
    if (!scope().editable) return
    timer = setTimeout(() => {
      if (v.signal.aborted) return
      changed()
      void preview()
    }, 450)
  }

  function insert(prefix: string, suffix = '', from = cursor, to = cursor) {
    const text = v.form.markdown || ''
    const at = from >= 0 && from <= text.length ? from : text.length
    const value = text.slice(0, at) + prefix + suffix + text.slice(Math.max(at, to))
    if (!validMarkdown(value)) return v.done('error.invalid')
    cursor = at + prefix.length
    v.fill({ markdown: value })
    edited()
    v.set({ cursor, focus: true })
    schedule()
  }

  async function addImage() {
    if (!scope().editable || sending) return
    sending = new AbortController()
    const { signal } = sending
    try {
      const file = await v.pick(true)
      signal.throwIfAborted()
      if (!file) return
      if (!file.path || !/\.(?:png|jpe?g)$/i.test(file.name) ||
        !Number.isSafeInteger(file.size) || file.size <= 0 || file.size > 20 * 1024 * 1024)
        return v.done('wiki.imageLimit')
      v.set({ uploading: true, progress: 0 })
      const asset = await upload(file, v.school, 'wiki_image', signal, (bytes) => {
        if (!signal.aborted) v.set({ progress: Math.round(100 * bytes / file.size) })
      })
      signal.throwIfAborted()
      if (!uuid.test(asset)) throw new HttpError(400, 'invalid')
      staged.set(asset, file.path)
      const name = file.name.replace(/[\\[\]\r\n]/g, '')
      insert('![' + name + '](wiki-asset://' + asset + ')')
    } catch (error) {
      if (signal.aborted) return
      throw error instanceof HttpError ? error : new HttpError(0, 'internal')
    } finally {
      sending = undefined
      if (!v.signal.aborted) v.set({ uploading: false, progress: 0 })
    }
  }

  return {
    reset,
    schedule,
    saved() {
      staged.clear()
      cursor = -1
      v.set({ cursor, focus: false })
      schedule()
    },
    actions: {
      ...body.actions,
      preview,
      input({ value, cursor: offset }: Record<string, string>) {
        if (!scope().editable) return
        const index = Number(offset)
        cursor = Number.isInteger(index) && index >= 0 && index <= value.length ? index : value.length
        v.form.markdown = value
        edited()
        schedule()
      },
      cursor({ cursor: offset }: Record<string, string>) {
        const index = Number(offset)
        if (Number.isInteger(index) && index >= 0 && index <= v.form.markdown.length) cursor = index
        v.set({ focus: false })
      },
      insert({ key }: Record<string, string>) {
        if (!scope().editable) return
        const tool = tools.find((item) => item.key === key)
        if (tool) insert(tool.prefix, tool.suffix)
      },
      complete({ code }: Record<string, string>) {
        const choice = suggestions.find((s) => s.short_code === code)
        if (!choice || !scope().editable || completion?.text !== v.form.markdown || completion.to !== cursor) return
        const title = choice.title.replace(/[\\[\]]/g, '\\$&')
        insert('[' + title + '](wiki://' + code + ')', '', completion.from, completion.to)
      },
      upload: addImage,
      cancelUpload() { sending?.abort() },
    },
  }
}
