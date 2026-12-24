// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { Toaster, toast as sonnerToast } from 'vue-sonner'
import { createShell } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import GroupDetailView from './GroupDetailView.vue'

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.restoreAllMocks()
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

const secondGroup = {
  ...sampleGroup,
  id: '01944000-0000-7000-8000-00000000a202',
  short_code: '8522222222',
  name: 'Systems Reading Group',
}

async function mountDetail(code = '8511111111', expectedName = 'Algorithms Study Circle') {
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', '/groups/' + code)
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
  await vi.waitFor(() => expect(host.textContent).toContain(expectedName))
  return { host, zh, router: app.config.globalProperties.$router }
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

it('R04: keeps revoke and create invite retry channels isolated so revoke retry never triggers a second create', async () => {
  let postCreateCount = 0
  let deleteRevokeCount = 0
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
    if (url.pathname.endsWith('/invites') && r.method === 'GET') {
      return Response.json({
        items: [
          {
            id: 'inv-existing',
            code_prefix: 'grp_exist1',
            max_uses: 10,
            used_count: 1,
            expires_at: '2026-12-31T00:00:00Z',
            created_at: '2026-12-24T00:00:00Z',
          },
        ],
        next_cursor: '',
      })
    }
    if (url.pathname.endsWith('/invites') && r.method === 'POST') {
      postCreateCount++
      return Response.json({
        id: 'inv-new',
        code_prefix: 'grp_new123',
        code: 'grp_new1234567890abcdef',
        max_uses: 20,
        used_count: 0,
        expires_at: '2026-12-31T00:00:00Z',
        created_at: '2026-12-24T00:00:00Z',
      })
    }
    if (url.pathname.endsWith('/invites/inv-existing') && r.method === 'DELETE') {
      deleteRevokeCount++
      if (deleteRevokeCount === 1) {
        throw new TypeError('Failed to fetch')
      }
      return new Response(null, { status: 204 })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const invitesTab = Array.from(host.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
    (b) => b.textContent?.trim() === zh['groups.tabs.invites'],
  )
  invitesTab!.click()
  await vi.waitFor(() => expect(host.textContent).toContain('grp_exist1'))

  // 1) Revoke existing invite -> fails with uncertain network error.
  const revokeBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['groups.revoke'],
  )
  revokeBtn!.click()
  await vi.waitFor(() =>
    expect(host.querySelector('[data-testid="invite-revoke-notice"]')?.textContent).toContain(
      zh['common.retryOriginal'],
    ),
  )

  // 2) Create a new invite (succeeds).
  const createBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['groups.createInvite']),
  )
  createBtn!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="fresh-invite-code"]')).toBeTruthy())
  expect(postCreateCount).toBe(1)

  // 3) Click retry on the revoke MutationNotice -> MUST replay DELETE, NEVER POST create!
  const retryRevokeBtn = Array.from(
    host.querySelectorAll<HTMLButtonElement>('[data-testid="invite-revoke-notice"] button'),
  ).find((b) => b.textContent?.trim() === zh['common.retryOriginal'])
  expect(retryRevokeBtn).toBeTruthy()
  retryRevokeBtn!.click()

  await vi.waitFor(() => expect(deleteRevokeCount).toBe(2))
  expect(postCreateCount).toBe(1)
})

