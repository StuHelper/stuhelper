// @vitest-environment jsdom
import { defineComponent, h, nextTick, type Component } from 'vue'
import { afterEach, it, expect, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import AuditView from './features/access/AuditView.vue'
import ModerationPolicies from './features/policies/ModerationPolicies.vue'
import { schoolScope } from './shared/scope'

let dispose: (() => void) | undefined
afterEach(() => {
  dispose?.()
  vi.unstubAllGlobals()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  history.replaceState({}, '', '/')
})
function mount(view: Component, handle: (req: Request) => Promise<Response>) {
  vi.stubGlobal('matchMedia', () => ({
    matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {},
  }))
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  vi.stubGlobal('fetch', handle)
  history.replaceState({}, '', '/?school=east')
  document.cookie = 'stuhelper_csrf=check; Path=/'
  const permissions = ['moderation.configure', 'platform.audit.read']
  const root = defineComponent(() => {
    const runtime = useRuntime()
    runtime.confirmSession({
      is_super_admin: false, username: 'staff', id: 'staff', display_name: 'Staff',
      consent_required: false, closure_effective_at: null, permissions,
      grants: permissions.map((permission) => ({ permission, ...schoolScope('east') })),
    }, runtime.csrf())
    return () => h(view)
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'audit.title' } }], admin, {})
  const host = document.createElement('div')
  document.body.append(host)
  dispose = () => { app.unmount(); host.remove() }
  app.mount(host)
  return host
}
function input(el: HTMLInputElement | HTMLTextAreaElement, value: string) {
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
}
function submit(form: HTMLFormElement) {
  form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
}

it('binds all six filters to the audit cursor until a new search is applied', async () => {
  const queries: URLSearchParams[] = []
  const host = mount(AuditView, async (req) => {
    queries.push(new URL(req.url).searchParams)
    return Response.json({ items: [], cursor: 'opaque-token' })
  })
  await vi.waitFor(() => expect(queries.at(-1)?.get('school')).toBe('east'))
  const form = host.querySelector<HTMLFormElement>('[data-testid="audit-search"]')!
  const fields = {
    actor: '01944000-0000-7000-8000-000000000001', action: 'edit', target_type: 'test',
    target_id: 'item-1', from: '2026-04-01T08:00', until: '2026-04-02T09:00',
  }
  for (const [key, value] of Object.entries(fields)) input(form.querySelector('input[name="' + key + '"]')!, value)
  await nextTick()
  submit(form)
  await vi.waitFor(() => expect(queries.at(-1)?.get('action')).toBe('edit'))
  input(form.querySelector('input[name="action"]')!, 'add')
  await vi.waitFor(() => expect(host.querySelector('[data-testid="audit-next"]')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('[data-testid="audit-next"]')!.click()
  await vi.waitFor(() => expect(queries.at(-1)?.get('cursor')).toBe('opaque-token'))
  expect(Object.fromEntries(queries.at(-1)!)).toMatchObject({
    ...fields, from: new Date(fields.from).toISOString(), until: new Date(fields.until).toISOString(),
  })
  submit(form)
  await vi.waitFor(() => expect(queries.at(-1)?.get('action')).toBe('add'))
  expect(queries.at(-1)?.get('cursor')).toBeFalsy()
})

it('separates audited rule writes from read-only policy preview', async () => {
  const changes: unknown[] = []
  const previews: unknown[] = []
  const host = mount(ModerationPolicies, async (req) => {
    const path = new URL(req.url).pathname
    if (path.endsWith('/east/rules') && req.method === 'POST') {
      changes.push({ key: req.headers.get('Idempotency-Key'), body: await req.json() })
      return Response.json({})
    }
    if (path.endsWith('/east/preview')) {
      previews.push(await req.json())
      return Response.json({ action: 'refer', reason: 'rule', matches: [] })
    }
    return Response.json([])
  })
  await vi.waitFor(() => expect(host.querySelector('[data-testid="rule-form"]')).toBeTruthy())
  const form = host.querySelector<HTMLFormElement>('[data-testid="rule-form"]')!
  input(form.querySelector('input[name="reason"]')!, 'operational change')
  await nextTick()
  submit(form)
  await vi.waitFor(() => expect(changes).toEqual([{
    key: expect.any(String), body: { content_kind: 'review', action: 'refer', reason: 'operational change' },
  }]))
  const preview = host.querySelector<HTMLFormElement>('[data-testid="policy-preview"]')!
  input(preview.querySelector('textarea')!, 'sample')
  await nextTick()
  submit(preview)
  await vi.waitFor(() => expect(previews).toEqual([{ title: '', body: 'sample', content_kind: 'review' }]))
  expect(changes).toHaveLength(1)
})
