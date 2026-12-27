import { HttpError } from '@stuhelper/client-core'
import { t } from '../../runtime/i18n'
import type { Binding, View } from '../../runtime/page'
import { go } from '../../runtime/routes'
import { article, type Article } from './ast'
import { media } from './media'

export function cancelLink(this: Binding) {
  void this.perform('closeLink')
}

export function reader(v: View, reveal = (id: string) => v.scroll.revealAnchor(id, -96), published = false) {
  const { signal, school } = v
  let body: Awaited<ReturnType<typeof article>> | undefined
  const images = media(v, 'images')
  let code = ''
  let windowIndex = -1
  let externalLink = ''
  function reset() {
    images.clear()
    body = undefined
    windowIndex = -1
    externalLink = ''
  }
  signal.addEventListener('abort', reset)

  function showWindow(index: number, anchor?: string) {
    const current = body
    const part = current?.windows[index]
    if (!current || !part || signal.aborted) return
    windowIndex = index
    images.clear()
    v.set({
      blocks: current.blocks.slice(part.start, part.end), images: {},
      windowIndex, windowCount: current.windows.length,
    }, () => {
      if (signal.aborted || current !== body || windowIndex !== index) return
      if (anchor) reveal(anchor)
      images.mount(part.assets, current.images)
    })
  }
  function scroll(anchor: string) {
    const id = body?.headings.get(anchor)?.id
    if (!id || signal.aborted) return
    const index = body?.windowByHeading.get(id)
    if (index !== undefined && index !== windowIndex) showWindow(index, id)
    else reveal(id)
  }

  return {
    clear() {
      reset()
      v.set({ blocks: [], toc: [], externalLink, images: {}, windowCount: 0, showToc: false })
    },
    async render(
      input: Article & { toc: { anchor: string }[] },
      anchor = '',
      current = signal,
      ready?: () => void,
    ) {
      const result = await article(input, t('wiki.unavailable'), current).catch((error) => {
        current.throwIfAborted()
        if (error instanceof HttpError) throw error
        // Keep WASM internals and protected article text out of the page logger.
        throw new HttpError(0, 'internal')
      })
      signal.throwIfAborted()
      current.throwIfAborted()
      code = input.short_code
      body = result
      const toc = input.toc.flatMap(({ anchor }) => {
        const heading = result.headings.get(anchor)
        return heading ? [{ ...heading, anchor }] : []
      })
      ready?.()
      v.set({ toc })
      const id = result.headings.get(anchor)?.id
      showWindow(id ? result.windowByHeading.get(id) ?? 0 : 0, id)
    },
    actions: {
      readWindow({ index }: Record<string, string>) {
        showWindow(Number(index), 'wiki-body')
      },
      toggleToc({ open }: Record<string, string>) {
        v.set({ showToc: !!open && open !== 'false' })
      },
      jump({ anchor }: Record<string, string>) {
        const current = body
        v.set({ showToc: false }, () => {
          if (body === current) scroll(anchor)
        })
      },
      sectionLink({ anchor }: Record<string, string>) {
        if (!published || !body?.headings.has(anchor) || !/^[^\s#<>]{1,240}$/u.test(anchor)) return
        externalLink = 'wiki://' + code + '#' + anchor
        v.set({ externalLink, linkTitle: 'wiki.anchor' })
      },
      follow({ index }: Record<string, string>) {
        const action = body?.actions.get(Number(index))
        if (!action) return
        if ('href' in action) {
          externalLink = action.href
          v.set({ externalLink, linkTitle: 'wiki.link' })
        } else if (action.code === code && action.anchor) scroll(action.anchor)
        else go('wikiPage', { ...action, school })
      },
      closeLink() {
        externalLink = ''
        v.set({ externalLink })
      },
      async copy() {
        if (!externalLink) return
        await wx.setClipboardData({ data: externalLink })
        externalLink = ''
        v.set({ externalLink })
      },
      retryImage: images.retry,
    },
  }
}
