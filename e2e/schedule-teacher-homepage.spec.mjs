import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  adminLanguage,
  button,
  changeLanguage,
  choose,
  login,
  noOverflow,
  response,
  switchSchool,
  web,
  writeFixture,
} from './helpers.mjs'

const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64',
)

function currentMondayISO() {
  const now = new Date()
  const day = now.getDay()
  const diff = day === 0 ? -6 : 1 - day
  const mon = new Date(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate() + diff))
  return mon.toISOString().slice(0, 10)
}

test('R1b • timetable, offerings, personal schedule, .ics export, review badge, teacher homepage governance & RTL', async ({
  page,
  browser,
}) => {
  test.setTimeout(120000)
  const member = await browser.newPage()
  const pageErrors = []
  page.on('pageerror', (err) => pageErrors.push(`admin: ${err.message}`))
  member.on('pageerror', (err) => pageErrors.push(`web: ${err.message}`))
  try {
    // 1) Admin configures term timetable, creates term offering & class with teacher + schedule.
    await page.goto(admin + '/catalog/timetables')
    await adminLanguage(page, 'en-US')
    await login(page, 'admin')
    await writeFixture(page, admin, 'post', 'auth/consents', {
      documents: [
        { document_key: 'terms', version: 'v2026-01' },
        { document_key: 'privacy', version: 'v2026-01' },
      ],
    })
    await switchSchool(page, 'east')

    await expect(page.getByTestId('timetable-week-one')).toBeVisible()
    await page.getByTestId('timetable-week-one').fill(currentMondayISO())
    await page.getByRole('button', { name: /^Add period/ }).click()
    await page.getByRole('button', { name: /^Add period/ }).click()

    const savedTimetable = page.waitForResponse(
      (r) => r.request().method() === 'PUT' && r.url().includes('/timetable'),
    )
    await button(page, 'Save timetable').click()
    const timetable = await (await savedTimetable).json()
    expect(timetable.term_id).toBeTruthy()
    await expect(page.locator('.ant-alert-success')).toContainText('Timetable saved.')

    // Switch to Offerings & classes tab.
    await page.getByRole('tab', { name: 'Offerings & classes' }).click()
    await button(page, 'Add term offering').click()
    const offModal = page.locator('.ant-modal-content:visible')
    await choose(page, offModal.getByTestId('offering-course-select'), '高等数学')
    const createdOffering = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().endsWith('/offerings'),
    )
    await offModal.getByRole('button', { name: 'OK' }).click()
    expect((await createdOffering).status()).toBe(200)
    await expect(page.locator('.ant-card-head-title').filter({ hasText: '高等数学' })).toBeVisible()

    // Create class with teacher assignment & auto-parsed Chinese schedule text.
    await button(page, 'Add class').first().click()
    const clsModal = page.locator('.ant-modal-content:visible')
    await clsModal.getByTestId('class-code-input').fill('01')
    await clsModal.getByTestId('class-name-input').fill('Section A')
    await clsModal.getByTestId('class-teachers-select').locator('.ant-select-selector').click()
    const firstTeacherOption = page.locator('.ant-select-dropdown:visible .ant-select-item-option').first()
    await firstTeacherOption.click()
    await clsModal.getByTestId('class-name-input').click()
    await clsModal.getByPlaceholder('周一 第1-2节 第1-16周').fill('周一 第1-2节 第1-4周(单)')
    await clsModal.locator('input[placeholder="Location"]').fill('Main-101')
    const createdClass = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().endsWith('/classes'),
    )
    await clsModal.getByRole('button', { name: 'OK' }).click()
    expect((await createdClass).status()).toBe(200)
    await expect(page.locator('main')).toContainText('Section A')

    const requested = []
    member.on('request', r => requested.push(new URL(r.url()).pathname))
    // The default denies all schedule reads, including direct calendar exports.
    await member.goto(web + '/courses')
    await login(member, 'member')
    await acceptTermsIfRequired(member)
    await member.goto(web + '/courses?school=east')
    const mathLink = member.locator('li.line').filter({ hasText: '高等数学' }).locator('a.name')
    await expect(mathLink).toBeVisible()
    await mathLink.click()

    await expect(member.locator('.subject-head .write')).toBeVisible()
    await expect(member.locator('.offerings-panel')).toHaveCount(0)
    expect(requested.some(p => /\/(offerings|enrollments)$/.test(p))).toBe(false)
    const calendar = web + '/api/v1/me/schedule/terms/' + timetable.term_id + '/calendar.ics'
    expect((await member.request.get(calendar)).status()).toBe(404)
    await member.goto(web + '/me/courses?school=east')
    await expect(member).toHaveURL(web + '/me?school=east')
    await expect(member.locator('a[href^="/me/schedule"]')).toHaveCount(0)
    await writeFixture(page, admin, 'put', 'admin/policies/catalog.my_schedule_enabled', {
      school: 'east', value: true, expected_revision: 0,
    })
    const emptyCalendar = await member.request.get(calendar)
    expect(emptyCalendar.status()).toBe(200)
    expect(await emptyCalendar.text()).toContain('BEGIN:VCALENDAR')
    expect(await emptyCalendar.text()).not.toContain('VEVENT')
    await member.goto(web + '/me/schedule?school=east')
    await button(member, '添加课程').click()
    await member.locator('.pick-item').filter({ hasText: '高等数学' }).first().click()
    const enrolledReq = response(member, 'POST', 'me/enrollments')
    await button(member, '加入课表').click()
    const enrollment = await (await enrolledReq).json()
    expect(enrollment.source).toBe('manual')
    expect(enrollment).not.toHaveProperty('external_ref')
    expect(enrollment).not.toHaveProperty('class_id')
    await button(member, '列表视图').click()
    await expect(member.locator('.enrollment-list')).toContainText('手动添加')
    await expect(member.locator('main')).not.toContainText('Main-101')
    expect(requested.some(p => p.endsWith('/offerings'))).toBe(false)

    // Verify Arabic RTL layout on /me/schedule has zero horizontal overflow!
    await member.setViewportSize({ width: 390, height: 844 })
    await changeLanguage(member, 'ar-EG')
    await expect(member.locator('html')).toHaveAttribute('dir', 'rtl')
    await noOverflow(member)
    await changeLanguage(member, 'zh-CN')
    await member.setViewportSize({ width: 1280, height: 800 })

    // Manual entries grant no evidence for the review composer.
    await member.goto(web + '/courses?school=east')
    await member.locator('li.line').filter({ hasText: '高等数学' }).locator('a.name').click()
    await member.locator('.subject-head .write').click()
    const editor = member.locator('form.editor.card')
    await expect(editor).not.toContainText('已根据个人课表自动预填开课学期与授课教师。')
    await editor.getByRole('group', { name: '评课学期' }).locator('.choice').first().click()
    await editor.getByRole('group', { name: '任课教师' }).locator('.choice').first().click()
    for (const [i, value] of [5, 5, 3, 3, 5].entries()) {
      await editor
        .locator('.rating-group')
        .nth(i)
        .locator('.rating-option')
        .nth(value - 1)
        .click()
    }
    await editor.locator('input.input').first().fill('E2E Schedule Review')
    await editor.locator('textarea').fill('Clear lectures and accurate timetable schedule.')
    const createdReview = response(member, 'POST', 'schools/east/reviews')
    await button(editor, '发布').click()
    const revJson = await (await createdReview).json()
    expect(revJson.enrollment_status).toBe('unknown')
    expect(revJson.enrollment_verified).toBe(false)
    const revCard = member.locator('article.review').filter({ hasText: 'E2E Schedule Review' })
    await expect(revCard).toBeVisible()
    await expect(revCard).not.toContainText('自填已修读')

    // 4) Admin binds scraped teacher homepage profile, hides research field, and uploads override portrait!
    await page.goto(admin + '/teacher-homepage?school=east')
    await expect(page.locator('main')).toContainText('main-faculty')
    await page.getByRole('tab', { name: 'Match queue' }).click()
    const matchRow = page.locator('tbody tr.ant-table-row').filter({ hasText: 'Mathematics Dept' })
    await expect(matchRow).toBeVisible()
    const matchedTeacherName = (await matchRow.locator('td').first().locator('.font-medium').innerText()).trim()
    await button(matchRow, 'Bind teacher').click()
    const bindModal = page.locator('.ant-modal-content:visible')
    const decidedReq = page.waitForResponse(
      (r) => r.request().method() === 'PUT' && r.url().includes('/matches/') && r.url().endsWith('/decision'),
    )
    await bindModal.getByRole('button', { name: 'OK' }).click()
    expect((await decidedReq).status()).toBe(200)
    await expect(page.locator('.ant-alert-success')).toContainText('Decision saved.')

    // Open Teacher controls tab -> pick teacher -> hide research & upload override portrait.
    await page.getByRole('tab', { name: 'Teacher controls' }).click()
    await choose(page, page.getByTestId('controls-teacher-select'), matchedTeacherName)
    await expect(page.locator('main')).toContainText('https://faculty.example.edu/people/prof-e2e-01')

    await button(page, 'Add field rule').click()
    await choose(page, page.getByTestId('controls-rule-field').last(), 'Research')

    const uploadedOverride = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().includes('/media/uploads'),
    )
    await page.getByTestId('controls-override-photo-input').setInputFiles({
      name: 'override.png',
      mimeType: 'image/png',
      buffer: PNG_1X1,
    })
    expect((await uploadedOverride).status()).toBe(200)
    await expect(page.locator('main')).toContainText('Override portrait set')

    const savedControls = page.waitForResponse(
      (r) => r.request().method() === 'PUT' && r.url().endsWith('/homepage-controls'),
    )
    await button(page, 'Save controls').click()
    expect((await savedControls).status()).toBe(200)
    await expect(page.locator('.ant-alert-success:visible')).toContainText('Teacher homepage controls saved.')

    // 5) Member opens teacher page -> sees bio + override portrait, research hidden, contacts masked -> reveals contacts -> submits complaint!
    await member.goto(web + '/teachers?school=east')
    const teacherLink = member.locator('a.row-title').filter({ hasText: matchedTeacherName }).first()
    await expect(teacherLink).toBeVisible()
    const teacherCode = new URL(await teacherLink.getAttribute('href'), web).pathname.split('/').pop()
    await teacherLink.click()

    const hpPanel = member.locator('.homepage-panel')
    await expect(hpPanel).toBeVisible()
    await expect(hpPanel).toContainText('Official E2E biography')
    await expect(hpPanel).not.toContainText('Quantum Verification')
    await expect(hpPanel).not.toContainText('prof.e2e@faculty.example.edu')
    await expect(hpPanel.locator('.homepage-portrait img[src^="blob:"]')).toBeVisible()

    // Click reveal contacts -> real email & phone appear!
    const revealedReq = member.waitForResponse(
      (r) => r.url().includes('/homepage') && r.url().includes('reveal_contacts=true'),
    )
    await button(hpPanel, '查看联系方式').click()
    expect((await revealedReq).status()).toBe(200)
    await expect(hpPanel).toContainText('prof.e2e@faculty.example.edu')
    await expect(hpPanel).toContainText('010-55551234')

    // Submit complaint against visible homepage.
    await button(hpPanel, '投诉主页').click()
    const compDialog = member.getByRole('dialog')
    await compDialog.locator('.violation-trigger').click()
    await member.getByRole('button', { name: /信息错误/ }).click()
    await compDialog.locator('textarea').fill('E2E complaint against homepage details')
    const compReq = response(member, 'POST', `schools/east/teachers/${teacherCode}/homepage/complaints`)
    await button(compDialog, '提交').click()
    expect((await compReq).status()).toBe(200)
    await expect(hpPanel).toContainText('投诉已提交')

    // 6) Moderator hides teacher homepage via unified /moderation/queue -> immediately hidden & photo 404!
    await page.goto(admin + '/moderation/queue?module=teacher_homepage&school=east')
    const compRow = page.locator('tbody tr.ant-table-row').first()
    await expect(compRow).toBeVisible()
    await compRow.getByRole('button', { name: 'Open' }).click()
    const detail = page.getByTestId('moderation-split-detail')
    await expect(detail).toBeVisible()
    await detail.locator('#decisionpanel-field-1').click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option')
      .getByText('Hide the teacher homepage', { exact: true })
      .click()
    await detail.locator('[name="reason"]').fill('Confirmed E2E homepage complaint')
    const hideDecision = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().includes('/decisions'),
    )
    await button(detail, 'Save decision').click()
    const decision = await hideDecision
    expect(decision.status()).toBe(200)
    expect(await decision.json()).toMatchObject({ state: 'decided', target_state: 'hidden' })

    // Reload teacher page as member -> homepage & photo are immediately hidden!
    await member.reload()
    const hiddenPanel = member.locator('.homepage-panel')
    await expect(hiddenPanel).toContainText('该教师的官方主页信息当前已隐藏。')
    await expect(hiddenPanel).not.toContainText('Official E2E biography')
    const photoStatus = (
      await member.request.get(`${web}/api/v1/schools/east/teachers/${teacherCode}/homepage/photo`)
    ).status()
    expect(photoStatus).toBe(404)

    expect(pageErrors).toEqual([])
  } finally {
    await member.close()
  }
})
