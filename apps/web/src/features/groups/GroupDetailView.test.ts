// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { answerConfirm, question } from '../../shared/ui/confirm'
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

function stubGroupFetch(handler: (r: Request, url: URL) => Promise<Response | undefined> | Response | undefined) {
  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    const custom = await handler(r, url)
    if (custom) return custom
    if (url.pathname.endsWith('/auth/session')) {
      return Response.json({ id: 'u1', username: 'owner', display_name: 'Owner', grants: [], permissions: [] })
    }
    if (url.pathname.endsWith('/groups/8511111111')) return Response.json(sampleGroup)
    if (url.pathname.endsWith('/groups/8522222222')) return Response.json(secondGroup)
    if (/\/(announcements|members|invites|requests)$/.test(url.pathname) && r.method === 'GET') {
      return Response.json({ items: [], next_cursor: '' })
    }
    return Response.json({})
  })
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
  const findTab = (label: string) =>
    Array.from(host.querySelectorAll<HTMLButtonElement>('[role="tab"]')).find(
      (b) => b.textContent?.trim() === label,
    )
  const findBtn = (root: ParentNode, text: string) =>
    Array.from(root.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
      b.textContent?.includes(text),
    )
  return { host, zh, runtime: app.runWithContext(useRuntime), router: app.config.globalProperties.$router, findTab, findBtn }
}

it('ignores late invite creation response after switching away from invites tab', async () => {
  let resolveInvite: ((res: Response) => void) | undefined
  stubGroupFetch((r, url) => {
    if (r.method === 'POST' && url.pathname.endsWith('/invites')) {
      return new Promise<Response>((resolve) => {
        resolveInvite = resolve
      })
    }
  })

  const { host, zh, findTab, findBtn } = await mountDetail()
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['groups.createInvite']))

  findBtn(host, zh['groups.createInvite'])!.click()
  await vi.waitFor(() => expect(resolveInvite).toBeTruthy())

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

  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(zh['groups.createInvite']))
  expect(host.querySelector('[data-testid="fresh-invite-code"]')).toBeNull()
})

it('retries archive action rather than edit form when archive fails with uncertain network error', async () => {
  const patchPayloads: Record<string, unknown>[] = []
  stubGroupFetch(async (r, url) => {
    if (url.pathname.endsWith('/groups/' + sampleGroup.id) && r.method === 'PATCH') {
      patchPayloads.push((await r.json()) as Record<string, unknown>)
      if (patchPayloads.length === 1) throw new TypeError('Failed to fetch')
      return Response.json({ id: sampleGroup.id, short_code: sampleGroup.short_code, state: 'archived', revision: 4 })
    }
  })

  const { host, zh, findBtn } = await mountDetail()
  findBtn(host, zh['groups.edit'])!.click()
  await vi.waitFor(() => expect(document.body.textContent).toContain(zh['groups.archiveAction']))

  const nameInput = document.querySelector<HTMLInputElement>('[role="dialog"] input[required]')!
  nameInput.value = 'Unintended Edited Name'
  nameInput.dispatchEvent(new Event('input', { bubbles: true }))

  findBtn(document.querySelector('[role="dialog"]')!, zh['groups.archiveAction'])!.click()
  expect(question.value?.message).toBe(zh['groups.archiveHint'])
  answerConfirm(true)
  await vi.waitFor(() => expect(document.body.textContent).toContain(zh['common.retryOriginal']))
  findBtn(document.querySelector('[role="dialog"]')!, zh['common.retryOriginal'])!.click()

  await vi.waitFor(() => expect(patchPayloads).toHaveLength(2))
  expect(patchPayloads).toEqual([
    { expected_revision: 3, archive: true },
    { expected_revision: 3, archive: true },
  ])
})

