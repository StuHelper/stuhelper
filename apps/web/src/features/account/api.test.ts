// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import { useProfileEditor } from './api'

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
