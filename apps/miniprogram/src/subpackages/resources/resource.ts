import { fileBadge, formatBytes } from '../../runtime/shared-display'
import { HttpError, isPreviewableMime } from '@stuhelper/client-core'
import { memoryPreview, previewSizeLimit } from '../../runtime/image-canvas'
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
      const { close, prev, next, jump, open } = memoryPreview(v, 'resource-preview')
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
          files: resource.version.files.map((file) => ({ ...file, ...fileBadge(file.display_name), size: formatBytes(file.size_bytes), previewable: canPreview(file) })),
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
      function preview(id: string) {
        const file = target(id)
        if (!canPreview(file)) return v.done('resources.downloadOnly')
        return open({
          id, path: '/api/v1/resources/' + short_code + '/files/' + id + '/preview',
          school: resource.school, mime: file.mime_type, size: file.size_bytes, maxBytes: previewSizeLimit,
        })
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
        prev, next, jump,
        preview: ({ id }) => preview(id),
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
          await v.files.open(data.download_path, file.mime_type, file.display_name)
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