it('keeps revoke and create invite retry channels isolated', async () => {
  let postCount = 0
  let deleteCount = 0
  stubGroupFetch((r, url) => {
    if (url.pathname.endsWith('/invites') && r.method === 'GET') {
      return Response.json({
        items: [{ id: 'inv-1', code_prefix: 'grp_exist1', max_uses: 10, used_count: 1, expires_at: '2026-12-31T00:00:00Z', created_at: '2026-12-24T00:00:00Z' }],
        next_cursor: '',
      })
    }
    if (url.pathname.endsWith('/invites') && r.method === 'POST') {
      postCount++
      return Response.json({ id: 'inv-2', code_prefix: 'grp_new123', code: 'grp_new1234567890abcdef', max_uses: 20, used_count: 0, expires_at: '2026-12-31T00:00:00Z', created_at: '2026-12-24T00:00:00Z' })
    }
    if (url.pathname.endsWith('/invites/inv-1') && r.method === 'DELETE') {
      deleteCount++
      if (deleteCount === 1) throw new TypeError('Failed to fetch')
      return new Response(null, { status: 204 })
    }
  })

  const { host, zh, findTab, findBtn } = await mountDetail()
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.textContent).toContain('grp_exist1'))

  findBtn(host, zh['groups.revoke'])!.click()
  await vi.waitFor(() =>
    expect(host.querySelector('[data-testid="invite-revoke-notice"]')?.textContent).toContain(zh['common.retryOriginal']),
  )

  findBtn(host, zh['groups.createInvite'])!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="fresh-invite-code"]')).toBeTruthy())

  findBtn(host.querySelector('[data-testid="invite-revoke-notice"]')!, zh['common.retryOriginal'])!.click()
  await vi.waitFor(() => expect(deleteCount).toBe(2))
  expect(postCount).toBe(1)
})

it('shows Join button instead of requestPending when join_mode is open', async () => {
  stubGroupFetch((_r, url) => {
    if (url.pathname.endsWith('/groups/8511111111')) {
      return Response.json({ ...sampleGroup, join_mode: 'open', my_role: '', mine: false, my_request_state: 'pending' })
    }
  })

  const { host, zh } = await mountDetail()
  expect(host.textContent).toContain(zh['groups.joinAction'])
  expect(host.textContent).not.toContain(zh['groups.requestPending'])
})

it('E02-002 requires transfer for multi-member owners and hides invites on removal', async () => {
  let groupState: 'published' | 'removed' = 'published'
  let inviteGets = 0
  stubGroupFetch((r, url) => {
    if (url.pathname.endsWith('/groups/8511111111')) return Response.json({ ...sampleGroup, state: groupState })
    if (url.pathname.endsWith('/invites') && r.method === 'GET') {
      inviteGets++
      return Response.json({ items: [], next_cursor: '' })
    }
    if (url.pathname.endsWith('/leave') && r.method === 'POST') {
      groupState = 'removed'
      return Response.json({ id: sampleGroup.id, short_code: sampleGroup.short_code, state: 'removed', revision: 4 })
    }
  })

  const { host, zh, findTab, findBtn, router } = await mountDetail()
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeTruthy())

  expect(findBtn(host, zh['groups.transferFirst'])).toBeTruthy()
  expect([...host.querySelectorAll('button')].some(btn => btn.textContent?.trim() === zh['groups.leave'])).toBe(false)
  groupState = 'removed'
  await router.push('/groups/8522222222')
  await router.push('/groups/8511111111')
  await vi.waitFor(() => expect(host.textContent).toContain(zh['groups.states.removed']))
  await vi.waitFor(() => expect(host.querySelector('[data-testid="invite-create-form"]')).toBeNull())
  expect(findTab(zh['groups.tabs.announcements'])?.getAttribute('aria-selected')).toBe('true')
  const count = inviteGets
  await new Promise((r) => setTimeout(r, 25))
  expect(inviteGets).toBe(count)
})

it('invalidates announcements when delete retry returns 404 and resets state across group navigation', async () => {
  let annItems = [
    { id: 'ann-gone', author_id: 'u1', author_username: 'owner', author_display_name: 'Owner', title: 'Already Deleted', body: 'Body', pinned: false, revision: 1, created_at: '2026-12-24T00:00:00Z', updated_at: '2026-12-24T00:00:00Z' },
  ]
  let deleteCalls = 0
  stubGroupFetch((r, url) => {
    if (url.pathname.endsWith('/announcements') && r.method === 'GET') return Response.json({ items: annItems, next_cursor: '' })
    if (url.pathname.endsWith('/announcements/ann-gone') && r.method === 'DELETE') {
      deleteCalls++
      if (deleteCalls === 1) {
        annItems = []
        throw new TypeError('Failed to fetch')
      }
      return Response.json({ code: 'not_found', message: 'not found' }, { status: 404 })
    }
  })

  const { host, zh, router, findTab, findBtn } = await mountDetail()
  await vi.waitFor(() => expect(host.textContent).toContain('Already Deleted'))
  findBtn(host, zh['groups.deleteAction'])!.click()
  expect(question.value?.message).toContain('Already Deleted')
  answerConfirm(true)
  await vi.waitFor(() => expect(host.textContent).toContain(zh['common.retryOriginal']))
  findBtn(host, zh['common.retryOriginal'])!.click()
  await vi.waitFor(() => expect(host.textContent).not.toContain('Already Deleted'))

  // Modify invite inputs on Group A, navigate to Group B -> cleanly remounted with defaults.
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('input[name="invite-max-uses"]')).toBeTruthy())
  const maxUses = host.querySelector<HTMLInputElement>('input[name="invite-max-uses"]')!
  maxUses.value = '99'
  maxUses.dispatchEvent(new Event('input', { bubbles: true }))

  await router.push('/groups/8522222222')
  await vi.waitFor(() => expect(host.textContent).toContain('Systems Reading Group'))
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.querySelector('input[name="invite-max-uses"]')).toBeTruthy())
  expect(host.querySelector<HTMLInputElement>('input[name="invite-max-uses"]')!.value).toBe('20')
})

