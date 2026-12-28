import { afterEach, expect, it, vi } from 'vitest'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})
it('rejects foreign URLs, unapproved types and disk previews, cancels late reads on hide', async () => {
  const abort = vi.fn(), consume = vi.fn()
  const request = vi.fn(() => ({ abort }))
  const downloadFile = vi.fn()
  vi.stubGlobal('wx', { request, downloadFile, openDocument: vi.fn(), previewImage: vi.fn() })
  const { PreviewFiles } = await import('./files')
  const { withMemoryPreview } = await import('./image-canvas')
  const files = new PreviewFiles()
  const path = '/api/v1/admin/resources/versions/a/files/b/preview'
  const controller = new AbortController()
  const read = (path: string, mime = 'image/png') => withMemoryPreview({ path, mime }, controller.signal, consume)
  for (const invalid of ['https://example.org' + path, path + '#a', path + '?ticket=x',
    path.replace('/files/', '/other/../files/'), path.replace('/b/', '/img-1/')]) {
    await expect(read(invalid)).rejects.toMatchObject({ status: 400 })
  }
  await expect(read(path, 'text/html')).rejects.toMatchObject({ status: 415 })
  await expect(files.open(path, 'application/pdf', 'doc.pdf')).rejects.toMatchObject({ status: 400 })
  expect(request).not.toHaveBeenCalled()
  const pending = read(path)
  await vi.waitFor(() => expect(request).toHaveBeenCalledOnce())
  controller.abort()
  await expect(pending).rejects.toThrow()
  expect(abort).toHaveBeenCalledOnce()
  expect(consume).not.toHaveBeenCalled()
  expect(downloadFile).not.toHaveBeenCalled()
  expect(wx.openDocument).not.toHaveBeenCalled()
  expect(wx.previewImage).not.toHaveBeenCalled()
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
      files.open('/api/v1/resources/a/files/b/download?ticket=x', 'application/pdf', 'notes.pdf'),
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
      files.open(path + tail, 'text/plain', 'notes.txt'),
    ).rejects.toThrow()
  }
  expect(request).not.toHaveBeenCalled()
  await expect(
    files.open(path + 'download?ticket=x', 'text/plain', 'notes.txt'),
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
    await expect((await import('./image-canvas')).withMemoryPreview(
      { path: preview, mime }, new AbortController().signal, vi.fn(),
    )).rejects.toMatchObject({ status: 415 })
  await files.open(path, mime, resourceName)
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

it('writes binary exports verbatim, sanitizes names, and cleans up on WeChat share cancellation', async () => {
  const { writeFileSync, shareFileMessage, unlink } = exportsBridge()
  const saved: number[][] = []
  writeFileSync.mockImplementation((_path, value) => saved.push([...new Uint8Array(value)]))
  shareFileMessage.mockRejectedValueOnce({ errMsg: 'shareFileMessage:fail cancel' })
  const { PreviewFiles } = await import('./files')
  const files = new PreviewFiles()
  const bytes = new Uint8Array([0, 255, 80, 75, 3, 4])
  await expect(files.share('../path/evil\x00.ics', bytes.buffer)).resolves.toBe(false)
  const path = writeFileSync.mock.calls[0][0]
  expect(writeFileSync.mock.calls[0]).toHaveLength(2)
  expect(path).toMatch(/^private\/stuhelper-\d+-_path_evil_\.ics$/)
  expect(saved).toEqual([[0, 255, 80, 75, 3, 4]])
  expect(bytes.every((n) => n === 0)).toBe(true)
  expect(unlink).toHaveBeenCalledWith({ filePath: path })
  expect(files.viewing).toBe(false)
  shareFileMessage.mockRejectedValueOnce({ errMsg: 'shareFileMessage:fail IO' })
  await expect(files.share('notes.txt', 'hello')).rejects.toMatchObject({ errMsg: 'shareFileMessage:fail IO' })
  expect(writeFileSync).toHaveBeenLastCalledWith(expect.any(String), 'hello', 'utf8')
  expect(unlink).toHaveBeenCalledTimes(2)
})
