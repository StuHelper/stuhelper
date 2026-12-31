// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import {
  formatScheduleText,
  parseScheduleText,
  scheduleCorrection,
  scheduleInputs,
  scheduleRow,
  syncScheduleFromStructured,
  syncScheduleFromText,
} from './academic/timetable'
import SchoolsView from './academic/SchoolsView.vue'
import LegalView from './legal/LegalView.vue'
import CategoryCounts from './moderation/CategoryCounts.vue'
import { stopExpandedSelectEscape } from '../shared/ui/popupEscape'

vi.mock('ant-design-vue', async (original) => {
  const ui = await original<typeof import('ant-design-vue')>()
  return {
    ...ui,
    Drawer: defineComponent({
      props: { open: Boolean },
      setup(props, { slots }) {
        return () => (props.open ? h('aside', { 'data-testid': 'test-drawer' }, slots.default?.()) : null)
      },
    }),
  }
})

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  history.replaceState({}, '', '/')
})

function stubBrowser() {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  vi.stubGlobal('matchMedia', () => ({
    matches: false,
    media: '',
    onchange: null,
    addListener() {},
    removeListener() {},
    addEventListener() {},
    removeEventListener() {},
    dispatchEvent: () => false,
  }))
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
}

const superAdmin = {
  id: 'admin-1',
  username: 'root',
  display_name: 'Root',
  consent_required: false,
  closure_effective_at: null,
  is_super_admin: true,
  permissions: [],
  grants: [],
}

it('A1-01 keeps schedule text and structured weekday/periods/weeks synchronized without breaking custom notes', () => {
  const tuesdayEven = '\u5468\u4e8c \u7b2c1-2\u8282 \u7b2c1-4\u5468(\u53cc)'
  const parsed = parseScheduleText(tuesdayEven)
  expect(parsed).toEqual({ weekday: 2, start_period: 1, end_period: 2, weeks: [2, 4] })
  expect(formatScheduleText(2, 1, 2, [2, 4])).toBe('\u5468\u4e8c \u7b2c1-2\u8282 \u7b2c2-4\u5468(\u53cc)')
  expect(parseScheduleText(formatScheduleText(2, 1, 2, [2, 4]))).toEqual(parsed)

  const row = scheduleRow({
    id: 's1',
    revision: 1,
    weekday: 1,
    start_period: 1,
    end_period: 2,
    weeks: [1, 3],
    time_text: '\u5468\u4e00 \u7b2c1-2\u8282 \u7b2c1-3\u5468(\u5355)',
    location: 'Room 101',
  })
  row.time_text = tuesdayEven
  syncScheduleFromText(row)
  expect(row.weekday).toBe(2)
  expect(row.weeks).toEqual([2, 4])

  row.weekday = 3
  row.weeks = [1, 2, 3, 4]
  syncScheduleFromStructured(row)
  expect(row.time_text).toBe('\u5468\u4e09 \u7b2c1-2\u8282 \u7b2c1-4\u5468')

  // A pre-existing conflict must not silently replace the calendar on save.
  const stale = { ...row, time_text: tuesdayEven }
  expect(scheduleCorrection(stale)).toBe(row.time_text)
  expect(scheduleInputs([stale])).toBeUndefined()
})

it('A1-02 invalidates stale legal preview on edit and A1-03 preserves draft on real 409 conflict until explicit reload', async () => {
  stubBrowser()
  let detailCalls = 0
  let savedMarkdown = 'Initial saved content'
  let revision = 1
  vi.stubGlobal('fetch', async (req: Request) => {
    const url = new URL(req.url)
    if (url.pathname === '/api/v1/auth/session') return Response.json(superAdmin)
    if (url.pathname === '/api/v1/admin/legal/documents') {
      return Response.json([
        {
          slug: 'review-faq',
          kind: 'guide',
          requires_consent: false,
          requires_reading: true,
          versions: [
            {
              id: 'v1-id',
              version: 'v1-draft',
              status: 'draft',
              effective_date: '2026-04-01',
              require_reread: false,
              revision,
              created_at: '2026-03-01T00:00:00Z',
              updated_at: '2026-03-01T00:00:00Z',
            },
          ],
        },
      ])
    }
    if (url.pathname === '/api/v1/admin/legal/documents/review-faq/versions/v1-draft' && req.method === 'GET') {
      detailCalls++
      return Response.json({
        id: 'v1-id',
        slug: 'review-faq',
        version: 'v1-draft',
        status: 'draft',
        effective_date: '2026-04-01',
        require_reread: false,
        translations: { 'zh-CN': { title: 'FAQ', markdown: savedMarkdown } },
        variable_snapshot: {},
        publication_digest: '',
        revision,
      })
    }
    if (url.pathname.endsWith('/preview') && req.method === 'POST') {
      return Response.json({
        slug: 'review-faq',
        version: 'v1-draft',
        ready_to_publish: true,
        publication_digest: 'digest1234567890',
        issues: [],
        translations: { 'zh-CN': { title: 'FAQ', html: '<p>Initial saved content</p>' } },
      })
    }
    if (url.pathname === '/api/v1/admin/legal/documents/review-faq/versions/v1-draft' && req.method === 'PUT') {
      // Simulate real 409 conflict caused by another tab saving revision 2.
      savedMarkdown = 'Other window saved content'
      revision = 2
      return Response.json({ code: 'conflict' }, { status: 409 })
    }
    if (url.pathname === '/api/v1/admin/legal/variables') return Response.json([])
    return Response.json({})
  })

  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(superAdmin, rt.csrf())
    return () => h(LegalView)
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'legal.title' } }], admin, {})
  const host = document.createElement('div')
  document.body.append(host)
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)

  await vi.waitFor(() => expect(host.textContent).toContain('v1-draft'))
  const editBtn = [...host.querySelectorAll('button')].find((b) =>
    b.textContent?.includes(admin['zh-CN']['legal.editDraft']),
  )!
  editBtn.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-preview-btn"]')).toBeTruthy())

  // Preview succeeds and makes Publish visible.
  host.querySelector<HTMLButtonElement>('[data-testid="legal-preview-btn"]')!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-publish-btn"]')).toBeTruthy())

  // A1-02: Editing markdown immediately invalidates stale preview & hides Publish.
  const md = host.querySelector<HTMLTextAreaElement>('[data-testid="legal-md-zh-CN"]')!
  md.value = 'My unique unsaved edit'
  md.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  expect(host.querySelector('[data-testid="legal-publish-btn"]')).toBeNull()
  expect(host.querySelector<HTMLButtonElement>('[data-testid="legal-preview-btn"]')!.disabled).toBe(true)
  expect(host.querySelector('[data-testid="legal-save-before-preview"]')).toBeTruthy()

  // A1-03: Saving hits 409 Conflict, keeps user's unsaved text intact without auto-refetching detail!
  const readsBeforeConflict = detailCalls
  host.querySelector<HTMLButtonElement>('[data-testid="legal-save-draft-btn"]')!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-conflict-banner"]')).toBeTruthy())
  expect(detailCalls).toBe(readsBeforeConflict)
  expect(host.querySelector<HTMLTextAreaElement>('[data-testid="legal-md-zh-CN"]')!.value).toBe(
    'My unique unsaved edit',
  )

  // Clicking explicit "Load latest draft" reloads the latest revision cleanly.
  host.querySelector<HTMLButtonElement>('[data-testid="legal-reload-latest"]')!.click()
  await vi.waitFor(() =>
    expect(host.querySelector<HTMLTextAreaElement>('[data-testid="legal-md-zh-CN"]')!.value).toBe(
      'Other window saved content',
    ),
  )
  expect(host.querySelector('[data-testid="legal-conflict-banner"]')).toBeNull()
})

