import { HttpError } from '@stuhelper/client-core'
import { api, mutation } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { screen, pagination, violations, type Binding } from '../../runtime/page'
import { go } from '../../runtime/routes'
import { article } from './ast'

Page({
  ...screen(
    'wikiPage',
    (v) => {
      const path = { school: v.school, short_code: v.query.code }
      const signal = v.signal
      let body: Awaited<ReturnType<typeof article>> | undefined
      let images: Record<string, { path?: string; failed?: boolean }> = {}
      let queue: string[] = []
      let running = 0
      let windowIndex = -1
      let target = ''
      let revision = ''
      let favorite = false
      let history: { label: string; summary: string; detail: string }[] = []
      let cursor: string | undefined
      let reportKey: { input: string; params: ReturnType<typeof mutation> } | undefined
      let externalLink = ''
      signal.addEventListener('abort', () => {
        body = undefined
        images = {}
        history = []
        externalLink = ''
        reportKey = undefined
      })
      const backlinks = pagination(v, async cursor => {
        const current = body
        const { data } = await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}/backlinks', {
          params: { path, query: { cursor } },
          signal,
        })
        if (body !== current) throw new DOMException('Expired', 'AbortError')
        return data!
      })

      function scroll(anchor: string) {
        const id = body?.headings.get(anchor)?.id
        if (!id || signal.aborted) return
        const index = body?.windowByHeading.get(id)
        if (index !== undefined && index !== windowIndex) showWindow(index, id)
        else v.scroll.revealAnchor(id, -96)
      }
      function showWindow(index: number, anchor?: string) {
        const current = body
        const part = current?.windows[index]
        if (!current || !part || signal.aborted) return
        windowIndex = index
        v.files.clear()
        const visible = (images = {})
        queue = []
        running = 0
        v.set({
          blocks: current.blocks.slice(part.start, part.end),
          images,
          windowIndex,
          windowCount: current.windows.length,
        }, () => {
          if (signal.aborted || visible !== images) return
          if (anchor) v.scroll.revealAnchor(anchor, -96)
          queue = [...part.assets]
          drain()
        })
      }
      function updateImage(id: string, state: typeof images[string]) {
        images[id] = state
        v.set({ ['images.' + id]: state })
      }
      function drain() {
        const visible = images
        while (running < 3 && queue.length && !signal.aborted) {
          const id = queue.shift()!
          const asset = body?.images.get(id)
          if (!asset) continue
          running++
          void v.files.open(asset.url, asset.mime_type, asset.size_bytes, {
            inline: true,
            noStore: true,
          }).then(file => file.image, () => undefined).then(path => {
            if (signal.aborted || visible !== images) return
            running--
            updateImage(id, path ? { path } : { failed: true })
            drain()
          })
        }
      }
      async function versions(more: boolean) {
        const { data } = await api().GET(
          '/api/v1/schools/{school}/wiki/pages/{short_code}/history',
          {
            params: { path, query: { cursor: more ? cursor : undefined } },
            signal,
          },
        )
        history = [
          ...(more ? history : []),
          ...data!.items.map((r) => ({
            label: t('wiki.version', { version: r.version_no }),
            summary: r.summary,
            detail: [
              r.author?.display_name || t('academic.author.anonymous'),
              r.published_at,
              ...(r.added_lines != null && r.removed_lines != null
                ? ['\u2066+' + r.added_lines + ' −' + r.removed_lines + '\u2069']
                : []),
            ].join(' · '),
          })),
        ]
        cursor = data!.next_cursor
        v.set({ history, historyMore: !!cursor })
      }
      return {
        async load() {
          body = undefined
          v.files.clear()
          images = {}
          history = []
          externalLink = ''
          v.set({
            title: '',
            externalLink,
            images,
            blocks: [],
            windowCount: 0,
            items: [],
            more: false,
            history: null,
            showToc: false,
            flag: false,
            favoriteReady: false,
            backlinksReady: false,
          })
          if (!/^[a-z0-9-]+$/.test(path.school) || !/^[1-9]\d{9}$/.test(path.short_code))
            throw new HttpError(400, 'invalid')
          const page = (
            await api().GET('/api/v1/schools/{school}/wiki/pages/{short_code}', {
              params: { path },
              signal,
            })
          ).data!
          signal.throwIfAborted()
          if (page.school !== path.school || page.short_code !== path.short_code)
            throw new HttpError(400, 'invalid')
          const current = await article(page, t('wiki.unavailable'), signal).catch((error) => {
            signal.throwIfAborted()
            if (error instanceof HttpError) throw error
            // Never pass bridge error details or article contents to the shared page logger.
            throw new HttpError(0, 'internal')
          })
          signal.throwIfAborted()
          target = page.id
          revision = page.revision.id
          body = current
          const names = page.section.names
          const toc = page.toc.flatMap(({ anchor }) => {
            const heading = current.headings.get(anchor)
            return heading ? [{ ...heading, anchor }] : []
          })
          v.set(
            {
              title: page.revision.title,
              version: t('wiki.version', { version: page.revision.version_no }),
              section: names[ui.loadedLocale] || names['zh-CN'] || page.section.slug,
              date: page.revision.published_at,
              breadcrumbs: page.breadcrumbs,
              toc,
              categories: violations(),
            },
          )
          const id = current.headings.get(v.query.anchor)?.id
          showWindow(id ? current.windowByHeading.get(id) ?? 0 : 0, id)
          // The shared client already handles terminal 401/403 responses.
          void Promise.allSettled([
            backlinks().then(() => {
              if (current === body) v.set({ backlinksReady: true })
            }),
            api()
              .GET('/api/v1/favorites/items', {
                params: { query: { kind: 'wiki', target_ids: target } },
                signal,
              })
              .then(({ data }) => {
                if (current !== body) return
                favorite = data!.items.some(
                  (i) => i.target_id === target && i.target_kind === 'wiki',
                )
                v.set({ favorite, favoriteReady: true })
              }),
          ])
        },
        more: () => backlinks(true),
        readWindow({ index }) {
          showWindow(Number(index), 'wiki-body')
        },
        toggleToc({ open }) {
          v.set({ showToc: !!open })
        },
        jump({ anchor }) {
          v.set({ showToc: false }, () => scroll(anchor))
        },
        follow({ index }) {
          const action = body?.actions.get(Number(index))
          if (!action) return
          if ('href' in action) {
            externalLink = action.href
            v.set({ externalLink })
          } else if (action.code === path.short_code && action.anchor) scroll(action.anchor)
          else go('wikiPage', { ...action, school: path.school })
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
        failed({ id, src }) {
          if (!src || images[id]?.path !== src) return
          v.files.release(src)
          updateImage(id, { failed: true })
        },
        retryImage({ id }) {
          if (!images[id]?.failed) return
          updateImage(id, {})
          queue.push(id)
          drain()
        },
        async favorite() {
          const body = { target_kind: 'wiki' as const, target_id: target }
          const options = { params: mutation(), body, signal }
          if (favorite) await api().POST('/api/v1/favorites/targets/remove', options)
          else await api().POST('/api/v1/favorites/targets/set', options)
          favorite = !favorite
          v.set({ favorite })
        },
        history: () => versions(false),
        older: () => versions(true),
        hideHistory() {
          v.set({ history: null })
        },
        flag() {
          v.set({ flag: true })
        },
        cancelFlag() {
          v.set({ flag: false })
        },
        async report() {
          const reason = v.form.reason?.trim()
          const category = v.form.category
          if (!reason || !violations().some((c) => c.value === category))
            return v.done('error.invalid')
          const body = { category, reason, revision_id: revision }
          const input = JSON.stringify(body)
          if (reportKey?.input !== input) reportKey = { input, params: mutation() }
          try {
            await api().POST('/api/v1/schools/{school}/wiki/pages/{short_code}/reports', {
              params: { path, ...reportKey.params },
              body,
              signal,
            })
          } catch (error) {
            if (error instanceof HttpError && error.status >= 400 && error.status < 500)
              reportKey = undefined
            throw error
          }
          reportKey = undefined
          v.fill({ category: '', reason: '' })
          v.set({ flag: false })
          v.done('academic.review.reportSent')
        },
      }
    },
    { incremental: true },
  ),
  cancelLink(this: Binding) {
    void this.perform('closeLink')
  },
  cancelReport(this: Binding) {
    void this.perform('cancelFlag')
  },
  imageError(this: Binding, event: WechatMiniprogram.CustomEvent) {
    this.handlers?.failed(event.currentTarget.dataset)
  },
})
