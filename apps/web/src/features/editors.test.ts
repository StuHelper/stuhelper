// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime, useSession } from '@stuhelper/vue-core'
import { useProfileEditor } from './account/api'
import { useDrafts, useMyVotes } from './academic/api'
import { useReviewDraft } from './academic/reviewDraft'

it('reuses a lost draft creation receipt without duplicating the draft', async () => {
  const drafts = new Set<string>()
  let attempt = 0
  vi.stubGlobal('fetch', async (r: Request) => {
    if (r.url.endsWith('/me/review-drafts/only')) {
      return Response.json({ id: 'only', revision: 2, payload: { body: 'new version' } })
    }
    if (r.method === 'GET') return Response.json({ terms: [], teachers: [], term_teacher_ids: {} })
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
    await editor.loadLatest()
    expect(editor.latest.value?.payload.body).toBe('new version')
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

it('unlocks a canceled publication but keeps a lost receipt available for retry', async () => {
  const keys: string[] = []
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.method === 'GET') return Response.json({ terms: [], teachers: [], term_teacher_ids: {} })
    keys.push(req.headers.get('Idempotency-Key')!)
    if (keys.length === 1) throw new DOMException('Canceled', 'AbortError')
    throw new TypeError('response lost')
  })
  let editor!: ReturnType<typeof useReviewDraft>
  const page = defineComponent(() => {
    editor = useReviewDraft(
      { kind: 'reply', targetId: 'course', schoolId: 'east', rootCode: '1234567890' },
      vi.fn(),
      vi.fn(),
    )
    return () => h('div')
  })
  const app = createShell(
    defineComponent(() => () => h(RouterView)),
    [{ path: '/', component: page, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app.mount(document.createElement('div'))
    await vi.waitFor(() => expect(editor).toBeDefined())
    editor.body.value = 'Reply'
    editor.submit(false)
    await vi.waitFor(() => expect(editor.write.error.value).toMatchObject({ name: 'AbortError' }))
    expect(editor.uncertain.value).toBe(false)
    expect(editor.locked.value).toBe(false)
    editor.submit(false)
    await vi.waitFor(() => expect(editor.uncertain.value).toBe(true))
    expect(keys[0]).toBeTruthy()
    expect(keys[1]).not.toBe(keys[0])
    expect(editor.locked.value).toBe(true)
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('keeps separate next-page cursors for personal votes and drafts', async () => {
  let votes!: ReturnType<typeof useMyVotes>
  let drafts!: ReturnType<typeof useDrafts>
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    const kind = url.pathname.split('-').at(-1)
    const cursor = url.searchParams.get('cursor')
    if (!cursor) return Response.json({ items: [], next_cursor: kind })
    if (kind !== cursor) throw new Error('crossed cursor')
    return Response.json({ items: [{ id: kind, review_id: kind }] })
  })
  const root = defineComponent(() => {
    votes = useMyVotes()
    drafts = useDrafts()
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  try {
    app.mount(document.createElement('div'))
    await vi.waitFor(() => expect(votes.hasNextPage.value && drafts.hasNextPage.value).toBe(true))
    await Promise.all([votes.fetchNextPage(), drafts.fetchNextPage()])
    expect(votes.data.value?.pages[1].items[0].review_id).toBe('votes')
    expect(drafts.data.value?.pages[1].items[0].id).toBe('drafts')
    expect(votes.hasNextPage.value || drafts.hasNextPage.value).toBe(false)
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('retains canonical teachers after saving and keeping local draft text on a conflict', async () => {
  const requests: string[][] = []
  let editor!: ReturnType<typeof useReviewDraft>
  vi.stubGlobal('fetch', async (request: Request) => {
    if (request.url.endsWith('/me/review-drafts/only') && request.method === 'GET') {
      return Response.json({
        id: 'only',
        revision: 3,
        payload: { body: 'remote', teacher_ids: ['third'] },
      })
    }
    if (request.method === 'GET') return Response.json({ terms: [], teachers: [], term_teacher_ids: {} })
    const body = await request.json()
    requests.push(body.payload.teacher_ids)
    if (requests.length === 2) return new Response(null, { status: 409 })
    return Response.json({
      id: 'only',
      revision: requests.length + 1,
      payload: { ...body.payload, teacher_ids: [requests.length === 1 ? 'second' : 'third'] },
    })
  })
  const page = defineComponent(() => {
    editor = useReviewDraft(
      { kind: 'course', targetId: 'course', schoolId: 'east', initialTeacherIds: ['first'] },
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
    editor.submit(true)
    await vi.waitFor(() => expect(editor.teachers.value).toEqual(['second']))
    editor.body.value = 'local'
    editor.submit(true)
    await vi.waitFor(() => expect(editor.error.value).toBe('conflict'))
    await editor.loadLatest()
    editor.keepMine()
    expect(editor.teachers.value).toEqual(['third'])
    expect(editor.body.value).toBe('local')
    editor.submit(true)
    await vi.waitFor(() => expect(requests).toEqual([['first'], ['second'], ['third']]))
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('preserves intentional local teacher changes and clears across 409 conflicts on keepMine', async () => {
  const requests: string[][] = []
  let editor!: ReturnType<typeof useReviewDraft>
  vi.stubGlobal('fetch', async (request: Request) => {
    if (request.url.endsWith('/me/review-drafts/only') && request.method === 'GET') {
      return Response.json({
        id: 'only',
        revision: 3,
        payload: { body: 'remote text', teacher_ids: ['teacher-A'] },
      })
    }
    if (request.method === 'GET') return Response.json({ terms: [], teachers: [], term_teacher_ids: {} })
    const body = await request.json()
    requests.push(body.payload.teacher_ids)
    if (requests.length === 1 || requests.length === 3) return new Response(null, { status: 409 })
    return Response.json({
      id: 'only',
      revision: requests.length + 3,
      payload: { ...body.payload, teacher_ids: body.payload.teacher_ids },
    })
  })
  const page = defineComponent(() => {
    editor = useReviewDraft(
      {
        kind: 'course',
        targetId: 'course',
        schoolId: 'east',
        draft: {
          id: 'only',
          kind: 'course',
          target_kind: 'course',
          target_id: 'course',
          target_name: 'Course',
          school: 'east',
          revision: 2,
          withdrawn: false,
          payload: { body: 'initial', teacher_ids: ['teacher-A'] },
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
          expires_at: '2099-01-01T00:00:00Z',
        },
      },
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
    // User intentionally switches teacher A -> B while another tab edits text.
    editor.teachers.value = ['teacher-B']
    editor.body.value = 'my local text'
    editor.submit(true)
    await vi.waitFor(() => expect(editor.error.value).toBe('conflict'))
    await editor.loadLatest()
    editor.keepMine()
    expect(editor.teachers.value).toEqual(['teacher-B'])
    expect(editor.body.value).toBe('my local text')
    editor.submit(true)
    await vi.waitFor(() => expect(requests).toEqual([['teacher-B'], ['teacher-B']]))

    // User intentionally clears teachers -> [] and hits another 409.
    editor.teachers.value = []
    editor.submit(true)
    await vi.waitFor(() => expect(editor.error.value).toBe('conflict'))
    await editor.loadLatest()
    editor.keepMine()
    expect(editor.teachers.value).toEqual([])
    editor.submit(true)
    await vi.waitFor(() => expect(requests).toEqual([['teacher-B'], ['teacher-B'], [], []]))
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('publishes mentor reviews without course fields or an assessment placeholder', async () => {
  const writes: unknown[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    if (request.method === 'GET') return Response.json({ terms: [], teachers: [], term_teacher_ids: {}, eligible: true })
    writes.push(await request.json())
    return Response.json({ id: 'review', state: 'published' })
  })
  let editor!: ReturnType<typeof useReviewDraft>
  const page = defineComponent(() => {
    editor = useReviewDraft({ kind: 'mentor', targetId: 'teacher', schoolId: 'east' }, vi.fn(), vi.fn())
    return () => h('div')
  })
  const app = createShell(defineComponent(() => () => h(RouterView)),
    [{ path: '/:pathMatch(.*)*', component: page, meta: { title: 'common.home' } }],
    { 'zh-CN': {} }, {})
  try {
    app.mount(document.createElement('div'))
    await vi.waitFor(() => expect(editor).toBeDefined())
    editor.title.value = 'Guidance'
    editor.body.value = 'Research meetings'
    await vi.waitFor(() => expect(editor.canPublish.value).toBe(true))
    editor.submit(false)
    await vi.waitFor(() => expect(writes).toEqual([{
      kind: 'mentor', target_kind: 'teacher', target_id: 'teacher', title: 'Guidance',
      body: 'Research meetings', signed: false,
    }]))
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
