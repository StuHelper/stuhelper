// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { createWebApp } from '../../index'
import messages from '@stuhelper/i18n/user'

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  localStorage.clear()
  history.replaceState({}, '', '/')
})

it('distinguishes edit withdrawal from destructive published+draft withdrawal across consecutive actions', async () => {
  const zh = messages.initial['zh-CN']
  const withdrawnRevisions: number[] = []
  let phase = 0
  const pages = [
    // Phase 0: published V1 with pending edit V2, plus first-submission pending and plain published.
    [
      {
        id: 'r-edit',
        short_code: 'EDIT01',
        school: 'east',
        course_name: 'MATH101',
        state: 'published',
        revision: 5,
        title: 'Published V1',
        version: { version_no: 2, state: 'pending', title: 'Pending Edit V2', files: [] },
      },
      {
        id: 'r-first',
        short_code: 'FIRST1',
        school: 'east',
        course_name: 'MATH101',
        state: 'pending',
        revision: 2,
        title: 'First Submission',
        version: { version_no: 1, state: 'pending', title: 'First Submission', files: [] },
      },
      {
        id: 'r-pub',
        short_code: 'PUB001',
        school: 'east',
        course_name: 'MATH101',
        state: 'published',
        revision: 3,
        version: { version_no: 1, state: 'published', title: 'Plain Published', files: [] },
      },
      {
        id: 'r-rej',
        short_code: 'REJ001',
        school: 'east',
        course_name: 'MATH101',
        state: 'published',
        revision: 4,
        version: { version_no: 2, state: 'rejected', title: 'Rejected Edit V2', files: [] },
      },
    ],
    // Phase 1: after cancelling pending edit V2, r-edit is published with an unsent draft V2.
    [
      {
        id: 'r-edit',
        short_code: 'EDIT01',
        school: 'east',
        course_name: 'MATH101',
        state: 'published',
        revision: 6,
        title: 'Published V1',
        version: { version_no: 2, state: 'draft', title: 'Unsent Draft V2', files: [] },
      },
    ],
    // Phase 2: after withdrawing publication + discarding draft V2.
    [
      {
        id: 'r-edit',
        short_code: 'EDIT01',
        school: 'east',
        course_name: 'MATH101',
        state: 'withdrawn',
        revision: 7,
        title: 'Published V1',
        version: { version_no: 1, state: 'published', title: 'Published V1', files: [] },
      },
    ],
  ]

  vi.stubGlobal('fetch', async (r: Request) => {
    const url = new URL(r.url)
    if (url.pathname.endsWith('/auth/session'))
      return Response.json({ id: 'member', username: 'member', permissions: [], grants: [] })
    if (url.pathname.endsWith('/system/capabilities')) return Response.json({ enabled: ['resources'] })
    if (url.pathname.endsWith('/schools')) return Response.json([])
    if (url.pathname.endsWith('/me/resources')) {
      return Response.json({ items: pages[phase], next_cursor: '' })
    }
    if (url.pathname.endsWith('/withdraw') && r.method === 'POST') {
      const body = await r.json()
      withdrawnRevisions.push(body.expected_revision)
      phase++
      return Response.json({ id: 'r-edit', revision: body.expected_revision + 1 })
    }
    return Response.json({})
  })

  const host = document.createElement('div')
  document.body.append(host)
  history.replaceState({}, '', '/me/resources?school=east')
  document.cookie = 'stuhelper_csrf=test; Path=/'
  vi.stubGlobal('scrollTo', vi.fn())
  const app = createWebApp({})
  stop = () => {
    app.unmount()
    host.remove()
  }
  app.mount(host)

  await vi.waitFor(() => expect(host.querySelectorAll('article')).toHaveLength(4))
  expect(host.querySelectorAll('nav.me-nav')).toHaveLength(1)
  expect(host.querySelectorAll('main h1')).toHaveLength(1)
  expect(host.querySelector('.me-nav [aria-current="page"]')?.getAttribute('href')).toBe('/me/resources?school=east')
  expect(host.querySelector('.page-actions a')?.getAttribute('href')).toBe('/resources/new?school=east')
  const [editCard, firstCard, pubCard, rejCard] = [...host.querySelectorAll('article')]
  expect(editCard.textContent).toContain(zh['resources.pending'])
  expect(editCard.textContent).not.toContain(zh['resources.published'])
  const findButton = (el: Element, text: string) =>
    [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === text)

  // All 4 withdraw modes have pairwise distinct button labels.
  expect(
    new Set([
      zh['resources.withdraw'],
      zh['resources.withdrawEdit'],
      zh['resources.withdrawPublication'],
      zh['resources.withdrawWithDraft'],
    ]).size,
  ).toBe(4)

  // Check distinct labels & confirmation copy for first-submission pending, plain published, and published+rejected edit.
  const dialog = () => document.body.querySelector('[role="alertdialog"], [role="dialog"]')
  findButton(firstCard!, zh['resources.withdraw'])!.click()
  await vi.waitFor(() => expect(dialog()?.textContent).toContain(zh['resources.confirmWithdrawSubmission']))
  findButton(dialog()!, zh['common.cancel'])!.click()
  await vi.waitFor(() => expect(dialog()).toBeNull())

  findButton(pubCard!, zh['resources.withdrawPublication'])!.click()
  await vi.waitFor(() => expect(dialog()?.textContent).toContain(zh['resources.confirmWithdraw']))
  findButton(dialog()!, zh['common.cancel'])!.click()
  await vi.waitFor(() => expect(dialog()).toBeNull())

  findButton(rejCard!, zh['resources.withdrawPublication'])!.click()
  await vi.waitFor(() => {
    const text = dialog()?.textContent ?? ''
    expect(text).toContain(zh['resources.confirmWithdraw'])
    expect(text).toContain(zh['resources.confirmWithdrawRejectedEditDetail'])
    expect(text).not.toContain('Rejected Edit V2')
  })
  findButton(dialog()!, zh['common.cancel'])!.click()
  await vi.waitFor(() => expect(dialog()).toBeNull())

  // Consecutive step 1: cancel pending edit V2 (keeps V1 published).
  const cancelEditBtn = findButton(editCard!, zh['resources.withdrawEdit'])
  expect(cancelEditBtn).toBeDefined()
  cancelEditBtn!.click()
  await vi.waitFor(() => {
    expect(dialog()?.textContent).toContain(zh['resources.confirmWithdrawEdit'])
    expect(dialog()?.textContent).toContain('Pending Edit V2')
  })
  findButton(dialog()!, zh['common.confirm'])!.click()
  await vi.waitFor(() => expect(withdrawnRevisions).toEqual([5]))

  // Consecutive step 2: button changes to explicit destructive warning for published + unsent draft V2.
  await vi.waitFor(() =>
    expect(findButton(host.querySelector('article')!, zh['resources.withdrawWithDraft'])).toBeDefined(),
  )
  expect(host.querySelector('article')?.textContent).toContain(zh['resources.draft'])
  findButton(host.querySelector('article')!, zh['resources.withdrawWithDraft'])!.click()
  await vi.waitFor(() => {
    expect(dialog()?.textContent).toContain(zh['resources.confirmWithdrawWithDraft'])
    expect(dialog()?.textContent).toContain('Unsent Draft V2')
  })
  findButton(dialog()!, zh['common.confirm'])!.click()
  await vi.waitFor(() => expect(withdrawnRevisions).toEqual([5, 6]))
})