it('R05: locks inputs while in-flight and replays exact frozen payload and Idempotency-Key on retry', async () => {
  let rejectFirst: ((err: unknown) => void) | undefined
  const attempts: { body: Record<string, unknown>; key: string | null }[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'owner', display_name: 'Owner', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json(sampleGroup)
    }
    if (url.pathname.endsWith('/announcements') && r.method === 'GET') {
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/announcements') && r.method === 'POST') {
      const body = (await r.json()) as Record<string, unknown>
      attempts.push({ body, key: r.headers.get('Idempotency-Key') })
      if (attempts.length === 1) {
        return new Promise<Response>((_res, rej) => {
          rejectFirst = rej
        })
      }
      return Response.json({
        id: 'ann-1',
        author_id: 'u1',
        title: body.title,
        body: body.body,
        pinned: Boolean(body.pinned),
        revision: 1,
        created_at: '2026-12-24T00:00:00Z',
        updated_at: '2026-12-24T00:00:00Z',
      })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const newAnnBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['groups.newAnnouncement']),
  )
  newAnnBtn!.click()

  await vi.waitFor(() =>
    expect(document.querySelector('[role="dialog"] input[name="announcement-title"]')).toBeTruthy(),
  )
  const titleInput = document.querySelector<HTMLInputElement>(
    '[role="dialog"] input[name="announcement-title"]',
  )!
  const bodyInput = document.querySelector<HTMLTextAreaElement>(
    '[role="dialog"] textarea[name="announcement-body"]',
  )!
  titleInput.value = 'Original Title'
  titleInput.dispatchEvent(new Event('input', { bubbles: true }))
  bodyInput.value = 'Original Body'
  bodyInput.dispatchEvent(new Event('input', { bubbles: true }))

  const publishBtn = Array.from(document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')).find(
    (b) => b.textContent?.trim() === zh['groups.publishAnnouncement'],
  )!
  await vi.waitFor(() => expect(publishBtn.disabled).toBe(false))
  publishBtn.click()

  await vi.waitFor(() => expect(rejectFirst).toBeTruthy())
  // Inputs MUST be locked while request is in-flight!
  expect(titleInput.disabled).toBe(true)
  expect(bodyInput.disabled).toBe(true)

  // Even if live DOM values were mutated programmatically before failure, frozen payload stays immutable.
  bodyInput.value = 'Tampered Body'
  bodyInput.dispatchEvent(new Event('input', { bubbles: true }))
  rejectFirst!(new TypeError('Failed to fetch'))

  await vi.waitFor(() =>
    expect(document.body.textContent).toContain(zh['common.retryOriginal']),
  )
  expect(titleInput.disabled).toBe(true)
  expect(bodyInput.disabled).toBe(true)

  const retryBtn = Array.from(document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')).find(
    (b) => b.textContent?.trim() === zh['common.retryOriginal'],
  )!
  retryBtn.click()

  await vi.waitFor(() => expect(attempts).toHaveLength(2))
  expect(attempts[0].body).toEqual({ title: 'Original Title', body: 'Original Body', pinned: false })
  expect(attempts[1].body).toEqual(attempts[0].body)
  expect(attempts[0].key).toBeTruthy()
  expect(attempts[1].key).toBe(attempts[0].key)
})

it('R06: shows Join button instead of requestPending when join_mode is open', async () => {
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u2', username: 'bob', display_name: 'Bob', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json({
        ...sampleGroup,
        join_mode: 'open',
        my_role: '',
        mine: false,
        my_request_state: 'pending',
      })
    }
    if (url.pathname.endsWith('/announcements')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  expect(host.textContent).toContain(zh['groups.joinAction'])
  expect(host.textContent).not.toContain(zh['groups.requestPending'])
})

it('R07: synchronously leaves invites tab and hides panel when group transitions to removed', async () => {
  let groupState: 'published' | 'removed' = 'published'
  let inviteGetCount = 0
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'owner', display_name: 'Owner', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json({ ...sampleGroup, state: groupState })
    }
    if (url.pathname.endsWith('/invites') && r.method === 'GET') {
      inviteGetCount++
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/announcements')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/leave') && r.method === 'POST') {
      groupState = 'removed'
      return Response.json({
        id: sampleGroup.id,
        short_code: sampleGroup.short_code,
        state: 'removed',
        revision: 4,
      })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const invitesTab = Array.from(host.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
    (b) => b.textContent?.trim() === zh['groups.tabs.invites'],
  )
  invitesTab!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeTruthy())

  // Trigger a mutation that invalidates group-detail and transitions state -> removed.
  const leaveBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['groups.leave'],
  )!
  leaveBtn.click()

  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeNull())
  expect(host.querySelector('[data-testid="invite-revoke-notice"]')).toBeNull()
  const annTab = Array.from(host.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
    (b) => b.textContent?.trim() === zh['groups.tabs.announcements'],
  )
  expect(annTab?.getAttribute('aria-selected')).toBe('true')
  const invitesAfterTransition = inviteGetCount
  await new Promise((r) => setTimeout(r, 30))
  expect(inviteGetCount).toBe(invitesAfterTransition)
})

