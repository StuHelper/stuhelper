// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref, watch } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { purgeQueryCache } from '@stuhelper/client-core'
import {
  createShell,
  useCapabilities,
  useRuntime,
  useScopedPages,
  useScopedQuery,
} from '@stuhelper/vue-core'
import { deferred } from '../../../../../packages/test-utils/deferred'
import { useActiveSchool } from '../school'
import { useVisibleContent } from './visibleContent'
import { useUploadSession } from './upload'

let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
  vi.unstubAllGlobals()
  localStorage.clear()
  history.replaceState({}, '', '/')
})

function mount<T>(setup: () => T) {
  let rt!: ReturnType<typeof useRuntime>
  let result!: T
  const root = defineComponent(() => {
    rt = useRuntime()
    result = setup()
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  app.mount(document.createElement('div'))
  unmount = () => app.unmount()
  return { rt, result }
}

it('resolves the preferred school once without re-keying startup queries or losing the selection', async () => {
  const requests: Request[] = []
  const capabilities = deferred<Response>()
  vi.stubGlobal('fetch', async (req: Request) => {
    requests.push(req)
    if (req.url.endsWith('/capabilities')) return capabilities.promise
    if (req.url.endsWith('/profile/me')) return Response.json({ preferred_school: 'west' })
    return Response.json([{ slug: 'east' }, { slug: 'west' }])
  })
  const seen: (string | undefined)[] = []
  const { rt, result } = mount(() => {
    const { school, schools, profile } = useActiveSchool()
    const caps = useCapabilities()
    watch(school, (s) => seen.push(s?.slug), { flush: 'sync' })
    return [schools, profile, caps]
  })
  const keys = result.map((q) => q.queryKey.value)
  await vi.waitFor(() => expect(rt.activeSchool.value).toBe('west'))
  expect(rt.school.value).toBe('')
  expect(rt.scope().school).toBe('west')
  capabilities.resolve(Response.json({ enabled: [] }))
  await vi.waitFor(() => expect(rt.client.isFetching()).toBe(0))
  expect(seen).toEqual(['west'])
  expect(result.map((q) => q.queryKey.value)).toEqual(keys)
  expect(requests.map((r) => new URL(r.url).pathname).sort()).toEqual([
    '/api/v1/profile/me',
    '/api/v1/schools',
    '/api/v1/system/capabilities',
  ])
  expect(requests.some((r) => r.signal.aborted)).toBe(false)
})

it('keeps a validated school through a same-session purge and drops it on a school change', async () => {
  const profile = deferred<Response>()
  let reads = 0
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.url.endsWith('/profile/me'))
      return ++reads === 1 ? Response.json({ preferred_school: 'west' }) : profile.promise
    return Response.json([{ slug: 'east' }, { slug: 'west' }])
  })
  const seen: (string | undefined)[] = []
  const { rt, result } = mount(() => {
    const active = useActiveSchool()
    watch(() => active.school.value?.slug, (slug) => seen.push(slug), { flush: 'sync' })
    return active
  })
  await vi.waitFor(() => expect(result.school.value?.slug).toBe('west'))
  purgeQueryCache(rt.client.getQueryCache(), 403)
  const pending = result.profile.refetch()
  await result.schools.refetch()
  expect(seen).toEqual(['west'])
  profile.resolve(Response.json({ preferred_school: 'west' }))
  await pending
  expect(seen).toEqual(['west'])
  await rt.router.replace('/?school=east')
  await vi.waitFor(() => expect(result.school.value?.slug).toBe('east'))
  expect(rt.activeSchool.value).toBe('east')
})

it('hides purged content on revocation and reloads it in the same session', async () => {
  const load = vi.fn().mockResolvedValueOnce('private').mockResolvedValueOnce('public')
  const { rt, result } = mount(() => useVisibleContent(useScopedQuery('detail', load)))
  await vi.waitFor(() => expect(result.value).toBe('private'))
  purgeQueryCache(rt.client.getQueryCache())
  await nextTick()
  expect(result.value).toBe('private')
  rt.http.revokeBinaries()
  expect(result.value).toBeUndefined()
  await vi.waitFor(() => expect(result.value).toBe('public'))
  expect(load).toHaveBeenCalledTimes(2)
})

