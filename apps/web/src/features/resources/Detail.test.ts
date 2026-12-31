// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { provideAccess } from '../account/access'
import { provideFavorites } from '../favorites/state'
import Detail from './Detail.vue'

const zh = messages.initial['zh-CN']
let stop: () => void
afterEach(() => {
  stop()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  history.replaceState({}, '', '/')
  localStorage.clear()
})

function mountDetail() {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  let rt!: ReturnType<typeof useRuntime>
  const entitlement = { unlocked: false, covered_by_plan: false }
  const requests: string[] = []
  const files = ['abc', 'def'].map((id) => ({
    id,
    display_name: id,
    size_bytes: 3,
    mime_type: 'text/plain',
  }))
  vi.stubGlobal('fetch', async (req: Request) => {
    const path = new URL(req.url).pathname
    if (path.endsWith('/auth/session')) {
      return Response.json({ id: 'member', permissions: [], grants: [] })
    }
    if (path.endsWith('/system/capabilities')) return Response.json({ enabled: [] })
    if (path.endsWith('/resources/1234567890')) {
      return Response.json({
        id: 'resource',
        short_code: '1234567890',
        school: 'east',
        access: 'restricted',
        version: { id: 'v1', title: 'Notes', origin_kind: 'unknown', files },
        entitlement,
      })
    }
    if (path.includes('/files/')) {
      requests.push(path)
      if (path.endsWith('/download-ticket')) return Response.json({ download_path: '/export' })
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
  return { entitlement, requests, host, refresh }
}

it('only requests the selected download on click after the resource is unlocked', async () => {
  const { entitlement, requests, host, refresh } = mountDetail()
  const download = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  const button = () => host.querySelector<HTMLButtonElement>('.card .btn-primary')
  await vi.waitFor(() => expect(host.textContent).toContain(zh['resources.locked']))
  expect(button()).toBeNull()
  entitlement.unlocked = true
  await refresh()
  await vi.waitFor(() => expect(button()?.textContent).toContain(zh['resources.download']))
  host.querySelectorAll<HTMLButtonElement>('.card .line button')[1]!.click()
  await vi.waitFor(() => expect(host.querySelector('.chosen')?.textContent).toContain('def'))
  expect(requests).toEqual([])
  expect(host.querySelector('.card pre, .card canvas, .card img')).toBeNull()
  button()!.click()
  await vi.waitFor(() => expect(download).toHaveBeenCalledOnce())
  expect(requests).toEqual(['/api/v1/resources/1234567890/files/def/download-ticket'])
  entitlement.unlocked = false
  entitlement.covered_by_plan = true
  await refresh()
  expect(button()).not.toBeNull()
})
