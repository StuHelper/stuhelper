// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import LegalView from './LegalView.vue'

vi.mock('ant-design-vue', async (original) => {
  const ui = await original<typeof import('ant-design-vue')>()
  return {
    ...ui,
    Drawer: defineComponent({
      props: { open: Boolean },
      setup(props, { slots }) {
        return () => (props.open ? h('aside', { 'data-testid': 'legal-drawer' }, slots.default?.()) : null)
      },
    }),
    Modal: defineComponent({
      props: { open: Boolean, title: String, okButtonProps: Object },
      emits: ['ok', 'cancel'],
      setup(props, { slots, emit }) {
        return () =>
          props.open
            ? h('div', { 'data-testid': 'legal-modal' }, [
                slots.default?.(),
                h('button', { 'data-testid': 'legal-modal-cancel', onClick: () => emit('cancel') }),
                h(
                  'button',
                  {
                    type: 'button',
                    'data-testid': 'legal-modal-ok',
                    disabled: Boolean(props.okButtonProps?.disabled),
                    onClick: () => emit('ok'),
                  },
                  'OK',
                ),
              ])
            : null
      },
    }),
  }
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

it('requires reasons for non-super-admin deletes, sends { reason }, and shows H-44/H-48 legal states', async () => {
  stubBrowser()
  const legalPrincipal = {
    id: 'legal-1',
    username: 'legal_mgr',
    display_name: 'Legal Mgr',
    consent_required: false,
    closure_effective_at: null,
    is_super_admin: false,
    permissions: ['legal.manage'],
    grants: [{ permission: 'legal.manage', school: '*', campus: '*', module: '*', group_id: '*' }],
  }
  const draftDeletes: unknown[] = []
  const variableDeletes: unknown[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    if (url.pathname === '/api/v1/auth/session') {
      return Response.json(legalPrincipal)
    }
    if (url.pathname === '/api/v1/admin/legal/documents') {
      return Response.json([
        {
          slug: 'terms',
          kind: 'legal',
          requires_consent: true,
          requires_reading: false,
          versions: [
            {
              id: '01950000-0000-7000-8000-000000000030',
              version: 'v2026-01',
              status: 'published',
              effective_date: '2026-01-01',
              require_reread: false,
              revision: 2,
              created_at: '2026-01-01T00:00:00Z',
              updated_at: '2026-01-01T00:00:00Z',
            },
            {
              id: '01950000-0000-7000-8000-000000000031',
              version: 'v2026-draft',
              status: 'draft',
              effective_date: '2026-04-01',
              require_reread: false,
              revision: 1,
              created_at: '2026-03-01T00:00:00Z',
              updated_at: '2026-03-01T00:00:00Z',
            },
          ],
        },
        {
          slug: 'review-faq',
          kind: 'guide',
          requires_consent: false,
          requires_reading: true,
          versions: [
            {
              id: '01950000-0000-7000-8000-000000000032',
              version: 'v1-draft',
              status: 'draft',
              effective_date: '2026-04-01',
              require_reread: true,
              revision: 1,
              created_at: '2026-03-01T00:00:00Z',
              updated_at: '2026-03-01T00:00:00Z',
            },
          ],
        },
      ])
    }
    if (url.pathname === '/api/v1/admin/legal/documents/terms/versions/v2026-draft' && request.method === 'GET') {
      return Response.json({
        id: '01950000-0000-7000-8000-000000000031',
        slug: 'terms',
        version: 'v2026-draft',
        status: 'draft',
        effective_date: '2026-04-01',
        require_reread: false,
        translations: {},
        variable_snapshot: {},
        publication_digest: '',
        revision: 1,
        created_at: '2026-03-01T00:00:00Z',
        updated_at: '2026-03-01T00:00:00Z',
      })
    }
    if (url.pathname === '/api/v1/admin/legal/documents/review-faq/versions/v1-draft' && request.method === 'GET') {
      return Response.json({
        id: '01950000-0000-7000-8000-000000000032',
        slug: 'review-faq',
        version: 'v1-draft',
        status: 'draft',
        effective_date: '2026-04-01',
        require_reread: true,
        translations: {},
        variable_snapshot: {},
        publication_digest: '',
        revision: 1,
        created_at: '2026-03-01T00:00:00Z',
        updated_at: '2026-03-01T00:00:00Z',
      })
    }
    if (url.pathname === '/api/v1/admin/legal/documents/terms/versions/v2026-draft' && request.method === 'DELETE') {
      draftDeletes.push(await request.json())
      return new Response(null, { status: 204 })
    }
    if (url.pathname === '/api/v1/admin/legal/variables' && request.method === 'GET') {
      return Response.json([
        {
          key: 'support_email',
          description: 'Support email',
          value: 'help@example.org',
          revision: 1,
          updated_by: 'admin',
          updated_at: '2026-03-01T00:00:00Z',
        },
      ])
    }
    if (url.pathname === '/api/v1/admin/legal/variables/support_email' && request.method === 'DELETE') {
      variableDeletes.push(await request.json())
      return new Response(null, { status: 204 })
    }
    return Response.json({})
  })

  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(legalPrincipal, rt.csrf())
    return () => h(LegalView)
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'legal.title' } }],
    admin,
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    // H-44: published effective version displays both Published and In effect tags.
    await vi.waitFor(() => expect(host.textContent).toContain('v2026-draft'))
    expect(host.textContent).toContain(admin['zh-CN']['legal.status.published'])
    expect(host.textContent).toContain(admin['zh-CN']['legal.status.inEffect'])

    // H-48: mandatory-consent doc hides require_reread switch and shows auto-reaccept note.
    const editBtns = [...host.querySelectorAll('button')].filter((b) =>
      b.textContent?.includes(admin['zh-CN']['legal.editDraft']),
    )
    editBtns[0]!.click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-delete-draft-btn"]')).toBeTruthy())
    const drawer = host.querySelector('[data-testid="legal-drawer"]')!
    expect(drawer.querySelector('.ant-switch')).toBeNull()
    expect(drawer.textContent).toContain(admin['zh-CN']['legal.consentAutoReaccept'])

    // Delete draft requires reason for non-super-admin and sends { reason }.
    const deleteDraftBtn = drawer.querySelector<HTMLButtonElement>('[data-testid="legal-delete-draft-btn"]')!
    expect(deleteDraftBtn.disabled).toBe(true)
    const draftReason = drawer.querySelector<HTMLInputElement>('input[name="reason"]')!
    draftReason.value = 'obsolete draft'
    draftReason.dispatchEvent(new Event('input'))
    await nextTick()
    expect(deleteDraftBtn.disabled).toBe(false)
    deleteDraftBtn.click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-drawer"]')).toBeNull())
    expect(draftDeletes).toEqual([{ reason: 'obsolete draft' }])

    // H-48: reading guide keeps independent require_reread switch.
    editBtns[1]!.click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-drawer"] .ant-switch')).toBeTruthy())

    // Delete variable opens modal requiring reason for non-super-admin and sends { reason }.
    const varsTab = [...host.querySelectorAll('[role="tab"]')].find((el) =>
      el.textContent?.includes(admin['zh-CN']['legal.variablesTab']),
    ) as HTMLElement
    varsTab.click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-delete-var-btn-support_email"]')).toBeTruthy())
    host.querySelector<HTMLButtonElement>('[data-testid="legal-delete-var-btn-support_email"]')!.click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-modal"]')).toBeTruthy())
    const modal = host.querySelector('[data-testid="legal-modal"]')!
    const okBtn = modal.querySelector<HTMLButtonElement>('[data-testid="legal-modal-ok"]')!
    expect(okBtn.disabled).toBe(true)
    const varReason = modal.querySelector<HTMLInputElement>('input[name="reason"]')!
    varReason.value = 'cleanup unused variable'
    varReason.dispatchEvent(new Event('input'))
    await nextTick()
    expect(okBtn.disabled).toBe(false)
    okBtn.click()
    await vi.waitFor(() => expect(variableDeletes).toEqual([{ reason: 'cleanup unused variable' }]))
  } finally {
    app.unmount()
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    vi.unstubAllGlobals()
  }
})

