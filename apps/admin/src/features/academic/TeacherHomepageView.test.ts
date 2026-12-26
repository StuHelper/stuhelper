// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import TeacherHomepageView from './TeacherHomepageView.vue'

function setupBrowserStubs() {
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

const officeLabel = admin['zh-CN']['page.teacherHomepage.fields.office_location']
const superPrincipal = {
  id: 'admin-1',
  username: 'admin',
  display_name: 'Admin',
  consent_required: false,
  closure_effective_at: null,
  is_super_admin: true,
  permissions: [],
  grants: [],
}

afterEach(() => {
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  localStorage.clear()
  history.replaceState({}, '', '/')
  vi.unstubAllGlobals()
})

async function mountView(fetchHandler: (req: Request) => Promise<Response> | Response) {
  setupBrowserStubs()
  history.replaceState({}, '', '/?school=east')
  vi.stubGlobal('fetch', fetchHandler)
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(superPrincipal, rt.csrf())
    rt.school.value = 'east'
    return () => h(TeacherHomepageView)
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'page.teacherHomepage.title' } }],
    admin,
    {},
  )
  const host = document.createElement('div')
  document.body.appendChild(host)
  app.mount(host)
  await nextTick()
  return {
    host,
    cleanup() {
      app.unmount()
      host.remove()
    },
  }
}

