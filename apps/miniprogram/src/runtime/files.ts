import { HttpError, isPreviewableMime, PREVIEW_MAX_BYTES } from '@stuhelper/client-core'
import { downloadWechatFile } from '@stuhelper/client-core/miniprogram'
import { extensionRequestHeaders } from './extensions'
import { ui } from './i18n'
import { api, http, mutation, onAuthError, origin, resolveDownloadChallenge } from './http'
import { onClear, session, type Schema } from './session'

export type LocalFile = { path: string; name: string; size: number }
export function readLocalFileBytes(filePath: string, maxBytes: number): ArrayBuffer {
  if (!filePath || !Number.isFinite(maxBytes) || maxBytes <= 0) {
    throw new HttpError(400, 'invalid')
  }
  const fs = wx.getFileSystemManager()
  if (typeof fs.statSync === 'function') {
    const stat = fs.statSync(filePath, false)
    const size = stat && typeof stat === 'object' && 'size' in stat ? stat.size : undefined
    if (typeof size === 'number' && size > maxBytes) {
      throw new HttpError(413, 'payload_too_large')
    }
  }
  const raw = fs.readFileSync(filePath)
  const bytes =
    raw instanceof ArrayBuffer
      ? raw
      : typeof raw === 'string'
        ? new TextEncoder().encode(raw).buffer
        : null
  if (!bytes) throw new HttpError(400, 'invalid')
  if (bytes.byteLength > maxBytes) throw new HttpError(413, 'payload_too_large')
  return bytes
}
export async function choose(image = false): Promise<LocalFile> {
  if (!image) return (await wx.chooseMessageFile({ count: 1, type: 'file' })).tempFiles[0]
  const f = (await wx.chooseMedia({ count: 1, mediaType: ['image'] })).tempFiles[0]
  return { path: f.tempFilePath, name: f.tempFilePath.split('/').pop()!, size: f.size }
}
export async function upload(
  file: LocalFile,
  school: string,
  purpose: Schema['CreateUploadBody']['purpose'],
  signal: AbortSignal,
  progress: (bytes: number) => void,
) {
  return (await uploadAsset(file, school, purpose, signal, progress)).asset_id!
}

export async function uploadAsset(
  file: LocalFile,
  school: string,
  purpose: Schema['CreateUploadBody']['purpose'],
  signal: AbortSignal,
  progress: (bytes: number) => void,
  digest?: string,
) {
  signal = AbortSignal.any([signal, http.binarySignal])
  signal.throwIfAborted()
  const { sessionEpoch, schoolEpoch, school: activeSchool, denialEpoch } = session
  const principal = session.principal?.id
  const current = () =>
    session.sessionEpoch === sessionEpoch &&
    session.schoolEpoch === schoolEpoch &&
    session.denialEpoch === denialEpoch &&
    session.school === activeSchool &&
    principal === session.principal?.id
  const { data } = await api().POST('/api/v1/media/uploads', {
    params: { query: school ? { school } : {}, ...mutation() },
    signal,
    body: {
      declared_size: file.size,
      filename: file.name,
      purpose,
      ...(digest ? { expected_sha256: digest, reuse_existing: true } : {}),
    },
  })
  if (!data || !current()) throw new DOMException('Expired', 'AbortError')
  let complete = !!data.asset_id
  try {
    signal.throwIfAborted()
    if (data.asset_id) return data
    const result = await http.upload({
      id: data.id,
      file,
      offset: data.uploaded_bytes,
      signal,
      progress,
      chunkReader: (offset, length) =>
        wx.getFileSystemManager().readFileSync(file.path, undefined, offset, length) as ArrayBuffer,
    })
    complete = !!result.asset_id
    signal.throwIfAborted()
    if (!current()) throw new DOMException('Expired', 'AbortError')
    if (!complete) throw new HttpError(409, 'conflict')
    return result
  } finally {
    // An abort only releases an unfinished upload owned by this exact session.
    // Do not use the already aborted request signal for its cleanup.
    if (!complete && signal.aborted && principal && current() && data.id) {
      const cleanup = new AbortController()
      const off = onClear(() => cleanup.abort())
      void api()
        .DELETE('/api/v1/media/uploads/{id}', {
          params: { path: { id: data.id } },
          signal: cleanup.signal,
        })
        .catch(() => {})
        .finally(off)
    }
  }
}

function unlink(filePath: string) {
  if (filePath) wx.getFileSystemManager().unlink({ filePath })
}
const active = new Set<PreviewFiles>()
onClear(() => active.forEach((files) => files.clear()))

