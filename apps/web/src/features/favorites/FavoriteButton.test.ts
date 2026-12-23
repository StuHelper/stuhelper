// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { provideAccess } from '../account/access'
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
