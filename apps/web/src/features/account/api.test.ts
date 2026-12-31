// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { useProfileEditor } from './api'
import { provideAccess } from './access'
import ConsentGate from './ConsentGate.vue'
import PrivacyView from './PrivacyView.vue'
import AccountClosure from './AccountClosure.vue'

it('keeps hosted avatar preview while omitting avatar_url from PATCH unless user enters an external URL', async () => {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const memberPrincipal = {
    id: 'u-1',
    username: 'member',
    display_name: 'Member',
    consent_required: false,
    closure_effective_at: null,
    is_super_admin: false,
    permissions: [],
    grants: [],
  }
  let patchBody: Record<string, unknown> | undefined
  let revision = 3
  let currentBio = 'Initial bio'
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url)
    if (url.pathname === '/api/v1/auth/session') {
      return Response.json(memberPrincipal)
    }
    if (url.pathname === '/api/v1/profile/me') {
      if (request.method === 'PATCH') {
        patchBody = (await request.json()) as Record<string, unknown>
        if (patchBody.expected_revision !== revision || patchBody.username === 'taken')
          return Response.json({ code: 'conflict' }, { status: 409 })
        if (typeof patchBody.bio === 'string') currentBio = patchBody.bio
        revision++
      }
      return Response.json({
        username: 'member',
        display_name: 'Member',
        avatar_url: '/api/v1/users/member/avatar',
        avatar_asset_id: '01950000-0000-7000-8000-000000000001',
        avatar_review_state: '',
        display_name_review_state: '',
        profile_revision: revision,
        bio: currentBio,
        preferred_school: 'east',
        preferred_locale: 'zh-CN',
        privacy_settings: {
          show_avatar: true,
          show_bio: true,
          show_school: true,
          show_badge: true,
          show_department: true,
          show_grade: false,
          show_reviews: true,
          show_resources: true,
        },
        group_card_consent: {
          school: false,
          grade: false,
          department: false,
          name: false,
          student_id: false,
          gender: false,
          nickname: false,
        },
        username_changed_at: null,
        closure_effective_at: null,
      })
    }
    return Response.json({})
  })

  let editor!: ReturnType<typeof useProfileEditor>
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(memberPrincipal, rt.csrf())
    editor = useProfileEditor()
    return () => h('div', editor.activeProfile.value?.avatar_url ?? '')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toBe('/api/v1/users/member/avatar'))
    expect(editor.draft.avatar_url).toBe('')
    expect(editor.dirty.value).toBe(false)

    editor.draft.bio = 'Updated after avatar approval'
    await nextTick()
    expect(editor.dirty.value).toBe(true)
    editor.submitProfile()

    await vi.waitFor(() => expect(editor.activeProfile.value?.profile_revision).toBe(4))
    expect(patchBody).toEqual({ expected_revision: 3, bio: 'Updated after avatar approval' })
    expect(editor.dirty.value).toBe(false)
    editor.draft.bio = 'Unsaved'
    await editor.privacySave.mutateAsync({ show_bio: false })
    expect(patchBody).toEqual({ expected_revision: 4, privacy_settings: { show_bio: false } })
    await editor.groupCardSave.mutateAsync({ grade: true })
    expect(patchBody).toEqual({ expected_revision: 5, group_card_consent: { grade: true } })
    await editor.avatarSave.mutateAsync({ clear_avatar: true })
    expect(patchBody).toEqual({ expected_revision: 6, clear_avatar: true })
    expect(editor.draft.bio).toBe('Unsaved')

    editor.draft.username = 'taken'
    revision++
    currentBio = 'Remote edit'
    editor.submitProfile()
    await vi.waitFor(() => expect(editor.save.isError.value).toBe(true))
    expect(editor.activeProfile.value).toMatchObject({ profile_revision: 8, bio: currentBio })
    expect(editor.usernameTaken.value).toBe(false)
    expect(editor.draft.bio).toBe('Unsaved')
    editor.submitProfile()
    await vi.waitFor(() => expect(editor.usernameTaken.value).toBe(true))
    expect(patchBody).toMatchObject({ expected_revision: 8, username: 'taken' })
  } finally {
    app.unmount()
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    vi.unstubAllGlobals()
  }
})

