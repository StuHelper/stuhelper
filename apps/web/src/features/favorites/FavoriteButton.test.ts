// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { computed, defineComponent, h, nextTick, ref } from 'vue'
import { RouterView } from 'vue-router'
import { createShell, useRuntime, useScopedPages } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { provideAccess } from '../account/access'
import PagedState from '../../shared/ui/PagedState.vue'
import { provideFavorites } from './state'
import FavoriteButton from './FavoriteButton.vue'

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  localStorage.clear()
  history.replaceState({}, '', '/')
})

it('does not loop batched FavoriteButton queries on persistent 403 and supports manual retry & unrelated recovery', async () => {
  let favoritesCalls = 0
  let sessionCalls = 0
  let denyFavorites = true
  const user = {
    id: 'u1',
    username: 'member',
    display_name: 'Member',
    is_super_admin: false,
    permissions: [],
    grants: [],
    consent_required: false,
    closure_effective_at: null,
  }
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      sessionCalls++
      return Response.json(user, { headers: { 'Cache-Control': 'no-store' } })
    }
    if (url.pathname.endsWith('/system/capabilities')) {
      return Response.json({ enabled: ['favorites'] })
    }
    if (url.pathname.endsWith('/favorites/items')) {
      favoritesCalls++
      if (denyFavorites) return Response.json({ code: 'forbidden' }, { status: 403 })
      return Response.json({
        items: [{ id: 'i1', target_kind: 'course', target_id: 'c1', folder_id: 'f1' }],
      })
    }
    if (url.pathname.endsWith('/search')) {
      return Response.json({ code: 'forbidden' }, { status: 403 })
    }
    return Response.json({})
  })
  let rt!: ReturnType<typeof useRuntime>
  const Shell = defineComponent(() => {
    rt = useRuntime()
    provideAccess()
    provideFavorites()
    return () => h(RouterView)
  })
  const Page = defineComponent(() => () =>
    h('div', [
      h(FavoriteButton, { kind: 'course', id: 'c1' }),
      h(FavoriteButton, { kind: 'course', id: 'c2' }),
    ]),
  )
  const host = document.createElement('div')
  document.body.append(host)
    const zh = messages.initial['zh-CN']
  const app = createShell(
    Shell,
    [{ path: '/', component: Page, meta: { title: 'common.home' } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)

  // Both mounted FavoriteButtons batch into 1 request; persistent 403 triggers 1 session recheck and stops cleanly.
  await vi.waitFor(() => expect(host.querySelectorAll('button.favorite-button')).toHaveLength(2))
  await vi.waitFor(() => {
    const buttons = [...host.querySelectorAll<HTMLButtonElement>('button.favorite-button')]
    expect(buttons.every((b) => b.getAttribute('aria-label') === zh['common.retry'])).toBe(true)
  })
  await new Promise((r) => setTimeout(r, 30))
  expect(favoritesCalls).toBe(1)
  expect(sessionCalls).toBe(2)

  // Manual retry after 403 clears recovers the button cleanly.
  denyFavorites = false
  host.querySelectorAll<HTMLButtonElement>('button.favorite-button')[0]!.click()
  await vi.waitFor(() =>
    expect(
      host.querySelectorAll<HTMLButtonElement>('button.favorite-button')[0]!.getAttribute('aria-pressed'),
    ).toBe('true'),
  )
  expect(favoritesCalls).toBe(2)

  // Unrelated 403 on another API purges L1 and recovers previously loaded favorite buttons automatically.
  await expect(rt.http.api().GET('/api/v1/search', { params: { query: { q: 'x' } } })).rejects.toMatchObject({
    status: 403,
  })
  await vi.waitFor(() => expect(favoritesCalls).toBe(3))
  await vi.waitFor(() =>
    expect(
      host.querySelectorAll<HTMLButtonElement>('button.favorite-button')[0]!.getAttribute('aria-pressed'),
    ).toBe('true'),
  )
})

