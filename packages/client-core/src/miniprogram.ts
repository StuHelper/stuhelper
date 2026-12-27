import { bufferedResponse, hasNoStore, HttpError, type ChunkDelivery } from './http'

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
  enableChunked?: boolean
  redirect?: 'manual'
  dataType: 'text'
  success: (response: {
    statusCode: number
    header: Record<string, string>
    data: ArrayBuffer
  }) => void
  fail: (error: { errMsg: string }) => void
}

type WechatNetwork = {
  request(options: WechatRequestOptions): {
    abort(): void
    onHeadersReceived?(fn: (r: { header: Record<string, string>; statusCode?: number }) => void): void
    onChunkReceived?(fn: (r: { data: ArrayBuffer }) => void): void
  }
}

// Some hosts report the status only in success(). Keep those bytes private
// until both status and cache policy are known. Never stream a challenge or
// error response to a view; the shared client still owns rotation and denial.
function receiveChunks({ kind, consume }: ChunkDelivery) {
  const bufferLimit = (kind === 'event' ? 2 : 8) * 1024 * 1024
  let accepted = false
  let total = 0
  const waiting: Uint8Array[] = []
  function headers({ header, statusCode }: { header: Record<string, string>; statusCode?: number }) {
    const h = new Headers(header)
    // onHeadersReceived may only expose the headers. An actual HTTP
    // status, when present, must always win over the origin's signal.
    const marker = h.get('X-StuHelper-Stream-Status')
    const full = statusCode === undefined ? marker === '200' : statusCode === 200
    accepted = full && (marker === null || marker === '200') &&
      !h.has('Location') && !h.has('Content-Range') && hasNoStore(h) &&
      (kind === 'export'
        ? h.get('X-StuHelper-Delivery-Purpose') === 'explicit_export'
        : h.get('Content-Type')?.split(';')[0].trim().toLowerCase() === 'text/event-stream')
    if (accepted) {
      for (const bytes of waiting) consume(bytes)
      waiting.length = 0
    }
  }
  return {
    headers,
    add(data: ArrayBuffer) {
      const bytes = new Uint8Array(data)
      total += bytes.byteLength
      if ((!accepted || kind === 'event') && total > bufferLimit)
        throw new HttpError(413, 'payload_too_large')
      if (accepted) consume(bytes)
      else waiting.push(bytes)
    },
    finish(init: { header: Record<string, string>; statusCode: number }, data: ArrayBuffer) {
      headers(init)
      if (init.statusCode >= 200 && init.statusCode < 300) {
        if (!accepted) throw new HttpError(403, 'forbidden')
        // No chunk support: let the caller parse the final, buffered response.
        if (!total && data?.byteLength > bufferLimit) throw new HttpError(413, 'payload_too_large')
        return total ? new ArrayBuffer(0) : data
      }
      if (!waiting.length) return data
      const body = new Uint8Array(total)
      let offset = 0
      for (const bytes of waiting) {
        body.set(bytes, offset)
        offset += bytes.byteLength
      }
      return body.buffer
    },
  }
}

export function createWechatTransport(
  wx = (globalThis as typeof globalThis & { wx: WechatNetwork }).wx,
) {
  return async (request: Request, chunks?: ChunkDelivery) => {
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
      const delivery = chunks && receiveChunks(chunks)
      let settled = false
      const abort = () => stop(signal.reason)
      function cleanup() {
        settled = true
        signal.removeEventListener('abort', abort)
      }
      function stop(reason: unknown) {
        if (settled) return
        cleanup()
        reject(reason)
        task.abort()
      }
      const task = wx.request({
        url,
        header,
        data,
        method: wireMethod,
        responseType: 'arraybuffer',
        dataType: 'text',
        ...(delivery && { enableChunked: true, redirect: 'manual' as const }),
        success({ statusCode, header, data }) {
          if (settled) return
          cleanup()
          try {
            if (delivery) data = delivery.finish({ statusCode, header }, data)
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
      if (settled) return
      signal.addEventListener('abort', abort, { once: true })
      if (signal.aborted) return abort()
      if (delivery) {
        task.onHeadersReceived?.((info) => {
          if (settled) return
          try { delivery.headers(info) } catch (error) { stop(error) }
        })
        task.onChunkReceived?.(({ data }) => {
          if (settled) return
          try { delivery.add(data) } catch (error) { stop(error) }
        })
      }
    })
  }
}

// Native streaming avoids buffering large downloads in the JS heap. Callers
// validate the endpoint and own cancellation and temporary-file disposal.
export interface WechatFileBridge {
  downloadFile(options: {
    url: string
    header: Record<string, string>
    success(result: { tempFilePath: string; statusCode: number }): void
    fail(error: unknown): void
    complete(): void
  }): { abort(): void }
}

export function downloadWechatFile(
  bridge: WechatFileBridge,
  url: string,
  header: Record<string, string>,
  pending: Set<{ abort(): void }>,
) {
  return new Promise<{ tempFilePath: string; statusCode: number }>((resolve, reject) => {
    const task = bridge.downloadFile({
      url,
      header,
      success: resolve,
      fail: reject,
      complete: () => pending.delete(task),
    })
    pending.add(task)
  })
}