it.each(['logout', 'unmount'])('skips the queued content reload on %s', async (action) => {
  const refetch = vi.fn()
  const { rt, result } = mount(() =>
    useVisibleContent({
      data: ref('private'),
      isSuccess: ref(true),
      refetch,
    }),
  )
  if (action === 'logout') rt.clearSession(false)
  else {
    rt.http.revokeBinaries()
    unmount?.()
    unmount = undefined
  }
  expect(result.value).toBeUndefined()
  await nextTick()
  expect(refetch).not.toHaveBeenCalled()
})

it.each(['cancel', 'unmount', 'finalized', 'logout'])(
  'cleans up a late upload receipt exactly once when appropriate on %s',
  async (action) => {
    const started = deferred<void>()
    const response = deferred<Response>()
    const deletes: string[] = []
    vi.stubGlobal('fetch', async (req: Request) => {
      if (req.method === 'POST') {
        started.resolve()
        return response.promise
      }
      if (req.method === 'DELETE') deletes.push(new URL(req.url).pathname)
      return new Response(null, { status: 204 })
    })
    const { rt, result } = mount(useUploadSession)
    result.start()
    const upload = result.upload(
      'east',
      new File(['x'], 'test.txt'),
      { purpose: 'resource_file', filename: 'test.txt', declared_size: 1 },
      vi.fn(),
    )
    await started.promise
    if (action === 'logout') rt.clearSession(false)
    else if (action === 'unmount') {
      unmount?.()
      unmount = undefined
    } else result.cancel()
    response.resolve(
      Response.json({
        id: 'late',
        uploaded_bytes: 0,
        asset_id: action === 'finalized' ? 'done' : undefined,
      }),
    )
    await expect(upload).rejects.toMatchObject({ name: 'AbortError' })
    result.cancel()
    expect(deletes).toEqual(
      action === 'cancel' || action === 'unmount' ? ['/api/v1/media/uploads/late'] : [],
    )
  },
)

it('restores and re-arms unchanged public content after a direct privileges refresh', async () => {
  const load = vi.fn(async () => ({ body: 'same' }))
  const { rt, result } = mount(() => useVisibleContent(useScopedQuery('detail', load)))
  await vi.waitFor(() => expect(result.value?.body).toBe('same'))
  rt.http.revokeBinaries()
  expect(result.value).toBeUndefined()
  await vi.waitFor(() => expect(result.value?.body).toBe('same'))
  expect(load).toHaveBeenCalledTimes(2)
  rt.clearSession(false)
  expect(result.value).toBeUndefined()
})

it('waits for a school before reloading a dependent feed on revocation', async () => {
  const schools = deferred<Response>()
  let reads = 0
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.url.endsWith('/profile/me')) return Response.json({ preferred_school: 'east' })
    return ++reads === 1 ? Response.json([{ slug: 'east' }]) : schools.promise
  })
  const slugs: (string | undefined)[] = []
  const { rt, result } = mount(() => {
    const { school } = useActiveSchool()
    const feed = useScopedPages({
      name: 'feed',
      enabled: () => !!school.value,
      args: () => school.value?.slug,
      load: async () => {
        slugs.push(school.value?.slug)
        return { items: ['post'], next_cursor: '' }
      },
    })
    return useVisibleContent(feed)
  })
  await vi.waitFor(() => expect(result.value).toBeDefined())
  purgeQueryCache(rt.client.getQueryCache())
  await nextTick()
  rt.http.revokeBinaries()
  expect(result.value).toBeUndefined()
  await vi.waitFor(() => expect(reads).toBe(2))
  schools.resolve(Response.json([{ slug: 'east' }]))
  await vi.waitFor(() => expect(result.value).toBeDefined())
  expect(slugs).toEqual(['east', 'east'])
})

it.each([403, 404])(
  'surfaces %i instead of restoring restricted content after revocation',
  async (status) => {
    const denied = deferred<Response>()
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(Response.json([{ slug: 'restricted' }]))
      .mockReturnValueOnce(denied.promise)
    vi.stubGlobal('fetch', fetch)
    const { rt, result } = mount(() => {
      const query = useScopedQuery(
        'detail',
        async (api) => (await api().GET('/api/v1/schools')).data!,
      )
      return { visible: useVisibleContent(query), error: query.error }
    })
    await vi.waitFor(() => expect(result.visible.value).toBeDefined())
    rt.http.revokeBinaries()
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
    expect(result.visible.value).toBeUndefined()
    denied.resolve(Response.json({ code: status === 403 ? 'forbidden' : 'not_found' }, { status }))
    await vi.waitFor(() => expect(result.error.value).toMatchObject({ status }))
    expect(result.visible.value).toBeUndefined()
    expect(fetch).toHaveBeenCalledTimes(2)
  },
)

