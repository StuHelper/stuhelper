import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  adminLanguage,
  button,
  changeLanguage,
  chooseOption,
  field,
  login,
  noOverflow,
  response,
  web,
} from './helpers.mjs'

test('R1a • review edit history, search FTS/popular, course compare, favorites export, feedback & overview', async ({
  page,
  browser,
}) => {
  test.setTimeout(90000)
  const member = await browser.newPage()
  const legalNotFound = []
  member.on('response', (res) => {
    if (res.url().includes('/api/v1/legal/documents/') && res.status() === 404) {
      legalNotFound.push(res.url())
    }
  })
  try {
    // 1) Member signs in, visits two courses, submits & edits a review (creating append-only history).
    await member.goto(web + '/courses')
    await login(member, 'member')
    await acceptTermsIfRequired(member)
    await member.goto(web + '/courses?school=east')

    const courseLinks = member.locator('li.line a.name')
    await expect(courseLinks.first()).toBeVisible()
    const mathLink = member.locator('li.line').filter({ hasText: '高等数学' }).locator('a.name')
    const mathCode = new URL(await mathLink.getAttribute('href'), web).pathname.split('/').pop()
    const visitReq = response(member, 'POST', 'schools/east/courses/' + mathCode + '/visit')
    await mathLink.click()
    expect((await visitReq).status()).toBe(200)

    // Add first course to compare & favorites.
    await button(member, '加入对比').click()
    await member.locator('.subject-head .favorite-button').click()
    await expect(member.locator('.subject-head .favorite-button')).toHaveAttribute('aria-pressed', 'true')

    // Submit signed review v1.
    const editor = member.locator('form.editor.card')
    await member.locator('.subject-head .write').click()
    await editor.getByRole('group', { name: '评课学期' }).locator('.choice').first().click()
    await editor.getByRole('group', { name: '任课教师' }).locator('.choice').first().click()
    for (const [i, value] of [5, 4, 3, 2, 1].entries()) {
      await editor
        .locator('.rating-group')
        .nth(i)
        .locator('.rating-option')
        .nth(value - 1)
        .click()
    }
    await editor.locator('input.input').first().fill('Calculus Review V1')
    await editor.locator('textarea').fill('Initial review text before editing.')
    await chooseOption(member, editor.locator('.app-select-trigger'), '闭卷考试')
    await editor.locator('.check.switch').click()
    const createdReview = response(member, 'POST', 'schools/east/reviews')
    await button(editor, '发布').click()
    const rev1 = await (await createdReview).json()
    expect(rev1.state).toBe('published')

    // Edit review inline within edit window to v2 with a unique FTS token.
    const reviewCard = member.locator('article.review').filter({ hasText: 'Calculus Review V1' })
    await expect(reviewCard).toBeVisible()
    await button(reviewCard, '编辑').click()
    const editPanel = reviewCard.locator('form.review-panel')
    await editPanel.locator('textarea').fill('Updated review mentioning quantum_lattice_r1a clearly.')
    const updatedReview = response(member, 'PATCH', 'reviews/' + rev1.short_code)
    await button(editPanel, '提交').click()
    expect((await updatedReview).status()).toBe(200)

    // 2) Add a second course to compare & verify /compare SVG radar chart + table + Arabic RTL.
    await member.locator('.subnav a[href^="/courses"]').click()
    const second = member.locator('li.line').filter({ hasText: '线性代数' }).locator('a.name')
    const secondCode = new URL(await second.getAttribute('href'), web).pathname.split('/').pop()
    expect(secondCode).not.toBe(mathCode)
    await second.click()
    await button(member, '加入对比').click()
    const summaries = new Map()
    member.on('response', res => {
      const url = new URL(res.url())
      if (url.pathname === '/api/v1/schools/east/reviews/summary' && url.searchParams.get('target_kind') === 'course')
        summaries.set(url.searchParams.get('target_id'), res)
    })
    await member.locator('.compare-tray a').click()
    const polygons = member.locator('svg.radar-svg polygon[fill-opacity]')
    await expect(polygons).toHaveCount(2)
    await expect(member.locator('.radar-legend bdi')).toHaveText(['高等数学', '线性代数'])
    await expect(member.locator('.compare-table thead bdi')).toHaveText(['高等数学', '线性代数'])
    expect(summaries.size).toBe(2)
    for (const [id, res] of summaries) {
      expect([200, 304]).toContain(res.status())
      if (res.status() === 200) {
        const data = await res.json()
        expect(data.target_id).toBe(id)
        expect(data.review_count).toBeGreaterThanOrEqual(3)
      }
    }
    const samples = member.locator('.compare-table tbody tr').first()
    await expect(samples.locator('td')).toHaveText(['4', '3'])
    await expect(member.locator('.compare-table tbody tr').nth(1).locator('td')).toHaveText(['5.00', '2.00'])
    expect(await polygons.nth(0).getAttribute('points')).not.toBe(await polygons.nth(1).getAttribute('points'))
    await member.setViewportSize({ width: 360, height: 780 })
    await changeLanguage(member, 'ar-EG')
    await noOverflow(member)
    await changeLanguage(member, 'zh-CN')
    await member.setViewportSize({ width: 1280, height: 800 })

    // 3) Search: check recent courses + popular section + review FTS for quantum_lattice_r1a.
    await member.goto(web + '/search')
    await expect(member.locator('main')).toContainText('高等数学')
    await member.locator('input[type="search"]').fill('quantum_lattice_r1a')
    await button(member, '搜索').click()
    await member.getByRole('tab', { name: '评价' }).click()
    await expect(member.locator('main')).toContainText('Calculus Review V1')

    // 4) Favorites JSON export.
    await member.goto(web + '/me/favorites')
    const exportRes = response(member, 'GET', 'favorites/export')
    const downloaded = member.waitForEvent('download')
    await member.getByTestId('favorites-export-btn').click()
    const exported = await exportRes
    expect(exported.status()).toBe(200)
    const exportJson = await exported.json()
    const artifact = await downloaded
    expect(await artifact.failure()).toBeNull()
    const { readFile } = await import('node:fs/promises')
    const saved = JSON.parse(await readFile(await artifact.path(), 'utf8'))
    expect(saved.items).toEqual(exportJson.items)
    expect(saved.folders).toEqual(exportJson.folders)
    expect(exportJson.items.some((i) => i.title_snapshot.includes('高等数学') && i.route_path.includes('/courses/'))).toBe(true)

    // 5) Member submits feedback ticket on /me/feedback.
    await member.goto(web + '/me/feedback')
    await button(member, '新建反馈工单').click()
    const fbDialog = member.getByRole('dialog')
    await field(fbDialog, 'subject').fill('E2E Timetable Feedback')
    await field(fbDialog, 'body').fill('Please add calendar export for course schedules.')
    const createdTicket = response(member, 'POST', 'feedback/tickets')
    await button(fbDialog, '提交').click()
    const ticketRes = await createdTicket
    expect(ticketRes.status()).toBe(200)
    const ticket = await ticketRes.json()
    expect(ticket.ticket_no).toMatch(/^FB\d+/)

    // 6) Admin checks Overview Dashboard, Review Edit History, and replies to Feedback with internal note.
    await page.goto(admin + '/')
    await adminLanguage(page, 'en-US')
    await login(page, 'admin')
    await expect(page.getByTestId('overview-card-feedback.open')).toContainText('1')
    // H4: Overview capabilities table renders real capability names with Enabled tags.
    await expect(page.locator('tbody tr.ant-table-row').filter({ hasText: 'overview' })).toContainText('Enabled')

    // Review Edit History viewer in /admin/moderation/content.
    await page.goto(admin + '/moderation/content?school=east')
    const reviewRow = page.locator('tbody tr.ant-table-row').filter({ hasText: 'Calculus Review V1' })
    await expect(reviewRow).toBeVisible()
    await reviewRow.getByRole('button', { name: 'Open' }).click()
    const modDetail = page.getByTestId('moderation-split-detail')
    await modDetail.getByRole('tab', { name: 'Edit history' }).click()
    await expect(modDetail.getByTestId('review-history-item')).toHaveCount(2)
    await expect(modDetail.getByTestId('review-history-item').first()).toContainText('quantum_lattice_r1a')
    await expect(modDetail.getByTestId('review-history-item').last()).toContainText('Initial review text before editing.')

    // Feedback Workbench: save secret internal note + send staff reply.
    await page.goto(admin + '/feedback')
    const ticketRow = page.locator('tbody tr.ant-table-row').filter({ hasText: 'E2E Timetable Feedback' })
    await expect(ticketRow).toBeVisible()
    await ticketRow.getByRole('button', { name: 'Inspect' }).click()
    const fbDrawer = page.locator('.ant-drawer-content:visible')
    await fbDrawer.locator('textarea').first().fill('SECRET_INTERNAL_NOTE_R1A')
    const triageSave = response(page, 'PATCH', 'admin/feedback/tickets/' + ticket.id)
    await button(fbDrawer, 'Save').click()
    expect((await triageSave).status()).toBe(200)

    await fbDrawer.getByTestId('admin-feedback-reply-input').fill('Thank you, scheduled for upcoming milestone.')
    const replyReq = response(page, 'POST', 'admin/feedback/tickets/' + ticket.id + '/replies')
    await fbDrawer.getByTestId('admin-feedback-reply-submit').click()
    expect((await replyReq).status()).toBe(200)

    // 7) Member sees 4-box notifications (incl. verification box) + feedback.replied notification, and ZERO internal_note leak!
    await member.goto(web + '/me/notifications')
    for (const label of ['互动', '审核', '认证与资质', '系统']) {
      await expect(member.locator('.d-chip').filter({ hasText: label })).toBeVisible()
    }
    await expect
      .poll(async () => {
        const res = await member.request.get(web + '/api/v1/notifications')
        const body = await res.json()
        return body.items.map((n) => n.title_key)
      })
      .toContain('feedback.replied')

    const memberTicketRes = await member.request.get(web + '/api/v1/me/feedback/tickets/' + ticket.id)
    expect(memberTicketRes.status()).toBe(200)
    const memberTicketText = await memberTicketRes.text()
    expect(memberTicketText).toContain('Thank you, scheduled for upcoming milestone.')
    expect(memberTicketText).not.toContain('SECRET_INTERNAL_NOTE_R1A')

    await member.goto(web + '/me/feedback')
    await member.setViewportSize({ width: 360, height: 780 })
    await changeLanguage(member, 'ar-EG')
    await noOverflow(member)
    // M4: Opening ReviewEditor must never issue 404 requests to /api/v1/legal/documents/.
    expect(legalNotFound).toEqual([])
  } finally {
    await member.close()
  }
})