it('does not loop when a paged parent list purges, unmounts and remounts FavoriteButtons after a no-store 403', async () => {
  let favoritesCalls = 0
  let listCalls = 0
  let sessionCalls = 0
  let denyFavorites = true
  const user = {
    id: 'u1',
    username: 'member',
    display_name: 'Member',
    is_super_admin: false,
    permissions: [],
    grants: [],
    consent_required: false,
    closure_effective_at: null,
  }
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      sessionCalls++
      return Response.json(user, { headers: { 'Cache-Control': 'no-store' } })
    }
    if (url.pathname.endsWith('/system/capabilities')) {
      return Response.json({ enabled: ['favorites'] })
    }
    if (url.pathname.endsWith('/schools/east/resources')) {
      listCalls++
      return Response.json(
        { items: [{ id: 'r1' }, { id: 'r2' }], next_cursor: '' },
        { headers: { ETag: '"list-v1"', 'Cache-Control': 'private, no-cache' } },
      )
    }
    if (url.pathname.endsWith('/favorites/items')) {
      favoritesCalls++
      if (denyFavorites) {
        return Response.json(
          { code: 'forbidden' },
          { status: 403, headers: { 'Cache-Control': 'no-store' } },
        )
      }
      return Response.json({
        items: [{ id: 'i1', target_kind: 'resource', target_id: 'r1', folder_id: 'f1' }],
      })
    }
    return Response.json({})
  })
  const Shell = defineComponent(() => {
    provideAccess()
    provideFavorites()
    return () => h(RouterView)
  })
  const ListPage = defineComponent(() => {
    const list = useScopedPages<{ items: { id: string }[]; next_cursor?: string }>({
      name: 'browse-resources-test',
      args: () => 'east',
      load: async (api) =>
        (await api().GET('/api/v1/schools/{school}/resources', {
          params: { path: { school: 'east' } },
        })).data as unknown as { items: { id: string }[]; next_cursor?: string },
    })
    const rows = computed(() => list.data.value?.pages.flatMap((p) => p.items) ?? [])
    return () =>
      h(
        PagedState,
        {
          status: list.error.value ? 'error' : list.isPending.value ? 'loading' : 'ready',
          error: '',
          count: rows.value.length,
          next: '',
          appending: false,
        },
        {
          default: () =>
            rows.value.map((row) =>
              h('article', { key: row.id }, [h(FavoriteButton, { kind: 'resource', id: row.id })]),
            ),
        },
      )
  })
  const host = document.createElement('div')
  document.body.append(host)
  const zh = messages.initial['zh-CN']
  const app = createShell(
    Shell,
    [{ path: '/', component: ListPage, meta: { title: 'common.home' } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)

  // Parent list loads -> mounts 2 buttons -> 403 purges list -> list recovers & remounts 2 buttons -> stays stable!
  await vi.waitFor(() => expect(listCalls).toBe(2))
  await vi.waitFor(() => {
    const buttons = [...host.querySelectorAll<HTMLButtonElement>('button.favorite-button')]
    expect(buttons).toHaveLength(2)
    expect(buttons.every((b) => b.getAttribute('aria-label') === zh['common.retry'])).toBe(true)
  })
  await new Promise((r) => setTimeout(r, 50))
  expect(favoritesCalls).toBe(1)
  expect(sessionCalls).toBe(2)
  expect(listCalls).toBe(2)

  // Lifting 403 and clicking retry on the first button recovers cleanly.
  denyFavorites = false
  host.querySelectorAll<HTMLButtonElement>('button.favorite-button')[0]!.click()
  await vi.waitFor(() =>
    expect(
      host.querySelectorAll<HTMLButtonElement>('button.favorite-button')[0]!.getAttribute('aria-pressed'),
    ).toBe('true'),
  )
  expect(favoritesCalls).toBe(2)
})