it('R08: invalidates and refetches announcements when delete retry returns 404', async () => {
  let annItems = [
    {
      id: 'ann-gone',
      author_id: 'u1',
      author_username: 'owner',
      author_display_name: 'Owner',
      title: 'Already Deleted On Server',
      body: 'Body text',
      pinned: false,
      revision: 1,
      created_at: '2026-12-24T00:00:00Z',
      updated_at: '2026-12-24T00:00:00Z',
    },
  ]
  let deleteCalls = 0
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'owner', display_name: 'Owner', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json(sampleGroup)
    }
    if (url.pathname.endsWith('/announcements') && r.method === 'GET') {
      return Response.json({ items: annItems, next_cursor: '' })
    }
    if (url.pathname.endsWith('/announcements/ann-gone') && r.method === 'DELETE') {
      deleteCalls++
      if (deleteCalls === 1) {
        // Server actually deleted it before the network dropped!
        annItems = []
        throw new TypeError('Failed to fetch')
      }
      return Response.json({ code: 'not_found', message: 'not found' }, { status: 404 })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  await vi.waitFor(() => expect(host.textContent).toContain('Already Deleted On Server'))

  const delBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
    b.textContent?.includes(zh['groups.deleteAction']),
  )!
  delBtn.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['common.retryOriginal']))

  const retryBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['common.retryOriginal'],
  )!
  retryBtn.click()

  // 404 triggers invalidate -> authoritative refetch removes the deleted item from DOM!
  await vi.waitFor(() => expect(host.textContent).not.toContain('Already Deleted On Server'))
  expect(deleteCalls).toBe(2)
})

it('R09: resets invite maxUses and expiresDays inputs when navigating to another group', async () => {
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'owner', display_name: 'Owner', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json(sampleGroup)
    }
    if (url.pathname.endsWith('/groups/8522222222')) {
      return Response.json(secondGroup)
    }
    if (url.pathname.endsWith('/announcements') || url.pathname.endsWith('/invites')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    return Response.json({})
  })

  const { host, zh, router } = await mountDetail()
  const findTab = (label: string) =>
    Array.from(host.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
      (b) => b.textContent?.trim() === label,
    )
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('input[name="invite-max-uses"]')).toBeTruthy())

  const maxUses = host.querySelector<HTMLInputElement>('input[name="invite-max-uses"]')!
  const expiresDays = host.querySelector<HTMLInputElement>('input[name="invite-expires-days"]')!
  maxUses.value = '99'
  maxUses.dispatchEvent(new Event('input', { bubbles: true }))
  expiresDays.value = '14'
  expiresDays.dispatchEvent(new Event('input', { bubbles: true }))
  expect(maxUses.value).toBe('99')
  expect(expiresDays.value).toBe('14')

  await router.push('/groups/8522222222')
  await vi.waitFor(() => expect(host.textContent).toContain('Systems Reading Group'))
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('input[name="invite-max-uses"]')).toBeTruthy())

  expect(host.querySelector<HTMLInputElement>('input[name="invite-max-uses"]')!.value).toBe('20')
  expect(host.querySelector<HTMLInputElement>('input[name="invite-expires-days"]')!.value).toBe('7')
})

