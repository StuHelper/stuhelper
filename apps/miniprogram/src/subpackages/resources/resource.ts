import { HttpError, isPreviewableMime } from '@stuhelper/client-core'
import { previewSizeLimit, renderImage } from './image'
import { screen, favorite, violations } from '../../runtime/page'
import { api, http } from '../../runtime/http'
import { allowed } from '../../runtime/routes'
import { resolveExtensionHttpError } from '../../runtime/extensions'
import { t } from '../../runtime/i18n'
import type { Schema } from '../../runtime/session'
import {
  changeResource,
  myResource,
  overBatch,
  packageFiles,
  request,
  resourceState,
} from './owner'

const pageSize = 32 * 1024
const canPreview = (file: Schema['ResourceFile']) =>
  file.size_bytes > 0 &&
  isPreviewableMime(file.mime_type) &&
  file.size_bytes <= (file.mime_type === 'application/pdf' ? 50 * 1024 ** 2 : previewSizeLimit)

Page(
  screen(
    'resource',
    (v) => {
      const short_code = v.query.code
      let resource: Schema['Resource']
      let text = ''
      let currentFile = ''
      let index = 0
      let pages = 0
      let release: (() => void) | undefined
      function close() {
        release?.()
        release = undefined
        text = ''
        currentFile = ''
        index = pages = 0
        if (!v.signal.aborted) v.set({ preview: null })
      }
      v.signal.addEventListener('abort', close, { once: true })
      function turn(at: number) {
        if (!currentFile || !Number.isInteger(at) || at < 0 || at >= pages)
          return v.done('error.invalid')
        if (at === index) return
        if (target(currentFile).mime_type === 'application/pdf') return preview(currentFile, at)
        showText(at)
      }
      function showText(at: number) {
        pages = Math.max(1, Math.ceil(text.length / pageSize))
        index = at
        v.fill({ pageNumber: String(at + 1) })
        function boundary(pos: number) {
          const char = text.charCodeAt(pos)
          return char >= 0xdc00 && char <= 0xdfff ? pos - 1 : pos
        }
        v.set({
          preview: {
            id: currentFile,
            text: text.slice(boundary(at * pageSize), boundary((at + 1) * pageSize)),
            page: at + 1,
            pages,
          },
        })
      }
      const selected = () => resource.version.files.filter((file) => v.flags[file.id])
      function selection() {
        const files = selected()
        v.set({ count: files.length, over: overBatch(files) })
      }
      function project() {
        if (!resource) return
        const info = resourceState(resource)
        const unlock = info.locked
          ? resolveExtensionHttpError(new HttpError(403, 'entitlement_required'), {
              route: 'resource',
              school: resource.school,
              query: { code: short_code, id: resource.id },
            })
          : undefined
        v.set({
          resource: { ...resource, history: undefined },
          ...info,
          ownerView: v.query.mine === '1',
          canWithdraw: v.query.mine === '1' && info.canWithdraw,
          unlock: unlock && allowed(unlock.route, resource.school) ? unlock : null,
          batch: overBatch(resource.version.files),
          categories: violations(),
          files: resource.version.files.map((file) => ({ ...file, previewable: canPreview(file) })),
          origin: [
            t('resources.' + resource.version.origin_kind),
            resource.version.origin_source,
            resource.version.origin_author,
            resource.version.origin_license,
          ]
            .filter(Boolean)
            .join(' · '),
        })
      }
      async function load() {
        close()
        v.set({
          resource: null,
          files: [],
          locked: false,
          request: '',
          canDownload: false,
          unlock: null,
        })
        const row =
          v.query.mine === '1'
            ? await myResource(short_code, v.signal)
            : (
                await api().GET('/api/v1/resources/{short_code}', {
                  params: { path: { short_code }, query: { school: v.query.school || undefined } },
                  signal: v.signal,
                })
              ).data
        v.signal.throwIfAborted()
        if (
          !row ||
          (row.short_code && row.short_code !== short_code) ||
          (v.query.school && row.school !== v.query.school)
        )
          throw new HttpError(404, 'not_found')
        resource = row
        const batch = overBatch(row.version.files)
        v.fill(
          { category: 'wrong_info', reason: '' },
          Object.fromEntries(row.version.files.map((file) => [file.id, !batch])),
        )
        project()
        selection()
      }
      function target(id: string) {
        const file = resource.version.files.find((file) => file.id === id)
        const info = resourceState(resource)
        if (!info.canDownload || !file) throw new HttpError(400, 'invalid')
        if (info.locked) throw new HttpError(403, 'entitlement_required')
        return file
      }
      async function preview(id: string, at = 0) {
        close()
        const file = target(id)
        if (!canPreview(file)) return v.done('resources.downloadOnly')
        const pdf = file.mime_type === 'application/pdf'
        const signal = AbortSignal.any([v.signal, http.binarySignal])
        const { data, response } = await http
          .api(undefined, { requireNoStore: true })
          .GET('/api/v1/resources/{short_code}/files/{file_id}/preview', {
            params: { path: { short_code, file_id: id }, query: {
              school: resource.school,
              pdf_page: pdf ? at + 1 : undefined,
            } },
            headers: { 'Cache-Control': 'no-store' },
            signal,
            parseAs: 'arrayBuffer',
          })
        signal.throwIfAborted()
        const mime = response.headers.get('Content-Type')?.split(';')[0].trim()
        if (
          response.status !== 200 ||
          mime !== (pdf ? 'image/png' : file.mime_type) ||
          response.headers.get('X-StuHelper-Delivery-Purpose') !== 'memory_only'
        )
          throw new HttpError(403, 'forbidden')
        if (!data || data.byteLength > previewSizeLimit)
          throw new HttpError(413, 'payload_too_large')
        if (mime.startsWith('image/')) {
          try {
            if (pdf) {
              const count = response.headers.get('X-StuHelper-PDF-Pages') ?? ''
              if (!/^[1-9]\d{0,4}$/.test(count) || Number(count) > 10000 || Number(count) <= at)
                throw new HttpError(415, 'unsupported_media_type')
              pages = Number(count)
              currentFile = id
              index = at
              v.fill({ pageNumber: String(at + 1) })
            }
            const clear = await renderImage(v, id, mime, data, signal,
              pdf ? { page: at + 1, pages } : undefined,
            )
            if (signal.aborted) clear()
            else release = clear
          } catch (error) {
            close()
            throw error
          }
          return
        }
        text = new TextDecoder().decode(data)
        currentFile = id
        showText(0)
      }
      return {
        load,
        project,
        selection,
        conflict: load,
        async save() {
          if (!allowed('favorites', resource.school) || resource.state !== 'published') return
          await favorite(v, 'resource', resource.id)
        },
        async withdraw() {
          if (v.query.mine === '1' && (await changeResource(v, resource, false))) v.back()
        },
        async remove() {
          if (v.query.mine === '1' && (await changeResource(v, resource, true))) v.back()
        },
        request: ({ kind }) => request(v, resource, kind, v.form.reason?.trim(), v.form.category),
        close,
        prev: () => turn(index - 1),
        next: () => turn(index + 1),
        preview: ({ id }) => preview(id),
        jump: () => turn(Number(v.form.pageNumber) - 1),
        async download({ id }) {
          const file = target(id)
          close()
          const signal = AbortSignal.any([v.signal, http.binarySignal])
          const { data } = await api().POST(
            '/api/v1/resources/{short_code}/files/{file_id}/download-ticket',
            {
              params: { path: { short_code, file_id: id }, query: { school: resource.school } },
              signal,
            },
          )
          signal.throwIfAborted()
          if (
            !data?.download_path.startsWith(
              '/api/v1/resources/' +
                encodeURIComponent(short_code) +
                '/files/' +
                encodeURIComponent(id) +
                '/download?',
            )
          )
            throw new HttpError(400, 'invalid')
          await v.files.open(data.download_path, file.mime_type, file.size_bytes, {
            resourceName: file.display_name,
            noStore: true,
          })
        },
        async zip() {
          const info = resourceState(resource)
          if (!info.canDownload || info.locked) return
          close()
          await packageFiles(v, resource.school, selected())
        },
      }
    },
    { incremental: true },
  ),
)