it('H-03 renders dynamic consent checklist, per-doc status, hides submit when all accepted, and resets on version change', async () => {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const zh = messages.initial['zh-CN']
  let docs = [
    { document_key: 'terms', title: '服务条款', version: 'v2026-01', digest: 'd1', accepted: true },
    { document_key: 'privacy', title: '隐私政策', version: 'v2026-02', digest: 'd2', accepted: false },
  ]
  vi.stubGlobal('fetch', async (req: Request) => {
    const { pathname } = new URL(req.url)
    if (pathname === '/api/v1/auth/consents') return Response.json({ documents: docs })
    return Response.json({})
  })
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    rt.confirmSession({
      id: 'u1', username: 'u', display_name: 'U', consent_required: true, closure_effective_at: null,
      is_super_admin: false, permissions: [], grants: [],
    }, rt.csrf())
    return () => h(ConsentGate)
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'consent.title' } }], { 'zh-CN': zh }, {})
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('隐私政策'))
    expect(host.textContent).toContain(zh['consent.accepted'])
    expect(host.textContent).toContain(zh['consent.pending'])
    const labelText = host.querySelector('label.check')?.textContent ?? ''
    expect(labelText).toContain('隐私政策 (v2026-02)')
    expect(labelText).not.toContain('服务条款')

    const checkbox = host.querySelector<HTMLInputElement>('input[type=checkbox]')!
    checkbox.checked = true
    checkbox.dispatchEvent(new Event('change'))
    await nextTick()
    expect(checkbox.checked).toBe(true)

    docs = [
      { document_key: 'terms', title: '服务条款', version: 'v2026-01', digest: 'd1', accepted: true },
      { document_key: 'privacy', title: '隐私政策', version: 'v2026-03', digest: 'd3', accepted: false },
    ]
    await rt.client.invalidateQueries({ queryKey: ['terms'] })
    await vi.waitFor(() => expect(host.textContent).toContain('v2026-03'))
    expect(host.querySelector<HTMLInputElement>('input[type=checkbox]')?.checked).toBe(false)

    docs = docs.map((d) => ({ ...d, accepted: true }))
    await rt.client.invalidateQueries({ queryKey: ['terms'] })
    await vi.waitFor(() => expect(host.textContent).toContain(zh['consent.allAccepted']))
    expect(host.querySelector('button[type=submit]')).toBeNull()
  } finally {
    app.unmount()
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    vi.unstubAllGlobals()
  }
})

it.each([false, true])('H-22 shows group card consent section only when group card capability is enabled (%s)', async (enabled) => {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const zh = messages.initial['zh-CN']
  const member = {
    id: 'u1', username: 'member', display_name: 'Member', consent_required: false, closure_effective_at: null,
    is_super_admin: false, permissions: [], grants: [],
  }
  vi.stubGlobal('fetch', async (req: Request) => {
    const { pathname } = new URL(req.url)
    if (pathname === '/api/v1/auth/session') return Response.json(member)
    if (pathname === '/api/v1/system/capabilities') {
      return Response.json({ enabled: enabled ? ['ee.qq_groups'] : ['catalog'] })
    }
    if (pathname === '/api/v1/auth/consents') return Response.json({ documents: [] })
    if (pathname === '/api/v1/profile/me') {
      return Response.json({
        username: 'member', display_name: 'Member', avatar_url: '', profile_revision: 1, bio: '',
        preferred_school: 'east', preferred_locale: 'zh-CN',
        privacy_settings: { show_avatar: true, show_bio: true, show_school: true, show_badge: true, show_department: true, show_grade: false, show_reviews: true, show_resources: true },
        group_card_consent: { school: false, grade: false, department: false, name: false, student_id: false, gender: false, nickname: false },
      })
    }
    return Response.json({})
  })
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(member, rt.csrf())
    provideAccess()
    return () => h(PrivacyView)
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'privacy.title' } }], { 'zh-CN': zh }, {})
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.querySelector('[data-testid="privacy-show_reviews"]')).toBeTruthy())
    expect(Boolean(host.querySelector('[data-testid="group-card-school"]'))).toBe(enabled)
  } finally {
    app.unmount()
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    vi.unstubAllGlobals()
  }
})

it('H-46/H-47 displays server cooling_days and phrase input hint in AccountClosure', async () => {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const zh = messages.initial['zh-CN']
  vi.stubGlobal('fetch', async (req: Request) => {
    const { pathname } = new URL(req.url)
    if (pathname === '/api/v1/profile/closure') {
      return Response.json({ cooling_days: 14, closure_requested_at: null, closure_effective_at: null })
    }
    return Response.json({})
  })
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession({
      id: 'u1', username: 'member', display_name: 'Member', consent_required: false, closure_effective_at: null,
      is_super_admin: false, permissions: [], grants: [],
    }, rt.csrf())
    return () => h(AccountClosure)
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'security.closure.title' } }], { 'zh-CN': zh }, {})
  const host = document.createElement('div')
  document.body.append(host)
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain(zh['security.closure.request']))
    host.querySelector<HTMLButtonElement>('button.btn-danger')!.click()
    await vi.waitFor(() => expect(document.body.textContent).toContain('14'))
    expect(document.body.textContent).toContain('不用输入引号')
  } finally {
    app.unmount()
    host.remove()
    document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
    vi.unstubAllGlobals()
  }
})