it('A1-04 stopExpandedSelectEscape stops Esc propagation only when select combobox is expanded', () => {
  const input = document.createElement('input')
  input.setAttribute('aria-expanded', 'true')
  const openEsc = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })
  Object.defineProperty(openEsc, 'target', { value: input })
  const stopOpen = vi.spyOn(openEsc, 'stopPropagation')
  stopExpandedSelectEscape(openEsc)
  expect(stopOpen).toHaveBeenCalledTimes(1)

  input.setAttribute('aria-expanded', 'false')
  const closedEsc = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })
  Object.defineProperty(closedEsc, 'target', { value: input })
  const stopClosed = vi.spyOn(closedEsc, 'stopPropagation')
  stopExpandedSelectEscape(closedEsc)
  expect(stopClosed).not.toHaveBeenCalled()
})

it('A1-08 SchoolsView honors ?tab=terms query parameter and opens the Terms tab directly', async () => {
  stubBrowser()
  history.replaceState({}, '', '/schools?school=east&tab=terms')
  vi.stubGlobal('fetch', async (req: Request) => {
    const url = new URL(req.url)
    if (url.pathname === '/api/v1/auth/session') return Response.json(superAdmin)
    if (url.pathname === '/api/v1/admin/schools') {
      return Response.json([
        { id: 's1', slug: 'east', code: 'E', name: 'East', status: 'active', revision: 1, updated_at: '2026-03-01T00:00:00Z' },
      ])
    }
    if (url.pathname === '/api/v1/admin/schools/east/structure') {
      return Response.json({ slug: 'east', name: 'East', campuses: [], departments: [], categories: [], natures: [] })
    }
    if (url.pathname === '/api/v1/admin/schools/east/terms') {
      return Response.json([
        { id: 't1', name: 'Fall 2026', code: '2026F', starts_on: '2026-09-01', ends_on: '2027-01-15', status: 'active', revision: 1, updated_at: '2026-03-01T00:00:00Z' },
      ])
    }
    return Response.json({})
  })
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(superAdmin, rt.csrf())
    return () => h(SchoolsView)
  })
  const app = createShell(root, [{ path: '/schools', component: root, meta: { title: 'catalog.schools' } }], admin, {})
  const host = document.createElement('div')
  document.body.append(host)
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)
  await vi.waitFor(() => expect(host.textContent).toContain('Fall 2026'))
  const activeTab = host.querySelector('[role="tab"][aria-selected="true"]')
  expect(activeTab?.textContent).toContain(admin['zh-CN']['catalog.term'])
})

it('A1-11 CategoryCounts stops loading indicator and shows error when summary returns 403', async () => {
  stubBrowser()
  vi.stubGlobal('fetch', async (req: Request) => {
    const url = new URL(req.url)
    if (url.pathname === '/api/v1/auth/session') return Response.json(superAdmin)
    if (url.pathname.includes('/moderation/summary')) {
      return Response.json({ code: 'forbidden' }, { status: 403 })
    }
    return Response.json({})
  })
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(superAdmin, rt.csrf())
    return () => h(CategoryCounts, { active: '', scope: { school: 'west' }, locked: false })
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'page.moderation.queueTitle' } }], admin, {})
  const host = document.createElement('div')
  document.body.append(host)
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)
  await vi.waitFor(() => expect(host.querySelector('[role="alert"]')).toBeTruthy())
  expect(host.textContent).not.toContain(admin['zh-CN']['page.common.loading'])
})