it('stays fail-closed when a query settles right before revokeBinaries in the same turn', async () => {
  const first = deferred<string>()
  const second = deferred<string>()
  let calls = 0
  const load = vi.fn(() => (++calls === 1 ? first.promise : second.promise))
  const { rt, result } = mount(() => useVisibleContent(useScopedQuery('detail', load)))
  await vi.waitFor(() => expect(calls).toBe(1))
  first.resolve('stale')
  await Promise.resolve()
  rt.http.revokeBinaries()
  expect(result.value).toBeUndefined()
  await vi.waitFor(() => expect(calls).toBe(2))
  expect(result.value).toBeUndefined()
  second.resolve('fresh')
  await vi.waitFor(() => expect(result.value).toBe('fresh'))
})

it('never flashes cached dependent feed items on direct revocation while post-revocation fetch is pending 403', async () => {
  const schoolsSecond = deferred<Response>()
  const feedSecond = deferred<Response>()
  let schoolReads = 0
  let feedReads = 0
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.url.endsWith('/profile/me')) return Response.json({ preferred_school: 'east' })
    if (req.url.endsWith('/schools'))
      return ++schoolReads === 1 ? Response.json([{ slug: 'east' }]) : schoolsSecond.promise
    return ++feedReads === 1
      ? Response.json({ items: [{ id: 'old-post' }], next_cursor: '' })
      : feedSecond.promise
  })
  const observed: (string | undefined)[] = []
  const { rt, result } = mount(() => {
    const { school } = useActiveSchool()
    const feed = useScopedPages({
      name: 'feed',
      enabled: () => !!school.value,
      args: () => school.value?.slug,
      load: async (api) =>
        (await api().GET('/api/v1/schools/{school}/community/posts', {
          params: { path: { school: school.value!.slug } },
        })).data!,
    })
    const visible = useVisibleContent(feed)
    watch(
      visible,
      (v) => observed.push((v?.pages[0]?.items[0] as { id?: string } | undefined)?.id),
      { flush: 'sync' },
    )
    return { visible, error: feed.error }
  })
  await vi.waitFor(() => expect(result.visible.value).toBeDefined())
  observed.length = 0
  rt.http.revokeBinaries()
  expect(result.visible.value).toBeUndefined()
  await vi.waitFor(() => expect(schoolReads).toBe(2))
  schoolsSecond.resolve(Response.json([{ slug: 'east' }]))
  await vi.waitFor(() => expect(feedReads).toBe(2))
  expect(result.visible.value).toBeUndefined()
  expect(observed.every((id) => id === undefined)).toBe(true)
  feedSecond.resolve(Response.json({ code: 'forbidden' }, { status: 403 }))
  await vi.waitFor(() => expect(result.error.value).toMatchObject({ status: 403 }))
  expect(result.visible.value).toBeUndefined()
  expect(observed.every((id) => id === undefined)).toBe(true)
})

it('handles overlapping revocations while a post-revocation refetch is still in flight', async () => {
  const second = deferred<string>()
  const third = deferred<string>()
  let calls = 0
  const load = vi.fn(() => {
    calls++
    if (calls === 1) return Promise.resolve('v1')
    if (calls === 2) return second.promise
    return third.promise
  })
  const { rt, result } = mount(() => useVisibleContent(useScopedQuery('detail', load)))
  await vi.waitFor(() => expect(result.value).toBe('v1'))
  rt.http.revokeBinaries()
  await vi.waitFor(() => expect(calls).toBe(2))
  rt.http.revokeBinaries()
  second.resolve('v2-stale')
  await vi.waitFor(() => expect(calls).toBe(3))
  expect(result.value).toBeUndefined()
  third.resolve('v3-fresh')
  await vi.waitFor(() => expect(result.value).toBe('v3-fresh'))
})