it('H2: loads, preserves, edits, deduplicates, and submits fields_customized allowlist without flattening labeled selectors', async () => {
  const allowlistPuts: Record<string, unknown>[] = []
  let currentAllowlist = {
    school_id: '01950000-0000-7000-8000-000000000001',
    allowed_domains: ['faculty.example.edu'],
    allowed_fields: [
      { field: 'name' },
      { field: 'biography' },
      { field: 'fields', label: officeLabel },
      { field: 'sections', label: 'Selected papers' },
    ],
    fields_customized: true,
    excluded_photo_sha256s: [],
    revision: 2,
  }

  const { host, cleanup } = await mountView(async (req) => {
    const url = new URL(req.url)
    if (url.pathname === '/api/v1/auth/session') return Response.json(superPrincipal)
    if (url.pathname.endsWith('/teacher-homepage/sites')) {
      return Response.json({ items: [], available_adapters: ['faculty_v1'] })
    }
    if (url.pathname.endsWith('/teacher-homepage/allowlist')) {
      if (req.method === 'PUT') {
        const body = (await req.json()) as Record<string, unknown>
        allowlistPuts.push(body)
        currentAllowlist = {
          ...currentAllowlist,
          allowed_domains: body.allowed_domains as string[],
          fields_customized: Boolean(body.fields_customized),
          allowed_fields: (body.allowed_fields as typeof currentAllowlist.allowed_fields) ?? [],
          revision: currentAllowlist.revision + 1,
        }
        return Response.json(currentAllowlist)
      }
      return Response.json(currentAllowlist)
    }
    if (url.pathname.endsWith('/teachers')) return Response.json({ items: [] })
    if (url.pathname.endsWith('/matches')) return Response.json({ items: [] })
    if (url.pathname.endsWith('/refresh-runs')) {
      return Response.json({ items: [], matched_count: 0, unmatched_count: 0 })
    }
    return Response.json({})
  })

  try {
    await vi.waitFor(() => {
      const extraArea = host.querySelector<HTMLTextAreaElement>('[data-testid="allowlist-extra-labels"]')
      expect(extraArea?.value).toBe(officeLabel)
    })

    // 1. Editing only domains keeps fields_customized=true and preserves labeled selectors intact.
    const domainsArea = host.querySelector<HTMLTextAreaElement>('textarea[placeholder="faculty.example.edu"]')!
    domainsArea.value = 'faculty.example.edu\ncs.example.edu'
    domainsArea.dispatchEvent(new Event('input'))
    await nextTick()

    const saveBtn = [...host.querySelectorAll('button')].find((b) =>
      b.textContent?.includes(admin['zh-CN']['page.teacherHomepage.allowlist.save']),
    )!
    const hashes = host.querySelector<HTMLTextAreaElement>('[data-testid="excluded-photos"]')!
    hashes.value = 'invalid'
    hashes.dispatchEvent(new Event('input'))
    await nextTick()
    expect(saveBtn.disabled).toBe(true)
    hashes.value = 'a'.repeat(64) + '\n' + 'A'.repeat(64)
    hashes.dispatchEvent(new Event('input'))
    await nextTick()
    saveBtn.click()
    await vi.waitFor(() => expect(allowlistPuts).toHaveLength(1))
    expect(allowlistPuts[0]?.excluded_photo_sha256s).toEqual(['a'.repeat(64)])
    expect(allowlistPuts[0]).toMatchObject({
      fields_customized: true,
      allowed_domains: ['faculty.example.edu', 'cs.example.edu'],
      allowed_fields: [
        { field: 'name' },
        { field: 'biography' },
        { field: 'fields', label: officeLabel },
        { field: 'sections', label: 'Selected papers' },
      ],
    })

    // 2. Editing labeled fields deduplicates normalized label duplicates and preserves non-empty labels.
    const extraArea = host.querySelector<HTMLTextAreaElement>('[data-testid="allowlist-extra-labels"]')!
    const sectionArea = host.querySelector<HTMLTextAreaElement>('[data-testid="allowlist-section-labels"]')!
    extraArea.value = `${officeLabel}\n${officeLabel}：\nEmail\nemail`
    extraArea.dispatchEvent(new Event('input'))
    sectionArea.value = 'Selected papers\nAdmissions\nSelected papers:'
    sectionArea.dispatchEvent(new Event('input'))
    await nextTick()

    saveBtn.click()
    await vi.waitFor(() => expect(allowlistPuts).toHaveLength(2))
    expect(allowlistPuts[1]).toMatchObject({
      fields_customized: true,
      allowed_fields: [
        { field: 'name' },
        { field: 'biography' },
        { field: 'fields', label: officeLabel },
        { field: 'fields', label: 'Email' },
        { field: 'sections', label: 'Selected papers' },
        { field: 'sections', label: 'Admissions' },
      ],
    })

    // 3. Turning off fields_customized sends fields_customized=false and omits allowed_fields.
    const customSwitch = host.querySelector<HTMLButtonElement>('[data-testid="allowlist-fields-customized"]')!
    customSwitch.click()
    await nextTick()
    saveBtn.click()
    await vi.waitFor(() => expect(allowlistPuts).toHaveLength(3))
    expect(allowlistPuts[2]?.fields_customized).toBe(false)
    expect('allowed_fields' in allowlistPuts[2]!).toBe(false)
  } finally {
    cleanup()
  }
})

