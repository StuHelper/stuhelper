import { test, expect } from '@playwright/test'
const web = 'http://127.0.0.1:4311',
  admin = 'http://127.0.0.1:4312'
const session = '/api/v1/auth/session'
async function login(page, user) {
  await page.locator('[name=username]').fill(user)
  await page.locator('[name=password]').fill('demo-' + user)
  const response = page.waitForResponse((r) => r.url().endsWith(session) && r.status() === 200)
  await page.locator('button[type=submit]').click()
  expect((await response).headers()['cache-control']).toBe('no-store')
}
test('Web • all languages, RTL layout, strong validators and real 304', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 810 })
  await page.goto(web)
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN')
  const picker = page.getByTestId('language')
  await expect(picker.locator('option')).toHaveCount(8)
  for (const lang of ['zh-CN', 'en-US', 'fr-FR', 'ru-RU', 'ja-JP', 'ko-KR', 'es-ES', 'ar-EG']) {
    await picker.selectOption(lang)
    await expect(page.locator('html')).toHaveAttribute('lang', lang)
    await expect(page.locator('html')).toHaveAttribute('dir', lang === 'ar-EG' ? 'rtl' : 'ltr')
    await expect(page.locator('li')).toHaveCount(3)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  }
  const home = page.getByRole('navigation').getByRole('link')
  await expect(home).toHaveAttribute('href', '/')
  await expect(page).toHaveTitle('StuHelper · ' + (await home.innerText()))
  const url = web + '/api/v1/system/capabilities'
  const first = await page.request.get(url)
  expect(first.status()).toBe(200)
  const tag = first.headers().etag
  expect(tag).toMatch(/^"[0-9a-f]{64}"$/)
  expect((await page.request.get(url, { headers: { 'If-None-Match': tag } })).status()).toBe(304)
})
test('Web • HttpOnly, no-store, session L1 and revocation', async ({ page, request }) => {
  await page.goto(web)
  await page.locator('[name=username]').fill('member')
  await page.locator('[name=password]').fill('invalid')
  await page.locator('button[type=submit]').click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.locator('li')).toHaveCount(3)
  await login(page, 'member')
  await expect(page.getByText(/Demo member/)).toBeVisible()
  const cookies = await page.context().cookies()
  const token = cookies.find((c) => c.name === 'stuhelper_session')
  expect(token.httpOnly).toBe(true)
  expect(cookies.find((c) => c.name === 'stuhelper_csrf').httpOnly).toBe(false)
  expect(await page.evaluate(() => window.sessionCached())).toBe(true)
  const logout = page.waitForResponse((r) => r.url().endsWith('/logout'))
  await page.getByRole('button', { name: '退出登录' }).click()
  expect((await logout).status()).toBe(204)
  await expect(page.locator('[name=username]')).toBeVisible()
  expect(await page.evaluate(() => window.sessionCached())).toBe(false)
  const replay = await request.get(web + session, {
    headers: { Cookie: 'stuhelper_session=' + token.value },
  })
  expect(replay.status()).toBe(401)

  // Offline logout clears local sensitive state immediately, shows retry banner, and confirms on reconnect.
  await login(page, 'member')
  await expect(page.getByText(/Demo member/)).toBeVisible()
  const offlineToken = (await page.context().cookies()).find((c) => c.name === 'stuhelper_session')
  try {
    await page.context().setOffline(true)
    await page.getByRole('button', { name: '退出登录' }).click()
    await expect(page.locator('[name=username]')).toBeVisible()
    await expect(page.getByText(/Demo member/)).toHaveCount(0)
    expect(await page.evaluate(() => window.sessionCached())).toBe(false)
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page.getByRole('button', { name: '重试退出' })).toBeVisible()
    await page.context().setOffline(false)
    const retry = page.waitForResponse((r) => r.url().endsWith('/logout'))
    await page.getByRole('button', { name: '重试退出' }).click()
    expect((await retry).status()).toBe(204)
    await expect(page.getByRole('alert')).toHaveCount(0)
  } finally {
    await page.context().setOffline(false)
  }
  const offlineReplay = await request.get(web + session, {
    headers: { Cookie: 'stuhelper_session=' + offlineToken.value },
  })
  expect(offlineReplay.status()).toBe(401)
})
test('Admin • two languages, persisted policy and immutable audit entry', async ({ page }) => {
  await page.goto(admin)
  const picker = page.getByTestId('language')
  await expect(picker.locator('option')).toHaveCount(2)
  for (const [lang, label] of [
    ['en-US', 'Sign in'],
    ['zh-CN', '登录'],
    ['en-US', 'Sign in'],
  ]) {
    await picker.selectOption(lang)
    await expect(page.locator('h1')).toHaveText(label)
  }
  await login(page, 'admin')
  const key = 'reviews.default_moderation_mode'
  const card = page.getByTestId(key)
  await card.locator('select').selectOption('pending')
  await card.getByPlaceholder('Reason for change').fill('Semester review')
  const change = page.waitForResponse((r) => r.request().method() === 'PUT')
  await card.getByRole('button', { name: 'Save' }).click()
  expect((await change).status()).toBe(200)
  await expect(card.getByRole('status')).toHaveText('Saved')
  await page.reload()
  await expect(card.locator('select')).toHaveValue('pending')
  await page.getByRole('link', { name: 'Audit Logs' }).click()
  const event = page.locator('article').filter({ hasText: key })
  await expect(event).toContainText('Semester review')
  await expect(event).toContainText('pending')
})