it('exempts super admins from required reasons on legal draft and variable actions', async () => {
  stubBrowser()
  const superPrincipal = {
    id: 'super-1',
    username: 'root',
    display_name: 'Super Admin',
    consent_required: false,
    closure_effective_at: null,
    is_super_admin: true,
    permissions: [],
    grants: [],
  }
  const deletes: string[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    if (url.pathname === '/api/v1/auth/session') return Response.json(superPrincipal)
    if (url.pathname === '/api/v1/admin/legal/documents') {
      return Response.json([
        {
          slug: 'terms',
          kind: 'legal',
          requires_consent: true,
          requires_reading: false,
          versions: [
            {
              id: 'draft-1',
              version: 'v2',
              status: 'draft',
              effective_date: '2026-04-01',
              require_reread: false,
              revision: 1,
              created_at: '2026-03-01T00:00:00Z',
              updated_at: '2026-03-01T00:00:00Z',
            },
          ],
        },
      ])
    }
    if (url.pathname.endsWith('/versions/v2') && request.method === 'GET') {
      return Response.json({
        id: 'draft-1',
        slug: 'terms',
        version: 'v2',
        status: 'draft',
        effective_date: '2026-04-01',
        require_reread: false,
        translations: {},
        variable_snapshot: {},
        publication_digest: '',
        revision: 1,
      })
    }
    if (url.pathname.endsWith('/variables') && request.method === 'GET') {
      return Response.json([
        { key: 'support_email', description: 'Support', value: 'help@example.org', revision: 1 },
      ])
    }
    if (request.method === 'DELETE') {
      deletes.push(url.pathname)
      return new Response(null, { status: 204 })
    }
    return Response.json({})
  })

  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(superPrincipal, rt.csrf())
    return () => h(LegalView)
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'legal.title' } }],
    admin,
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('v2'))
    const editBtn = [...host.querySelectorAll('button')].find((b) =>
      b.textContent?.includes(admin['zh-CN']['legal.editDraft']),
    )
    editBtn!.click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-delete-draft-btn"]')).toBeTruthy())
    const deleteDraftBtn = host.querySelector<HTMLButtonElement>('[data-testid="legal-delete-draft-btn"]')!
    expect(deleteDraftBtn.disabled).toBe(false)
    deleteDraftBtn.click()
    await vi.waitFor(() => expect(deletes).toHaveLength(1))

    const varsTab = [...host.querySelectorAll('[role="tab"]')].find((el) =>
      el.textContent?.includes(admin['zh-CN']['legal.variablesTab']),
    ) as HTMLElement
    varsTab.click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-delete-var-btn-support_email"]')).toBeTruthy())
    host.querySelector<HTMLButtonElement>('[data-testid="legal-delete-var-btn-support_email"]')!.click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="legal-modal-ok"]')).toBeTruthy())
    const okBtn = host.querySelector<HTMLButtonElement>('[data-testid="legal-modal-ok"]')!
    expect(okBtn.disabled).toBe(false)
    okBtn.click()
    await vi.waitFor(() => expect(deletes).toHaveLength(2))
  } finally {
    app.unmount()
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    vi.unstubAllGlobals()
  }
})