it('F02: late invite response from Group A does not clear Group B uncertain retry Idempotency-Key', async () => {
  let resolveA: ((res: Response) => void) | undefined
  const groupBKeys: (string | null)[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'owner', display_name: 'Owner', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json(sampleGroup)
    }
    if (url.pathname.endsWith('/groups/8522222222')) {
      return Response.json(secondGroup)
    }
    if (url.pathname.endsWith(`/groups/${sampleGroup.id}/invites`) && r.method === 'POST') {
      return new Promise<Response>((resolve) => {
        resolveA = resolve
      })
    }
    if (url.pathname.endsWith(`/groups/${secondGroup.id}/invites`) && r.method === 'POST') {
      groupBKeys.push(r.headers.get('Idempotency-Key'))
      if (groupBKeys.length === 1) {
        throw new TypeError('Failed to fetch')
      }
      return Response.json({
        id: 'inv-b',
        code_prefix: 'grp_bbb123',
        code: 'grp_bbb1234567890abcdef',
        max_uses: 20,
        used_count: 0,
        expires_at: '2026-12-31T00:00:00Z',
        created_at: '2026-12-24T00:00:00Z',
      })
    }
    if (url.pathname.endsWith('/announcements') || url.pathname.endsWith('/invites')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    return Response.json({})
  })

  const { host, zh, router } = await mountDetail()
  const findTab = (label: string) =>
    Array.from(host.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
      (b) => b.textContent?.trim() === label,
    )
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeTruthy())
  host.querySelector<HTMLButtonElement>('[data-testid="invite-create-form"] button[type="submit"]')!.click()
  await vi.waitFor(() => expect(resolveA).toBeTruthy())

  // Navigate to Group B while Group A's invite creation is still in-flight.
  await router.push('/groups/8522222222')
  await vi.waitFor(() => expect(host.textContent).toContain('Systems Reading Group'))
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeTruthy())

  // Group B invite creation fails with uncertain network error.
  host.querySelector<HTMLButtonElement>('[data-testid="invite-create-form"] button[type="submit"]')!.click()
  await vi.waitFor(() =>
    expect(host.querySelector('[data-testid="invite-create-form"]')?.textContent).toContain(
      zh['common.retryOriginal'],
    ),
  )

  // Group A's late response now resolves.
  resolveA!(
    Response.json({
      id: 'inv-a',
      code_prefix: 'grp_aaa123',
      code: 'grp_aaa1234567890abcdef',
      max_uses: 20,
      used_count: 0,
      expires_at: '2026-12-31T00:00:00Z',
      created_at: '2026-12-24T00:00:00Z',
    }),
  )
  await new Promise((r) => setTimeout(r, 30))

  // Retry Group B -> MUST reuse Group B's original Idempotency-Key!
  const retryBtn = Array.from(
    host.querySelectorAll<HTMLButtonElement>('[data-testid="invite-create-form"] button'),
  ).find((b) => b.textContent?.trim() === zh['common.retryOriginal'])!
  retryBtn.click()

  await vi.waitFor(() => expect(groupBKeys).toHaveLength(2))
  expect(groupBKeys[0]).toBeTruthy()
  expect(groupBKeys[1]).toBe(groupBKeys[0])
})

