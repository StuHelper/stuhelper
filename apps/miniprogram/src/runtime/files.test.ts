import { afterEach, expect, it, vi } from 'vitest'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})
it('rejects foreign URLs and unapproved preview types, unlinks a download finishing after hide', async () => {
  const unlink = vi.fn(),
    abort = vi.fn(),
    openDocument = vi.fn()
  let finish!: () => void
  const downloadFile = vi.fn((options: WechatMiniprogram.DownloadFileOption) => {
    finish = () =>
      options.success?.({
        tempFilePath: 'late',
        statusCode: 200,
      } as WechatMiniprogram.DownloadFileSuccessCallbackResult)
    return { abort }
  })
  vi.stubGlobal('wx', { getFileSystemManager: () => ({ unlink }), downloadFile, openDocument })
  const { PreviewFiles } = await import('./files')
  const files = new PreviewFiles()
  const path = '/api/v1/admin/resources/versions/a/files/b/preview'
  await expect(
    files.open('https://example.org' + path, 'application/pdf', 1),
  ).rejects.toMatchObject({ status: 400 })
  await expect(files.open(path, 'text/html', 1)).rejects.toMatchObject({ status: 415 })
  expect(downloadFile).not.toHaveBeenCalled()
  const pending = files.open(path, 'application/pdf', 1)
  files.clear()
  expect(abort).toHaveBeenCalledOnce()
  finish()
  await expect(pending).rejects.toThrow()
  expect(unlink).toHaveBeenCalledWith({ filePath: 'late' })
  expect(openDocument).not.toHaveBeenCalled()
})

it.each([
  ['docx', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'],
  ['pptx', 'application/vnd.openxmlformats-officedocument.presentationml.presentation'],
  ['xlsx', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'],
  ['doc', 'application/msword'],
  ['xls', 'application/vnd.ms-excel'],
  ['ppt', 'application/vnd.ms-powerpoint'],
  ['pdf', 'application/pdf'],
  ['docx', 'application/octet-stream'],
])('offers the menu only for resource downloads of %s (%s)', async (fileType, mime) => {
  const openDocument = vi.fn()
  vi.stubGlobal('wx', {
    openDocument,
    getFileSystemManager: () => ({ unlink: vi.fn() }),
    downloadFile(o: WechatMiniprogram.DownloadFileOption) {
      queueMicrotask(() =>
        o.success?.({
          tempFilePath: 'temp',
          statusCode: 200,
        } as WechatMiniprogram.DownloadFileSuccessCallbackResult),
      )
      return { abort: vi.fn() }
    },
  })
  const { PreviewFiles } = await import('./files')
  const files = new PreviewFiles()
  const preview = '/api/v1/admin/resources/versions/a/files/b/preview'
  const path = '/api/v1/resources/a/files/b/download?ticket=test'
  const resourceName = mime === 'application/octet-stream' ? 'notes.DOCX' : 'notes'
  if (fileType !== 'pdf')
    await expect(files.open(preview, mime, 1)).rejects.toMatchObject({ status: 415 })
  await files.open(path, mime, 1, { resourceName })
  expect(openDocument).toHaveBeenCalledWith({ filePath: 'temp', fileType, showMenu: true })
  files.clear()
})

it('shares only a matching, single-ticket package and disposes its temporary file', async () => {
  const shareFileMessage = vi.fn()
  const unlink = vi.fn()
  const downloadFile = vi.fn((o: WechatMiniprogram.DownloadFileOption) => {
    queueMicrotask(() =>
      o.success?.({
        tempFilePath: 'archive',
        statusCode: 200,
      } as WechatMiniprogram.DownloadFileSuccessCallbackResult),
    )
    return { abort: vi.fn() }
  })
  vi.stubGlobal('wx', { downloadFile, shareFileMessage, getFileSystemManager: () => ({ unlink }) })
  const { PreviewFiles } = await import('./files')
  const files = new PreviewFiles()
  const path = '/api/v1/schools/east/resources/packages/bundle/download'
  for (const invalid of [
    path,
    'https://other.example' + path + '?ticket=x',
    path + '?ticket=x&ticket=y',
    path.replace('east', 'west') + '?ticket=x',
  ]) {
    await expect(files.archive(invalid, 'east', 'bundle')).rejects.toMatchObject({ status: 400 })
  }
  expect(downloadFile).not.toHaveBeenCalled()
  await files.archive(path + '?ticket=x', 'east', 'bundle')
  expect(shareFileMessage).toHaveBeenCalledWith({ filePath: 'archive', fileName: 'StuHelper.zip' })
  expect(unlink).toHaveBeenCalledWith({ filePath: 'archive' })
})
