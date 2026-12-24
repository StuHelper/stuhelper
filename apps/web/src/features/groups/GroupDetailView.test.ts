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
