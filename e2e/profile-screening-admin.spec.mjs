import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  adminLanguage,
  button,
  changeLanguage,
  field,
  login,
  noOverflow,
  response,
  session,
  web,
} from './helpers.mjs'

const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64',
)

test('R1a • profile screening queue, pending avatar preview, privacy, closures & admin session revoke', async ({
  page,
  browser,
}) => {
  test.setTimeout(90000)
  const member = await browser.newPage()
  const anon = await browser.newPage()
  const pageErrors = []
  page.on('pageerror', (err) => pageErrors.push(`admin: ${err.message}`))
  member.on('pageerror', (err) => pageErrors.push(`web: ${err.message}`))
  try {
    // 1) Admin enables nickname & avatar screening with 'refer' rule.
    await page.goto(admin + '/profile-screening')
    await adminLanguage(page, 'en-US')
    await login(page, 'admin')
    await expect(page.getByTestId('screening-nickname-enabled')).toBeVisible()

    await page.getByTestId('screening-nickname-enabled').click()
    await page.getByTestId('screening-nickname-rule').locator('.ant-select-selector').click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option')
      .filter({ hasText: /Send for review/i })
      .first()
      .click()
    await expect(page.locator('.ant-select-dropdown:visible')).toHaveCount(0)

    await page.getByTestId('screening-avatar-enabled').click()
    await page.getByTestId('screening-avatar-rule').locator('.ant-select-selector').click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option')
      .filter({ hasText: /Send for review/i })
      .first()
      .click()
    await expect(page.locator('.ant-select-dropdown:visible')).toHaveCount(0)

    const savedSettings = response(page, 'PUT', 'admin/profile-screening')
    await button(page, 'Save').click()
    expect((await savedSettings).status()).toBe(200)

    // 2) Member uploads PNG avatar and updates display name -> both enter pending review.
    await member.goto(web + '/me/profile')
    await login(member, 'member')
    await acceptTermsIfRequired(member)
    await member.goto(web + '/me/profile')
    await expect(field(member, 'display_name')).toBeVisible()

    const avatarPatch = response(member, 'PATCH', 'profile/me')
    await member.getByTestId('avatar-file-input').setInputFiles({
      name: 'avatar.png',
      mimeType: 'image/png',
      buffer: PNG_1X1,
    })
    const avatarRes = await avatarPatch
    expect(avatarRes.status()).toBe(200)
    expect((await avatarRes.json()).avatar_review_state).toBe('pending')

    await field(member, 'display_name').fill('Screened Member Name')
    const namePatch = response(member, 'PATCH', 'profile/me')
    await button(member, '保存').click()
    const nameRes = await namePatch
    expect(nameRes.status()).toBe(200)
    expect((await nameRes.json()).display_name_review_state).toBe('pending')

    // Anonymous public view must NOT leak pending display name or pending avatar.
    const pubBefore = await anon.request.get(web + '/api/v1/users/member')
    expect(pubBefore.status()).toBe(200)
    expect(await pubBefore.json()).toMatchObject({
      username: 'member',
      display_name: 'Demo member',
      avatar_url: '',
    })
    expect((await anon.request.get(web + '/api/v1/users/member/avatar')).status()).toBe(404)

    // 3) Admin visits Overview (/), verifies moderation.profiles card & capability rows, and clicks into /moderation/queue?module=profiles.
    await page.goto(admin + '/')
    const profCard = page.getByTestId('overview-card-moderation.profiles')
    await expect(profCard).toContainText('2')
    await expect(page.locator('tbody code').filter({ hasText: 'overview' })).toBeVisible()
    await profCard.click()
    await expect(page).toHaveURL(/\/moderation\/queue\?module=profiles/)
    await expect(page.locator('tbody tr.ant-table-row')).toHaveCount(2)

    const avatarRow = page.locator('tbody tr.ant-table-row').filter({ hasText: 'Avatar Review' })
    await avatarRow.getByRole('button', { name: 'Open' }).click()
    const detail = page.getByTestId('moderation-split-detail')
    await expect(detail).toBeVisible()
    await detail.getByRole('button', { name: 'avatar.png' }).click()
    const previewModal = page.locator('.ant-modal-content:visible')
    await expect(previewModal.locator('img[src^="blob:"]')).toBeVisible()
    await previewModal.locator('.ant-modal-close').click()
    await expect(previewModal).toHaveCount(0)

    await detail.locator('#decisionpanel-field-1').click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option')
      .filter({ hasText: /^Approve$/ })
      .click()
    const approveAvatar = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().includes('/decisions'),
    )
    await button(detail, 'Save decision').click()
    expect((await approveAvatar).status()).toBe(200)

    // Approve remaining nickname review task (autoNext opens it automatically).
    await expect(detail).toContainText('Screened Member Name')
    await detail.locator('#decisionpanel-field-1').click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option')
      .filter({ hasText: /^Approve$/ })
      .click()
    const approveNick = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().includes('/decisions'),
    )
    await button(detail, 'Save decision').click()
    expect((await approveNick).status()).toBe(200)

    // Public profile & avatar endpoint now serve the approved values!
    const pubAfter = await anon.request.get(web + '/api/v1/users/member')
    expect(pubAfter.status()).toBe(200)
    expect(await pubAfter.json()).toMatchObject({
      username: 'member',
      display_name: 'Screened Member Name',
      avatar_url: '/api/v1/users/member/avatar',
    })
    const avatarStream = await anon.request.get(web + '/api/v1/users/member/avatar')
    expect(avatarStream.status()).toBe(200)
    expect(avatarStream.headers()['content-type']).toContain('image/png')

    // H2: After uploaded avatar approval, member can still view preview and save profile without avatar_url validation failure.
    await member.goto(web + '/me/profile')
    await expect(member.locator('img[src="/api/v1/users/member/avatar"]')).toBeVisible()
    await expect(field(member, 'avatar_url')).toHaveValue('')
    await field(member, 'bio').fill('Bio saved after avatar approval')
    const bioPatch = response(member, 'PATCH', 'profile/me')
    await button(member, '保存').click()
    const bioRes = await bioPatch
    expect(bioRes.status()).toBe(200)
    expect((await bioRes.json()).bio).toBe('Bio saved after avatar approval')

    // 4) Member toggles fine-grained privacy (group card hidden in pure open-core per H-22) & verifies Arabic RTL 360px.
    await member.goto(web + '/me/privacy')
    const showReviews = member.getByTestId('privacy-show_reviews')
    await expect(showReviews).toBeChecked()
    await expect(member.getByTestId('group-card-school')).toHaveCount(0)
    const privSave = response(member, 'PATCH', 'profile/me')
    await showReviews.click()
    expect((await privSave).status()).toBe(200)
    await member.reload()
    await expect(member.getByTestId('privacy-show_reviews')).not.toBeChecked()
    await expect(member.getByTestId('group-card-school')).toHaveCount(0)
    await member.setViewportSize({ width: 360, height: 780 })
    await changeLanguage(member, 'ar-EG')
    await noOverflow(member)
    await changeLanguage(member, 'zh-CN')
    await member.setViewportSize({ width: 1280, height: 800 })

    // 5) Member requests closure -> Admin cancels it in /admin/closures.
    await member.goto(web + '/me/account')
    const closureReq = response(member, 'POST', 'profile/closure')
    await button(member, '申请注销').click()
    const sheet = member.getByRole('dialog')
    await sheet.getByRole('checkbox').check()
    await sheet.getByRole('textbox').fill('确认注销')
    await button(sheet, '提交注销申请').click()
    expect((await closureReq).status()).toBe(200)

    await page.goto(admin + '/closures')
    const closureRow = page.locator('tbody tr.ant-table-row').filter({ hasText: '@member' })
    await expect(closureRow).toBeVisible()
    await closureRow.getByRole('button', { name: 'Cancel closure' }).click()
    const cancelModal = page.locator('.ant-modal-content:visible')
    const cancelled = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().includes('/admin/closures/') && r.url().endsWith('/cancel'),
    )
    await cancelModal.locator('.ant-modal-footer .ant-btn-primary').click()
    expect((await cancelled).status()).toBe(204)
    await expect(closureRow).toHaveCount(0)
    await page.getByRole('button', { name: 'Closure audit', exact: true }).click()
    await expect(page.getByText('Cancelled by administrator', { exact: true }).first()).toBeVisible()
    await expect(page.getByText('Requested', { exact: true }).first()).toBeVisible()

    // 6) Admin inspects member in /admin/users and force-revokes all active sessions.
    await page.goto(admin + '/users')
    await page.locator('input[placeholder*="Search"]').fill('member')
    const userRow = page.locator('tbody tr.ant-table-row').filter({ hasText: '@member' })
    await expect(userRow).toBeVisible()
    await userRow.getByRole('button', { name: 'Inspect' }).click()
    const userDrawer = page.locator('.ant-drawer-content:visible')
    await expect(userDrawer).toContainText('@member')
    // H3: Session drawer renders active session rows with created_at / expires_at and zero RangeError crashes.
    await expect(userDrawer).toContainText(/#\d+\s*·\s*web/)
    await expect(userDrawer).toContainText('Expires at')
    const revokedAll = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().endsWith('/sessions/revoke-all'),
    )
    await button(userDrawer, 'Revoke all sessions').click()
    expect((await revokedAll).status()).toBe(200)

    // Member's session cookie is immediately rejected with 401.
    expect((await member.request.get(web + session)).status()).toBe(401)
    expect(pageErrors).toEqual([])
  } finally {
    await Promise.all([member.close(), anon.close()])
  }
})

