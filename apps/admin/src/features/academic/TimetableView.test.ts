// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import TimetableView from './TimetableView.vue'

it('loads the next term offering after the first hundred and retains the first page', async () => {
  vi.stubGlobal('matchMedia', () => ({
    matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {},
  }))
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  const cursors: (string | null)[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    if (url.pathname.endsWith('/terms')) return Response.json([{ id: 'term', name: 'Autumn' }])
    if (url.pathname.endsWith('/timetable')) return Response.json({ periods: [], timezone: 'UTC' })
    if (url.pathname.endsWith('/east/terms/term/offerings')) {
      const cursor = url.searchParams.get('cursor')
      cursors.push(cursor)
      return Response.json({
        items: Array.from({ length: cursor ? 1 : 100 }, (_, index) => ({
          id: String(cursor ? 101 : index + 1), classes: [], status: 'active',
          course_name: 'Course ' + (cursor ? 101 : index + 1),
        })),
        next_cursor: cursor ? undefined : 'opaque-next',
      })
    }
    return Response.json({})
  })
  history.replaceState({}, '', '/?school=east')
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession({
      id: 'admin', username: 'admin', display_name: 'Admin', consent_required: false, closure_effective_at: null,
      permissions: [], grants: [], is_super_admin: true,
    }, rt.csrf())
    return () => h(TimetableView)
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'page.timetable.title' } }], admin, {})
  const host = document.createElement('div')
  document.body.appendChild(host)
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.querySelectorAll('[role="tab"]')).toHaveLength(2))
    host.querySelectorAll<HTMLElement>('[role="tab"]')[1].click()
    await vi.waitFor(() => expect(host.textContent).toContain('Course 100'))
    host.querySelector<HTMLButtonElement>('[data-testid="offerings-next"]')!.click()
    await vi.waitFor(() => expect(host.textContent).toContain('Course 101'))
    expect(host.textContent).toContain('Course 100')
    expect(cursors).toEqual([null, 'opaque-next'])
    expect(host.querySelector('[data-testid="offerings-next"]')).toBeNull()
  } finally {
    app.unmount()
    host.remove()
    history.replaceState({}, '', '/')
    vi.unstubAllGlobals()
  }
})
