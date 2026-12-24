import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  button,
  changeLanguage,
  chooseOption,
  field,
  login,
  noOverflow,
  response,
  signOutWeb,
  web,
} from './helpers.mjs'

test('M3d-1 • campus groups directory, create, announcement, invite join, RTL modals & admin moderation', async ({
  page,
}) => {
  test.setTimeout(60000)

  // 1) Member opens /groups, verifies seeded group & zero spurious error notices (M04).
  await page.goto(web + '/groups')
  await login(page, 'member')
  await acceptTermsIfRequired(page)
  await page.goto(web + '/groups')
  await expect(page.getByText('Algorithms Study Circle')).toBeVisible()
  await expect(page.locator('.notice-error')).toHaveCount(0)

  // Mobile 360px Arabic RTL directory & create sheet zero overflow (L03).
  await page.setViewportSize({ width: 360, height: 760 })
  await changeLanguage(page, 'ar-EG')
  await expect(page.getByText('Algorithms Study Circle')).toBeVisible()
  await noOverflow(page)
  await button(page, 'إنشاء مجموعة').click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await expect(page.locator('.notice-error, .notice-warning')).toHaveCount(0)
  await noOverflow(page)
  await page.keyboard.press('Escape')
  await changeLanguage(page, 'zh-CN')
  await page.setViewportSize({ width: 1280, height: 800 })

  // 2) Member creates a new group with approval join mode.
  await button(page, '创建群组').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.locator('.notice-error')).toHaveCount(0)
  await field(dialog, 'group-name').fill('Distributed Systems Lab')
  await field(dialog, 'group-description').fill('Weekly paper reading and Raft labs.')
  const joinSelect = dialog.locator('.app-select-trigger').nth(2)
  await chooseOption(page, joinSelect, '审核加入')
  const created = response(page, 'POST', 'schools/east/groups')
  await button(dialog, '创建').click()
  const createRes = await created
  expect(createRes.status()).toBe(200)
  const receipt = await createRes.json()
  await expect(page).toHaveURL(new RegExp('/groups/' + receipt.short_code + '$'))
  await expect(page.getByRole('heading', { name: 'Distributed Systems Lab' })).toBeVisible()
  await expect(page.locator('.notice-error')).toHaveCount(0)

  // 3) Owner posts a pinned announcement.
  await button(page, '发布公告').click()
  const annDialog = page.getByRole('dialog')
  await expect(annDialog.locator('.notice-error')).toHaveCount(0)
  await field(annDialog, 'announcement-title').fill('Kickoff Meeting')
  await field(annDialog, 'announcement-body').fill('Thursday 19:00 in Lab 302.')
  await annDialog.getByRole('checkbox').check()
  const annCreated = response(page, 'POST', 'groups/' + receipt.id + '/announcements')
  await button(annDialog, '发布').click()
  expect((await annCreated).status()).toBe(200)
  await expect(page.getByText('Kickoff Meeting')).toBeVisible()
  await expect(page.getByText('置顶', { exact: true })).toBeVisible()

  // 4) Owner generates a one-time invite code.
  await page.getByRole('tab', { name: '邀请码' }).click()
  await expect(page.locator('.notice-error')).toHaveCount(0)
  const invCreated = response(page, 'POST', 'groups/' + receipt.id + '/invites')
  await button(page, '生成邀请码').click()
  expect((await invCreated).status()).toBe(200)
  const inviteCode = (await page.getByTestId('fresh-invite-code').textContent())?.trim() ?? ''
  expect(inviteCode.startsWith('grp_')).toBe(true)

  // Mobile 360px Arabic RTL on group detail & invite code box zero overflow (L03).
  await page.setViewportSize({ width: 360, height: 760 })
  await changeLanguage(page, 'ar-EG')
  await noOverflow(page)
  await changeLanguage(page, 'zh-CN')
  await page.setViewportSize({ width: 1280, height: 800 })

  // 5) Admin signs in on Web, joins via invite code, verifies announcement & member count.
  await signOutWeb(page)
  await login(page, 'admin')
  await acceptTermsIfRequired(page)
  await page.goto(web + '/groups')
  await button(page, '邀请码入群').click()
  const invDialog = page.getByRole('dialog')
  await field(invDialog, 'invite-code').fill(inviteCode)
  const joined = response(page, 'POST', 'groups/join-by-invite')
  await button(invDialog, '加入群组').click()
  expect((await joined).status()).toBe(200)
  await expect(page).toHaveURL(new RegExp('/groups/' + receipt.short_code + '$'))
  await expect(page.getByText('Kickoff Meeting')).toBeVisible()
  await expect(page.getByText('2 / 200')).toBeVisible()

  // 6) Admin moderates the group from Admin /groups drawer -> hide with reason (already signed in as admin).
  await page.goto(admin + '/groups')
  await expect(page.getByText('Distributed Systems Lab')).toBeVisible()
  const row = page.locator('tr', { hasText: 'Distributed Systems Lab' })
  const detailLoaded = response(page, 'GET', 'admin/groups/' + receipt.id)
  await button(row, '管理').click()
  expect((await detailLoaded).status()).toBe(200)
  const drawer = page.locator('.ant-drawer-content')
  await expect(drawer).toBeVisible()
  await field(drawer, 'reason').fill('E2E moderation verification')
  const moderated = response(page, 'POST', 'admin/groups/' + receipt.id + '/moderate')
  await button(drawer, '隐藏内容').click()
  expect((await moderated).status()).toBe(200)
  await expect(row.getByText('已隐藏')).toBeVisible()
})