it('ignores a late 403 body after retry/locale switch and clears latches across consecutive privilege shrinks', async () => {
  let favoritesCalls = 0
  let denyFavorites = true
  let permissions = ['a', 'b']
  let finishStale403Body!: () => void
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json(
        {
          id: 'u1',
          username: 'member',
          display_name: 'Member',
          is_super_admin: false,
          permissions,
          grants: [],
          consent_required: false,
          closure_effective_at: null,
        },
        { headers: { 'Cache-Control': 'no-store' } },
      )
    }
    if (url.pathname.endsWith('/system/capabilities')) {
      return Response.json({ enabled: ['favorites'] })
    }
    if (url.pathname.endsWith('/favorites/items')) {
      favoritesCalls++
      if (favoritesCalls === 1) {
        return new Response(
          new ReadableStream({
            start(controller) {
              let closed = false
              finishStale403Body = () => {
                if (!closed) {
                  closed = true
                  controller.enqueue(new TextEncoder().encode('{"code":"consent_required"}'))
                  controller.close()
                }
              }
            },
          }),
          {
            status: 403,
            headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' },
          },
        )
      }
      if (denyFavorites) {
        return Response.json(
          { code: 'forbidden' },
          { status: 403, headers: { 'Cache-Control': 'no-store' } },
        )
      }
      return Response.json({
        items: [{ id: 'i1', target_kind: 'resource', target_id: 'r1', folder_id: 'f1' }],
      })
    }
    return Response.json({})
  })
  let rt!: ReturnType<typeof useRuntime>
  const mounted = ref(true)
  const Shell = defineComponent(() => {
    rt = useRuntime()
    provideAccess()
    provideFavorites()
    return () => (mounted.value ? h(RouterView) : null)
  })
  const Page = defineComponent(() => () => h(FavoriteButton, { kind: 'resource', id: 'r1' }))
  const host = document.createElement('div')
  document.body.append(host)
  const zh = messages.initial['zh-CN']
  const app = createShell(
    Shell,
    [{ path: '/', component: Page, meta: { title: 'common.home' } }],
    { 'zh-CN': zh, 'en-US': zh },
    {},
  )
  stop = () => {
    finishStale403Body?.()
    app.unmount()
    host.remove()
  }
  app.mount(host)

  // Initial 403 headers latch r1 while body hangs; manual retry succeeds; late 403 body must NOT re-latch r1.
  await vi.waitFor(() =>
    expect(host.querySelector<HTMLButtonElement>('button.favorite-button')?.getAttribute('aria-label')).toBe(
      zh['common.retry'],
    ),
  )
  denyFavorites = false
  host.querySelector<HTMLButtonElement>('button.favorite-button')!.click()
  await vi.waitFor(() =>
    expect(host.querySelector<HTMLButtonElement>('button.favorite-button')?.getAttribute('aria-pressed')).toBe(
      'true',
    ),
  )
  finishStale403Body()
  await new Promise((r) => setTimeout(r, 20))
  // Switching locale and back (fresh mount/query) must not resurrect the stale 403 latch.
  rt.locale.value = 'en-US'
  await vi.waitFor(() => expect(favoritesCalls).toBe(3))
  rt.locale.value = 'zh-CN'
  await vi.waitFor(() =>
    expect(host.querySelector<HTMLButtonElement>('button.favorite-button')?.getAttribute('aria-pressed')).toBe(
      'true',
    ),
  )

  // Two consecutive same-principal privilege shrinks must clear latches both times (rebound binarySignal).
  denyFavorites = true
  permissions = ['a']
  await rt.refreshSession()
  await vi.waitFor(() =>
    expect(host.querySelector<HTMLButtonElement>('button.favorite-button')?.getAttribute('aria-label')).toBe(
      zh['common.retry'],
    ),
  )
  const afterFirstShrink = favoritesCalls
  denyFavorites = false
  permissions = []
  await rt.refreshSession()
  // Simulate parent list remounting FavoriteButton after the second consecutive privilege shrink.
  mounted.value = false
  await nextTick()
  mounted.value = true
  await vi.waitFor(() => expect(favoritesCalls).toBe(afterFirstShrink + 1))
  await vi.waitFor(() =>
    expect(host.querySelector<HTMLButtonElement>('button.favorite-button')?.getAttribute('aria-pressed')).toBe(
      'true',
    ),
  )
})