it('F03: clears manager tab and fresh invite plaintext when non-owner admin receives 404', async () => {
  let group404 = false
  let inviteGetCount = 0
  const adminGroup = { ...sampleGroup, my_role: 'admin', mine: false }
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u2', username: 'adm', display_name: 'Admin', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      if (group404) {
        return Response.json({ code: 'not_found', message: 'not found' }, { status: 404 })
      }
      return Response.json(adminGroup)
    }
    if (url.pathname.endsWith('/invites') && r.method === 'POST') {
      return Response.json({
        id: 'inv-secret',
        code_prefix: 'grp_sec123',
        code: 'grp_sec1234567890abcdef',
        max_uses: 20,
        used_count: 0,
        expires_at: '2026-12-31T00:00:00Z',
        created_at: '2026-12-24T00:00:00Z',
      })
    }
    if (url.pathname.endsWith('/invites') && r.method === 'GET') {
      inviteGetCount++
      if (group404) {
        return Response.json({ code: 'not_found', message: 'not found' }, { status: 404 })
      }
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/announcements')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const findTab = (label: string) =>
    Array.from(host.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
      (b) => b.textContent?.trim() === label,
    )
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeTruthy())

  // Create invite -> plaintext shown.
  host.querySelector<HTMLButtonElement>('[data-testid="invite-create-form"] button[type="submit"]')!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="fresh-invite-code"]')).toBeTruthy())

  // Group is removed -> admin gets 404 on reconnect refetch.
  group404 = true
  window.dispatchEvent(new Event('offline'))
  window.dispatchEvent(new Event('online'))
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeNull())
  const invitesAt404 = inviteGetCount

  // Another reconnect while still 404 MUST NOT re-request /invites!
  window.dispatchEvent(new Event('offline'))
  window.dispatchEvent(new Event('online'))
  await new Promise((r) => setTimeout(r, 30))
  expect(inviteGetCount).toBe(invitesAt404)

  // Group is later restored -> refetch returns 200 -> tab is announcements and old plaintext is gone!
  group404 = false
  window.dispatchEvent(new Event('offline'))
  window.dispatchEvent(new Event('online'))
  await vi.waitFor(() => expect(host.textContent).toContain('Algorithms Study Circle'))
  expect(findTab(zh['groups.tabs.announcements'])?.getAttribute('aria-selected')).toBe('true')

  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeTruthy())
  expect(host.querySelector('[data-testid="fresh-invite-code"]')).toBeNull()
})

it('F04: isolates join and leave notices and clears stale join error once membership is confirmed', async () => {
  let isMember = false
  const actions: string[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u2', username: 'bob', display_name: 'Bob', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json({
        ...sampleGroup,
        my_role: isMember ? 'member' : '',
        mine: false,
      })
    }
    if (url.pathname.endsWith('/announcements')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/join') && r.method === 'POST') {
      actions.push('join')
      // Server actually succeeded before network dropped!
      isMember = true
      throw new TypeError('Failed to fetch')
    }
    if (url.pathname.endsWith('/leave') && r.method === 'POST') {
      actions.push('leave')
      isMember = false
      return Response.json({
        id: sampleGroup.id,
        short_code: sampleGroup.short_code,
        state: 'published',
        revision: 3,
      })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const joinBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['groups.joinAction'],
  )!
  joinBtn.click()
  await vi.waitFor(() =>
    expect(host.querySelector('[data-testid="group-join-notice"]')?.textContent).toContain(
      zh['common.retryOriginal'],
    ),
  )

  // Network reconnects and detail confirms user is already a member -> stale join notice clears!
  window.dispatchEvent(new Event('offline'))
  window.dispatchEvent(new Event('online'))
  await vi.waitFor(() =>
    expect(
      Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
        (b) => b.textContent?.trim() === zh['groups.leave'],
      ),
    ).toBeTruthy(),
  )
  expect(host.querySelector('[data-testid="group-join-notice"]')?.textContent?.trim()).toBe('')

  // User leaves -> succeeds cleanly with NO stale retry notice remaining!
  const leaveBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['groups.leave'],
  )!
  leaveBtn.click()
  await vi.waitFor(() => expect(actions).toEqual(['join', 'leave']))
  expect(host.querySelector('[data-testid="group-join-notice"]')?.textContent?.trim()).toBe('')
  expect(host.querySelector('[data-testid="group-leave-notice"]')?.textContent?.trim()).toBe('')
})