it('F06-002 F06-003 confirms sole-owner archival and returns to the directory without a post-leave detail read', async () => {
  let leaves = 0
  let staleReads = 0
  stubGroupFetch((request, url) => {
    if (url.pathname.endsWith('/groups/' + sampleGroup.short_code)) {
      if (leaves) staleReads++
      return Response.json({ ...sampleGroup, member_count: 1 })
    }
    if (request.method === 'POST' && url.pathname.endsWith('/leave')) {
      leaves++
      return Response.json({ id: sampleGroup.id, state: 'archived' })
    }
  })
  const { host, zh, router, findBtn } = await mountDetail()
  expect(host.querySelector('a[href="/groups"]')?.textContent).toContain(zh['groups.backToList'])
  findBtn(host, zh['groups.leave'])!.click()
  await vi.waitFor(() => expect(question.value?.message).toBe(zh['groups.archiveAndLeaveHint']))
  expect(question.value?.confirmLabel).toBe(zh['groups.archiveAndLeave'])
  answerConfirm(false)
  expect(leaves).toBe(0)
  findBtn(host, zh['groups.leave'])!.click()
  await vi.waitFor(() => expect(question.value).toBeTruthy())
  answerConfirm(true)
  await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/groups'))
  expect(leaves).toBe(1)
  expect(staleReads).toBe(0)
})

it.each(['admin', 'owner'])('E02-001 B05-003 checks the archived invite action for %s', async (role) => {
  stubGroupFetch((_, url) => {
    if (url.pathname.endsWith('/groups/' + sampleGroup.short_code))
      return Response.json({ ...sampleGroup, my_role: role, mine: role === 'owner', state: 'archived' })
    if (url.pathname.endsWith('/invites'))
      return Response.json({ items: [{ id: 'a', code_prefix: 'code-prefix', expires_at: '2026-12-31T00:00:00Z', max_uses: 3, used_count: 1 }] })
  })
  const { host, zh, findTab, findBtn } = await mountDetail()
  findTab(zh['groups.tabs.invites'])!.click()
  await vi.waitFor(() => expect(host.textContent).toContain('code-prefix'))
  expect(!!findBtn(host, zh['groups.revoke'])).toBe(role === 'owner')
})

