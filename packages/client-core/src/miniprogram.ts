import { bufferedResponse, HttpError } from './http'

// Only wx.request's fail callback reports a transport failure. Setup, decoding
// and other JavaScript errors keep their identity and use the internal message.
export function wechatErrorCode(error: unknown) {
  return error instanceof HttpError ? error.code : 'internal'
}

export interface WechatRequestOptions {
  url: string
  method: 'GET' | 'PUT' | 'POST' | 'DELETE' | 'OPTIONS' | 'HEAD' | 'TRACE'
  header: Record<string, string>
  data?: ArrayBuffer
  responseType: 'arraybuffer'
  dataType: 'text'
  success: (response: {
    statusCode: number
    header: Record<string, string>
    data: ArrayBuffer
  }) => void
  fail: (error: { errMsg: string }) => void
}

type WechatNetwork = {
  request(options: WechatRequestOptions): { abort(): void }
}

export function createWechatTransport(
  wx = (globalThis as typeof globalThis & { wx: WechatNetwork }).wx,
) {
  return async (request: Request) => {
    const { signal, method, url } = request
    signal.throwIfAborted()
    const wireMethod = method === 'PATCH' ? 'POST' : method
    if (
      wireMethod !== 'GET' &&
      wireMethod !== 'PUT' &&
      wireMethod !== 'POST' &&
      wireMethod !== 'DELETE' &&
      wireMethod !== 'OPTIONS' &&
      wireMethod !== 'HEAD' &&
      wireMethod !== 'TRACE'
    )
      throw new TypeError('Unsupported WeChat request method')
    const header = Object.fromEntries(request.headers)
    if (method === 'PATCH') header['X-HTTP-Method-Override'] = 'PATCH'
    // On JSCore the Fetch polyfill has no Blob/FileReader. Explicit UTF-8
    // conversion avoids both a failed string arrayBuffer() and Latin-1 JSON.
    let data: ArrayBuffer | undefined
    if (method !== 'GET' && method !== 'HEAD') {
      const contentType = request.headers.get('Content-Type')?.trim() ?? ''
      if (/^(?:application\/octet-stream|image\/)/i.test(contentType))
        data = await request.arrayBuffer()
      else {
        const body = await request.text()
        if (body) data = new TextEncoder().encode(body).buffer
      }
    }
    signal.throwIfAborted()
    return new Promise<Response>((resolve, reject) => {
      const abort = () => {
        reject(signal.reason)
        task.abort()
      }
      const cleanup = () => signal.removeEventListener('abort', abort)
      const task = wx.request({
        url,
        header,
        data,
        method: wireMethod,
        responseType: 'arraybuffer',
        dataType: 'text',
        success({ statusCode, header, data }) {
          cleanup()
          try {
            const empty = method === 'HEAD' || [204, 205, 304].includes(statusCode)
            const init = { status: statusCode, headers: header }
            const json = new Headers(header).get('Content-Type')?.includes('json')
            resolve(
              empty
                ? new Response(null, init)
                : bufferedResponse(json ? new TextDecoder().decode(data) : data, init),
            )
          } catch (error) {
            reject(error)
          }
        },
        fail(error) {
          cleanup()
          if (signal.aborted) reject(signal.reason)
          else reject(error instanceof Error ? error : new HttpError(0, 'network'))
        },
      })
      signal.addEventListener('abort', abort, { once: true })
      if (signal.aborted) abort()
    })
  }
}

// Native streaming avoids buffering large downloads in the JS heap. Callers
// validate the endpoint and own cancellation and temporary-file disposal.
type DownloadResult = { tempFilePath: string; statusCode: number; header?: Record<string, string> }
export interface WechatFileBridge {
  downloadFile(options: {
    url: string
    header: Record<string, string>
    success(result: DownloadResult): void
    fail(error: unknown): void
    complete(): void
  }): {
    abort(): void
    onHeadersReceived?(listener: (result: { header: Record<string, string> }) => void): void
  }
}

export function downloadWechatFile(
  bridge: WechatFileBridge,
  url: string,
  header: Record<string, string>,
  pending: Set<{ abort(): void }>,
) {
  return new Promise<DownloadResult>((resolve, reject) => {
    let received: DownloadResult['header']
    const task = bridge.downloadFile({
      url,
      header,
      success: result => resolve({ ...result, header: { ...received, ...result.header } }),
      fail: reject,
      complete: () => pending.delete(task),
    })
    // Native DownloadTask exposes headers separately from its success result.
    task.onHeadersReceived?.(result => { received = result.header })
    pending.add(task)
  })
}
