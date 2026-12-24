// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { createShell } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import GroupDetailView from './GroupDetailView.vue'

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  localStorage.clear()
  history.replaceState({}, '', '/')
})

const sampleGroup = {
  id: '01944000-0000-7000-8000-00000000a101',
  short_code: '8511111111',
  school: 'east',
  campus: 'main',
  kind: 'study',
  name: 'Algorithms Study Circle',
  description: 'Weekly problem solving.',
  tags: ['cs'],
  join_mode: 'open',
  visibility: 'school',
  member_limit: 200,
  member_count: 2,
  state: 'published',
  revision: 3,
  my_role: 'owner',
  mine: true,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

async function mountDetail() {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', '/groups/8511111111')
  const zh = messages.initial['zh-CN']
  const host = document.createElement('div')
  document.body.append(host)
  const app = createShell(
    defineComponent(() => () => h(RouterView)),
    [{ path: '/groups/:code', component: GroupDetailView, meta: { title: 'groups.title' } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)
  await vi.waitFor(() => expect(host.textContent).toContain('Algorithms Study Circle'))
  return { host, zh }
}

it('ignores late invite creation response after switching away from invites tab', async () => {
  let resolveInvite: ((res: Response) => void) | undefined
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'owner', display_name: 'Owner', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json(sampleGroup)
    }
    if (url.pathname.endsWith('/announcements') || url.pathname.endsWith('/members') || url.pathname.endsWith('/invites')) {
      if (r.method === 'POST' && url.pathname.endsWith('/invites')) {
        return new Promise<Response>((resolve) => {
          resolveInvite = resolve
        })
      }
      return Response.json({ items: [], next_cursor: '' })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const findTab = (label: string) =>
    Array.from(host.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
      (b) => b.textContent?.trim() === label,
    )
  const invitesTab = findTab(zh['groups.tabs.invites'])
  expect(invitesTab).toBeTruthy()
  invitesTab!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['groups.createInvite']))

  const createBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['groups.createInvite']),
  )
  createBtn!.click()
  await vi.waitFor(() => expect(resolveInvite).toBeTruthy())

  // Switch away to Announcements BEFORE the invite creation response resolves.
  findTab(zh['groups.tabs.announcements'])!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['groups.newAnnouncement']))

  resolveInvite!(
    Response.json({
      id: 'inv-1',
      code_prefix: 'grp_late12',
      code: 'grp_late1234567890abcdef',
      max_uses: 20,
      used_count: 0,
      expires_at: '2026-12-31T00:00:00Z',
      created_at: '2026-12-24T00:00:00Z',
    }),
  )
  await new Promise((r) => setTimeout(r, 20))

  // Switching back to Invites must NOT display the stale late invite code!
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['groups.createInvite']))
  expect(host.querySelector('[data-testid="fresh-invite-code"]')).toBeNull()
})

it('retries archive action rather than edit form when archive fails with uncertain network error', async () => {
  const patchPayloads: Record<string, unknown>[] = []
  let attempt = 0
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'owner', display_name: 'Owner', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json(sampleGroup)
    }
    if (url.pathname.endsWith('/announcements')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/groups/' + sampleGroup.id) && r.method === 'PATCH') {
      const body = (await r.json()) as Record<string, unknown>
      patchPayloads.push(body)
      attempt++
      if (attempt === 1) {
        throw new TypeError('Failed to fetch')
      }
      return Response.json({
        id: sampleGroup.id,
        short_code: sampleGroup.short_code,
        state: 'archived',
        revision: 4,
      })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const editBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['groups.edit']),
  )
  editBtn!.click()

  await vi.waitFor(() =>
    expect(document.body.textContent).toContain(zh['groups.archiveAction']),
  )
  // Mutate the name input in the edit form before clicking Archive.
  const nameInput = document.querySelector<HTMLInputElement>('[role="dialog"] input[required]')
  expect(nameInput).toBeTruthy()
  nameInput!.value = 'Unintended Edited Name'
  nameInput!.dispatchEvent(new Event('input', { bubbles: true }))

  const archiveBtn = Array.from(document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')).find(
    (b) => b.textContent?.trim() === zh['groups.archiveAction'],
  )
  archiveBtn!.click()

  await vi.waitFor(() =>
    expect(document.body.textContent).toContain(zh['common.retryOriginal']),
  )
  const retryBtn = Array.from(document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')).find(
    (b) => b.textContent?.trim() === zh['common.retryOriginal'],
  )
  retryBtn!.click()

  await vi.waitFor(() => expect(patchPayloads).toHaveLength(2))
  expect(patchPayloads[0]).toEqual({ expected_revision: 3, archive: true })
  expect(patchPayloads[1]).toEqual({ expected_revision: 3, archive: true })
})
