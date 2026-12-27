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

function exportsBridge(purpose: string | undefined = 'explicit_export', cache = 'no-store') {
  const writeFileSync = vi.fn(),
    unlink = vi.fn(),
    shareFileMessage = vi.fn(),
    openDocument = vi.fn()
  const request = vi.fn((o: import('@stuhelper/client-core/miniprogram').WechatRequestOptions) => {
    queueMicrotask(() =>
      o.success({
        statusCode: 200,
        header: {
          'Cache-Control': cache,
          'Content-Type': 'application/octet-stream',
          ...(purpose ? { 'X-StuHelper-Delivery-Purpose': purpose } : {}),
        },
        data: new ArrayBuffer(1),
      }),
    )
    return { abort: vi.fn() }
  })
  vi.stubGlobal('wx', {
    env: { USER_DATA_PATH: 'private' },
    request,
    openDocument,
    shareFileMessage,
    getFileSystemManager: () => ({ writeFileSync, unlink }),
  })
  return { writeFileSync, unlink, shareFileMessage, openDocument, request }
}
it.each(['', 'memory_only', 'public_cacheable', 'explicit_export, memory_only', 'unsupported'])(
  'never writes a disallowed delivery (%s)',
  async (purpose) => {
    const { writeFileSync, shareFileMessage, openDocument } = exportsBridge(purpose)
    const { PreviewFiles } = await import('./files')
    const files = new PreviewFiles()
    await expect(
      files.open('/api/v1/resources/a/files/b/download?ticket=x', 'application/pdf', 1, {
        resourceName: 'notes.pdf',
      }),
    ).rejects.toThrow()
    await expect(
      files.archive(
        '/api/v1/schools/east/resources/packages/bundle/download?ticket=x',
        'east',
        'bundle',
      ),
    ).rejects.toThrow()
    expect(writeFileSync).not.toHaveBeenCalled()
    expect(shareFileMessage).not.toHaveBeenCalled()
    expect(openDocument).not.toHaveBeenCalled()
  },
)
it('rejects missing no-store, ticketless resource downloads and disk-backed public previews', async () => {
  const { writeFileSync, request } = exportsBridge('explicit_export', 'private')
  const { PreviewFiles } = await import('./files')
  const files = new PreviewFiles()
  const path = '/api/v1/resources/a/files/b/'
  for (const tail of ['download', 'download?ticket=', 'preview', 'download?ticket=x&ticket=y']) {
    await expect(
      files.open(path + tail, 'text/plain', 1, { resourceName: 'notes.txt' }),
    ).rejects.toThrow()
  }
  expect(request).not.toHaveBeenCalled()
  await expect(
    files.open(path + 'download?ticket=x', 'text/plain', 1, { resourceName: 'notes.txt' }),
  ).rejects.toThrow()
  expect(writeFileSync).not.toHaveBeenCalled()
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
  const { openDocument, writeFileSync, unlink } = exportsBridge()
  const { PreviewFiles } = await import('./files')
  const files = new PreviewFiles()
  const preview = '/api/v1/admin/resources/versions/a/files/b/preview'
  const path = '/api/v1/resources/a/files/b/download?ticket=test'
  const resourceName = mime === 'application/octet-stream' ? 'notes.DOCX' : 'notes'
  if (fileType !== 'pdf')
    await expect(files.open(preview, mime, 1)).rejects.toMatchObject({ status: 415 })
  await files.open(path, mime, 1, { resourceName })
  const filePath = writeFileSync.mock.calls[0][0]
  expect(openDocument).toHaveBeenCalledWith({ filePath, fileType, showMenu: true })
  files.clear()
  expect(unlink).toHaveBeenCalledWith({ filePath })
})

it('shares only a matching, single-ticket package and disposes its temporary file', async () => {
  const { writeFileSync, shareFileMessage, unlink, request } = exportsBridge()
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
  expect(request).not.toHaveBeenCalled()
  await files.archive(path + '?ticket=x', 'east', 'bundle')
  const filePath = writeFileSync.mock.calls[0][0]
  expect(shareFileMessage).toHaveBeenCalledWith({ filePath, fileName: 'StuHelper.zip' })
  expect(unlink).toHaveBeenCalledWith({ filePath })
})

