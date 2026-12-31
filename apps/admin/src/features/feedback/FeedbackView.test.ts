// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import FeedbackView from './FeedbackView.vue'

vi.mock('ant-design-vue', async (original) => {
  const ui = await original<typeof import('ant-design-vue')>()
  return {
    ...ui,
    Drawer: defineComponent({
      props: { open: Boolean },
      setup(props, { slots }) {
        return () => (props.open ? h('aside', { 'data-testid': 'feedback-drawer' }, slots.default?.()) : null)
      },
    }),
  }
})

it.each(['web', 'email', 'spam'])('applies the reply contract for %s tickets', async (scenario) => {
  history.replaceState({}, '', '/?state=open')
  const states: (string | null)[] = []
  let revision = 1
  let note = ''
  const source = scenario === 'web' ? 'web' : 'email'
  let state = scenario === 'spam' ? 'spam' : 'new'
  let patch: Record<string, unknown> | undefined
  const inboundId = '01950000-0000-7000-8000-000000000023'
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
  const staffPrincipal = {
    id: 'staff-1',
    username: 'staff',
    display_name: 'Staff',
    consent_required: false,
    closure_effective_at: null,
    is_super_admin: false,
    permissions: ['feedback.read', 'feedback.manage'],
    grants: [
      { permission: 'feedback.read', school: '*', campus: '*', module: '*', group_id: '*' },
      { permission: 'feedback.manage', school: '*', campus: '*', module: '*', group_id: '*' },
    ],
  }
  let replyPayload: { body?: string; reason?: string } | undefined
  let replyKey: string | null = null
  const ticketId = '01950000-0000-7000-8000-000000000021'
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    if (url.pathname === '/api/v1/auth/session') {
      return Response.json(staffPrincipal)
    }
    if (url.pathname === '/api/v1/admin/feedback/tickets') {
      states.push(url.searchParams.get('state'))
      return Response.json({
        items: [
          {
            id: ticketId,
            ticket_no: 'FB000000000001',
            source,
            category: 'bug',
            subject: 'Search glitch',
            state,
            suspicious: false,
            revision: 1,
            created_at: '2026-03-01T00:00:00Z',
            updated_at: '2026-03-01T00:00:00Z',
          },
        ],
      })
    }
    if (url.pathname === `/api/v1/admin/feedback/tickets/${ticketId}`) {
      if (request.method === 'PATCH') {
        const body = await request.json()
        patch = body
        state = body.state ?? state
        note = body.internal_note
        revision++
      }
      return Response.json({
        id: ticketId,
        ticket_no: 'FB000000000001',
        source,
        category: 'bug',
        subject: 'Search glitch',
        state,
        suspicious: false,
        internal_note: note,
        revision,
        messages: [{ id: inboundId, direction: 'inbound', author_name: 'Sender', body: 'Details',
          delivery_state: 'delivered', created_at: '2026-03-01T00:00:00Z', attachments: [] }],
        created_at: '2026-03-01T00:00:00Z',
        updated_at: '2026-03-01T00:00:00Z',
      })
    }
    if (url.pathname === `/api/v1/admin/feedback/tickets/${ticketId}/replies` && request.method === 'POST') {
      state = 'processing'
      revision++
      replyKey = request.headers.get('Idempotency-Key')
      replyPayload = (await request.json()) as { body?: string; reason?: string }
      return Response.json({
        id: '01950000-0000-7000-8000-000000000022',
        direction: 'outbound',
        author_name: 'Staff',
        body: replyPayload.body ?? '',
        delivery_state: 'delivered',
        attachments: [],
        created_at: '2026-03-01T00:01:00Z',
      })
    }
    return Response.json({})
  })

  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(staffPrincipal, rt.csrf())
    return () => h(FeedbackView)
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'feedback.title' } }],
    admin,
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('Search glitch'))
    await vi.waitFor(() => expect(states.at(-1)).toBe('open'))
    expect(host.querySelector('.sm\\:hidden button')?.textContent).toContain('Search glitch')
    const inspectBtn = [...host.querySelectorAll('button')].find((b) =>
      b.textContent?.includes(admin['zh-CN']['feedback.inspect']),
    )
    inspectBtn!.click()
    await vi.waitFor(() => expect(host.textContent).toContain('Details'))
    const replyTo = host.querySelector<HTMLButtonElement>('[data-testid="feedback-reply-to"]')
    if (state === 'spam') {
      expect(replyTo).toBeNull()
      expect(host.querySelector('[data-testid="admin-feedback-reply-submit"]')).toBeNull()
      return
    }
    if (source === 'email') replyTo!.click()
    else expect(replyTo).toBeNull()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="admin-feedback-reply-input"]')).toBeTruthy())
    const drawer = host.querySelector('[data-testid="feedback-drawer"]')!
    const replyInput = drawer.querySelector<HTMLTextAreaElement>('[data-testid="admin-feedback-reply-input"]')!
    const replySubmit = drawer.querySelector<HTMLButtonElement>('[data-testid="admin-feedback-reply-submit"]')!
    const reasonInputs = drawer.querySelectorAll<HTMLInputElement>('input[name="reason"]')
    const replyReasonInput = reasonInputs[reasonInputs.length - 1]!

    replyInput.value = 'Resolved in patch'
    replyInput.dispatchEvent(new Event('input'))
    await nextTick()
    expect(replySubmit.disabled).toBe(true)

    replyReasonInput.value = 'customer support response'
    replyReasonInput.dispatchEvent(new Event('input'))
    await nextTick()
    expect(replySubmit.disabled).toBe(false)

    const noteInput = drawer.querySelector<HTMLTextAreaElement>('textarea')!
    noteInput.value = 'Saved note'
    noteInput.dispatchEvent(new Event('input'))
    reasonInputs[0]!.value = 'triage'
    reasonInputs[0]!.dispatchEvent(new Event('input'))
    noteInput.closest('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() => expect(note).toBe('Saved note'))
    await vi.waitFor(() => expect(replySubmit.disabled).toBe(false))
    expect(replyInput.value).toBe('Resolved in patch')
    expect(replyReasonInput.value).toBe('customer support response')
    noteInput.value = 'Unsent note'
    noteInput.dispatchEvent(new Event('input'))
    replySubmit.closest('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() => expect(replyPayload).toEqual({
      body: 'Resolved in patch', reason: 'customer support response',
      ...(source === 'email' ? { reply_to_message_id: inboundId } : {}),
    }))
    expect(replyKey).toBeTruthy()
    await vi.waitFor(() => expect(replyInput.value).toBe(''))
    expect(noteInput.value).toBe('Unsent note')
    const status = drawer.querySelector('[data-testid="feedback-status-select"]')!
    await vi.waitFor(() => expect(status.textContent).toContain(admin['zh-CN']['feedback.states.processing']))
    reasonInputs[0]!.value = 'follow up'
    reasonInputs[0]!.dispatchEvent(new Event('input'))
    await vi.waitFor(() => expect(noteInput.closest('form')!.querySelector('button')!.disabled).toBe(false))
    noteInput.closest('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() => expect(patch).toEqual({
      expected_revision: 3, internal_note: 'Unsent note', reason: 'follow up',
    }))
    expect(state).toBe('processing')
  } finally {
    app.unmount()
    history.replaceState({}, '', '/')
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    vi.unstubAllGlobals()
  }
})
