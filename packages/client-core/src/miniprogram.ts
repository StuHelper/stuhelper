import { bufferedResponse } from './http'

export interface WechatRequestOptions {
  url: string
  method: string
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
    const header = Object.fromEntries(request.headers)
    if (method === 'PATCH') header['X-HTTP-Method-Override'] = 'PATCH'
    const data = method === 'GET' || method === 'HEAD' ? undefined : await request.arrayBuffer()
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
        method: method === 'PATCH' ? 'POST' : method,
        responseType: 'arraybuffer',
        dataType: 'text',
        success({ statusCode, header, data }) {
          cleanup()
          try {
            const empty = method === 'HEAD' || [204, 205, 304].includes(statusCode)
            const init = { status: statusCode, headers: header }
            resolve(empty ? new Response(null, init) : bufferedResponse(data, init))
          } catch (error) {
            reject(error)
          }
        },
        fail({ errMsg }) {
          cleanup()
          reject(new Error(errMsg))
        },
      })
      signal.addEventListener('abort', abort, { once: true })
      if (signal.aborted) abort()
    })
  }
}