it.each(['cancel', 'session', 'school', 'completed'])(
  'only releases incomplete uploads on cancellation in the same scope (%s)',
  async (reason) => {
    const deletes: string[] = []
    const control = new AbortController()
    let onStart!: (chunk: () => void) => void
    const started = new Promise<() => void>((resolve) => { onStart = resolve })
    let onRelease!: () => void
    const released = new Promise<void>((resolve) => { onRelease = resolve })
    vi.stubGlobal('wx', {
      getFileSystemManager: () => ({ readFileSync: () => new ArrayBuffer(4) }),
      request(o: import('@stuhelper/client-core/miniprogram').WechatRequestOptions) {
        const finish = (body: object) =>
          o.success({
            statusCode: 200,
            header: { 'Content-Type': 'application/json' },
            data: new TextEncoder().encode(JSON.stringify(body)).buffer,
          })
        if (o.method === 'DELETE') {
          deletes.push(o.url)
          onRelease()
          queueMicrotask(() => finish({}))
        } else if (o.url.includes('/content')) {
          onStart(() =>
            finish({ id: 'one', uploaded_bytes: 4, asset_id: 'ready', sha256: 'a'.repeat(64) }),
          )
        } else queueMicrotask(() => finish({ id: 'one', uploaded_bytes: 0 }))
        return { abort: vi.fn() }
      },
    })
    const { session } = await import('./session')
    Object.assign(session, { school: 'east', principal: { id: 'one' } })
    const { upload } = await import('./files')
    const pending = upload(
      { size: 4, name: 'test.txt', path: 'local' },
      'west',
      'resource_file',
      control.signal,
      vi.fn(),
    )
    const chunk = await started
    if (reason === 'completed') {
      chunk()
      expect(await pending).toBe('ready')
    }
    if (reason === 'session') session.sessionEpoch++
    if (reason === 'school') session.schoolEpoch++
    control.abort()
    if (reason !== 'completed') await expect(pending).rejects.toThrow()
    if (reason === 'cancel') {
      await released
      expect(deletes).toHaveLength(1)
    } else expect(deletes).toEqual([])
  },
)

it('streams verified export chunks, disposes an interrupted export and ignores late chunks', async () => {
  let headers!: (value: { statusCode: number; header: Record<string, string> }) => void
  let chunk!: (value: { data: ArrayBuffer }) => void
  const writeFileSync = vi.fn(),
    appendFileSync = vi.fn(),
    unlink = vi.fn(),
    shareFileMessage = vi.fn(),
    abort = vi.fn()
  vi.stubGlobal('wx', {
    env: { USER_DATA_PATH: 'private' },
    shareFileMessage,
    getFileSystemManager: () => ({ writeFileSync, appendFileSync, unlink }),
    request() {
      return {
        abort,
        onHeadersReceived(fn: typeof headers) {
          headers = fn
        },
        onChunkReceived(fn: typeof chunk) {
          chunk = fn
        },
      }
    },
  })
  const { PreviewFiles } = await import('./files')
  const files = new PreviewFiles()
  const pending = files.archive(
    '/api/v1/schools/west/resources/packages/a/download?ticket=x',
    'west',
    'a',
  )
  await vi.waitFor(() => expect(headers).toBeDefined())
  chunk({ data: new ArrayBuffer(2) })
  expect(writeFileSync).not.toHaveBeenCalled()
  headers({
    statusCode: 200,
    header: { 'Cache-Control': 'no-store', 'X-StuHelper-Delivery-Purpose': 'explicit_export' },
  })
  chunk({ data: new ArrayBuffer(3) })
  expect(writeFileSync).toHaveBeenCalledOnce()
  expect(appendFileSync).toHaveBeenCalledOnce()
  files.clear()
  await expect(pending).rejects.toThrow()
  expect(abort).toHaveBeenCalledOnce()
  expect(unlink).toHaveBeenCalledWith({ filePath: writeFileSync.mock.calls[0][0] })
  chunk({ data: new ArrayBuffer(4) })
  expect(appendFileSync).toHaveBeenCalledOnce()
  expect(shareFileMessage).not.toHaveBeenCalled()
})