it('N01: keeps in-flight and uncertain leave mutation locked across transient 404 to 200 recovery', async () => {
  for (const mode of ['inflight', 'uncertain'] as const) {
    let group404 = false
    let resolveLeave: ((res: Response) => void) | undefined
    const leaveKeys: (string | null)[] = []
    vi.stubGlobal('fetch', async (r: Request) => {
      const url = new URL(r.url)
      if (url.pathname.endsWith('/auth/session')) {
        return Response.json({ id: 'u2', username: 'bob', display_name: 'Bob', grants: [], permissions: [] })
      }
      if (url.pathname.endsWith('/groups/8511111111')) {
        if (group404) {
          return Response.json({ code: 'not_found', message: 'not found' }, { status: 404 })
        }
        return Response.json({ ...sampleGroup, my_role: 'member', mine: false })
      }
      if (url.pathname.endsWith('/announcements')) {
        return Response.json({ items: [], next_cursor: '' })
      }
      if (url.pathname.endsWith('/leave') && r.method === 'POST') {
        leaveKeys.push(r.headers.get('Idempotency-Key'))
        if (mode === 'inflight') {
          return new Promise<Response>((resolve) => {
            resolveLeave = resolve
          })
        }
        if (leaveKeys.length === 1) {
          throw new TypeError('Failed to fetch')
        }
        return Response.json({
          id: sampleGroup.id,
          short_code: sampleGroup.short_code,
          state: 'published',
          revision: 3,
        })
      }
      return Response.json({})
    })

    const { host, zh } = await mountDetail()
    const findLeaveBtn = () =>
      Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
        (b) => b.textContent?.trim() === zh['groups.leave'],
      )
    findLeaveBtn()!.click()

    if (mode === 'inflight') {
      await vi.waitFor(() => expect(resolveLeave).toBeTruthy())
    } else {
      await vi.waitFor(() =>
        expect(host.querySelector('[data-testid="group-leave-notice"]')?.textContent).toContain(
          zh['common.retryOriginal'],
        ),
      )
    }

    // Group temporarily returns 404, then recovers 200 with user still a member.
    group404 = true
    window.dispatchEvent(new Event('offline'))
    window.dispatchEvent(new Event('online'))
    await vi.waitFor(() => expect(findLeaveBtn()).toBeUndefined())

    group404 = false
    window.dispatchEvent(new Event('offline'))
    window.dispatchEvent(new Event('online'))
    await vi.waitFor(() => expect(findLeaveBtn()).toBeTruthy())

    // Leave button MUST remain disabled!
    expect(findLeaveBtn()!.disabled).toBe(true)
    findLeaveBtn()!.click()
    expect(leaveKeys).toHaveLength(1)

    if (mode === 'inflight') {
      resolveLeave!(
        Response.json({
          id: sampleGroup.id,
          short_code: sampleGroup.short_code,
          state: 'published',
          revision: 3,
        }),
      )
      await new Promise((r) => setTimeout(r, 20))
      expect(leaveKeys).toHaveLength(1)
    } else {
      // Retry original button MUST still be visible and reuse the exact original Idempotency-Key!
      const retryBtn = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[data-testid="group-leave-notice"] button'),
      ).find((b) => b.textContent?.trim() === zh['common.retryOriginal'])!
      expect(retryBtn).toBeTruthy()
      retryBtn.click()
      await vi.waitFor(() => expect(leaveKeys).toHaveLength(2))
      expect(leaveKeys[0]).toBeTruthy()
      expect(leaveKeys[1]).toBe(leaveKeys[0])
    }

    stop?.()
    stop = undefined
  }
})

