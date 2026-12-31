// @vitest-environment jsdom
import { nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { t, button, field, testId, set, mount } from './adminTestHarness'
import ClosuresView from './users/ClosuresView.vue'
import UsersView from './users/UsersView.vue'
import LegalView from './legal/LegalView.vue'
import RolesView from './access/RolesView.vue'

function legalFixture() {
  return {
    slug: 'terms',
    version: 'v1',
    id: 'draft',
    revision: 4,
    status: 'draft',
    effective_date: '2026-03-01',
    require_reread: false,
    translations: {
      'zh-CN': { title: 'A', markdown: 'Body A' },
      'ar-EG': { title: '', markdown: 'Incomplete' },
    },
  }
}

it('E04-001/003/005 renders LTR digest, preserves partial translations on fill and RTL on Arabic', async () => {
  const draft = legalFixture()
  const preview = { ...draft, ready_to_publish: true, publication_digest: 'a'.repeat(64) }
  const { host } = await mount(LegalView, ({ pathname }) => {
    if (pathname.endsWith('/documents'))
      return Response.json([{ slug: 'terms', requires_consent: true, versions: [draft] }])
    if (pathname.endsWith('/variables')) return Response.json([])
    if (pathname.endsWith('/preview')) return Response.json(preview)
    return Response.json(draft)
  })
  await vi.waitFor(() => button(host, 'legal.editDraft').click())
  await vi.waitFor(() => expect(testId(host, 'legal-md-zh-CN')?.value).toBe('Body A'))
  testId(host, 'legal-preview-btn').click()
  await vi.waitFor(() => expect(testId(host, 'legal-publish-btn')).toBeTruthy())
  expect(host.querySelector('[dir=ltr].ant-typography')?.textContent).toContain(
    preview.publication_digest,
  )
  set(field(host, 'aside input[name=reason]'), 'first reason')
  testId(host, 'legal-fill-locales-btn').click()
  const arabicTab = [...host.querySelectorAll<HTMLElement>('aside [role=tab]')].find(
    (b) => b.textContent === 'ar-EG',
  )!
  arabicTab.click()
  await vi.waitFor(() => expect(testId(host, 'legal-md-ar-EG')?.value).toBe('Incomplete'))
  expect(testId(host, 'legal-md-ar-EG').getAttribute('dir')).toBe('rtl')
  field(host, 'aside .close').click()
  await nextTick()
  button(host, 'legal.editDraft').click()
  await vi.waitFor(() => expect(field(host, 'aside input[name=reason]')?.value).toBe(''))
})

const editableRole = {
  code: 'staff',
  id: '1',
  revision: 4,
  is_system: false,
  reserved: false,
  permissions: ['users.read'],
}
const roleRows = (role: typeof editableRole) =>
  Response.json([{ ...role, code: 'super_admin', id: '2', is_system: true }, role])
function submitRole(host: Element) {
  host.querySelector('aside form')!.dispatchEvent(new Event('submit', { cancelable: true }))
}

it('E04-027 chains returned revisions across role updates and deletion', async () => {
  let role = editableRole
  const writes: unknown[] = []
  const { host } = await mount(RolesView, async (url, req) => {
    if (req.method === 'GET') return roleRows(role)
    const body = await req.json()
    writes.push([req.method, url.pathname, body])
    if (req.method === 'DELETE') return new Response(null, { status: 204 })
    role = { ...role, code: body.code, revision: role.revision + 3 }
    return Response.json(role)
  })
  for (const code of ['first', 'second', '']) {
    await vi.waitFor(() => expect(button(host, code ? 'roles.edit' : 'roles.delete')).toBeTruthy())
    button(host, code ? 'roles.edit' : 'roles.delete').click()
    await nextTick()
    if (code) set(field(host, 'aside input[name=code]'), code)
    else set(field(host, 'aside input[name=reason]'), 'retired')
    submitRole(host)
    await vi.waitFor(() => expect(host.querySelector('aside')).toBeNull())
  }
  const path = '/api/v1/admin/roles/1'
  expect(writes).toEqual([
    ['PUT', path, { code: 'first', permissions: ['users.read'], expected_revision: 4 }],
    ['PUT', path, { code: 'second', permissions: ['users.read'], expected_revision: 7 }],
    ['DELETE', path, { expected_revision: 10, reason: 'retired' }],
  ])
})

it('E04-028/029 hides actionable filters on disabled users and retries blocked closures after confirmation', async () => {
  const calls: URL[] = []
  const blocked = {
    id: 'one',
    username: 'test',
    status: 'closing',
    actionable: true,
    closure_blocked_at: '2026-01-01T02:03:04Z',
    closure_blocked_reason: 'dependency',
  }
  const { host } = await mount(ClosuresView, (url, req) => {
    calls.push(url)
    return req.method === 'POST'
      ? new Response(null, { status: 204 })
      : Response.json({ items: [blocked] })
  })
  await vi.waitFor(() => expect(host.textContent).toContain('dependency'))
  button(host, 'page.common.retry').click()
  await nextTick()
  expect(calls).toHaveLength(1)
  field(host, 'aside .ok').click()
  await vi.waitFor(() => expect(calls.some((url) => url.pathname.endsWith('/retry'))).toBe(true))
  set(field(host, 'select'), 'disabled')
  await vi.waitFor(() => expect(calls.at(-1)?.searchParams.get('status')).toBe('disabled'))
  expect(calls.at(-1)?.searchParams.has('actionable')).toBe(false)
  expect(host.querySelector('.ant-switch')).toBeNull()
})

it('G03-007 E04-036 separates same-minute sessions, shows read errors and revokes the selected login', async () => {
  let failed = true
  const writes: string[] = []
  const user = {
    id: 'test',
    username: 'user',
    display_name: 'User',
    status: 'active',
    created_at: '2026-01-01T00:00:00Z',
  }
  const { host } = await mount(UsersView, ({ pathname }, req) => {
    if (req.method !== 'GET') {
      writes.push(pathname)
      return new Response(null, { status: 204 })
    }
    if (pathname.endsWith('/users')) return Response.json({ items: [user] })
    if (!pathname.endsWith('/sessions')) return Response.json(user)
    if (failed) return Response.json({ code: 'internal' }, { status: 500 })
    return Response.json(
      [1, 2].map((i) => ({
        id: 'hidden-' + i,
        client_kind: 'web',
        created_at: '2026-03-01T10:00:0' + i + 'Z',
        expires_at: '2026-06-01T01:01:01Z',
        device_label: '',
      })),
    )
  })
  await vi.waitFor(() => expect(button(host, 'users.inspect')).toBeTruthy())
  button(host, 'users.inspect').click()
  await vi.waitFor(() => expect(button(host, 'page.common.retry')).toBeTruthy())
  failed = false
  button(host, 'page.common.retry').click()
  await vi.waitFor(() => expect(host.textContent).toContain('#2'))
  expect(host.textContent).not.toContain('hidden-')
  expect(host.textContent).toContain(':02')
  button(host, 'users.revokeSession').click()
  await vi.waitFor(() => expect(writes).toEqual(['/api/v1/admin/users/test/sessions/hidden-1']))
})

it('E04-004 sends explicit clears for the effective date and existing translations', async () => {
  const draft = legalFixture()
  let input: unknown
  const { host } = await mount(LegalView, async ({ pathname }, req) => {
    if (pathname.endsWith('/documents'))
      return Response.json([{ slug: 'terms', versions: [draft] }])
    if (pathname.endsWith('/variables')) return Response.json([])
    if (req.method === 'PUT') {
      input = await req.json()
      return Response.json({ ...draft, revision: 5, effective_date: '', translations: {} })
    }
    return Response.json(draft)
  })
  await vi.waitFor(() => expect(button(host, 'legal.editDraft')).toBeTruthy())
  button(host, 'legal.editDraft').click()
  await vi.waitFor(() => expect(testId(host, 'legal-title-zh-CN')?.value).toBe('A'))
  set(testId(host, 'legal-title-zh-CN'), '')
  set(testId(host, 'legal-md-zh-CN'), '')
  set(field(host, 'aside input[placeholder="2026-03-01"]'), '')
  await nextTick()
  testId(host, 'legal-save-draft-btn').click()
  await vi.waitFor(() =>
    expect(input).toMatchObject({
      expected_revision: 4,
      effective_date: '',
      translations: { 'zh-CN': { title: '', markdown: '' } },
    }),
  )
  await vi.waitFor(() => expect(testId(host, 'legal-preview-btn').disabled).toBe(false))
})

it('G03-011 labels unknown role permissions without exposing a missing dictionary key', async () => {
  const { host } = await mount(RolesView, () =>
    Response.json([{ code: 'staff', id: 'role', permissions: ['feedback.reply', 'users.read'] }]),
  )
  await vi.waitFor(() => expect(host.textContent).toContain('feedback.reply'))
  expect(host.textContent).not.toContain('permission.feedback.reply')
  expect(host.textContent).toContain(t('permission.users.read'))
})
