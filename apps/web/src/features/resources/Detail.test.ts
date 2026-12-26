// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { deferred } from '../../../../../packages/test-utils/deferred'
import { provideAccess } from '../account/access'
import { provideFavorites } from '../favorites/state'
import Detail from './Detail.vue'

const zh = messages.initial['zh-CN']
let stop: () => void
afterEach(() => {
  stop()
  vi.unstubAllGlobals()
  history.replaceState({}, '', '/')
  localStorage.clear()
})

function mountDetail(
  preview: (id: string) => Response,
  { unlocked, shrink }: { unlocked?: boolean; shrink?: boolean } = {},
) {
  let rt!: ReturnType<typeof useRuntime>
  const state = { sessions: 0, details: 0, version: 'v1', unlocked }
  const previews: string[] = []
  const files = ['abc', 'def'].map((id) => ({
    id,
    display_name: id,
    size_bytes: 3,
    mime_type: 'text/plain',
  }))
  vi.stubGlobal('fetch', async (req: Request) => {
    const path = new URL(req.url).pathname
    if (path.endsWith('/auth/session')) {
      state.sessions++
      return Response.json({
        id: 'member',
        permissions: shrink && state.sessions === 1 ? ['reviews.moderate'] : [],
        grants: [],
      })
    }
    if (path.endsWith('/system/capabilities')) return Response.json({ enabled: [] })
    if (path.endsWith('/resources/1234567890')) {
      state.details++
      return Response.json({
        id: 'resource',
        short_code: '1234567890',
        school: 'east',
        access: 'restricted',
        version: { id: state.version, title: 'Notes', origin_kind: 'unknown', files },
        entitlement:
          state.unlocked === undefined
            ? undefined
            : {
                unlocked: state.unlocked,
                covered_by_plan: false,
              },
      })
    }
    if (path.endsWith('/preview')) {
      const id = path.split('/').at(-2)!
      previews.push(id)
      // Bound a regression so repeated immediate denials cannot starve the test runner.
      if (previews.length > 2) throw new Error('Unexpected preview retry')
      return preview(id)
    }
    throw new Error(path)
  })
  history.replaceState({}, '', '/resources/1234567890')
  const shell = defineComponent(() => {
    rt = useRuntime()
    provideAccess()
    provideFavorites()
    return () => rt.principal.value && h(RouterView)
  })
  const host = document.createElement('div')
  const app = createShell(
    shell,
    [{ path: '/resources/:code', component: Detail, meta: { title: 'resources.title' } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => app.unmount()
  app.mount(host)
  const refresh = () => rt.client.invalidateQueries({ queryKey: ['resource'] })
  return { rt, state, previews, host, refresh }
}

it('stops at the first 403 headers across L1 purge and detail remount, then allows a new version', async () => {
  const body = deferred<unknown>()
  const denied = new Response(null, { status: 403 })
  vi.spyOn(denied, 'json').mockReturnValue(body.promise)
  // Narrower grants on the same account revoke binaries and remount the detail's children.
  const { rt, state, previews, host, refresh } = mountDetail(
    () => (previews.length === 1 ? denied : new Response('new')),
    { shrink: true },
  )
  rt.http.cache.set('cached', 'tag', 'private')
  rt.client.setQueryData(['other'], 'private')
  try {
    await vi.waitFor(() => {
      expect(state.sessions).toBe(2)
      expect(state.details).toBeGreaterThanOrEqual(2)
      expect(host.textContent).toContain('Notes')
    })
    expect(rt.http.cache.get('cached')).toBeUndefined()
    expect(rt.client.getQueryData(['other'])).toBeUndefined()
    await refresh()
    expect(previews).toEqual(['abc'])
    expect(host.textContent).toContain(zh['error.forbidden'])
    state.version = 'v2'
    await refresh()
    await vi.waitFor(() => expect(host.querySelector('pre')?.textContent).toBe('new'))
    expect(previews).toEqual(['abc', 'abc'])
  } finally {
    body.resolve({ code: 'entitlement_required' })
  }
})

it('skips explicitly locked files, resumes on unlock and allows switching away from a denial', async () => {
  const { state, previews, host } = mountDetail(
    (id) =>
      id === 'abc'
        ? Response.json({ code: 'entitlement_required' }, { status: 403 })
        : new Response(id),
    { unlocked: false },
  )
  await vi.waitFor(() => expect(host.textContent).toContain('Notes'))
  expect(previews).toEqual([])
  expect(host.textContent).toContain(zh['error.entitlement_required'])
  state.unlocked = true
  host.querySelector<HTMLButtonElement>('.card [role=alert] button')!.click()
  await vi.waitFor(() => {
    expect(state.sessions).toBe(2)
    expect(state.details).toBeGreaterThanOrEqual(3)
    expect(host.querySelector('.card [role=alert]')).toBeTruthy()
  })
  expect(previews).toEqual(['abc'])
  host.querySelectorAll<HTMLButtonElement>('.card .line button')[1]!.click()
  await vi.waitFor(() => expect(host.querySelector('pre')?.textContent).toBe('def'))
  expect(previews).toEqual(['abc', 'def'])
})

it('allows an explicit retry when a scoped denial clears without a new version', async () => {
  let allowed = false
  const { host, previews, refresh } = mountDetail(() =>
    allowed ? new Response('ok') : new Response(null, { status: 403 }),
  )
  await vi.waitFor(() => expect(host.textContent).toContain(zh['error.forbidden']))
  allowed = true
  await refresh()
  expect(previews).toEqual(['abc'])
  host.querySelector<HTMLButtonElement>('.card [role=alert] button')!.click()
  await vi.waitFor(() => expect(host.querySelector('pre')?.textContent).toBe('ok'))
  expect(previews).toEqual(['abc', 'abc'])
})
