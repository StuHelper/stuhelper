import { canvasBridge, png } from '../../test/preview'
import { instantiateWiki } from '../../../../packages/client-core/test/wiki-wasm'
import { spawn } from 'node:child_process'
import { request } from 'node:http'
import { createInterface } from 'node:readline'
import { once } from 'node:events'
import { it, expect, vi } from 'vitest'
import { HttpClient } from '@stuhelper/client-core'
import type { Binding, screen } from './page'
import {
  createWechatTransport,
  type WechatRequestOptions,
} from '@stuhelper/client-core/miniprogram'

// Simulate the WeChat platform bridge. The Go router, storage, authorization,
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
      navigateBack: vi.fn(),
      showToast: vi.fn(),
      pageScrollTo: vi.fn(),
      chooseMessageFile: async () => ({
        tempFiles: [{ path: 'fixture', size: block + 7, name: 'notes.txt' }],
      }),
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
    const { languages } = await import('./i18n')
    const slug = 'review-faq'
    const version = 'v1'
    const admin = device(adminToken)
    async function publish(slug: string, version: string) {
      const draft = (
        await admin.api().POST('/api/v1/admin/legal/documents/{slug}/versions', {
          params: { path: { slug }, ...mutation() },
          body: {
            version,
            reason: 'Reading test fixture',
            effective_date: '2026-02-01',
            require_reread: slug === 'review-faq',
            translations: Object.fromEntries(
              languages.map(({ value }) => [
                value,
                { title: 'Test guide', markdown: '# Test guide' },
              ]),
            ),
          },
        })
      ).data!
      const preview = (
        await admin.api().POST('/api/v1/admin/legal/documents/{slug}/versions/{version}/preview', {
          params: { path: { slug, version } },
        })
      ).data!
      expect(preview.ready_to_publish).toBe(true)
      await admin.api().POST('/api/v1/admin/legal/documents/{slug}/versions/{version}/publish', {
        params: { path: { slug, version } },
        body: {
          expected_revision: draft.revision,
          publication_digest: preview.publication_digest,
          reason: 'Reading test fixture',
        },
      })
      return preview.publication_digest
    }
    const guideDigest = await publish(slug, version)
    await publish('upload-license', 'v1')
    await api().PUT('/api/v1/admin/policies/{key}', {
      params: { path: { key: 'community.posting' }, ...mutation() },
      body: { school: 'east', expected_revision: 0, value: { moderation: 'pending' } },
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
    session.capabilities = (await api().GET('/api/v1/system/capabilities')).data!.enabled!
    const { refreshUnread } = await import('./http')
    const summary = await refreshUnread()
    expect(session.unreadCount).toEqual(summary!.count)
    const next = (
      await api().GET('/api/v1/me/next-class-day', { params: { query: { school: 'east' } } })
    ).data!
    for (const rows of [next.today_items, next.tomorrow_items, next.items]) {
      expect(Array.isArray(rows)).toBe(true)
      for (const row of rows) expect(row.course_short_code).toMatch(/^[0-9]{10}$/)
    }
    const params = { path: { slug } }
    const locale = 'zh-CN'
    const guide = (
      await api().GET('/api/v1/legal/documents/{slug}', {
        params: { ...params, query: { locale } },
      })
    ).data!
    expect(guide).toMatchObject({ requires_reading: true, version, digest: guideDigest })
    const attempt = (
      await api().POST('/api/v1/legal/reading/{slug}/start', {
        params,
        body: { locale },
      })
    ).data!
    expect(Date.parse(attempt.available_at!) - Date.parse(attempt.started_at!)).toBe(20000)
    const body = { locale, version, digest: guide.digest, scrolled_to_end: true }
    await expect(
      api().PUT('/api/v1/legal/reading/{slug}/confirm', {
        params,
        body,
      }),
    ).rejects.toMatchObject({ status: 422 })
    await expect(
      api().PUT('/api/v1/legal/reading/{slug}/confirm', {
        params,
        body: { ...body, version: 'obsolete' },
      }),
    ).rejects.toMatchObject({ status: 409 })
    const name = 'Test · العربية'
    const before = (await api().GET('/api/v1/profile/me')).data!
    const updated = (
      await api().PATCH('/api/v1/profile/me', {
        body: { expected_revision: before.profile_revision, display_name: name },
      })
    ).data!
    expect(updated.display_name).toBe(name)
    expect(updated.profile_revision).toBeGreaterThan(before.profile_revision)
    await expect(
      api().PATCH('/api/v1/profile/me', {
        body: { expected_revision: before.profile_revision, bio: 'stale' },
      }),
    ).rejects.toMatchObject({ status: 409 })
    expect((await api().GET('/api/v1/profile/me')).data).toEqual(updated)
    // Exercise the four tabs and their subpages on the same authenticated API.
    const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
    vi.stubGlobal('Page', register)
    vi.stubGlobal('getCurrentPages', () => [{}, {}])
    session.schools = (await api().GET('/api/v1/schools')).data!
    session.school = 'east'
    let subjectCode = ''
    for (const load of [
      () => import('../pages/discover'),
      () => import('../pages/catalog'),
      () => import('../pages/feed'),
      () => import('../pages/me'),
      () => import('../subpackages/catalog/subject'),
      () => import('../subpackages/catalog/editor'),
      () => import('../subpackages/account/notifications'),
      () => import('../subpackages/account/settings'),
      () => import('../subpackages/account/developerApps'),
      () => import('../subpackages/wiki/wikiWorkspace'),
    ]) {
      await load()
      const rootState: Record<string, unknown> = {}
      const root = Object.assign(register.mock.lastCall![0], {
        query: {},
        busy: false,
        setData(patch: Record<string, unknown>, rendered?: () => void) {
          Object.assign(rootState, patch)
          rendered?.()
        },
      })
      const route = root.data.routeName
      root.onLoad(
        route === 'subject'
          ? { kind: 'course', code: subjectCode }
          : route === 'editor'
            ? { mode: 'pick' }
            : {},
      )
      root.onShow()
      await vi.waitFor(() =>
        expect(rootState).toMatchObject({ active: true, busy: false, error: '', guest: false }),
      )
      if (root.data.routeName === 'discover')
        expect(rootState.model).toMatchObject({ state: next.state })
      if (root.data.routeName === 'catalog') {
        for (const value of ['teacher', 'resource', 'review', 'course']) {
          await root.perform('category', { value })
          expect(rootState.error).toBe('')
          expect(rootState.form).toMatchObject({ kind: value })
        }
        subjectCode = (rootState.model as { items: { short_code: string }[] }).items[0].short_code
      }
      if (route === 'subject') {
        expect(rootState.model).toMatchObject({
          section: 'overview',
          subject: { short_code: subjectCode },
        })
        for (const value of ['reviews', 'resources', 'links']) {
          await root.perform('section', { value })
          expect(rootState.error).toBe('')
          expect(rootState.model).toMatchObject({ section: value })
        }
      }
      if (route === 'editor') {
        expect(rootState.model).toMatchObject({ picker: true, items: expect.any(Array) })
      }
      if (route === 'notifications') {
        expect(rootState.model).toMatchObject({
          boxes: ['', 'interaction', 'review', 'verification', 'system'],
        })
      }
      if (route === 'developerApps') {
        const view = (root as typeof root & Binding).context!
        const name = 'Integration study calendar'
        await root.perform('createApp')
        view.fill({ name, clientType: 'public', redirects: 'https://calendar.example.org/sign-in' })
        await root.perform('saveApp')
        expect(rootState.error).toBe('')
        const app = (await api().GET('/api/v1/me/developer-apps')).data!.items.find((a) => a.name === name)!
        expect(app.client_type).toBe('public')
        expect(rootState.model).toMatchObject({ items: [expect.objectContaining({ id: app.id })] })
        await root.perform('editApp', { id: app.id })
        view.fill({ description: 'Updated from a Mini Program' })
        await root.perform('saveApp')
        expect(rootState.error).toBe('')
        expect((await api().GET('/api/v1/me/developer-apps')).data!.items[0].description).toBe('Updated from a Mini Program')
        await root.perform('revokeApp', { id: app.id })
        expect(rootState.error).toBe('')
        expect(rootState.model).toMatchObject({ items: [expect.objectContaining({ state: 'revoked' })] })
      }
      if (route === 'settings') {
        expect(rootState.model).toMatchObject({
          account: expect.arrayContaining([expect.objectContaining({ value: 'profile' })]),
        })
      }
      if (root.data.routeName === 'feed') {
        await root.perform('filter', { section: 'groups' })
        expect(rootState.error).toBe('')
        expect(rootState.form).toMatchObject({ section: 'groups' })
      }
      root.onHide()
      root.onUnload()
    }
    // A new publication during an upload invalidates confirmation but keeps the file.
    register.mockClear()
    await import('../subpackages/resources/upload')
    const state: Record<string, unknown> = {}
    const page = Object.assign(register.mock.calls[0][0], {
      query: {},
      busy: false,
      setData(patch: Record<string, unknown>) {
        Object.assign(state, patch)
      },
    })
    page.onLoad({ school: 'east' })
    page.onShow()
    await vi.waitFor(() =>
      expect(state).toMatchObject({
        busy: false,
        model: { license: { version: 'v1' } },
      }),
    )
    const model = state.model as { categories: { value: string }[]; courses: { value: string }[] }
    function change(field: string, value: string | boolean) {
      const target = { id: field, dataset: { field }, offsetTop: 0, offsetLeft: 0 }
      page.change({
        type: 'change',
        timeStamp: 0,
        target,
        currentTarget: target,
        detail: { value },
      })
    }
    change('title', 'Mini Program original')
    change('course', model.courses[0].value)
    change('category', model.categories[0].value)
    await page.perform('choose')
    expect(chunks).toEqual([block, 7])
    change('accepted', true)
    const digest = await publish('upload-license', 'v2')
    await page.perform('submit')
    expect(state).toMatchObject({
      flags: { accepted: false },
      model: { license: { version: 'v2', digest }, files: ['notes.txt'] },
    })
    await page.perform('submit')
    expect(bridge.navigateBack).not.toHaveBeenCalled()
    change('accepted', true)
    await page.perform('submit')
    expect(state.error).toBe('')
    expect(bridge.navigateBack).toHaveBeenCalledOnce()
    page.onUnload()
    // Exercise member-only reads independently of public visibility.
    const { myResource } = await import('../subpackages/resources/owner')
    const mine = (await api().GET('/api/v1/me/resources')).data!.items.find(
      (item) => item.version.title === 'Mini Program original',
    )!
    expect(await myResource(mine.short_code)).toMatchObject({
      id: mine.id,
      mine: true,
      version: { access: 'public', upload_license_version: 'v2', upload_license_digest: digest },
    })
    const ticket = (
      await api().POST('/api/v1/feedback/tickets', {
        params: mutation(),
        body: { category: 'suggestion', subject: 'New class', body: 'Synthetic feedback' },
      })
    ).data!
    const ticketPath = { id: ticket.id }
    await api().POST('/api/v1/me/feedback/tickets/{id}/messages', {
      params: { path: ticketPath, ...mutation() },
      body: { body: 'Follow-up' },
    })
    const detail = await api().GET('/api/v1/me/feedback/tickets/{id}', {
      params: { path: ticketPath },
    })
    expect(detail.data?.messages).toHaveLength(2)
    const school = { school: 'east' }
    const teacher = (
      await api().GET('/api/v1/schools/{school}/teachers', { params: { path: school } })
    ).data!.items[0]!
    const mentor = (
      await api().POST('/api/v1/schools/{school}/reviews', {
        params: { path: school, ...mutation() },
        body: {
          target_kind: 'teacher',
          target_id: teacher.id,
          kind: 'mentor',
          body: 'Supervision',
        },
      })
    ).data!
    const reviewPath = { short_code: mentor.short_code }
    const withdraw = await api().POST('/api/v1/reviews/{short_code}/actions', {
      params: { path: reviewPath, ...mutation() },
      body: { action: 'withdraw', expected_revision: mentor.revision },
    })
    expect(withdraw.data?.state).toBe('withdrawn')
    const saved = await api().POST('/api/v1/reviews/{short_code}/actions', {
      params: { path: reviewPath, ...mutation() },
      body: {
        action: 'save_withdrawn',
        expected_revision: withdraw.data!.revision,
        input: { body: 'Updated supervision' },
      },
    })
    const own = await api().GET('/api/v1/me/reviews/{id}', { params: { path: { id: mentor.id } } })
    expect(own.data).toMatchObject({
      mine: true,
      state: 'withdrawn',
      body: 'Updated supervision',
      kind: 'mentor',
    })
    const republished = await api().POST('/api/v1/reviews/{short_code}/actions', {
      params: { path: reviewPath, ...mutation() },
      body: { action: 'republish', expected_revision: saved.data!.revision },
    })
    expect(['pending', 'published']).toContain(republished.data?.state)
    const course = (
      await api().GET('/api/v1/schools/{school}/courses', { params: { path: school } })
    ).data!.items[0]!
    await api().POST('/api/v1/schools/{school}/courses/{short_code}/visit', {
      params: { path: { ...school, short_code: course.short_code }, ...mutation() },
    })
    expect((await api().GET('/api/v1/me/recent-courses')).data?.[0]?.course_id).toBe(course.id)
    await api().DELETE('/api/v1/me/recent-courses')
    expect((await api().GET('/api/v1/me/recent-courses')).data ?? []).toHaveLength(0)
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
    const task = (
      await admin.api().GET('/api/v1/admin/moderation/tasks', {
        params: { query: { school: 'east', state: 'waiting', target_id: post.id } },
      })
    ).data!.items[0]
    const result = await admin.api().POST('/api/v1/admin/moderation/tasks/{id}/decisions', {
      params: { path: { id: task.id }, ...mutation() },
      body: { action: 'approve', expected_revision: task.revision, reason: 'Test approval' },
    })
    expect(result.data?.target_state).toBe('published')
    // A member started a draft before a different editor added a new image.
    // Render that image from the unsaved text through the real draft route.
    await admin.api().PUT('/api/v1/admin/policies/{key}', {
      params: { path: { key: 'wiki.edit_mode' }, ...mutation() },
      body: { school: school.school, expected_revision: 0, value: 'trusted_publish' },
    })
    const section = await admin.api().POST('/api/v1/admin/schools/{school}/wiki/sections', {
      params: { path: school, ...mutation() },
      body: { slug: 'guide', names: { 'zh-CN': 'Guide' }, reason: 'Fixture' },
    })
    const created = (await admin.api().POST('/api/v1/schools/{school}/wiki/pages', {
      params: { path: school, ...mutation() },
      body: { section_id: section.data!.id, title: 'Guide', markdown: 'Initial text', summary: 'First' },
    })).data!
    const wikiPath = { ...school, short_code: created.page.short_code }
    const submit = '/api/v1/schools/{school}/wiki/pages/{short_code}/submissions'
    const first = (await admin.api().POST(submit, {
      params: { path: wikiPath, ...mutation() },
      body: {
        draft_id: created.draft.id, expected_draft_revision: created.draft.revision,
        expected_page_revision: created.page.revision, base_revision_id: null,
      },
    })).data!
    expect(first.state).toBe('published')
    const draft = (await api().POST('/api/v1/schools/{school}/wiki/pages/{short_code}/drafts', {
      params: { path: wikiPath, ...mutation() },
    })).data!
    const image = png()
    const upload = await admin.api().POST('/api/v1/media/uploads', {
      params: { query: school, ...mutation() },
      body: { purpose: 'wiki_image', filename: 'guide.png', declared_size: image.byteLength },
    })
    const asset = (await admin.upload({
      id: upload.data!.id, file: image, offset: 0, signal: new AbortController().signal, progress: vi.fn(),
    })).asset_id!
    const markdown = '![picture](wiki-asset://' + asset + ')'
    const update = await admin.api().POST(submit, {
      params: { path: wikiPath, ...mutation() },
      body: {
        title: 'Guide', markdown, summary: 'Image', base_revision_id: first.revision_id!,
        expected_page_revision: first.page_revision,
      },
    })
    expect(update.data?.state).toBe('published')
    const { canvas, drawImage, bridge: rendering } = canvasBridge()
    Object.assign(bridge, rendering)
    vi.stubGlobal('WXWebAssembly', { instantiate: instantiateWiki })
    const requests = vi.spyOn(bridge, 'request')
    await import('../subpackages/wiki/wikiEditor')
    const wiki: Binding & ReturnType<typeof screen> = Object.assign(register.mock.lastCall![0], {
      query: {}, busy: false,
      setData(_patch: Record<string, unknown>, rendered?: () => void) { rendered?.() },
    })
    wiki.onLoad({ school: school.school, code: wikiPath.short_code })
    wiki.onShow()
    await vi.waitFor(() => expect(wiki.model?.conflict).toBe(true))
    await wiki.perform('input', { value: markdown, cursor: String(markdown.length) })
    await wiki.perform('preview')
    await vi.waitFor(() => expect(drawImage).toHaveBeenCalledOnce())
    expect(requests.mock.calls.some(([r]) => r.url.endsWith('/me/drafts/' + draft.id + '/images/' + asset))).toBe(true)
    expect(rendering.downloadFile).not.toHaveBeenCalled()
    wiki.onUnload()
    expect(canvas.width).toBe(0)
    requests.mockRestore()
    // Confirm against the real server clock after the rest of the fixture has run.
    await new Promise((resolve) =>
      setTimeout(resolve, Math.max(0, Date.parse(attempt.available_at!) - Date.now() + 50)),
    )
    const confirmed = await api().PUT('/api/v1/legal/reading/{slug}/confirm', { params, body })
    expect(confirmed.data).toMatchObject({ confirmed: true, version, digest: guide.digest })
    const current = (await api().GET('/api/v1/auth/sessions')).data!.find((s) => s.current)!
    await device(otherToken)
      .api()
      .DELETE('/api/v1/auth/sessions/{id}', { params: { path: { id: current.id } } })
    await expect(recheck()).rejects.toMatchObject({ status: 401 })
    expect(session.principal).toBeUndefined()
    expect(http.cache.size).toBe(0)
    expect(session.refresh).toBe('')
    expect(session.unreadCount).toBe(0)
  } finally {
    child.stdin.end()
    vi.unstubAllGlobals()
    vi.unstubAllEnvs()
    expect((await exit)[0]).toBe(0)
  }
}, 90000)
