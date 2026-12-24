import { HttpError, isPreviewableMime, PREVIEW_MAX_BYTES } from '@stuhelper/client-core'
import { ui } from './i18n'
import { api, http, mutation, origin } from './http'
import { clearSession, onClear, session, type Schema } from './session'

export type LocalFile = { path: string; name: string; size: number }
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
    params: { query: { school }, ...mutation() },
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

// Never accept absolute/redirect URLs from a ticket or the moderation API.
export class PreviewFiles {
  private paths = new Set<string>()
  private downloads = new Set<WechatMiniprogram.DownloadTask>()
  private generation = 0
  clear() {
    this.generation++
    active.delete(this)
    this.downloads.forEach((task) => task.abort())
    this.downloads.clear()
    this.paths.forEach(unlink)
    this.paths.clear()
  }
  async open(path: string, mime: string, size: number, inline = false) {
    if (!isPreviewableMime(mime)) throw new HttpError(415, 'unsupported_media_type')
    if (size > PREVIEW_MAX_BYTES) throw new HttpError(413, 'payload_too_large')
    const url = new URL(path, origin)
    if (
      url.origin !== new URL(origin).origin ||
      !path.startsWith('/api/v1/') ||
      !/^\/api\/v1\/(?:[\w-]+\/)+(?:files\/[\w-]+\/(?:preview|download)|images\/[\w-]+(?:\/preview)?)$/.test(
        url.pathname,
      ) ||
      url.pathname + url.search !== path ||
      url.hash ||
      (url.search &&
        !(
          /^\/api\/v1\/resources\/[\w-]+\/files\/[\w-]+\/download$/.test(url.pathname) &&
          url.searchParams.has('ticket') &&
          [...url.searchParams].length === 1
        ))
    )
      throw new HttpError(400, 'invalid')
    const generation = this.generation
    active.add(this)
    const filePath = await new Promise<string>((resolve, reject) => {
      const task = wx.downloadFile({
        url: url.href,
        header: { Authorization: 'Bearer ' + session.access, 'Accept-Language': ui.loadedLocale },
        success: ({ tempFilePath, statusCode }) => {
          if (generation !== this.generation || statusCode !== 200) {
            unlink(tempFilePath)
            if (generation === this.generation && (statusCode === 401 || statusCode === 403))
              clearSession(true)
            reject(new HttpError(statusCode, 'forbidden'))
          } else {
            this.paths.add(tempFilePath)
            resolve(tempFilePath)
          }
        },
        fail: reject,
        complete: () => this.downloads.delete(task),
      })
      this.downloads.add(task)
    })
    if (generation !== this.generation) throw new DOMException('Expired', 'AbortError')
    if (mime.startsWith('text/')) {
      // Bound setData payloads on JSCore. The document itself stays temporary.
      return {
        text: String(
          wx.getFileSystemManager().readFileSync(filePath, 'utf8', 0, Math.min(size, 128 * 1024)),
        ),
      }
    }
    if (mime.startsWith('image/')) {
      if (inline) return { image: filePath }
      await wx.previewImage({ urls: [filePath] })
    } else await wx.openDocument({ filePath, fileType: 'pdf', showMenu: false })
    return {}
  }
}
