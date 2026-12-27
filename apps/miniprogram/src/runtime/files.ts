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
  signal.throwIfAborted()
  const { data } = await api().POST('/api/v1/media/uploads', {
    params: { query: school ? { school } : {}, ...mutation() },
    signal,
    body: { declared_size: file.size, filename: file.name, purpose },
  })
  signal.throwIfAborted()
  if (data!.asset_id) return data!.asset_id
  const result = await http.upload({
    id: data!.id,
    file,
    offset: data!.uploaded_bytes,
    signal,
    progress,
    chunkReader: (offset, length) =>
      wx.getFileSystemManager().readFileSync(file.path, undefined, offset, length) as ArrayBuffer,
  })
  if (!result.asset_id) throw new HttpError(409, 'conflict')
  return result.asset_id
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
  clear() {
    this.viewing = false
    this.generation++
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
      url.pathname + url.search !== path ||
      !url.searchParams.get('ticket') ||
      [...url.searchParams].length !== 1
    )
      throw new HttpError(400, 'invalid')
    active.add(this)
    const generation = this.generation
    const filePath = await this.download(url.href, generation, true)
    if (generation !== this.generation) throw new DOMException('Expired', 'AbortError')
    await this.send(filePath, 'StuHelper.zip')
  }
  async open(
    path: string,
    mime: string,
    size: number,
    { inline, resourceName, noStore = false }: { inline?: boolean; resourceName?: string; noStore?: boolean } = {},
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
    const resource = download && resourceName !== undefined
    const preview = isPreviewableMime(mime)
    const fileType =
      resource && !preview
        ? (documents.get(mime) ??
          [...documents.values()].find((ext) => resourceName.toLowerCase().endsWith('.' + ext)))
        : undefined
    if (!resource && !preview && !fileType) throw new HttpError(415, 'unsupported_media_type')
    if (!resource && size > PREVIEW_MAX_BYTES) throw new HttpError(413, 'payload_too_large')
    const generation = this.generation
    active.add(this)
    const filePath = await this.download(url.href, generation, noStore)
    if (generation !== this.generation) throw new DOMException('Expired', 'AbortError')
    if (resource && ((!preview && !fileType) || size > PREVIEW_MAX_BYTES)) {
      await this.send(filePath, resourceName)
      return {}
    }
    if (mime.startsWith('text/') && !fileType) {
      // Bound setData payloads on JSCore. The document itself stays temporary.
      return {
        text: String(
          wx.getFileSystemManager().readFileSync(filePath, 'utf8', 0, Math.min(size, 128 * 1024)),
        ),
      }
    }
    const image = mime.startsWith('image/') && !fileType
    if (inline && image) return { image: filePath }
    this.viewing = true
    try {
      if (image) await wx.previewImage({ urls: [filePath] })
      else await wx.openDocument({ filePath, fileType: fileType ?? 'pdf', showMenu: resource })
    } catch (error) {
      this.clear()
      throw error
    }
    return {}
  }
}