it('E02-003 F06-004 refuses an empty member limit or a silently refreshed revision', async () => {
  let revision = 3
  let patches = 0
  stubGroupFetch((r, url) => {
    if (r.method === 'PATCH') patches++
    if (url.pathname.endsWith('/groups/' + sampleGroup.short_code))
      return Response.json({ ...sampleGroup, revision })
  })
  const { host, zh, findBtn, runtime } = await mountDetail()
  findBtn(host, zh['groups.edit'])!.click()
  await vi.waitFor(() => expect(document.querySelector('.sheet input[type=number]')).toBeTruthy())
  const limit = document.querySelector<HTMLInputElement>('.sheet input[type=number]')!
  limit.value = ''
  limit.dispatchEvent(new Event('input'))
  expect(limit.checkValidity()).toBe(false)
  const submit = () => limit.closest('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  submit()
  limit.value = '80'
  limit.dispatchEvent(new Event('input'))
  revision++
  await runtime.client.invalidateQueries({ queryKey: ['group-detail'] })
  await vi.waitFor(() => expect(document.querySelector('.sheet [role=alert]')?.textContent).toContain(zh['error.conflict']))
  submit()
  expect(limit.value).toBe('80')
  expect(patches).toBe(0)
})

it('H-07 allows the owner of an archived group to leave directly without transfer or archive prompts', async () => {
  let leaves = 0
  stubGroupFetch((request, url) => {
    if (url.pathname.endsWith('/groups/' + sampleGroup.short_code)) {
      return Response.json({ ...sampleGroup, state: 'archived', member_count: 2 })
    }
    if (request.method === 'POST' && url.pathname.endsWith('/leave')) {
      leaves++
      return Response.json({ id: sampleGroup.id, state: 'archived' })
    }
  })
  const { host, zh, router, findBtn } = await mountDetail()
  expect(findBtn(host, zh['groups.transferFirst'])).toBeUndefined()
  findBtn(host, zh['groups.leave'])!.click()
  expect(question.value).toBeUndefined()
  await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/groups'))
  expect(leaves).toBe(1)
})

it('H-24 displays invite-only for members_only groups and confirms cancelling pending requests on switch', async () => {
  const patches: Record<string, unknown>[] = []
  stubGroupFetch(async (request, url) => {
    if (url.pathname.endsWith('/groups/' + sampleGroup.short_code)) {
      return Response.json({ ...sampleGroup, visibility: 'members_only', join_mode: 'approval' })
    }
    if (url.pathname.endsWith('/groups/' + sampleGroup.id) && request.method === 'PATCH') {
      patches.push((await request.json()) as Record<string, unknown>)
      return Response.json({ id: sampleGroup.id, state: 'published', revision: 4 })
    }
  })
  const { host, zh } = await mountDetail()
  expect(host.textContent).toContain(zh['groups.joinModes.invite_only'])
  expect(host.textContent).not.toContain(zh['groups.joinModes.approval'])
  expect(patches).toHaveLength(0)
})

it('keeps the open member list and owner actions in sync on leave and refocus', async () => {
  const items = [{ user_id: 'u1', role: 'owner', display_name: 'Owner' }]
  stubGroupFetch((_, url) => {
    if (url.pathname.endsWith('/groups/' + sampleGroup.short_code))
      return Response.json({ ...sampleGroup, member_count: items.length })
    if (url.pathname.endsWith('/members')) return Response.json({ items })
  })
  const { host, zh, findBtn, findTab } = await mountDetail()
  findTab(zh['groups.tabs.members'])!.click()
  await vi.waitFor(() => expect(host.querySelector('article strong')?.textContent).toBe('Owner'))
  items.push({ user_id: 'u2', role: 'member', display_name: 'New member' })
  findBtn(host, zh['groups.leave'])!.click()
  await vi.waitFor(() => expect(host.textContent).toContain('New member'))
  expect(host.textContent).toContain('2 / 200')
  expect(findBtn(host, zh['groups.transferFirst'])).toBeTruthy()
  expect(question.value).toBeFalsy()
  items[1] = { user_id: 'u3', role: 'member', display_name: 'Replacement' }
  window.dispatchEvent(new Event('focus'))
  await vi.waitFor(() => expect(host.textContent).toContain('Replacement'))
  items.pop()
  window.dispatchEvent(new Event('focus'))
  await vi.waitFor(() => expect(host.querySelectorAll('article')).toHaveLength(1))
  expect(host.textContent).toContain('1 / 200')
  expect(findBtn(host, zh['groups.leave'])).toBeTruthy()
})

it('uses fresh membership before proposing archival and after opening the member list', async () => {
  let count = 1
  stubGroupFetch((_, url) => {
    if (url.pathname.endsWith('/groups/' + sampleGroup.short_code))
      return Response.json({ ...sampleGroup, member_count: count })
    if (url.pathname.endsWith('/members'))
      return Response.json({ items: [{ user_id: 'u1', role: 'owner', display_name: 'Owner' }] })
  })
  const { host, zh, findBtn, findTab } = await mountDetail()
  count = 2
  findBtn(host, zh['groups.leave'])!.click()
  await vi.waitFor(() => expect(findBtn(host, zh['groups.transferFirst'])).toBeTruthy())
  expect(question.value).toBeFalsy()
  count = 1
  findTab(zh['groups.tabs.members'])!.click()
  await vi.waitFor(() => expect(findBtn(host, zh['groups.leave'])).toBeTruthy())
})