const documents = new Map<string, NonNullable<WechatMiniprogram.OpenDocumentOption['fileType']>>([
  ['application/pdf', 'pdf'],
  ['application/msword', 'doc'],
  ['application/vnd.ms-excel', 'xls'],
  ['application/vnd.ms-powerpoint', 'ppt'],
  ['application/vnd.openxmlformats-officedocument.wordprocessingml.document', 'docx'],
  ['application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', 'xlsx'],
  ['application/vnd.openxmlformats-officedocument.presentationml.presentation', 'pptx'],
])

// Never accept absolute/redirect URLs from a ticket or the moderation API.
export class PreviewFiles {
  viewing = false
  private paths = new Set<string>()
  private downloads = new Set<{ abort(): void }>()
  private generation = 0
  private transfer?: AbortController
  clear() {
    this.viewing = false
    this.generation++
    this.transfer?.abort()
    this.transfer = undefined
    active.delete(this)
    this.downloads.forEach((task) => task.abort())
    this.downloads.clear()
    this.paths.forEach(unlink)
    this.paths.clear()
  }
  release(path: string) {
    if (this.paths.delete(path)) unlink(path)
  }
  private async download(url: string, generation: number, noStore: boolean) {
    let challenged = false
    let refreshed = false
    for (;;) {
      if (generation !== this.generation) throw new DOMException('Expired', 'AbortError')
      const token = session.access
      const extra = extensionRequestHeaders()
      const header: Record<string, string> = {}
      for (const [name, value] of Object.entries(extra)) {
        if (value && !/^(?:authorization|accept-language|x-csrf-token|cookie)$/i.test(name)) {
          header[name] = value
        }
      }
      if (noStore) header['Cache-Control'] = 'no-store'
      header.Authorization = 'Bearer ' + token
      header['Accept-Language'] = ui.loadedLocale
      const { tempFilePath, statusCode, header: headers } = await downloadWechatFile(wx, url, header, this.downloads)
      if (generation === this.generation && statusCode === 200) {
        this.paths.add(tempFilePath)
        return tempFilePath
      }
      unlink(tempFilePath)
      if (generation !== this.generation) throw new DOMException('Expired', 'AbortError')
      if (statusCode === 401 && !refreshed && session.refresh) {
        refreshed = true
        await http.refreshBearer(token)
        continue
      }
      if (statusCode === 403 && !challenged && headers) {
        const response = new Response(null, { status: statusCode, headers })
        if (response.headers.get('X-Guard-Challenge')?.trim()) {
          challenged = true
          const retry = await resolveDownloadChallenge(response).catch(() => false)
          if (generation !== this.generation) throw new DOMException('Expired', 'AbortError')
          if (retry) continue
        }
      }
      if (statusCode === 403) http.purgeCache()
      if (statusCode === 401 || statusCode === 403) onAuthError(statusCode)
      throw new HttpError(statusCode, statusCode === 401 ? 'unauthorized' : 'forbidden')
    }
  }
  async share(fileName: string, content: string | ArrayBuffer) {
    const path = wx.env.USER_DATA_PATH + '/' + Date.now() + '-' + fileName
    wx.getFileSystemManager().writeFileSync(path, content, 'utf8')
    this.paths.add(path)
    active.add(this)
    await this.send(path, fileName)
  }
  private async send(filePath: string, fileName: string) {
    this.viewing = true
    try {
      await wx.shareFileMessage({ filePath, fileName })
    } finally {
      this.clear()
    }
  }
  private async resourceExport(
    url: URL,
    target: { school: string; id: string } | { short_code: string; file_id: string },
    name: string,
    mime: string,
  ) {
    const ticket = url.searchParams.get('ticket')
    if (!ticket || [...url.searchParams].length !== 1 || this.transfer)
      throw new HttpError(400, 'invalid')
    const type =
      documents.get(mime) ??
      (mime === 'application/octet-stream'
        ? [...documents.values()].find((ext) => name.toLowerCase().endsWith('.' + ext))
        : undefined)
    const fileName = name.replace(/[\\/<>:"|?*]/g, '_').slice(-100) || 'document'
    const path =
      wx.env.USER_DATA_PATH +
      '/stuhelper-' +
      Date.now() +
      '-' +
      Math.random().toString(36).slice(2) +
      (type ? '.' + type : mime === 'application/zip' ? '.zip' : '')
    const transfer = (this.transfer = new AbortController())
    const signal = AbortSignal.any([transfer.signal, http.binarySignal])
    active.add(this)
    try {
      let written = 0
      const write = (bytes: Uint8Array) => {
        signal.throwIfAborted()
        if (!bytes.byteLength) return
        const fs = wx.getFileSystemManager()
        const block =
          bytes.byteOffset === 0 &&
          bytes.byteLength === bytes.buffer.byteLength &&
          bytes.buffer instanceof ArrayBuffer
            ? bytes.buffer
            : bytes.slice().buffer
        if (!written) {
          this.paths.add(path)
          fs.writeFileSync(path, block)
        } else {
          fs.appendFileSync(path, block)
        }
        written += bytes.byteLength
      }
      const client = http.api(undefined, { requireNoStore: true, onExportChunk: write })
      const common = {
        signal,
        parseAs: 'arrayBuffer' as const,
        headers: { 'Cache-Control': 'no-store' },
      }
      const { data, response } =
        'school' in target
          ? await client.GET('/api/v1/schools/{school}/resources/packages/{id}/download', {
              ...common,
              params: { path: target, query: { ticket } },
            })
          : await client.GET('/api/v1/resources/{short_code}/files/{file_id}/download', {
              ...common,
              params: { path: target, query: { ticket } },
            })
      signal.throwIfAborted()
      if (
        response.status !== 200 ||
        response.headers.get('X-StuHelper-Delivery-Purpose') !== 'explicit_export'
      )
        throw new HttpError(403, 'forbidden')
      if (!written && data?.byteLength) write(new Uint8Array(data))
      if (!written) throw new HttpError(400, 'invalid')
      signal.throwIfAborted()
      if (!type) return await this.send(path, fileName)
      this.viewing = true
      await wx.openDocument({ filePath: path, fileType: type, showMenu: true })
    } catch (e) {
      this.release(path)
      if (this.transfer === transfer) this.clear()
      throw e
    } finally {
      if (this.transfer === transfer) this.transfer = undefined
    }
  }
  async archive(path: string, school: string, id: string) {
    const url = new URL(path, origin)
    const expected =
      '/api/v1/schools/' +
      encodeURIComponent(school) +
      '/resources/packages/' +
      encodeURIComponent(id) +
      '/download'
    if (
      url.origin !== new URL(origin).origin ||
      url.pathname !== expected ||
      url.pathname + url.search !== path
    )
      throw new HttpError(400, 'invalid')
    await this.resourceExport(url, { school, id }, 'StuHelper.zip', 'application/zip')
  }
  async open(
    path: string,
    mime: string,
    size: number,
    {
      inline,
      resourceName,
      noStore = false,
    }: { inline?: boolean; resourceName?: string; noStore?: boolean } = {},
  ) {
    const url = new URL(path, origin)
    const download = /^\/api\/v1\/resources\/[\w-]+\/files\/[\w-]+\/download$/.test(url.pathname)
    if (
      url.origin !== new URL(origin).origin ||
      !path.startsWith('/api/v1/') ||
      !/^\/api\/v1\/(?:(?:[\w-]+\/)+(?:files\/[\w-]+\/(?:preview|download)|images\/[\w-]+(?:\/preview)?)|schools\/[a-z0-9-]+\/teachers\/[1-9]\d{9}\/homepage\/photo|admin\/teacher-homepage\/requests\/[0-9a-f-]+\/photo)$/.test(
        url.pathname,
      ) ||
      url.pathname + url.search !== path ||
      url.hash ||
      (url.search &&
        !(download && url.searchParams.has('ticket') && [...url.searchParams].length === 1))
    )
      throw new HttpError(400, 'invalid')
    if (download) {
      if (!resourceName) throw new HttpError(400, 'invalid')
      const parts = url.pathname.split('/')
      await this.resourceExport(
        url,
        { short_code: parts[4], file_id: parts[6] },
        resourceName,
        mime,
      )
      return {}
    }
    // Member previews are never passed to downloadFile or a platform viewer.
    if (resourceName !== undefined || url.pathname.startsWith('/api/v1/resources/') || url.pathname.includes('/wiki/'))
      throw new HttpError(400, 'invalid')
    if (!isPreviewableMime(mime)) throw new HttpError(415, 'unsupported_media_type')
    if (size > PREVIEW_MAX_BYTES) throw new HttpError(413, 'payload_too_large')
    const generation = this.generation
    active.add(this)
    const filePath = await this.download(url.href, generation, noStore)
    if (generation !== this.generation) throw new DOMException('Expired', 'AbortError')
    if (mime.startsWith('text/')) {
      // Bound setData payloads on JSCore. The document itself stays temporary.
      return {
        text: String(
          wx.getFileSystemManager().readFileSync(filePath, 'utf8', 0, Math.min(size, 128 * 1024)),
        ),
      }
    }
    const image = mime.startsWith('image/')
    if (inline && image) return { image: filePath }
    this.viewing = true
    try {
      if (image) await wx.previewImage({ urls: [filePath] })
      else await wx.openDocument({ filePath, fileType: 'pdf', showMenu: false })
    } catch (error) {
      this.clear()
      throw error
    }
    return {}
  }
}