it('H1 & M1: sends independent, preserves labeled/structured rules, omits unchanged photo, and clears override photo with empty string without clear_override_photo', async () => {
  const teacherId = '01950000-0000-7000-8000-000000000099'
  const assetId = '01950000-0000-7000-8000-000000000077'
  const controlPuts: Record<string, unknown>[] = []
  let controlsState = {
    school_id: '01950000-0000-7000-8000-000000000001',
    teacher_id: teacherId,
    page_visibility: 'visible',
    independent: false,
    rules: [
      { field: { field: 'fields', label: officeLabel }, hidden: false, override: { text: 'Main 305' } },
      { field: { field: 'sections', label: 'Awards' }, hidden: true },
      { field: { field: 'supervisors' }, hidden: false, override: { supervisors: ['doctoral'] } },
    ],
    override_photo_asset_id: assetId,
    override_photo_width: 64,
    override_photo_height: 64,
    revision: 3,
  }

  const { host, cleanup } = await mountView(async (req) => {
    const url = new URL(req.url)
    if (url.pathname === '/api/v1/auth/session') return Response.json(superPrincipal)
    if (url.pathname.endsWith('/teacher-homepage/sites')) {
      return Response.json({ items: [], available_adapters: ['faculty_v1'] })
    }
    if (url.pathname.endsWith('/teacher-homepage/allowlist')) {
      return Response.json({
        school_id: controlsState.school_id,
        allowed_domains: [],
        allowed_fields: [],
        fields_customized: false,
        excluded_photo_sha256s: [],
        revision: 1,
      })
    }
    if (url.pathname.endsWith('/teachers')) {
      return Response.json({ items: [{ id: teacherId, short_code: '1000000001', name: 'Dr. Lee' }] })
    }
    if (url.pathname.endsWith(`/teachers/${teacherId}/homepage-controls`)) {
      if (req.method === 'PUT') {
        const body = (await req.json()) as Record<string, unknown>
        controlPuts.push(body)
        controlsState = {
          ...controlsState,
          independent: Boolean(body.independent),
          rules: body.rules as typeof controlsState.rules,
          override_photo_asset_id:
            body.override_photo_asset_id === ''
              ? ''
              : (body.override_photo_asset_id as string | undefined) ?? controlsState.override_photo_asset_id,
          revision: controlsState.revision + 1,
        }
        return Response.json(controlsState)
      }
      return Response.json({
        teacher_id: teacherId,
        teacher_short_code: '1000000001',
        teacher_name: 'Dr. Lee',
        source: null,
        controls: controlsState,
      })
    }
    return Response.json({ items: [], matched_count: 0, unmatched_count: 0 })
  })

  try {
    // Open Teacher controls tab and select teacher.
    await vi.waitFor(() => {
      const controlsTab = [...host.querySelectorAll('[role="tab"]')].find((el) =>
        el.textContent?.includes(admin['zh-CN']['page.teacherHomepage.tabs.controls']),
      ) as HTMLElement | undefined
      expect(controlsTab).toBeTruthy()
      controlsTab!.click()
    })
    await nextTick()

    await vi.waitFor(() => expect(host.querySelector('[data-testid="controls-teacher-select"]')).toBeTruthy())
    const selectInput = host.querySelector<HTMLElement>(
      '[data-testid="controls-teacher-select"] .ant-select-selector',
    )!
    selectInput.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    selectInput.click()
    await vi.waitFor(() => {
      const opt = [...document.body.querySelectorAll('.ant-select-item-option')].find((o) =>
        o.textContent?.includes('Dr. Lee'),
      )
      expect(opt).toBeTruthy()
      ;(opt as HTMLElement).click()
    })

    await vi.waitFor(() => {
      expect(host.querySelector('[data-testid="controls-independent-switch"]')).toBeTruthy()
      expect(host.textContent).toContain(admin['zh-CN']['page.teacherHomepage.controls.structuredRulePreserved'])
    })

    // 1. Toggle independent=true without clearing photo -> omits override_photo_asset_id & preserves all rules.
    const indepSwitch = host.querySelector<HTMLButtonElement>('[data-testid="controls-independent-switch"]')!
    indepSwitch.click()
    await nextTick()

    const saveControlsBtn = [...host.querySelectorAll('button')].find((b) =>
      b.textContent?.includes(admin['zh-CN']['page.teacherHomepage.controls.save']),
    )!
    saveControlsBtn.click()
    await vi.waitFor(() => expect(controlPuts).toHaveLength(1))
    expect(controlPuts[0]).toMatchObject({
      independent: true,
      page_visibility: 'visible',
      rules: [
        { field: { field: 'fields', label: officeLabel }, hidden: false, override: { text: 'Main 305' } },
        { field: { field: 'sections', label: 'Awards' }, hidden: true },
        { field: { field: 'supervisors' }, hidden: false, override: { supervisors: ['doctoral'] } },
      ],
    })
    expect('override_photo_asset_id' in controlPuts[0]!).toBe(false)
    expect('clear_override_photo' in controlPuts[0]!).toBe(false)

    // 2. Click clear override photo and save -> sends override_photo_asset_id: "" and NO clear_override_photo.
    const clearBtn = [...host.querySelectorAll('button')].find((b) =>
      b.textContent?.includes(admin['zh-CN']['page.teacherHomepage.controls.clearPhoto']),
    )!
    clearBtn.click()
    await nextTick()

    saveControlsBtn.click()
    await vi.waitFor(() => expect(controlPuts).toHaveLength(2))
    expect(controlPuts[1]?.override_photo_asset_id).toBe('')
    expect('clear_override_photo' in controlPuts[1]!).toBe(false)
  } finally {
    cleanup()
  }
})