it('does not treat an unflushed pre-revocation refetch as post-revocation on revokeBinaries', async () => {
  const second = deferred<string>()
  const third = deferred<string>()
  let calls = 0
  const load = vi.fn(() => {
    calls++
    if (calls === 1) return Promise.resolve('v1-initial')
    if (calls === 2) return second.promise
    return third.promise
  })
  const observed: (string | undefined)[] = []
  const { rt, result } = mount(() => {
    const query = useScopedQuery('detail', load)
    const visible = useVisibleContent(query)
    watch(visible, (v) => observed.push(v), { flush: 'sync' })
    return { query, visible }
  })
  await vi.waitFor(() => expect(result.visible.value).toBe('v1-initial'))
  observed.length = 0
  // Start a pre-revocation refetch and revoke synchronously before Vue flushes.
  void result.query.refetch()
  rt.http.revokeBinaries()
  expect(result.visible.value).toBeUndefined()
  await vi.waitFor(() => expect(calls).toBe(3))
  second.resolve('v2-stale-private')
  await nextTick()
  expect(result.visible.value).toBeUndefined()
  expect(observed.every((v) => v === undefined)).toBe(true)
  third.resolve('v3-public')
  await vi.waitFor(() => expect(result.visible.value).toBe('v3-public'))
})

it('recovers instead of hanging when confirmSession shrinks privileges in the same turn as refetch', async () => {
  const second = deferred<string>()
  const third = deferred<string>()
  let calls = 0
  const load = vi.fn(() => {
    calls++
    if (calls === 1) return Promise.resolve('v1-admin')
    if (calls === 2) return second.promise
    return third.promise
  })
  const user = {
    id: 'u1',
    username: 'demo',
    display_name: 'Demo',
    permissions: ['resources.moderate'],
    grants: [],
    is_super_admin: true,
    consent_required: false,
    closure_effective_at: null,
  }
  const { rt, result } = mount(() => {
    const runtime = useRuntime()
    runtime.confirmSession(user, runtime.csrf())
    const query = useScopedQuery('detail', load)
    return { query, visible: useVisibleContent(query) }
  })
  await vi.waitFor(() => expect(result.visible.value).toBe('v1-admin'))
  void result.query.refetch()
  rt.confirmSession({ ...user, is_super_admin: false, permissions: [] }, rt.csrf())
  expect(result.visible.value).toBeUndefined()
  await vi.waitFor(() => expect(calls).toBe(3))
  second.resolve('v2-stale-admin')
  await nextTick()
  expect(result.visible.value).toBeUndefined()
  third.resolve('v3-member')
  await vi.waitFor(() => expect(result.visible.value).toBe('v3-member'))
  expect(result.query.isFetching.value).toBe(false)
})

it('stays fail-closed when a dependent query disables and re-enables mid post-revocation refetch', async () => {
  const second = deferred<{ items: string[]; next_cursor: string }>()
  const third = deferred<{ items: string[]; next_cursor: string }>()
  let calls = 0
  const enabled = ref(true)
  const observed: (string | undefined)[] = []
  const { rt, result } = mount(() => {
    const feed = useScopedPages({
      name: 'feed',
      enabled: () => enabled.value,
      args: () => 'east',
      load: async () => {
        calls++
        if (calls === 1) return { items: ['v1-private'], next_cursor: '' }
        if (calls === 2) return second.promise
        return third.promise
      },
    })
    const visible = useVisibleContent(feed)
    watch(visible, (v) => observed.push(v?.pages[0]?.items[0]), { flush: 'sync' })
    return visible
  })
  await vi.waitFor(() => expect(result.value?.pages[0]?.items[0]).toBe('v1-private'))
  observed.length = 0
  rt.http.revokeBinaries()
  await vi.waitFor(() => expect(calls).toBe(2))
  // Disable mid post-revocation refetch, then re-enable before fetch #3 finishes.
  enabled.value = false
  await nextTick()
  second.resolve({ items: ['v2-aborted'], next_cursor: '' })
  await nextTick()
  enabled.value = true
  await vi.waitFor(() => expect(calls).toBe(3))
  expect(result.value).toBeUndefined()
  expect(observed.every((item) => item === undefined)).toBe(true)
  third.resolve({ items: ['v3-public'], next_cursor: '' })
  await vi.waitFor(() => expect(result.value?.pages[0]?.items[0]).toBe('v3-public'))
})
