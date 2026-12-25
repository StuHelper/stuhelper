import { spawn } from 'node:child_process'
import { request } from 'node:http'
import { createInterface } from 'node:readline'
import { once } from 'node:events'
import { it, expect, vi } from 'vitest'
import { HttpClient } from '@stuhelper/client-core'
import {
  createWechatTransport,
  type WechatRequestOptions,
} from '@stuhelper/client-core/miniprogram'

// Simulate only wx's socket API. The Go router, storage, authorization,
// moderation, PG role and token rotation are real.
it('binds a WeChat identity, writes, moderates and observes remote revocation on PG18', async () => {
  const child = spawn('go', ['run', './e2e/miniprogram'], { stdio: ['pipe', 'pipe', 'inherit'] })
  const exit = once(child, 'exit')
  try {
    const lines = createInterface({ input: child.stdout })
    let origin = ''
    for await (const line of lines) {
      if (line.startsWith('http://127.0.0.1:')) {
        origin = line
        break
      }
    }
    expect(origin).toMatch(/^http:\/\/127\.0\.0\.1:/)
    const chunks: number[] = []
    const block = 4 * 1024 * 1024
    const bridge = {
      setStorageSync: vi.fn(),
      removeStorageSync: vi.fn(),
      getFileSystemManager: () => ({
        readFileSync: (_p: string, _e: undefined, _off: number, len: number) =>
          new Uint8Array(len).fill(97).buffer,
      }),
      request(o: WechatRequestOptions) {
        if (o.url.endsWith('/content')) chunks.push(o.data!.byteLength)
        const req = request(o.url, { method: o.method, headers: o.header }, (res) => {
          const parts: Buffer[] = []
          res.on('data', (b) => parts.push(b))
          res.on('end', () =>
            o.success({
              statusCode: res.statusCode!,
              header: res.headers as Record<string, string>,
              data: Uint8Array.from(Buffer.concat(parts)).buffer,
            }),
          )
        })
        req.on('error', (e) => o.fail({ errMsg: e.message }))
        req.end(o.data ? Buffer.from(o.data) : undefined)
        return { abort: () => req.destroy() }
      },
    }
    vi.stubEnv('VITE_API_ORIGIN', origin)
    vi.stubGlobal('wx', bridge)
    const { api, http, login, mutation, recheck } = await import('./http')
    const { session } = await import('./session')
    const { upload } = await import('./files')
    const local = (username: string) =>
      api().POST('/api/v1/auth/tokens', {
        body: { client_kind: 'miniprogram', username, password: 'demo-' + username },
      })
    await login(() => local('admin'))
    async function accept() {
      const terms = (await api().GET('/api/v1/auth/consents')).data!
      if (!terms.accepted)
        await api().POST('/api/v1/auth/consents', {
          body: {
            documents: terms.documents.map((d) => ({
              document_key: d.document_key,
              version: d.version,
            })),
          },
        })
    }
    await accept()
    const adminToken = session.access
    await api().PUT('/api/v1/admin/policies/{key}', {
      params: { path: { key: 'community.default_moderation_mode' }, ...mutation() },
      body: { school: 'east', expected_revision: 0, value: 'pending' },
    })
    await login(() => local('member'))
    await accept()
    const member = session.principal!.id,
      otherToken = session.access
    const bind = (await api().POST('/api/v1/auth/wechat/bind-code')).data!.bind_code
    await login(() =>
      api().POST('/api/v1/auth/wechat/login', { body: { code: 'synthetic', bind_code: bind } }),
    )
    expect(session.principal?.id).toBe(member)
    const name = 'Test · العربية'
    expect(
      (await api().PATCH('/api/v1/profile/me', { body: { display_name: name } })).data
        ?.display_name,
    ).toBe(name)
    const file = { path: 'fixture', size: block + 7, name: 'notes.txt' }
    expect(
      await upload(file, 'east', 'resource_file', new AbortController().signal, vi.fn()),
    ).toBeTruthy()
    expect(chunks).toEqual([block, 7])
    const post = (
      await api().POST('/api/v1/schools/{school}/community/posts', {
        params: { path: { school: 'east' }, ...mutation() },
        body: { zone: 'square', channel: 'campus', title: 'Mini Program', body: 'Test post' },
      })
    ).data!
    expect(post.state).toBe('pending')
    function device(token: string) {
      return new HttpClient({
        baseUrl: origin,
        authMode: 'bearer',
        getAccessToken: () => token,
        transport: createWechatTransport(bridge),
        scope: () => ({ principal: 'fixture', school: 'east', locale: 'en-US' }),
        onAuthError: vi.fn(),
      })
    }
    const admin = device(adminToken)
    const task = (
      await admin
        .api()
        .GET('/api/v1/admin/moderation/tasks', {
          params: { query: { school: 'east', state: 'waiting', target_id: post.id } },
        })
    ).data!.items[0]
    const result = await admin
      .api()
      .POST('/api/v1/admin/moderation/tasks/{id}/decisions', {
        params: { path: { id: task.id }, ...mutation() },
        body: { action: 'approve', expected_revision: task.revision, reason: 'Test approval' },
      })
    expect(result.data?.target_state).toBe('published')
    const current = (await api().GET('/api/v1/auth/sessions')).data!.find((s) => s.current)!
    await device(otherToken)
      .api()
      .DELETE('/api/v1/auth/sessions/{id}', { params: { path: { id: current.id } } })
    await expect(recheck()).rejects.toMatchObject({ status: 401 })
    expect(session.principal).toBeUndefined()
    expect(http.cache.size).toBe(0)
    expect(session.refresh).toBe('')
  } finally {
    child.stdin.end()
    vi.unstubAllGlobals()
    vi.unstubAllEnvs()
    expect((await exit)[0]).toBe(0)
  }
}, 90000)
