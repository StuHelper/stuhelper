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
