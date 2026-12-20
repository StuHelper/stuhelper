// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime, useSession } from '@stuhelper/vue-core'
import { useProfileEditor } from './account/api'
import { useReviewDraft } from './academic/reviewDraft'

it('reuses a lost draft creation receipt without duplicating the draft', async () => {
  const drafts = new Set<string>()
  let attempt = 0
  vi.stubGlobal('fetch', async (r: Request) => {
    if (r.method === 'GET') return Response.json({ terms: [], teachers: [] })
    const key = r.headers.get('Idempotency-Key')
    if (!key) throw new Error('missing key')
    drafts.add(key)
    if (++attempt === 1) throw new TypeError('response lost')
    if (attempt === 2) return Response.json({}, { status: 503 })
    return Response.json({ id: 'only', revision: 1 })
  })
  let editor!: ReturnType<typeof useReviewDraft>
  const page = defineComponent(() => {
    editor = useReviewDraft(
      { kind: 'reply', targetId: 'course', schoolId: 'east' },
      vi.fn(),
      vi.fn(),
    )
    return () => h('div')
  })
  const app = createShell(
    defineComponent(() => () => h(RouterView)),
    [{ path: '/:pathMatch(.*)*', component: page, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app.mount(document.createElement('div'))
    await vi.waitFor(() => expect(editor).toBeDefined())
    editor.body.value = 'Draft'
    for (let i = 1; i <= 3; i++) {
      editor.submit(true)
      await vi.waitFor(() => {
        expect(attempt).toBe(i)
        expect(editor.write.isPending.value).toBe(false)
      })
    }
    expect(editor.draftId.value).toBe('only')
    expect(drafts.size).toBe(1)
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('keeps same-principal edits but erases the profile if a subsequent recheck fails', async () => {
  let offline = false
  let probes = 0
  vi.stubGlobal('fetch', async (r: Request) => {
    if (r.url.endsWith('/session')) {
      probes++
      if (offline) throw new TypeError('offline')
      return Response.json({ id: 'one' })
    }
    if (r.url.endsWith('/profile/me')) return Response.json({ username: 'first', bio: 'private' })
    return Response.json({}, { status: 403 })
  })
  let rt!: ReturnType<typeof useRuntime>
  let editor!: ReturnType<typeof useProfileEditor>
  const page = defineComponent(() => {
    rt = useRuntime()
    useSession()
    editor = useProfileEditor()
    return () => h('div')
  })
  const app = createShell(
    page,
    [{ path: '/', component: page, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app.mount(document.createElement('div'))
    await vi.waitFor(() => expect(editor.draft.bio).toBe('private'))
    editor.draft.bio = 'unsaved'
    await expect(rt.http.api().GET('/api/v1/admin/policies')).rejects.toThrow()
    await vi.waitFor(() => expect(probes).toBe(2))
    expect(editor.draft.bio).toBe('unsaved')
    offline = true
    await expect(rt.http.api().GET('/api/v1/admin/policies')).rejects.toThrow()
    await vi.waitFor(() => expect(editor.activeProfile.value).toBeUndefined())
    expect(editor.draft.bio).toBe('')
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
