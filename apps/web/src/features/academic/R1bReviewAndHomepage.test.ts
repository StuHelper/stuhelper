// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { RouterView } from 'vue-router'
import { afterEach, expect, it, vi } from 'vitest'
import { createShell } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import ReviewEditor from './ReviewEditor.vue'
import TeacherHomepagePanel from './TeacherHomepagePanel.vue'

const zh = messages.initial['zh-CN']

afterEach(() => {
  vi.unstubAllGlobals()
})

it('M4: keeps enrollment selector editable when syncer is active but unverified, and locks only when enrollment_verified is true', async () => {
  for (const verified of [false, true]) {
    vi.stubGlobal('fetch', async (req: Request) => {
      const url = new URL(req.url)
      if (url.pathname.endsWith('/reviews/composer')) {
        return Response.json({
          eligible: true,
          target_id: 'course-1',
          terms: [{ id: 'term-1', name: '2026 Spring' }],
          teachers: [],
          term_teacher_ids: { 'term-1': [] },
          draft_ids: [],
          entry_ids: [],
          enrolled_teacher_ids: [],
          enrollment_status: verified ? 'enrolled' : 'unknown',
          enrollment_verified: verified,
          enrollment_sync_active: true,
        })
      }
      return Response.json({})
    })

    const page = defineComponent(() => () =>
      h(ReviewEditor, {
        kind: 'course',
        targetId: 'course-1',
        schoolId: 'east',
      }),
    )
    const app = createShell(
      defineComponent(() => () => h(RouterView)),
      [{ path: '/', component: page, meta: { title: 'common.home' } }],
      { 'zh-CN': zh },
      {},
    )
    const host = document.createElement('div')
    app.mount(host)
    try {
      await vi.waitFor(() => expect(host.textContent).toContain('2026 Spring'))
      const verifiedHint = zh['academic.enrollment.verifiedHint']
      const manualHint = zh['academic.enrollment.hint']
      if (verified) {
        expect(host.textContent).toContain(verifiedHint)
        expect(host.textContent).not.toContain(manualHint)
      } else {
        expect(host.textContent).not.toContain(verifiedHint)
        expect(host.textContent).toContain(manualHint)
        const notEnrolledOption = [...host.querySelectorAll('label, button')].find((el) =>
          el.textContent?.includes(zh['academic.enrollment.status.not_enrolled']),
        )
        expect(notEnrolledOption).toBeTruthy()
      }
    } finally {
      app.unmount()
      vi.unstubAllGlobals()
    }
  }
})

it('L1: shows reveal contacts button when contacts only exist in extra_fields/sections and toggles reveal_contacts=true', async () => {
  const requestedURLs: string[] = []
  vi.stubGlobal('fetch', async (req: Request) => {
    requestedURLs.push(req.url)
    const url = new URL(req.url)
    const reveal = url.searchParams.get('reveal_contacts') === 'true'
    return Response.json({
      teacher_id: '01950000-0000-7000-8000-000000000010',
      teacher_short_code: '1000000001',
      page_visibility: 'visible',
      contacts_available: true,
      contacts_revealed: reveal,
      can_manage: false,
      profile: {
        name: 'Professor Lin',
        email: '',
        phone: '',
        office_location: '',
        supervisors: ['Faculty mentor'],
        extra_fields: [{ label: 'Office email', value: reveal ? 'lin@faculty.example.edu' : '***' }],
        sections: [{ title: 'Contact details', html: reveal ? '<p>010-82317777</p>' : '***' }],
        body_media: [],
      },
    })
  })

  const page = defineComponent(() => () =>
    h(TeacherHomepagePanel, { school: 'east', shortCode: '1000000001' }),
  )
  const app = createShell(
    defineComponent(() => () => h(RouterView)),
    [{ path: '/', component: page, meta: { title: 'common.home' } }],
    { 'zh-CN': zh },
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    const revealLabel = zh['teacherHomepage.revealContacts']
    await vi.waitFor(() => {
      expect(host.textContent).toContain('Office email')
      const btn = [...host.querySelectorAll('button')].find((b) =>
        b.textContent?.includes(revealLabel),
      )
      expect(btn).toBeTruthy()
    })
    const revealBtn = [...host.querySelectorAll('button')].find((b) =>
      b.textContent?.includes(revealLabel),
    )!
    const panel = host.querySelector('.homepage-panel')
    expect(host.textContent).toContain('Faculty mentor')
    expect(host.textContent).not.toContain('teacherHomepage.supervisors.')
    revealBtn.click()
    await nextTick()
    await vi.waitFor(() => {
      expect(host.textContent).toContain('lin@faculty.example.edu')
      expect(host.textContent).toContain('010-82317777')
    })
    expect(requestedURLs.some((u) => u.includes('reveal_contacts=true'))).toBe(true)
    expect(host.querySelector('.homepage-panel')).toBe(panel)
    revealBtn.click()
    await nextTick()
    expect(host.querySelector('.homepage-panel')).toBe(panel)
    expect(host.textContent).not.toContain('lin@faculty.example.edu')
  } finally {
    app.unmount()
  }
})

it('H-51 dynamically lists active teacher disclosure fields when signed is enabled', async () => {
  vi.stubGlobal('fetch', async (req: Request) => {
    const url = new URL(req.url)
    if (url.pathname.endsWith('/reviews/composer')) {
      return Response.json({
        eligible: true,
        target_id: 'course-1',
        terms: [{ id: 'term-1', name: '2026 Spring' }],
        teachers: [],
        term_teacher_ids: { 'term-1': [] },
        draft_ids: [],
        entry_ids: [],
        enrolled_teacher_ids: [],
        enrollment_status: 'unknown',
      })
    }
    return Response.json({})
  })
  const page = defineComponent(() => () =>
    h(ReviewEditor, { kind: 'course', targetId: 'course-1', schoolId: 'east' }),
  )
  const app = createShell(
    defineComponent(() => () => h(RouterView)),
    [{ path: '/', component: page, meta: { title: 'common.home' } }],
    { 'zh-CN': zh },
    {
      extensions: [
        {
          id: 'teacher-disclosure-test',
          teacherDisclosures: async () => ['department', 'teacher'],
        },
      ],
    },
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('2026 Spring'))
    const signedBox = host.querySelector<HTMLInputElement>('label.check.switch input[type=checkbox]')!
    signedBox.click()
    await vi.waitFor(() => {
      expect(host.textContent).toContain(zh['academic.editor.disclosureFields.department'])
      expect(host.textContent).toContain(zh['academic.editor.disclosureFields.teacher'])
    })
  } finally {
    app.unmount()
  }
})