test('Admin • school moderation term, preview and filtered audit history', async ({ page }) => {
  await page.goto(admin + '/moderation/policies?school=east')
  await adminLanguage(page, 'en-US')
  await login(page, 'admin')
  await button(page, 'Banned terms').click()
  const form = page.getByTestId('rule-form')
  const term = 'synthetic-term'
  await form.getByPlaceholder('Banned terms').fill(term)
  await field(form, 'reason').fill('Verify review screening')
  const path = 'admin/moderation/policies/east/terms'
  const created = response(page, 'POST', path)
  await button(form, 'Save').click()
  const result = await created
  expect(result.status()).toBe(200)
  const entry = await result.json()
  expect(entry).toMatchObject({ school: 'east', content_kind: 'review', term, action: 'refer' })

  const preview = page.getByTestId('policy-preview')
  await preview.locator('textarea').fill('Sample containing ' + term)
  await button(preview, 'Preview moderation results').click()
  await expect(preview.locator('output')).toContainText('Matched banned term')
  await expect(preview.locator('output')).toContainText('east · ' + term)

  await button(page, 'Delete').click()
  const removed = response(page, 'DELETE', path + '/' + entry.id)
  await button(form, 'Delete').click()
  expect((await removed).status()).toBe(200)
  await expect(preview.locator('output')).toHaveCount(0)

  await page.goto(admin + '/audit?school=east')
  const search = page.getByTestId('audit-search')
  const rows = page.locator('tr[data-row-key]')
  await expect(rows.filter({ hasText: entry.id })).toHaveCount(2)
  await field(search, 'target_type').fill('moderation_term')
  await field(search, 'target_id').fill(entry.id)
  await field(search, 'action').fill('moderation_term.create')
  await button(search, 'Search').click()
  await expect(rows).toHaveCount(1)
  await expect(rows).toContainText('Verify review screening')
  await expect(rows).toContainText(entry.id)
})