it('N03: preserves join and leave success toasts when invalidation updates membership mid-flight', async () => {
  let isMember = false
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u2', username: 'bob', display_name: 'Bob', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json({ ...sampleGroup, my_role: isMember ? 'member' : '', mine: false })
    }
    if (url.pathname.endsWith('/announcements')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/join') && r.method === 'POST') {
      isMember = true
      return Response.json({ status: 'joined', group_id: sampleGroup.id, short_code: sampleGroup.short_code })
    }
    if (url.pathname.endsWith('/leave') && r.method === 'POST') {
      isMember = false
      return Response.json({
        id: sampleGroup.id,
        short_code: sampleGroup.short_code,
        state: 'published',
        revision: 3,
      })
    }
    return Response.json({})
  })
  document.cookie = 'stuhelper_csrf=test-csrf; Path=/'
  history.replaceState({}, '', '/groups/8511111111')
  const zh = messages.initial['zh-CN']
  const host = document.createElement('div')
  document.body.append(host)
  const app = createShell(
    defineComponent(() => () => h('div', [h(RouterView), h(Toaster)])),
    [{ path: '/groups/:code', component: GroupDetailView, meta: { title: 'groups.title' } }],
    { 'zh-CN': zh },
    {},
  )
  stop = () => {
    sonnerToast.dismiss()
    app.unmount()
    host.remove()
  }
  app.mount(host)
  await vi.waitFor(() => expect(host.textContent).toContain('Algorithms Study Circle'))

  // Join -> success toast MUST render!
  const joinBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['groups.joinAction'],
  )!
  joinBtn.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['groups.joined']))

  // Leave -> success toast MUST render!
  const leaveBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['groups.leave'],
  )!
  leaveBtn.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['groups.left']))
})

it('N04: disables top Join button during uncertain error so user retries with original Idempotency-Key', async () => {
  const joinKeys: (string | null)[] = []
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u2', username: 'bob', display_name: 'Bob', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json({ ...sampleGroup, my_role: '', mine: false })
    }
    if (url.pathname.endsWith('/announcements')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/join') && r.method === 'POST') {
      joinKeys.push(r.headers.get('Idempotency-Key'))
      if (joinKeys.length === 1) {
        throw new TypeError('Failed to fetch')
      }
      return Response.json({ status: 'joined', group_id: sampleGroup.id, short_code: sampleGroup.short_code })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const joinBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['groups.joinAction'],
  )!
  joinBtn.click()
  await vi.waitFor(() =>
    expect(host.querySelector('[data-testid="group-join-notice"]')?.textContent).toContain(
      zh['common.retryOriginal'],
    ),
  )
  // Primary Join button MUST be disabled while uncertain!
  expect(joinBtn.disabled).toBe(true)
  joinBtn.click()
  expect(joinKeys).toHaveLength(1)

  // Clicking Retry original reuses the exact original Idempotency-Key!
  const retryBtn = Array.from(
    host.querySelectorAll<HTMLButtonElement>('[data-testid="group-join-notice"] button'),
  ).find((b) => b.textContent?.trim() === zh['common.retryOriginal'])!
  retryBtn.click()
  await vi.waitFor(() => expect(joinKeys).toHaveLength(2))
  expect(joinKeys[0]).toBeTruthy()
  expect(joinKeys[1]).toBe(joinKeys[0])
})

it('R6-02: closes idle approval join dialog once authoritative detail confirms user is already a member', async () => {
  let isMember = false
  let joinPostCount = 0
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u2', username: 'bob', display_name: 'Bob', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json({
        ...sampleGroup,
        join_mode: 'approval',
        my_role: isMember ? 'member' : '',
        mine: false,
      })
    }
    if (url.pathname.endsWith('/announcements')) {
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/join') && r.method === 'POST') {
      joinPostCount++
      return Response.json({ status: 'pending', group_id: sampleGroup.id, short_code: sampleGroup.short_code })
    }
    return Response.json({})
  })

  const { host, zh } = await mountDetail()
  const applyBtn = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
    (b) => b.textContent?.trim() === zh['groups.applyJoin'],
  )!
  applyBtn.click()
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy())

  // Another tab adds the user to the group; detail refetches with my_role = member.
  isMember = true
  window.dispatchEvent(new Event('offline'))
  window.dispatchEvent(new Event('online'))
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeNull())
  expect(
    Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
      (b) => b.textContent?.trim() === zh['groups.leave'],
    ),
  ).toBeTruthy()
  expect(joinPostCount).toBe(0)
})