it('M3: clamps schedule_days to 1..28 deduplicated and constrains schedule_window_minutes to 5..120', async () => {
  let createdSiteBody: Record<string, unknown> | undefined
  const { host, cleanup } = await mountView(async (req) => {
    const url = new URL(req.url)
    if (url.pathname === '/api/v1/auth/session') return Response.json(superPrincipal)
    if (url.pathname.endsWith('/teacher-homepage/sites')) {
      if (req.method === 'POST') {
        createdSiteBody = (await req.json()) as Record<string, unknown>
        return Response.json({
          id: '01950000-0000-7000-8000-000000000055',
          school_id: '01950000-0000-7000-8000-000000000001',
          ...createdSiteBody,
          revision: 1,
          created_at: '2026-03-01T00:00:00Z',
          updated_at: '2026-03-01T00:00:00Z',
        })
      }
      return Response.json({ items: [], available_adapters: ['faculty_v1'] })
    }
    if (url.pathname.endsWith('/teacher-homepage/allowlist')) {
      return Response.json({
        school_id: '01950000-0000-7000-8000-000000000001',
        allowed_domains: ['faculty.example.edu'],
        allowed_fields: [],
        fields_customized: false,
        excluded_photo_sha256s: [],
        revision: 1,
      })
    }
    return Response.json({ items: [], matched_count: 0, unmatched_count: 0 })
  })

  try {
    await vi.waitFor(() => {
      const addBtn = [...host.querySelectorAll('button')].find((b) =>
        b.textContent?.includes(admin['zh-CN']['page.teacherHomepage.sites.add']),
      )
      expect(addBtn).toBeTruthy()
      addBtn!.click()
    })

    await vi.waitFor(() => expect(document.body.querySelector('.ant-modal-content')).toBeTruthy())
    const modal = document.body.querySelector('.ant-modal-content')!
    const inputs = [...modal.querySelectorAll<HTMLInputElement>('input')]
    const setVal = (el: HTMLInputElement, value: string) => {
      el.value = value
      el.dispatchEvent(new Event('input'))
    }
    setVal(inputs[0]!, 'site-a')
    setVal(inputs[1]!, 'Site A')
    setVal(inputs[2]!, 'https://faculty.example.edu/')

    // Toggle schedule_enabled (second switch inside modal).
    const switches = modal.querySelectorAll<HTMLButtonElement>('[role="switch"]')
    switches[1]!.click()
    await nextTick()

    const daysInput = modal.querySelectorAll<HTMLInputElement>('input')[4]!
    setVal(daysInput, '15,1,28,29,31,15')
    await nextTick()

    const winInput = modal.querySelector<HTMLInputElement>('input[aria-valuemin="5"][aria-valuemax="120"]')
    expect(winInput).toBeTruthy()

    const okBtn = modal.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!
    okBtn.click()
    await vi.waitFor(() => expect(createdSiteBody).toBeDefined())
    expect(createdSiteBody?.schedule_days).toEqual([1, 15, 28])
    expect(createdSiteBody?.schedule_window_minutes).toBe(60)
  } finally {
    cleanup()
  }
})
