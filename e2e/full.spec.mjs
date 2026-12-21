import { test, expect } from '@playwright/test'
const web = 'http://127.0.0.1:4311',
  admin = 'http://127.0.0.1:4312'
const webTheme = (page) => page.locator('.theme:visible')
const webLanguage = (page) => page.locator('.locale:visible .app-select-trigger')
async function changeLanguage(page, locale) {
  await webLanguage(page).click()
  const options = page.getByRole('option')
  await expect(options).toHaveCount(8)
  await page.locator('[role=option][lang="' + locale + '"]').click()
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
}
async function chooseOption(page, trigger, label) {
  await trigger.click()
  await page.getByRole('option', { name: label, exact: true }).click()
}
const session = '/api/v1/auth/session'
async function login(page, user, password = 'demo-' + user) {
  await page.locator('[name=username]').fill(user)
  await page.locator('[name=password]').fill(password)
  const response = page.waitForResponse((r) => r.url().endsWith(session) && r.status() === 200)
  await page.locator('button[type=submit]').click()
  expect((await response).headers()['cache-control']).toBe('no-store')
}
test('Web • all languages, RTL layout, strong validators and real 304', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 810 })
  await page.goto(web)
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN')
  await expect(page.locator('.nav-bar')).toHaveCSS('height', '52px')
  await expect(page.locator('.tabbar')).toHaveCount(0)
  await expect(page.locator('.nav-bar')).toHaveCSS('backdrop-filter', 'saturate(1.9) blur(28px)')
  await expect(page.locator('.lp-tile')).toHaveCount(4)
  await expect(page.locator('.lp-tile').first()).toHaveCSS('backdrop-filter', 'none')
  await expect(page.locator('.lp-name')).toBeVisible()
  await expect(page.locator('[aria-labelledby="portal-campus"] .lp-point')).toHaveCount(4)
  await expect(page.locator('.nav-tools .bar-setting')).toHaveCount(2)
  await expect(page.locator('.nav-tools .bar-setting:visible')).toHaveCount(0)
  await expect(page.locator('.footer-settings')).toBeVisible()
  await expect(webTheme(page)).toHaveCSS('width', '36px')
  await expect(page.locator('.footer-settings .locale')).toHaveCSS('width', '36px')
  await expect(page.locator('form.login')).toHaveCount(0)
  for (const lang of ['zh-CN', 'en-US', 'fr-FR', 'ru-RU', 'ja-JP', 'ko-KR', 'es-ES', 'ar-EG']) {
    await changeLanguage(page, lang)
    await expect(page.locator('html')).toHaveAttribute('lang', lang)
    await expect(page.locator('html')).toHaveAttribute('dir', lang === 'ar-EG' ? 'rtl' : 'ltr')
    await expect(page.locator('.lp-tile')).toHaveCount(4)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  }
  await webTheme(page).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  const revalidation = page.waitForResponse(
    (r) => r.url().endsWith('/capabilities') && r.status() === 304,
  )
  await changeLanguage(page, 'en-US')
  expect((await revalidation).request().headers()['if-none-match']).toMatch(/^"[0-9a-f]{64}"$/)
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await webTheme(page).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await page.goto(web + '/newapi')
  await expect(page.getByRole('heading', { name: 'StuHelper API' })).toBeVisible()
  await page.goto(web + '/store')
  await expect(page.getByRole('heading', { name: 'StuHelper Store' })).toBeVisible()
  await page.goto(web + '/campus')
  await expect(page.locator('.tabbar')).toBeVisible()
  await expect(page.locator('.tabbar')).toHaveCSS('backdrop-filter', 'saturate(1.9) blur(28px)')
  await page.locator('.tabbar a').first().waitFor({ state: 'visible' })
  await expect(page.locator('.tabbar a')).toHaveCount(5)
  await expect(page.locator('.tabbar a[aria-current=page]')).toHaveAttribute('href', '/campus')
  await page.locator('.brand').click()
  await expect(page.locator('.footer-brand')).toHaveText('StuHelper')
  await expect(page).toHaveTitle('StuHelper campus information platform')
  const url = web + '/api/v1/system/capabilities'
  const first = await page.request.get(url)
  expect(first.status()).toBe(200)
  const tag = first.headers().etag
  expect(tag).toMatch(/^"[0-9a-f]{64}"$/)
  expect((await page.request.get(url, { headers: { 'If-None-Match': tag } })).status()).toBe(304)
})
test('Web • HttpOnly, no-store, session L1 and revocation', async ({ page, request }) => {
  await page.goto(web)
  await page.getByTestId('sign-in').click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await expect(page.locator('.sheet')).toHaveCSS('backdrop-filter', 'saturate(1.9) blur(28px)')
  await expect(page.locator('.login button[type=submit]')).toHaveCSS(
    'background-color',
    'rgb(36, 72, 216)',
  )
  await page.locator('[name=username]').fill('member')
  await page.locator('[name=password]').fill('invalid')
  await page.locator('button[type=submit]').click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.locator('.lp-tile')).toHaveCount(4)
  await login(page, 'member')
  await page.getByTestId('account').click()
  await expect(page.getByRole('menu')).toContainText('Demo member')
  await expect(page.getByRole('menu')).toContainText('@member')
  await expect(page.getByRole('menu')).toHaveCSS('backdrop-filter', 'saturate(1.9) blur(28px)')
  await expect(page.getByRole('menuitem', { name: '公开主页' })).toHaveAttribute('href', '/@member')
  const cookies = await page.context().cookies()
  const token = cookies.find((c) => c.name === 'stuhelper_session')
  expect(token.httpOnly).toBe(true)
  expect(cookies.find((c) => c.name === 'stuhelper_csrf').httpOnly).toBe(false)
  expect(await page.evaluate(() => window.sessionCached())).toBe(true)
  const logout = page.waitForResponse((r) => r.url().endsWith('/logout'))
  await page.getByRole('menuitem', { name: '退出登录' }).click()
  expect((await logout).status()).toBe(204)
  await expect(page.getByTestId('sign-in')).toBeVisible()
  expect(await page.evaluate(() => window.sessionCached())).toBe(false)
  const replay = await request.get(web + session, {
    headers: { Cookie: 'stuhelper_session=' + token.value },
  })
  expect(replay.status()).toBe(401)

  // Offline logout clears local sensitive state immediately, shows retry banner, and confirms on reconnect.
  await page.getByTestId('sign-in').click()
  await login(page, 'member')
  await page.getByTestId('account').click()
  await expect(page.getByRole('menu')).toContainText('Demo member')
  const offlineToken = (await page.context().cookies()).find((c) => c.name === 'stuhelper_session')
  try {
    await page.context().setOffline(true)
    await page.getByRole('menuitem', { name: '退出登录' }).click()
    await expect(page.getByTestId('sign-in')).toBeVisible()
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
const response = (page, method, path) =>
  page.waitForResponse(
    (r) => r.request().method() === method && new URL(r.url()).pathname === '/api/v1/' + path,
  )
const button = (page, name) => page.getByRole('button', { name, exact: true })
const field = (page, name) => page.locator('[name="' + name + '"]')
const languages = (page) => page.getByTestId('language')
const noOverflow = async (page) =>
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)

test('Web • OIDC code flow, consent, private and public profile, closure', async ({
  page,
  browser,
}) => {
  const profileRequests = []
  page.on('request', (r) => {
    if (r.url().endsWith('/profile/me')) profileRequests.push(r.method())
  })
  await page.goto(web + '/me/profile')
  await changeLanguage(page, 'en-US')
  const auth = page.waitForRequest((r) => new URL(r.url()).pathname === '/authorize')
  const callback = response(page, 'GET', 'auth/oidc/callback')
  const terms = response(page, 'GET', 'auth/consents')
  await page.getByRole('link', { name: 'Single sign-on' }).click()
  const params = new URL((await auth).url()).searchParams
  expect(params.get('code_challenge_method')).toBe('S256')
  expect(params.get('scope')).toBe('openid profile')
  expect(params.get('nonce')).toBeTruthy()
  expect(params.get('state')).toBeTruthy()
  expect((await callback).status()).toBe(302)
  expect((await terms).status()).toBe(200)
  await expect(page).toHaveURL(web + '/me/profile')
  await expect(page.getByText(/2026-01/)).toBeVisible()
  expect(profileRequests).toEqual([])
  const checkbox = page.getByRole('checkbox')
  await expect(checkbox).not.toBeChecked()
  await expect(button(page, 'Accept and continue')).toBeDisabled()
  await checkbox.check()
  expect(profileRequests).toEqual([])
  const consent = response(page, 'POST', 'auth/consents')
  const sessionAfterConsent = response(page, 'GET', 'auth/session')
  await button(page, 'Accept and continue').click()
  expect((await consent).status()).toBe(200)
  expect(await (await sessionAfterConsent).json()).toMatchObject({
    username: 'alice_stu',
    consent_required: false,
  })
  await expect(field(page, 'username')).toHaveValue('alice_stu')
  expect(profileRequests).toEqual(['GET'])
  await page.locator('.nav-links a[href="/campus"]').click()
  await expect(page.locator('.hello')).toContainText('Alice Student')
  await expect(page.locator('.recent-course').filter({ hasText: '高等数学' })).toBeVisible()
  await page.locator('.shortcuts a[href="/me"]').click()
  await expect(page).toHaveURL(web + '/me')
  await page.locator('.profile-head a[href="/me/profile"]').click()
  await field(page, 'username').fill('member')
  const conflict = response(page, 'PATCH', 'profile/me')
  await button(page, 'Save').click()
  expect((await conflict).status()).toBe(409)
  await expect(page.getByRole('alert')).toContainText('taken')
  await field(page, 'username').fill('alice_stu')
  await field(page, 'display_name').fill('Alice A.')
  await field(page, 'bio').fill('Field notes')
  await field(page, 'avatar_url').fill('https://example.org/new.png')
  const schoolPreference = page.getByRole('combobox', { name: 'Preferred school' })
  await chooseOption(page, schoolPreference, '东部示例学校')
  await expect(field(page, 'preferred_school')).toHaveCount(0)
  await chooseOption(page, schoolPreference, 'Other school (optional)')
  await field(page, 'preferred_school').fill('East')
  await field(page, 'preferred_locale').click()
  await page.locator('[role=option][lang="fr-FR"]').click()
  await button(page, 'Save').click()
  await expect(page.getByRole('status')).toHaveText('Profile saved')
  await expect(page.locator('.me .card').first()).toHaveCSS('border-radius', '26px')
  await expect(page.locator('.check.switch').first()).toHaveCSS('gap', '16px')
  await expect(page.getByTestId('show_avatar')).toHaveCSS('width', '46px')
  await expect(page.getByTestId('show_avatar')).toHaveCSS('height', '26px')
  await field(page, 'bio').fill('Draft during visibility change')
  const privacy = response(page, 'PATCH', 'profile/me')
  await page.getByTestId('show_avatar').click()
  expect(await (await privacy).json()).toMatchObject({
    bio: 'Field notes',
    privacy_settings: { show_avatar: false, show_school: true, show_bio: true },
  })
  await expect(page.getByTestId('show_avatar')).toHaveAttribute('aria-checked', 'false')
  await expect(page.getByTestId('show_avatar')).toHaveAttribute('data-state', 'unchecked')
  await expect(field(page, 'bio')).toHaveValue('Draft during visibility change')
  await expect(page.locator('#privacy [role=status]')).toHaveText('Profile saved')
  await field(page, 'bio').fill('Field notes')
  await page.getByRole('link', { name: /@alice_stu/ }).click()
  await expect(page).toHaveURL(web + '/@alice_stu')
  await expect(page.locator('article')).toContainText('Field notes')
  const anonymous = await browser.newPage({ viewport: { width: 375, height: 810 } })
  try {
    const published = response(anonymous, 'GET', 'users/alice_stu')
    await anonymous.goto(web + '/@alice_stu')
    const body = await (await published).json()
    expect(body).toEqual({
      username: 'alice_stu',
      display_name: 'Alice A.',
      avatar_url: '',
      bio: 'Field notes',
      preferred_school: 'East',
    })
    const uuid = /[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}/i
    expect(JSON.stringify(body)).not.toMatch(uuid)
    for (const text of ['@alice_stu', 'Alice A.', 'Field notes', 'East'])
      await expect(anonymous.locator('article')).toContainText(text)
    await expect(anonymous.locator('article img')).toHaveCount(0)
    expect(await anonymous.content()).not.toMatch(uuid)
    await changeLanguage(anonymous, 'ar-EG')
    await expect(anonymous.locator('article h1')).toHaveText('Alice A.')
    await expect(anonymous.locator('.avatar')).toHaveCSS('width', '56px')
    const edges = await anonymous
      .locator('.group-body bdi')
      .evaluateAll((nodes) => nodes.map((node) => Math.round(node.getBoundingClientRect().right)))
    expect(edges).toHaveLength(3)
    expect(new Set(edges).size).toBe(1)
    await noOverflow(anonymous)
    await anonymous.goto(web + '/@unknown_stu')
    await expect(anonymous.getByRole('alert')).toContainText('404')
  } finally {
    await anonymous.close()
  }
  await page.getByTestId('account').click()
  await page.getByRole('menuitem', { name: 'Account settings' }).click()
  await expect(page).toHaveURL(web + '/me/account')
  await page.locator('.me-nav a[href="/me/privacy"]').click()
  await expect(page).toHaveURL(web + '/me/privacy')
  await expect(page.locator('.me-content')).toContainText('2026-01')
  await page.locator('.me-nav a[href="/me/account"]').click()
  const closing = response(page, 'POST', 'profile/closure')
  await button(page, 'Request closure').click()
  const sheet = page.getByRole('dialog')
  await expect(button(sheet, 'Submit closure request')).toBeDisabled()
  await sheet.getByRole('checkbox').check()
  await sheet.getByRole('textbox').fill('close my account')
  await button(sheet, 'Submit closure request').click()
  const { closure_effective_at } = await (await closing).json()
  expect(Date.parse(closure_effective_at)).toBeGreaterThan(Date.now())
  const effective = await page.evaluate(
    (at) =>
      new Intl.DateTimeFormat('en-US', {
        dateStyle: 'medium',
        timeStyle: 'short',
        timeZone: 'Asia/Shanghai',
      }).format(new Date(at)),
    closure_effective_at,
  )
  await expect(page.getByText(/Closure takes effect/)).toContainText(effective)
  const cancel = response(page, 'DELETE', 'profile/closure')
  await button(page, 'Cancel closure request').click()
  await button(sheet, 'Cancel closure request').click()
  expect((await cancel).status()).toBe(204)
  await expect(button(page, 'Request closure')).toBeEnabled()
  await page.locator('.me-nav a[href="/me/profile"]').click()
  await page.setViewportSize({ width: 375, height: 810 })
  // Unsaved draft survives locale change, and privacy toggle status stays scoped to its own card.
  await page.getByTestId('account').click()
  await page.getByRole('menuitem', { name: 'Appearance' }).click()
  await page.getByRole('menuitemradio', { name: 'Dark' }).click()
  await expect(page.locator('html')).toHaveClass(/dark/)
  await page.getByTestId('account').click()
  await page.getByRole('menuitem', { name: 'Language' }).click()
  await expect(page.getByRole('menuitemradio')).toHaveCount(8)
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await field(page, 'bio').fill('Unsaved Arabic check')
  await changeLanguage(page, 'ar-EG')
  await expect(field(page, 'display_name')).toHaveValue('Alice A.')
  await expect(field(page, 'bio')).toHaveValue('Unsaved Arabic check')
  await noOverflow(page)
  await changeLanguage(page, 'en-US')
  await field(page, 'bio').fill('Field notes')
  // Verify rename cooldown (429) on the synthetic OIDC user without touching seeded admin.
  await field(page, 'username').fill('alice_next')
  await button(page, 'Save').click()
  await expect(page.getByText(/Last changed on/)).toBeVisible()
  await field(page, 'username').fill('alice_third')
  const limited = response(page, 'PATCH', 'profile/me')
  await button(page, 'Save').click()
  expect((await limited).status()).toBe(429)
  await expect(page.getByRole('alert')).toContainText('must wait')
})

async function adminLanguage(page, lang) {
  await languages(page).click()
  const options = page.locator('.ant-dropdown:visible [role=menuitem]')
  await expect(options).toHaveCount(2)
  await options.filter({ has: page.locator('[lang="' + lang + '"]') }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', lang)
}
async function switchSchool(page, school) {
  const input = page.getByTestId('school').getByRole('combobox')
  await input.fill(school)
  await input.press('Enter')
  await expect(page).toHaveURL(new RegExp('school=' + school + '$'))
}
async function choose(page, container, label) {
  await container.locator('.ant-select-selector').click()
  await page.locator('.ant-select-item-option-content').filter({ hasText: label }).click()
}
async function filterBy(page, { campus, module, group }) {
  await field(page, 'campus').fill(campus)
  await field(page, 'module').fill(module)
  await field(page, 'group_id').fill(group)
  await button(page, 'Apply filters').click()
}
async function addPermission(page, permission) {
  const input = page.locator('#access-role-capabilities')
  if ((await input.getAttribute('aria-expanded')) !== 'true') await input.click()
  const option = page.locator(
    '.ant-select-dropdown:visible .ant-select-item-option[title="' + permission + '"]',
  )
  await option.click()
  await expect(option).toHaveAttribute('aria-selected', 'true')
  await input.press('Escape')
}
async function bind(page, role = 'review_lead') {
  await field(page, 'username').fill('member')
  await choose(page, page.locator('main'), role)
  if (role === 'review_reader') {
    await button(page, 'Add binding').click()
    expect(await field(page, 'reason').evaluate((input) => input.validity.valueMissing)).toBe(true)
    await field(page, 'reason').fill('Delegate reader')
  }
  const bound = response(page, 'POST', 'admin/bindings')
  await button(page, 'Add binding').click()
  const result = await bound
  expect(result.status()).toBe(200)
  return result.json()
}
async function revoke(page, row, reason = '') {
  await button(row, 'Revoke binding').click()
  const dialog = page.getByRole('dialog')
  if (reason) {
    await button(dialog, 'Confirm revocation').click()
    expect(await field(dialog, 'reason').evaluate((input) => input.validity.valueMissing)).toBe(
      true,
    )
    await field(dialog, 'reason').fill(reason)
  }
  const revoked = page.waitForResponse(
    (r) => r.request().method() === 'DELETE' && r.url().includes('/admin/bindings/'),
  )
  await button(dialog, 'Confirm revocation').click()
  expect((await revoked).status()).toBe(204)
  await expect(row).toHaveCount(0)
}
async function acceptTermsIfRequired(page) {
  const current = await page.request.get(web + session)
  expect(current.ok()).toBe(true)
  if (!(await current.json()).consent_required) return
  await page.getByRole('checkbox').check()
  const accepted = response(page, 'POST', 'auth/consents')
  await button(page, '同意并继续').click()
  expect((await accepted).status()).toBe(200)
  await expect(page.locator('li.line .name').first()).toBeVisible()
}

test('Web • stale profile edits cannot cross accounts in a shared context', async ({ page, context }) => {
  // Exercise the send-time guard even on browsers without cross-tab notifications.
  await page.addInitScript(() => { Reflect.deleteProperty(window, 'BroadcastChannel') })
  await page.goto(web + '/courses')
  await login(page, 'member')
  await acceptTermsIfRequired(page)
  await page.goto(web + '/me/profile')
  await expect(field(page, 'username')).toHaveValue('member')
  await field(page, 'display_name').fill('Unsaved first account')
  await field(page, 'bio').fill('Private first account draft')
  const writes = []
  page.on('request', (r) => {
    if (r.method() === 'PATCH' && r.url().endsWith('/profile/me')) writes.push(r.url())
  })
  const other = await context.newPage()
  await other.goto(web + '/courses')
  await other.getByTestId('account').click()
  const logout = response(other, 'POST', 'auth/logout')
  await other.getByRole('menuitem', { name: '退出登录' }).click()
  expect((await logout).status()).toBe(204)
  await login(other, 'admin')
  await acceptTermsIfRequired(other)
  const profile = async () => (await other.request.get(web + '/api/v1/profile/me')).json()
  const before = await profile()
  expect(before.username).toBe('admin')
  const reconciled = response(page, 'GET', 'auth/session')
  await page.locator('.form-actions.save button[type=submit]').evaluate((button) => button.click())
  expect((await (await reconciled).json()).username).toBe('admin')
  await expect(field(page, 'username')).toHaveValue('admin')
  await expect(field(page, 'display_name')).toHaveValue(before.display_name)
  await expect(field(page, 'bio')).toHaveValue(before.bio)
  expect(writes).toEqual([])
  expect(await profile()).toEqual(before)
  await other.close()
})

test('Reviews • publishing, draft conflicts, private identity, interaction and RTL', async ({
  page,
  browser,
}) => {
  test.setTimeout(90000)
  page.setDefaultTimeout(8500)
  const reader = await browser.newPage()
  reader.setDefaultTimeout(8500)
  const api = web + '/api/v1/'
  async function headers(p) {
    return {
      Origin: web,
      'X-CSRF-Token': (await p.context().cookies()).find((c) => c.name === 'stuhelper_csrf').value,
      'Idempotency-Key': crypto.randomUUID(),
    }
  }
  async function enter(p, user) {
    await p.goto(web + '/courses')
    await login(p, user)
    await acceptTermsIfRequired(p)
    await p.goto(web + '/courses?school=east')
  }
  async function submit(p, method, path, trigger, status = 200) {
    await expect(trigger).toBeEnabled()
    const result = response(p, method, path)
    await trigger.click()
    const res = await result
    expect(res.status(), path).toBe(status)
    return res.json()
  }
  try {
    await enter(page, 'member')
    await enter(reader, 'admin')
    const author = await (await page.request.get(web + session)).json()
    const clientErrors = []
    for (const client of [page, reader]) {
      client.on('pageerror', (err) => clientErrors.push(err.message))
      client.on('response', (res) => {
        if (res.status() >= 500) clientErrors.push(new URL(res.url()).pathname)
      })
    }
    const threshold = await reader.request.put(
      api + 'admin/policies/reviews.min_reviews_for_rating',
      {
        headers: await headers(reader),
        data: { school: 'east', expected_revision: 0, value: 2, reason: 'Review threshold test' },
      },
    )
    expect(threshold.status()).toBe(200)
    const line = page.locator('li.line').filter({ hasText: '高等数学' })
    const name = line.locator('a.name')
    const coursePath = await name.getAttribute('href')
    await name.click()
    const editor = page.locator('form.editor.card')
    async function compose(title, signed) {
      await page.locator('.subject-head .write').click()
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
      await editor.locator('input.input').first().fill(title)
      await editor.locator('textarea').fill('Synthetic body ' + title)
      await editor.locator('.grade-input .choice').filter({ hasText: '百分制' }).click()
      await editor.locator('.grade-percent').fill('92')
      await chooseOption(page, editor.locator('.app-select-trigger'), '闭卷考试')
      if (signed) await editor.locator('.check.switch').click()
    }
    await compose('Anonymous course notes', false)
    const root = await submit(page, 'POST', 'schools/east/reviews', button(editor, '发布'))
    expect(root).toMatchObject({
      signed: false,
      state: 'published',
      grade: { scale: 'percent', value: 92 },
      assessment_method: 'closed_book',
      ratings: { recommendation: 5, quality: 4, difficulty: 3, workload: 2, grading: 1 },
    })
    expect(root).not.toHaveProperty('author')
    const path = 'reviews/' + root.short_code
    await expect(page.locator('.stats')).toContainText('数据较少')
    // Check the reader's entire subject view before there are any signed contributions.
    await reader.goto(web + coursePath)
    await expect(reader.locator('.review-name')).toHaveText('匿名用户')
    const publicDOM = await reader.locator('main').innerHTML()
    const publicPage = await (
      await reader.request.get(
        api + 'schools/east/reviews?target_kind=course&target_id=' + root.target_id,
      )
    ).json()
    expect(publicPage.items).toHaveLength(1)
    for (const secret of [author.id, author.username, author.display_name]) {
      expect(secret).toBeTruthy()
      expect(publicDOM).not.toContain(secret)
      expect(JSON.stringify(publicPage)).not.toContain(secret)
    }
    await page.locator('.subnav a[href="/courses"]').click()
    await expect(line.locator('.cell.small').last()).toHaveText('1')
    await expect(line.locator('.rec .d-level')).toHaveCount(0)
    await name.click()
    await compose('Signed course notes', true)
    const draft = await submit(page, 'POST', 'me/review-drafts', button(editor, '保存草稿'))
    const draftPath = 'me/review-drafts/' + draft.id
    await expect(editor).toContainText('草稿已保存')
    const other = await page.context().newPage()
    await other.goto(web + '/me/reviews?tab=drafts')
    await button(other, '继续编辑').click()
    const newer = other.locator('form.editor')
    await newer.locator('textarea').fill('A newer saved version')
    const changed = await submit(other, 'PATCH', draftPath, button(newer, '保存草稿'))
    expect(changed.revision).toBe(draft.revision + 1)
    await expect(button(newer, '保存草稿')).toBeEnabled()
    await other.close()
    await editor.locator('textarea').fill('Preserve my text')
    await submit(page, 'PATCH', draftPath, button(editor, '保存草稿'), 409)
    await button(editor, '查看已保存版本').click()
    await expect(editor).toContainText('A newer saved version')
    await button(editor, '用当前内容更新此版本').click()
    const signed = await submit(page, 'POST', draftPath + '/publish', button(editor, '发布'))
    expect(signed).toMatchObject({
      signed: true,
      body: 'Preserve my text',
      author: { username: author.username },
    })
    expect(await (await page.request.get(api + 'me/review-drafts')).json()).toEqual([])
    await expect(page.locator('.stats .radar .shape')).toHaveCount(1)
    await expect(page.locator('.stats .dist li')).toHaveCount(5)
    await expect(page.locator('.stats .trend')).toBeVisible()
    await expect(page.locator('.stats')).toContainText('闭卷考试')
    await page.locator('.subnav a[href="/courses"]').click()
    await expect(line.locator('.cell.small').last()).toHaveText('2')
    await expect(line.locator('.rec .d-level')).toHaveText('强烈推荐')
    for (const label of ['评价最多', '最推荐']) {
      await chooseOption(page, page.getByRole('combobox', { name: '排序' }), label)
      await expect(page.locator('li.line .name').first()).toHaveText('高等数学')
    }
    await line.locator('.peek').click()
    await expect(page.locator('.d-drawer .verdict-level')).toHaveText('强烈推荐')
    await button(page.locator('.d-drawer'), '关闭').click()
    await page.goto(web + '/me/reviews')
    await page.locator('.own-rows .row-title').filter({ hasText: root.title }).click()
    await expect(page).toHaveURL(web + '/me/reviews/' + root.id)
    const own = page.locator('article.review').first()
    await button(own, '编辑').click()
    await own.locator('.review-panel textarea').fill('Edited while the window is open')
    const edited = await submit(
      page,
      'PATCH',
      path,
      own.locator('.review-panel button[type=submit]'),
    )
    expect(edited.revision).toBe(2)
    await expect(own.locator('.review-body')).toHaveText(edited.body)
    await own.locator('.review-followup-form textarea').fill('An extra note')
    await submit(page, 'POST', path + '/actions', own.locator('.review-followup-form button'))
    await expect(own.locator('.review-append')).toHaveText('An extra note')
    await reader.goto(web + '/' + path)
    await expect(reader).toHaveURL(web + coursePath + '?review=' + root.short_code)
    const card = reader.locator('.pinned > article')
    await expect(card.locator('.review-name')).toHaveText('匿名用户')
    const detail = await (await reader.request.get(api + path)).json()
    expect(detail).not.toHaveProperty('author')
    expect(detail).not.toHaveProperty('author_id')
    for (const secret of [author.id, author.username, author.display_name].filter(Boolean)) {
      expect(JSON.stringify(detail)).not.toContain(secret)
      expect(await card.evaluate((node) => node.outerHTML)).not.toContain(secret)
    }
    for (const [side, vote] of [
      ['up', 1],
      ['down', -1],
      ['down', 0],
      ['up', 1],
    ]) {
      const voted = await submit(reader, 'PUT', path + '/vote', card.locator('.vote.' + side))
      expect(voted.vote).toBe(vote)
      await expect(card.locator('.vote-score')).toHaveText(String(vote))
    }
    await card.locator('.reply-action').click()
    const inline = card.locator('.editor.inline')
    await inline.locator('textarea').fill('Synthetic reply')
    const reply = await submit(
      reader,
      'POST',
      path + '/replies',
      inline.locator('button[type=submit]'),
    )
    await expect(card.locator('.thread .review-body')).toHaveText(reply.body)
    await expect(card.locator(':scope > .review-foot .reply-action')).toContainText('1')
    expect((await (await reader.request.get(api + path)).json()).reply_count).toBe(1)
    await card.locator('.thread .reply-action').click()
    await inline.locator('textarea').fill('Nested synthetic reply')
    const nested = await submit(
      reader,
      'POST',
      path + '/replies',
      inline.locator('button[type=submit]'),
    )
    expect(nested).toMatchObject({ parent_id: reply.id, root_id: root.id })
    await expect(card.locator('.thread-children .review-body')).toHaveText(nested.body)
    await reader.goto(web + '/reviews/' + nested.short_code)
    await expect(card.locator('.thread-children article.focused')).toContainText(nested.body)
    // The last three replies form a branch entirely beyond the embedded first page.
    let parent = root
    const chain = []
    for (let n = 3; n <= 23; n++) {
      const result = await reader.request.post(api + path + '/replies', {
        headers: await headers(reader),
        data: { parent_id: parent.id, body: 'M7 reply ' + n },
      })
      expect(result.status()).toBe(200)
      if (n >= 21) {
        parent = await result.json()
        chain.push(parent)
      }
    }
    const focused = reader.waitForResponse(
      (r) =>
        new URL(r.url()).pathname.endsWith('/replies') &&
        new URL(r.url()).searchParams.get('focus_id') === parent.id,
    )
    await reader.goto(web + '/' + path + '?focus_id=' + parent.id)
    expect((await (await focused).json()).focused_chain.map((r) => r.id)).toEqual(
      chain.map((r) => r.id),
    )
    const branch = card
      .locator('.thread-group')
      .filter({ has: reader.locator('#review-' + parent.id) })
    await expect(branch.locator('article')).toHaveCount(3)
    await expect(branch.locator('.thread-children article.focused')).toContainText(parent.body)
    const next = reader.waitForResponse((r) => {
      const url = new URL(r.url())
      return url.pathname.endsWith('/replies') && !!url.searchParams.get('cursor')
    })
    await button(card, '加载更多回复').click()
    expect(new URL((await next).url()).searchParams.get('limit')).toBe('20')
    await expect(card.locator('.thread article')).toHaveCount(23)
    await expect(branch.locator('.focused')).toHaveCount(1)
    await expect(button(card, '加载更多回复')).toHaveCount(0)
    await card.locator(':scope > .review-head .corner-action').click()
    await card.locator('.violation-trigger').click()
    await reader.locator('.violation-option').filter({ hasText: '教师或课程对应错误' }).click()
    await card.locator('.review-panel textarea').fill('Review report')
    const report = await submit(
      reader,
      'POST',
      path + '/actions',
      card.locator('.review-panel button[type=submit]'),
    )
    expect(report.task_id).toBeTruthy()
    await reader.goto(web + '/me/votes')
    await expect(reader.locator('main a[href="/' + path + '"]')).toBeVisible()
    await submit(reader, 'PUT', path + '/vote', button(reader, '取消投票'))
    await expect(reader.locator('main a[href="/' + path + '"]')).toHaveCount(0)
    await page.goto(web + coursePath)
    await page.getByRole('tab', { name: '任课教师' }).click()
    await page.locator('.related a').filter({ hasText: '张示例' }).click()
    await expect(page.locator('.feed .review-title')).toHaveCount(2)
    await page.getByRole('tab', { name: '导师评价' }).click()
    await expect(page.locator('.feed')).toContainText('暂无导师评论')
    await page.locator('.subject-head .write').click()
    await editor.getByRole('group', { name: '评课学期' }).locator('.choice').first().click()
    for (const group of await editor.locator('.rating-group').all())
      await group.locator('.rating-option').last().click()
    await editor.locator('input.input').first().fill('Synthetic mentor')
    await editor.locator('textarea').fill('Synthetic supervision')
    const mentor = await submit(page, 'POST', 'schools/east/reviews', button(editor, '发布'))
    expect(mentor).toMatchObject({
      kind: 'mentor',
      target_kind: 'teacher',
      target_id: root.teacher_ids[0],
    })
    await expect(page.locator('.feed .review-title')).toHaveText(mentor.title)
    await page.locator('.launcher-bar').click()
    await page.locator('.launcher-input').fill('MATH101')
    await page.locator('.launcher-row').filter({ hasText: '高等数学' }).click()
    await expect(editor).toBeVisible()
    await button(editor, '取消').click()
    await expect(page).toHaveURL(web + coursePath)
    await page.setViewportSize({ width: 375, height: 810 })
    await changeLanguage(page, 'ar-EG')
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
    await expect(page.locator('.stats .dist')).toBeVisible()
    await expect(page.locator('.stats .radar')).toBeVisible()
    await expect(page.locator('.feed .review-title')).toHaveCount(2)
    await noOverflow(page)
    expect(clientErrors).toEqual([])
  } finally {
    await reader.close()
  }
})

test('Admin • scoped roles, four dimensions, policy reasons and immediate revocation', async ({
  page,
  browser,
}) => {
  test.setTimeout(60000)
  await page.goto(admin + '/roles?school=east')
  await expect(page.locator('a[href*="/auth/oidc/login"]')).toHaveAttribute(
    'href',
    '/api/v1/auth/oidc/login?return_to=%2Froles%3Fschool%3Deast',
  )
  await page.goto(admin)
  for (const [lang, label] of [
    ['en-US', 'Sign in'],
    ['zh-CN', '登录'],
    ['en-US', 'Sign in'],
  ]) {
    await adminLanguage(page, lang)
    await expect(page.locator('h1')).toHaveText(label)
  }
  await login(page, 'admin')
  const nav = page.getByRole('navigation')
  const tabs = page.getByTestId('tabs')
  await expect(nav.getByRole('link')).toHaveCount(13)
  await expect(nav.getByRole('link', { name: 'Moderation queue' })).toHaveAttribute(
    'href',
    '/moderation/queue',
  )
  await expect(nav.getByRole('link', { name: 'Content management' })).toHaveAttribute(
    'href',
    '/moderation/content',
  )
  await expect(page.locator('.policy-card')).toHaveCount(18)
  await expect(page.locator('.ant-layout-sider')).toHaveCSS('width', '240px')
  await expect(page.locator('.ant-layout-header')).toHaveCSS('height', '56px')
  await expect(page.locator('.ant-layout-header')).toHaveCSS('backdrop-filter', 'blur(12px)')
  await button(page, 'Toggle sidebar').click()
  await expect(page.locator('.ant-layout-sider')).toHaveCSS('width', '64px')
  await button(page, 'Toggle sidebar').click()
  await adminLanguage(page, 'zh-CN')
  await expect(nav.getByText('角色管理')).toBeVisible()
  await expect(page.locator('.policy-card button[data-testid^=policy-save-]').first()).toHaveText(
    '保存',
  )
  await adminLanguage(page, 'en-US')
  await page.getByTestId('theme').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  const cooldown = page.getByTestId('profile.username_change_cooldown_days')
  await expect(cooldown.getByRole('spinbutton')).toHaveAttribute('aria-valuemin', '0')
  await expect(cooldown.getByRole('spinbutton')).toHaveAttribute('aria-valuemax', '365')
  await expect
    .poll(() =>
      cooldown
        .locator('.ant-input-number')
        .evaluate((node) => getComputedStyle(node).backgroundColor),
    )
    .not.toBe('rgb(255, 255, 255)')
  await nav.getByText('Roles').click()
  await expect(page.getByTestId('super_admin').getByRole('button')).toHaveCount(0)
  await expect(page.getByTestId('super_admin')).toBeVisible()
  await button(page, 'New role').click()
  await field(page, 'code').fill('review_lead')
  for (const permission of [
    'platform.policies.read',
    'platform.policies.manage',
    'platform.audit.read',
    'platform.bindings.read',
    'platform.bindings.manage',
    'profiles.pii.read',
  ]) {
    await addPermission(page, permission)
  }
  const created = response(page, 'POST', 'admin/roles')
  await button(page, 'Save').click()
  expect((await created).status()).toBe(200)
  await expect(page.getByTestId('review_lead')).toBeVisible()
  await button(page, 'New role').click()
  await field(page, 'code').fill('reader')
  await addPermission(page, 'profiles.pii.read')
  await button(page, 'Save').click()
  await button(page.getByTestId('reader'), 'Edit').click()
  await field(page, 'code').fill('review_reader')
  await button(page, 'Save').click()
  await expect(page.getByTestId('review_reader')).toBeVisible()
  const schoolInput = page.getByTestId('school').getByRole('combobox', { name: 'School' })
  await schoolInput.fill('west')
  await schoolInput.blur()
  await expect(schoolInput).toHaveValue('')
  await switchSchool(page, 'east')
  await page.keyboard.press('Control+k')
  const palette = page.getByTestId('command-palette-modal')
  await expect(palette.getByRole('option')).toHaveCount(13)
  await expect(palette.getByRole('option').filter({ hasText: '/moderation/queue' })).toHaveCount(1)
  await expect(palette.getByRole('option').filter({ hasText: '/moderation/content' })).toHaveCount(
    1,
  )
  await palette.getByRole('textbox').fill('/bindings')
  await palette.getByRole('textbox').press('Enter')
  await expect(page).toHaveURL(admin + '/bindings?school=east')
  await nav.getByText('Role bindings').click()
  await expect(tabs.getByRole('link')).toHaveCount(3)
  await tabs.getByText('Policy Center').click()
  await expect(page).toHaveURL(admin + '/?school=east')
  await button(tabs, 'Close Policy Center').click()
  await expect(tabs.getByRole('link')).toHaveCount(2)
  await tabs.getByText('Role bindings').click()
  await expect(page).toHaveURL(admin + '/bindings?school=east')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.getByTestId('school').getByRole('combobox')).toHaveValue('东部示例学校 (east)')
  await page.getByTestId('theme').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await filterBy(page, { campus: 'north', module: 'reviews', group: 'g1' })
  const filterTops = await page
    .locator('.scope-filter :is(.ant-tag, input, button)')
    .evaluateAll((nodes) => nodes.map((node) => Math.round(node.getBoundingClientRect().top)))
  expect(filterTops).toHaveLength(5)
  expect(new Set(filterTops).size).toBe(1)
  const narrow = await bind(page)
  expect(narrow).toMatchObject({
    username: 'member',
    school: 'east',
    campus: 'north',
    module: 'reviews',
    group_id: 'g1',
    can_revoke: true,
  })
  const row = page.getByRole('row').filter({ hasText: 'review_lead' })
  await expect(row).toContainText('Demo member')
  await expect(page).toHaveURL(
    admin + '/bindings?school=east&campus=north&module=reviews&group_id=g1',
  )
  await nav.getByText('Audit Logs').click()
  await filterBy(page, { campus: 'south', module: '*', group: '*' })
  await tabs.getByText('Role bindings').click()
  for (const [fieldName, value] of [
    ['campus', 'north'],
    ['module', 'reviews'],
    ['group_id', 'g1'],
  ]) {
    await expect(field(page, fieldName)).toHaveValue(value)
    await expect(page.getByTestId('binding-form').locator('.tags')).toContainText(value)
    await expect(row).toContainText(value)
  }
  await page.reload()
  await expect(field(page, 'group_id')).toHaveValue('g1')
  await expect(row).toBeVisible()
  await revoke(page, row)
  await filterBy(page, { campus: '*', module: '*', group: '*' })
  expect(await bind(page)).toMatchObject({
    school: 'east',
    campus: '*',
    module: '*',
    group_id: '*',
  })
  await expect(row).toBeVisible()
  const member = await browser.newPage()
  try {
    await member.goto(admin)
    await adminLanguage(member, 'en-US')
    const reads = []
    member.on('response', (r) => {
      const url = new URL(r.url())
      if (url.pathname.endsWith('/admin/policies'))
        reads.push([
          r.status(),
          url.searchParams.get('school'),
          r.request().headers()['x-school-id'] ?? null,
        ])
    })
    await login(member, 'member')
    await expect(member).toHaveURL(admin + '/?school=east')
    const key = 'reviews.default_moderation_mode'
    const card = member.getByTestId(key)
    await expect(card).toBeVisible()
    expect(reads).toEqual([[200, 'east', null]])
    await expect(member.getByRole('navigation').getByText('Roles', { exact: true })).toHaveCount(0)
    await member.getByTestId('shell-command-trigger').click()
    const commands = member.getByTestId('command-palette-modal')
    await expect(commands.getByRole('option')).toHaveCount(3)
    await expect(commands.getByText('Roles', { exact: true })).toHaveCount(0)
    await member.keyboard.press('Escape')
    await choose(member, card, 'Pending')
    await button(card, 'Save').click()
    const diff = member.getByTestId('policy-diff-modal')
    await button(diff, 'Confirm update').click()
    expect(await field(diff, 'reason').evaluate((input) => input.validity.valueMissing)).toBe(true)
    const missing = await member.request.put(admin + '/api/v1/admin/policies/' + key, {
      headers: {
        Origin: admin,
        'X-CSRF-Token': (await member.context().cookies()).find((c) => c.name === 'stuhelper_csrf')
          .value,
        'Idempotency-Key': crypto.randomUUID(),
      },
      data: { school: 'east', value: 'pending', expected_revision: 0 },
    })
    expect(missing.status()).toBe(422)
    expect(await missing.json()).toMatchObject({ code: 'invalid' })
    await field(diff, 'reason').fill('Semester review')
    const concurrent = await page.request.put(admin + '/api/v1/admin/policies/' + key, {
      headers: {
        Origin: admin,
        'X-CSRF-Token': (await page.context().cookies()).find((c) => c.name === 'stuhelper_csrf')
          .value,
        'Idempotency-Key': crypto.randomUUID(),
      },
      data: { school: 'east', value: 'flagged', expected_revision: 0 },
    })
    expect(concurrent.status()).toBe(200)
    const stale = response(member, 'PUT', 'admin/policies/' + key)
    await button(diff, 'Confirm update').click()
    expect((await stale).status()).toBe(409)
    await button(diff, 'Reload latest').click()
    await expect(diff.locator('code')).toHaveText(['flagged', 'pending'])
    await expect(field(diff, 'reason')).toHaveValue('Semester review')
    const update = response(member, 'PUT', 'admin/policies/' + key)
    await button(diff, 'Confirm update').click()
    expect((await update).status()).toBe(200)
    await expect(card.getByRole('status')).toHaveText('Saved')
    await member.reload()
    await expect(card).toContainText('Pending')
    await member.getByRole('navigation').getByText('Audit Logs').click()
    await expect(member.locator('tr[data-row-key]').filter({ hasText: key }).first()).toContainText(
      'Semester review',
    )
    const assignable = response(member, 'GET', 'admin/assignable-roles')
    await member.getByRole('navigation').getByText('Role bindings').click()
    expect((await (await assignable).json()).map((r) => r.code)).toEqual(['review_reader'])
    await expect(member.getByRole('row').filter({ hasText: 'review_lead' })).toBeVisible()
    await expect(button(member, 'Revoke binding')).toHaveCount(0)
    // Pending filter edits block BindingForm submission until applied.
    await field(member, 'campus').fill('north')
    await expect(button(member, 'Add binding')).toBeDisabled()
    await filterBy(member, { campus: 'north', module: 'reviews', group: 'g2' })
    expect(await bind(member, 'review_reader')).toMatchObject({
      school: 'east',
      campus: 'north',
      module: 'reviews',
      group_id: 'g2',
    })
    await revoke(
      member,
      member.getByRole('row').filter({ hasText: 'review_reader' }),
      'Revoke reader',
    )
    await member.getByRole('navigation').getByText('Policy Center').click()
    await expect(card).toBeVisible()
    const denied = member.waitForResponse((r) => {
      const url = new URL(r.url())
      return (
        url.pathname.endsWith('/admin/policies') &&
        url.searchParams.get('school') === 'west' &&
        r.request().headers()['x-school-id'] === undefined
      )
    })
    await switchSchool(member, 'west')
    expect((await denied).status()).toBe(403)
    await expect(member.getByText('Access denied')).toBeVisible()
    await member.getByTestId('school').getByRole('combobox').click()
    await expect(
      member
        .locator('.ant-select-item-option-content')
        .filter({ hasText: /东部示例学校 \(east\)/ }),
    ).toHaveCount(0)
    await member.getByTestId('school').getByRole('combobox').fill('')
    await expect(
      member.locator('.ant-select-item-option-content').filter({ hasText: /west/ }),
    ).toHaveCount(0)
    await member
      .locator('.ant-select-item-option-content')
      .filter({ hasText: /东部示例学校 \(east\)/ })
      .click()
    await expect(member).toHaveURL(admin + '/?school=east')
    await expect(card).toBeVisible()
    expect(reads.filter(([, school]) => school === 'west')).toEqual([[403, 'west', null]])
    await revoke(page, row)
    await choose(member, card, 'Published')
    await button(card, 'Save').click()
    await field(diff, 'reason').fill('After revocation')
    const forbidden = response(member, 'PUT', 'admin/policies/' + key)
    const recheck = response(member, 'GET', 'auth/session')
    await button(diff, 'Confirm update').click()
    expect((await forbidden).status()).toBe(403)
    expect(await (await recheck).json()).toMatchObject({ permissions: [], grants: [] })
    await expect(member.getByText('Access denied')).toBeVisible()
    await expect(card).toHaveCount(0)
    await expect(member.getByRole('navigation').getByRole('link')).toHaveCount(0)
    expect(await member.evaluate(() => window.l1Empty())).toBe(true)
  } finally {
    await member.close()
  }
  await nav.getByText('Audit Logs').click()
  await expect(page.getByRole('heading', { name: 'Audit Logs' })).toBeVisible()
  await filterBy(page, { campus: 'north', module: 'reviews', group: 'g1' })
  await expect(page.locator('tr[data-row-key]')).toHaveCount(2)
  await expect(page.locator('tr[data-row-key]').first()).toContainText('binding.delete')
  await expect(page.locator('tr[data-row-key]').last()).toContainText('binding.create')
  await nav.getByText('Roles').click()
  // Create a non-policy delegated role to verify / auto-redirects to the first allowed page
  // and that an unauthorized ScopeFilter keeps the filter mounted so the user can recover.
  await button(page, 'New role').click()
  await field(page, 'code').fill('audit_only')
  await addPermission(page, 'platform.audit.read')
  await button(page, 'Save').click()
  await expect(page.getByTestId('audit_only')).toBeVisible()
  await nav.getByText('Role bindings').click()
  await filterBy(page, { campus: 'north', module: '*', group: '*' })
  await bind(page, 'audit_only')
  const auditor = await browser.newPage()
  try {
    await auditor.goto(admin)
    await adminLanguage(auditor, 'en-US')
    await login(auditor, 'member')
    await expect(auditor).toHaveURL(admin + '/audit?school=east')
    await expect(auditor.getByRole('heading', { name: 'Audit Logs' })).toBeVisible()
    const deniedAudit = auditor.waitForResponse(
      (r) =>
        new URL(r.url()).pathname === '/api/v1/admin/audit-logs' &&
        new URL(r.url()).searchParams.get('campus') === 'south',
    )
    await filterBy(auditor, { campus: 'south', module: '*', group: '*' })
    expect((await deniedAudit).status()).toBe(403)
    await expect(auditor.getByText('Access denied')).toBeVisible()
    await expect(field(auditor, 'campus')).toBeVisible()
    await filterBy(auditor, { campus: 'north', module: '*', group: '*' })
    await expect(auditor.getByRole('alert')).toHaveCount(0)
  } finally {
    await auditor.close()
  }
  await revoke(page, page.getByRole('row').filter({ hasText: 'audit_only' }))
  await nav.getByText('Roles').click()
  await button(page.getByTestId('audit_only'), 'Delete').click()
  await button(page.getByRole('dialog'), 'Delete').click()
  await expect(page.getByTestId('audit_only')).toHaveCount(0)
  await button(page.getByTestId('review_reader'), 'Delete').click()
  await button(page.getByRole('dialog'), 'Delete').click()
  await expect(page.getByTestId('review_reader')).toHaveCount(0)
  await page.getByTestId('school').hover()
  await page.getByTestId('school').locator('.ant-select-clear').click()
  await expect(page).toHaveURL(admin + '/roles')
  await page.setViewportSize({ width: 375, height: 810 })
  await button(page, 'Toggle sidebar').click()
  await page.locator('.ant-drawer').getByText('Policy Center').click()
  await expect(page.locator('.ant-drawer nav')).not.toBeVisible()
  await expect(button(page, 'Toggle sidebar')).toHaveAttribute('aria-expanded', 'false')
  await expect(page.getByRole('heading', { name: 'Policy Center' })).toBeVisible()
  await noOverflow(page)
  await page.getByTestId('account').click()
  const signedOut = response(page, 'POST', 'auth/logout')
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  expect((await signedOut).status()).toBe(204)
  await expect(field(page, 'password')).toBeVisible()
})

test('Admin • offline sign-out clears the workspace and supports retry', async ({ page }) => {
  await page.goto(admin)
  await adminLanguage(page, 'en-US')
  await login(page, 'admin')
  await expect(page.locator('.policy-card')).toHaveCount(18)
  await page.getByTestId('account').click()
  try {
    await page.context().setOffline(true)
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page.locator('.policy-card')).toHaveCount(0)
    await expect(page.getByTestId('tabs')).toHaveCount(0)
    expect(await page.evaluate(() => window.sessionCached())).toBe(false)
    await expect(page.getByRole('alert')).toContainText('server sign-out is not yet confirmed')
  } finally {
    await page.context().setOffline(false)
  }
  const retry = response(page, 'POST', 'auth/logout')
  await button(page, 'Retry sign out').click()
  expect((await retry).status()).toBe(204)
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('Catalog • school filters, short links, search and private 304', async ({ page }) => {
  const api = web + '/api/v1'
  const east = api + '/schools/east'
  const url = east + '/courses?campus=main&q=' + encodeURIComponent('高数')
  expect((await page.request.get(url)).status()).toBe(401)
  await page.goto(web)
  await page.getByTestId('sign-in').click()
  await login(page, 'member')
  const csrf = (await page.context().cookies()).find((c) => c.name === 'stuhelper_csrf')
  const terms = await (await page.request.get(api + '/auth/consents')).json()
  const consent = await page.request.post(api + '/auth/consents', {
    headers: { Origin: web, 'X-CSRF-Token': csrf.value },
    data: { version: terms.version },
  })
  expect(consent.status()).toBe(200)
  const response = await page.request.get(url)
  expect(response.status()).toBe(200)
  expect(response.headers()['cache-control']).toBe('private, no-cache')
  const { items, total } = await response.json()
  expect(total).toBe(1)
  expect(items[0].short_code).toMatch(/^[1-9][0-9]{9}$/)
  const headers = { 'If-None-Match': response.headers().etag }
  expect((await page.request.get(url, { headers })).status()).toBe(304)
  const link = api + '/catalog/courses/' + items[0].short_code
  const detail = await (await page.request.get(link)).json()
  expect(detail.school.slug).toBe('east')
  expect(detail.course.id).toBe(items[0].id)
  const search = await page.request.get(east + '/search?q=' + detail.teachers[0].short_code)
  expect((await search.json()).items).toMatchObject([
    { kind: 'teacher', id: detail.teachers[0].id },
  ])
  const wrong = api + '/schools/west/courses/' + items[0].short_code
  expect((await page.request.get(wrong)).status()).toBe(404)
})

test('Web • campus, directories, detail, search, private cache and Arabic RTL', async ({
  page,
  browser,
}) => {
  await page.goto(web + '/campus')
  await expect(page.locator('.intro li')).toHaveCount(3)
  await page.locator('main a[href*="oidc/login"]').click()
  await expect(page.locator('.hello')).toContainText('Alice A.')
  await expect(page.locator('.recent-course').filter({ hasText: '高等数学' })).toBeVisible()
  await chooseOption(page, page.locator('.school-picker button'), '西部示例学校')
  await expect(page.locator('.recent-course')).toContainText('基础物理')
  await chooseOption(page, page.locator('.school-picker button'), '东部示例学校')
  await page.getByRole('link', { name: '课程目录' }).click()
  await expect(page.locator('li.line .name')).toHaveCount(3)
  await expect(page.locator('.subnav')).toBeVisible()
  await page.locator('.d-chip').filter({ hasText: '基础课' }).click()
  await expect(page.locator('li.line .name')).toHaveCount(2)
  await expect(page.locator('.d-chip').filter({ hasText: '专业课' })).toContainText('1')
  await page.locator('.line button[aria-label*="快速查看"]').first().click()
  const quickDrawer = page.locator('.d-drawer')
  await expect(quickDrawer).toBeVisible()
  await expect(quickDrawer.getByRole('link', { name: '查看详情' })).toBeVisible()
  await quickDrawer.getByRole('button', { name: '关闭' }).click()
  await expect(quickDrawer).toHaveCount(0)
  await chooseOption(page, page.getByRole('combobox', { name: '开课学院' }), '数学系')
  await page.getByRole('searchbox').fill('高数')
  await expect(page.locator('li.line .name')).toHaveText(['高等数学'])
  await button(page, '按学院').click()
  await expect(page.locator('.group-head')).toContainText('数学系')
  const courseLink = page.locator('.masonry .line a')
  const coursePath = await courseLink.getAttribute('href')
  expect(coursePath).toMatch(/^\/courses\/[1-9]\d{9}$/)
  const url = web + '/api/v1/catalog' + coursePath
  const initial = page.waitForResponse(url)
  await expect(courseLink).toBeVisible()
  await courseLink.click()
  await expect(page).toHaveURL(web + coursePath)
  const tag = (await initial).headers().etag
  expect(tag).toMatch(/^"[0-9a-f]{64}"$/)
  const headers = { 'If-None-Match': tag, 'Accept-Language': 'zh-CN' }
  expect((await page.request.get(url, { headers })).status()).toBe(304)
  const differentLocale = await page.request.get(url, {
    headers: { ...headers, 'Accept-Language': 'ja-JP' },
  })
  expect(differentLocale.status()).toBe(200)
  expect(differentLocale.headers().etag).not.toBe(tag)
  const member = await browser.newPage()
  try {
    await member.goto(web + '/courses')
    await login(member, 'member')
    const other = await member.request.get(url, { headers })
    expect(other.status()).toBe(200)
    expect(other.headers().etag).not.toBe(tag)
  } finally {
    await member.close()
  }
  await expect(page.locator('.facts-card')).toContainText('MATH101')
  await expect(page.locator('.facts-card')).toContainText('必修')
  await expect(page.locator('a[href^="/resources?"][href*="course_id="]')).toBeVisible()
  await expect(page.locator('.subject-layout [role=tab]')).toHaveCount(2)
  await page.getByRole('tab', { name: '任课教师' }).click()
  await expect(page.locator('.subject-head .favorite-button')).toBeVisible()
  await page.locator('.related a').filter({ hasText: '张示例' }).click()
  await expect(page).toHaveURL(/\/teachers\/\d{10}$/)
  await expect(page.locator('h1')).toHaveText('张示例')
  const teacherCode = new URL(page.url()).pathname.split('/').at(-1)
  await page.getByRole('tab', { name: '教授过的课程' }).click()
  const cached = page.waitForResponse((r) => r.url() === url && r.status() === 304)
  await page.locator('.related a').filter({ hasText: '高等数学' }).click()
  expect((await cached).request().headers()['if-none-match']).toBe(tag)
  await page.locator('.subnav a[href="/teachers"]').click()
  await expect(page.locator('.row-title')).toHaveCount(2)
  await page.locator('.row-title').filter({ hasText: '张示例' }).click()
  await expect(page.locator('h1')).toHaveText('张示例')
  await page.keyboard.press('Meta+k')
  await expect(page.locator('.palette')).toBeVisible()
  await page.keyboard.press('Escape')
  await page.keyboard.press('Control+k')
  await expect(page.locator('.palette')).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByTestId('search-trigger').click()
  const paletteInput = page.locator('.palette input')
  await paletteInput.fill('高')
  await expect(page.locator('.palette [role="option"]')).toContainText('高等数学')
  await button(page.locator('.palette'), '查看全部结果').click()
  await expect(page).toHaveURL(/\/search\?q=%E9%AB%98$/)
  const input = page.getByRole('searchbox')
  await expect(page.locator('.group-row')).toContainText('高等数学')
  await page.getByRole('tab', { name: '教师' }).click()
  await expect(button(page, '清除筛选')).toBeVisible()
  await input.fill(teacherCode)
  await button(page, '搜索').click()
  await expect(page.locator('.group-row')).toContainText('讲师')
  await page.getByRole('tab', { name: '学校' }).click()
  await input.fill('东部')
  await input.press('Enter')
  await page.locator('.group-row').filter({ hasText: '东部示例学校' }).click()
  await expect(page).toHaveURL(web + '/courses?school=east')
  await page.setViewportSize({ width: 375, height: 810 })
  await changeLanguage(page, 'ar-EG')
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await expect(page.locator('li.line .name')).toHaveCount(3)
  await noOverflow(page)
  await webTheme(page).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.locator('.tabbar a[href="/search"]').click()
  await page.locator('.search-filters summary').click()
  await chooseOption(
    page,
    page.locator('.search-filters .app-select-trigger').first(),
    '东部示例学校',
  )
  await chooseOption(
    page,
    page.locator('.search-filters .app-select-trigger').last(),
    'main campus',
  )
  await input.fill('高数')
  await input.press('Enter')
  await expect(page.locator('.group-row')).toContainText('高等数学')
  await noOverflow(page)
})

test('Admin • school structure, course revisions, lifecycle, merge and canonical Web link', async ({
  page,
  browser,
}) => {
  await page.goto(admin + '/schools')
  await login(page, 'admin')
  await expect(page).toHaveURL(admin + '/schools?school=east')
  const selectOption = async (select, name) => {
    await select.locator('.ant-select-selector').click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option-content')
      .filter({ hasText: name })
      .click()
  }
  for (const slug of ['west', 'east']) {
    const picker = page.getByTestId('school').getByRole('combobox')
    await picker.fill('')
    await picker.click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option-content')
      .filter({ hasText: '(' + slug + ')' })
      .click()
    await expect(page).toHaveURL(admin + '/schools?school=' + slug)
    await expect(page.locator('.ant-tabs-tabpane-active')).toContainText(
      slug === 'west' ? 'north campus' : 'main campus',
    )
  }
  const modal = page.locator('.ant-modal:visible')
  const createStructure = async ({ kind, name, path }) => {
    await button(page, '新建' + kind).click()
    if (kind === '校区') await field(modal, 'slug').fill('harbor')
    await field(modal, 'name').fill(name)
    await field(modal, 'reason').fill('Add ' + name)
    const saved = response(page, 'POST', 'admin/schools/east/' + path)
    await button(modal, '保存').click()
    const result = await saved
    expect(result.status()).toBe(200)
    expect(result.request().headers()['idempotency-key']).toBeTruthy()
    await expect(page.locator('.ant-tabs-tabpane-active')).toContainText(name)
    await expect(modal).toHaveCount(0)
  }
  await createStructure({ kind: '校区', name: 'Harbor', path: 'campuses' })
  await page.getByRole('tab', { name: '院系', exact: true }).click()
  await createStructure({ kind: '院系', name: 'Navigation', path: 'departments' })
  for (const [kind, name] of [
    ['课程类别', 'Seamanship'],
    ['课程性质', 'Practical'],
  ]) {
    await page.getByRole('tab', { name: kind, exact: true }).click()
    await createStructure({ kind, name, path: 'taxonomies' })
  }
  await page.getByRole('navigation').getByText('目录维护').click()
  await selectOption(page.getByTestId('catalog-status'), /^启用$/)
  await expect(page.locator('tbody')).toContainText('高等数学')
  const drawer = page.locator('.ant-drawer-content:visible')
  const row = (name) => page.getByRole('row').filter({ hasText: name })
  const courses = 'admin/schools/east/courses'
  async function createCourse(name, code) {
    await button(page, '新建课程').click()
    await field(drawer, 'name').fill(name)
    await field(drawer, 'course_code').fill(code)
    await selectOption(
      drawer.locator('.ant-form-item').filter({ has: page.locator('#entry-campus') }),
      'Harbor',
    )
    await selectOption(
      drawer.locator('.ant-form-item').filter({ has: page.locator('#entry-department') }),
      'Navigation',
    )
    await field(drawer, 'reason').fill('Create ' + code)
    const created = response(page, 'POST', courses)
    await button(drawer, '保存').click()
    const result = await created
    expect(result.status()).toBe(200)
    expect(result.request().headers()['idempotency-key']).toBeTruthy()
    const course = await result.json()
    expect(course.short_code).toMatch(/^[1-9]\d{9}$/)
    await expect(row(name)).toContainText(course.short_code)
    await expect(row(name)).toContainText('Harbor')
    await expect(row(name)).toContainText('Navigation')
    return course
  }
  const source = await createCourse('Sailing I', 'SEA101')
  const target = await createCourse('Navigation Basics', 'SEA102')
  await button(row('Sailing I'), '编辑').click()
  await field(drawer, 'name').fill('Sailing Fundamentals')
  const updated = response(page, 'PATCH', courses + '/' + source.id)
  await button(drawer, '保存').click()
  expect((await (await updated).json()).revision).toBe(2)
  const sourceRow = row('Sailing Fundamentals')
  await button(sourceRow, '编辑').click()
  await drawer.getByRole('tab', { name: '生命周期与合并' }).click()
  await button(drawer, '停用').click()
  await expect(sourceRow).toHaveCount(0)
  await selectOption(page.getByTestId('catalog-status'), /^停用$/)
  await button(sourceRow, '编辑').click()
  await drawer.getByRole('tab', { name: '生命周期与合并' }).click()
  await selectOption(drawer.locator('.ant-tabs-tabpane-active'), 'Navigation Basics')
  await field(drawer.locator('.ant-tabs-tabpane-active'), 'reason').fill('Merge duplicate')
  await button(drawer, '确认合并').click()
  const merged = response(page, 'POST', courses + '/' + source.id + '/merge')
  await button(page.locator('.ant-popover:visible'), '确认合并').click()
  const result = await merged
  expect(result.status()).toBe(200)
  expect(await result.json()).toMatchObject({ id: target.id, revision: 2 })
  expect(result.request().headers()['idempotency-key']).toBeTruthy()
  await selectOption(page.getByTestId('catalog-status'), /^已合并$/)
  await expect(sourceRow).toContainText('已合并')
  await expect(button(sourceRow, '编辑')).toHaveCount(0)
  const reader = await browser.newPage()
  try {
    await reader.goto(web + '/courses/' + source.short_code)
    const requests = []
    reader.on('request', (r) => {
      if (r.url().includes('/catalog/courses/')) requests.push(r.url())
    })
    await login(reader, 'member')
    await expect(reader).toHaveURL(web + '/courses/' + target.short_code)
    await expect(reader.locator('h1')).toHaveText('Navigation Basics')
    await expect(reader.getByRole('status')).toContainText('已合并')
    await expect(reader.locator('.facts-card')).toContainText('SEA101')
    expect(requests).toHaveLength(1)
  } finally {
    await reader.close()
  }
})

test('Admin • campus-limited teacher editor, required reason and concurrent revision recovery', async ({
  page,
  browser,
}) => {
  await page.goto(admin + '/roles?school=east')
  await adminLanguage(page, 'en-US')
  await login(page, 'admin')
  await button(page, 'New role').click()
  await field(page, 'code').fill('catalog_operator')
  for (const name of ['catalog.read', 'catalog.manage']) await addPermission(page, name)
  await button(page, 'Save').click()
  await expect(page.getByTestId('catalog_operator')).toBeVisible()
  await page.getByRole('navigation').getByText('Role bindings').click()
  await filterBy(page, { campus: 'main', module: 'catalog', group: '*' })
  await bind(page, 'catalog_operator')
  const editor = await browser.newPage()
  try {
    await editor.goto(admin + '/schools')
    await login(editor, 'member')
    await expect(editor).toHaveURL(admin + '/schools?school=east')
    await expect(editor.locator('.ant-tabs-tabpane-active')).toContainText('main campus')
    await expect(editor.locator('.ant-tabs-tabpane-active')).not.toContainText('south campus')
    await expect(button(editor, '新建校区')).toHaveCount(0)
    await expect(button(editor, '新建学校')).toHaveCount(0)
    const list = response(editor, 'GET', 'admin/schools/east/courses')
    await editor.getByRole('navigation').getByText('目录维护').click()
    const result = await list
    expect(result.status()).toBe(200)
    expect(new URL(result.url()).searchParams.get('campus')).toBe('main')
    await editor.locator('.ant-radio-group').getByText('教师').click()
    await button(editor, '新建教师').click()
    const drawer = editor.locator('.ant-drawer-content:visible')
    await field(drawer, 'name').fill('North Star')
    await field(drawer, 'title').fill('Lecturer')
    await field(drawer, 'homepage_url').fill('https://example.org/lecturer')
    await button(drawer, '保存').click()
    expect(await field(drawer, 'reason').evaluate((el) => el.validity.valueMissing)).toBe(true)
    await field(drawer, 'reason').fill('New faculty')
    const created = response(editor, 'POST', 'admin/schools/east/teachers')
    await button(drawer, '保存').click()
    const teacher = await (await created).json()
    expect(teacher.short_code).toMatch(/^[1-9]\d{9}$/)
    await button(editor.getByRole('row').filter({ hasText: 'North Star' }), '编辑').click()
    await field(drawer, 'title').fill('Stale draft')
    await field(drawer, 'reason').fill('Revision check')
    const path = 'admin/schools/east/teachers/' + teacher.id
    const update = await page.request.patch(admin + '/api/v1/' + path, {
      headers: {
        Origin: admin,
        'X-CSRF-Token': (await page.context().cookies()).find((c) => c.name === 'stuhelper_csrf')
          .value,
      },
      data: { revision: teacher.revision, title: 'Professor' },
    })
    expect(update.status()).toBe(200)
    const conflict = response(editor, 'PATCH', path)
    await button(drawer, '保存').click()
    expect((await conflict).status()).toBe(409)
    await expect(field(drawer, 'title')).toHaveValue('Stale draft')
    await button(drawer, '重新加载').click()
    await expect(field(drawer, 'title')).toHaveValue('Professor')
    await editor.goto(web + '/teachers/' + teacher.short_code)
    await expect(editor.locator('h1')).toHaveText('North Star')
    await expect(
      editor.locator('.facts-card a[href="https://example.org/lecturer"]'),
    ).toHaveAttribute('rel', 'noopener noreferrer')
  } finally {
    await editor.close()
    await revoke(page, page.getByRole('row').filter({ hasText: 'catalog_operator' }))
  }
})

test('Catalog • cursor pages and complete department previews beyond the first page', async ({
  page,
}) => {
  await page.goto(admin + '/catalog?school=west')
  await login(page, 'admin')
  const api = admin + '/api/v1/admin/schools/west'
  const { departments } = await (await page.request.get(api + '/structure')).json()
  const csrf = (await page.context().cookies()).find((c) => c.name === 'stuhelper_csrf')
  for (let i = 0; i < 32; i++) {
    const result = await page.request.post(api + '/courses', {
      headers: {
        Origin: admin,
        'X-CSRF-Token': csrf.value,
        'Idempotency-Key': crypto.randomUUID(),
      },
      data: { name: 'Navigation Lab ' + i, department_id: departments[0].id },
    })
    expect(result.status()).toBe(200)
  }
  await field(page, 'keyword').fill('Navigation Lab')
  await button(page, '搜索').click()
  await expect(page.locator('tbody tr[data-row-key]')).toHaveCount(30)
  await button(page, '加载更多').click()
  await expect(page.locator('tbody tr[data-row-key]')).toHaveCount(32)
  await page.goto(web + '/courses?school=west')
  await acceptTermsIfRequired(page)
  await expect(page.locator('li.line .name')).toHaveCount(30)
  await button(page, '按学院').click()
  await expect(page.locator('.group-head')).toContainText('33')
  await expect(page.locator('.masonry .line')).toHaveCount(5)
  await button(page, '全部展开').click()
  await expect(page.locator('.masonry .line')).toHaveCount(33)
  await button(page, '全部收起').click()
  await expect(page.locator('.masonry .line')).toHaveCount(5)
  await page.locator('.d-seg').getByText('全部').click()
  await button(page, '加载更多').click()
  await expect(page.locator('li.line .name')).toHaveCount(33)
  await chooseOption(page, page.locator('.school-picker button'), '东部示例学校')
  await expect(page.locator('.line').filter({ hasText: 'Navigation Lab' })).toHaveCount(0)
  await expect(page.locator('.line').filter({ hasText: '高等数学' })).toHaveCount(1)
  await page.goto(web + '/search?q=Navigation%20Lab')
  await expect(page.locator('.group-row')).toHaveCount(20)
  await button(page, '加载更多').click()
  await expect(page.locator('.group-row')).toHaveCount(32)
})

test('Admin • new school and revisioned school edits', async ({ page }) => {
  await page.goto(admin + '/schools?school=east')
  await login(page, 'admin')
  await button(page, '新建学校').click()
  const modal = page.locator('.ant-modal:visible')
  await field(modal, 'slug').fill('harbor')
  await field(modal, 'name').fill('Harbor Institute')
  const created = response(page, 'POST', 'admin/schools')
  await button(modal, '保存').click()
  const result = await created
  expect(result.status()).toBe(200)
  expect(result.request().headers()['idempotency-key']).toBeTruthy()
  const row = page.getByRole('row').filter({ hasText: 'Harbor Institute' })
  await button(row, '编辑').click()
  await expect(field(modal, 'slug')).toBeDisabled()
  await field(modal, 'name').fill('Harbor Institute North')
  const changed = response(page, 'PATCH', 'admin/schools/harbor')
  await button(modal, '保存').click()
  expect(await (await changed).json()).toMatchObject({
    revision: 2,
    name: 'Harbor Institute North',
  })
  await expect(row).toContainText('Harbor Institute North')
})

test('Moderation • teacher sorting and revisioned academic terms', async ({ page }) => {
  await page.goto(web + '/courses')
  await login(page, 'admin')
  await acceptTermsIfRequired(page)
  await page.goto(web + '/teachers?school=east')
  await expect(page.locator('.teacher-row .row-title').first()).toBeVisible()
  for (const [label, sort] of [
    ['评价最多', 'reviews'],
    ['最推荐', 'recommend'],
  ]) {
    const list = response(page, 'GET', 'schools/east/teachers')
    await chooseOption(page, page.getByRole('combobox', { name: '排序' }), label)
    const result = await list
    expect(result.status()).toBe(200)
    expect(new URL(result.url()).searchParams.get('sort')).toBe(sort)
    await expect(page.locator('.teacher-row .row-title').first()).toHaveText(
      (await result.json()).items[0].name,
    )
  }
  const path = 'admin/schools/east/terms'
  const terms = response(page, 'GET', path)
  await page.goto(admin + '/schools?school=east')
  await page.getByRole('tab', { name: '学期', exact: true }).click()
  expect((await terms).status()).toBe(200)
  await button(page, '新建学期').click()
  const modal = page.getByRole('dialog')
  for (const [key, value] of Object.entries({
    name: 'Spring term',
    code: 'S2031',
    starts_on: '2031-02-10',
    ends_on: '2031-06-15',
    reason: 'Calendar setup',
  })) {
    await field(modal, key).fill(value)
  }
  const create = response(page, 'POST', path)
  await button(modal, '保存').click()
  const created = await create
  expect(created.status()).toBe(200)
  expect(created.request().headers()['idempotency-key']).toBeTruthy()
  const term = await created.json()
  expect(term).toMatchObject({ revision: 1, code: 'S2031', starts_on: '2031-02-10' })
  const row = page.getByRole('row').filter({ hasText: 'S2031' })
  await expect(row).toContainText('Spring term')
  await button(row, '编辑').click()
  await field(modal, 'name').fill('Spring semester')
  await field(modal, 'ends_on').fill('2031-06-18')
  const patch = response(page, 'PATCH', path + '/' + term.id)
  await button(modal, '保存').click()
  const changed = await patch
  expect(changed.status()).toBe(200)
  expect(await changed.json()).toMatchObject({
    revision: 2,
    name: 'Spring semester',
    ends_on: '2031-06-18',
  })
  await expect(row).toContainText('Spring semester')
})

test('Moderation • cross-app queue, shortcuts, batch, history, audited reveal and revocation', async ({
  page,
  browser,
}) => {
  test.setTimeout(100000)
  const student = await browser.newPage()
  const operator = await browser.newPage()
  const reader = await page.context().newPage()
  const api = '/api/v1/'
  const tasks = 'admin/moderation/tasks'
  const schoolReviews = 'schools/west/reviews'
  const title = 'Anonymous physics lab'
  const errors = []
  for (const client of [student, operator, reader, page]) {
    client.setDefaultTimeout(8000)
    client.on('pageerror', (err) => errors.push(err.message))
    client.on('response', (res) => {
      if (res.status() >= 500) errors.push(res.url())
    })
  }
  async function post(p, origin, path, data) {
    const token = (await p.context().cookies()).find((c) => c.name === 'stuhelper_csrf').value
    return p.request.post(origin + api + path, {
      headers: { Origin: origin, 'X-CSRF-Token': token, 'Idempotency-Key': crypto.randomUUID() },
      data,
    })
  }
  try {
    await page.goto(admin + '/?school=west')
    await adminLanguage(page, 'en-US')
    await login(page, 'admin')
    const key = 'reviews.default_moderation_mode'
    const card = page.getByTestId(key)
    await choose(page, card, 'Pending')
    await button(card, 'Save').click()
    const diff = page.getByTestId('policy-diff-modal')
    await field(diff, 'reason').fill('Moderate lab reviews')
    const update = response(page, 'PUT', 'admin/policies/' + key)
    await button(diff, 'Confirm update').click()
    const updated = await update
    expect(updated.status()).toBe(200)
    expect(updated.request().headers()['x-school-id']).toBeUndefined()
    await expect(diff).not.toBeVisible()
    const windowCard = page.getByTestId('reviews.edit_window_minutes')
    await windowCard.getByRole('spinbutton').fill('0')
    await button(windowCard, 'Save').click()
    const windowUpdate = response(page, 'PUT', 'admin/policies/reviews.edit_window_minutes')
    await button(diff, 'Confirm update').click()
    expect((await windowUpdate).status()).toBe(200)
    const nav = page.getByRole('navigation')
    await nav.getByText('Roles', { exact: true }).click()
    await button(page, 'New role').click()
    await field(page, 'code').fill('campus_moderator')
    await addPermission(page, 'moderation.decide')
    await addPermission(page, 'reviews.moderate')
    await button(page, 'Save').click()
    await expect(page.getByTestId('campus_moderator')).toBeVisible()
    await nav.getByText('Role bindings').click()
    await filterBy(page, { campus: 'north', module: 'reviews', group: '*' })
    const binding = await bind(page, 'campus_moderator')
    expect(binding).toMatchObject({
      school: 'west',
      campus: 'north',
      module: 'reviews',
      group_id: '*',
    })

    await student.goto(web + '/courses')
    const logged = response(student, 'GET', 'auth/oidc/callback')
    await student.locator('main a[href*="oidc/login"]').click()
    expect((await logged).status()).toBe(302)
    await student.waitForURL(web + '/courses')
    await acceptTermsIfRequired(student)
    const author = await (await student.request.get(web + session)).json()
    await expect(student.locator('li.line .name').first()).toBeVisible()
    await student.goto(web + '/courses?school=west&campus=north&q=SCI101')
    const line = student.locator('li.line').filter({ hasText: '基础物理' })
    await line.locator('a.name').click()
    await student.locator('.subject-head .write').click()
    const course = student.url()
    const editor = student.locator('form.editor.card')
    await editor.getByRole('group', { name: '评课学期' }).locator('.choice').first().click()
    await editor.getByRole('group', { name: '任课教师' }).locator('.choice').first().click()
    for (let i = 0; i < 5; i++)
      await editor.locator('.rating-group').nth(i).locator('.rating-option').nth(3).click()
    await editor.locator('input.input').first().fill(title)
    await editor.locator('textarea').fill('Laboratory and weekly experiments')
    const latestFeed = response(student, 'GET', schoolReviews)
    const submission = response(student, 'POST', schoolReviews)
    await button(editor, '发布').click()
    const sent = await submission
    expect(sent.status()).toBe(200)
    const review = await sent.json()
    expect(review).toMatchObject({ state: 'pending', signed: false, campus: 'north' })
    await expect(editor).not.toBeVisible()
    await expect(student.getByText('已提交，等待审核。')).toBeVisible()
    const refreshed = await latestFeed
    if (refreshed.status() === 304) {
      expect(refreshed.request().headers()['if-none-match']).toBeTruthy()
    } else {
      expect(refreshed.status()).toBe(200)
      expect((await refreshed.json()).items).toHaveLength(0)
    }
    await expect(student.locator('.feed .review-title')).toHaveCount(0)
    await student.goto(web + '/me/reviews')
    await expect(student.locator('.own-rows li').filter({ hasText: title })).toContainText('审核中')
    await student.locator('.own-rows a').filter({ hasText: title }).click()
    await expect(button(student, '撤回')).toBeVisible()
    await expect(button(student, '编辑')).toHaveCount(0)
    await reader.goto(web + '/courses')
    await acceptTermsIfRequired(reader)
    await expect(reader.locator('li.line .name').first()).toBeVisible()
    const feed = response(reader, 'GET', schoolReviews)
    await reader.goto(course)
    await expect(reader.locator('.subject-head')).toBeVisible()
    expect((await (await feed).json()).items).toHaveLength(0)
    await expect(reader.getByText(title)).toHaveCount(0)
    expect((await reader.request.get(web + api + 'reviews/' + review.short_code)).status()).toBe(
      404,
    )
    const adminReview = 'admin/reviews/' + review.id
    const reveal = adminReview + '/author-reveal'
    await operator.goto(admin + '/moderation/queue')
    await adminLanguage(operator, 'en-US')
    const list = response(operator, 'GET', tasks)
    await login(operator, 'member')
    const initial = await list
    expect(initial.status()).toBe(200)
    expect(new URL(initial.url()).searchParams.get('campus')).toBe('north')
    const queue = await initial.json()
    expect(queue.items).toHaveLength(1)
    const task = queue.items[0]
    expect(task.ticket_no).toMatch(/^RV\d{12}$/)
    await expect(operator.getByText('Waiting tasks at this school: 1')).toBeVisible()
    await expect(operator.getByText(task.ticket_no)).toBeVisible()
    const detail = operator.getByTestId('moderation-split-detail')
    const taskDetail = response(operator, 'GET', tasks + '/' + task.id)
    const ordinary = response(operator, 'GET', adminReview)
    await operator.keyboard.press('j')
    await expect(detail).toContainText(title)
    await expect(detail.locator('section .ant-tag')).toHaveCount(5)
    const payloads = [
      JSON.stringify(queue),
      await (await taskDetail).text(),
      await (await ordinary).text(),
      await operator.locator('main').innerHTML(),
    ]
    for (const secret of [
      author.id,
      author.username,
      author.display_name,
      'author_id',
      'reporter_id',
      '"username"',
      '"display_name"',
      '"avatar_url"',
    ]) {
      expect(secret).toBeTruthy()
      for (const payload of payloads) expect(payload).not.toContain(secret)
    }
    await expect(button(operator, 'Reveal anonymous author')).toHaveCount(0)
    expect((await post(operator, admin, reveal, { reason: 'Permission check' })).status()).toBe(403)
    await operator.keyboard.press('Space')
    await expect(operator.getByTestId('moderation-preview-modal')).toContainText(review.body)
    await operator.keyboard.press('Escape')
    await expect(operator.getByTestId('moderation-preview-modal')).not.toBeVisible()
    await operator.keyboard.press('a')
    await expect(field(detail, 'reason')).toBeFocused()
    await expect(button(detail, 'Save decision')).toBeDisabled()
    await field(detail, 'reason').fill('Approved by campus moderator')
    const approve = response(operator, 'POST', tasks + '/' + task.id + '/decisions')
    await button(detail, 'Save decision').click()
    const approved = await approve
    expect(approved.status()).toBe(200)
    expect(approved.request().headers()['idempotency-key']).toBeTruthy()
    const published = await approved.json()
    expect(published.target_state).toBe('published')
    await expect(operator.getByText('Waiting tasks at this school: 0')).toBeVisible()
    await reader.goto(course)
    const visible = reader.locator('#review-' + review.id)
    await expect(visible).toContainText(title)
    await expect(visible.locator('.review-name')).toHaveText('匿名用户')
    await student.goto(web + '/courses?school=west&campus=north&q=SCI101')
    await expect(line.locator('.cell.small').last()).toHaveText('1')

    await visible.locator(':scope > .review-head .corner-action').click()
    await visible.locator('.violation-trigger').click()
    await reader.locator('.violation-option').filter({ hasText: '广告垃圾' }).click()
    await visible.locator('.review-panel textarea').fill('Lab report check')
    const reportResult = response(reader, 'POST', 'reviews/' + review.short_code + '/actions')
    await visible.locator('.review-panel button[type=submit]').click()
    const report = await (await reportResult).json()
    expect(report.task_id).toBeTruthy()
    await operator.reload()
    await operator.getByRole('button', { name: /Spam or ads/ }).click()
    await expect(operator).toHaveURL(/category=spam/)
    await field(operator, 'q').fill('Lab report check')
    await button(operator, 'Search').click()
    await expect(operator).toHaveURL(/q=Lab\+report\+check/)
    await operator.setViewportSize({ width: 760, height: 850 })
    await button(operator.getByRole('row').filter({ hasText: 'Lab report check' }), 'Open').click()
    const drawer = operator.locator('.ant-drawer-content:visible')
    await expect(drawer).toContainText(title)
    await expect(detail).toHaveCount(0)
    await drawer.locator('h3').click()
    await operator.keyboard.press('r')
    await expect(drawer.locator('#decisionpanel-field-category')).toBeFocused()
    await expect(drawer.locator('.ant-select-selection-item').first()).toHaveText('Hide content')
    await drawer.locator('.ant-select-selector').first().click()
    await operator
      .locator('.ant-select-dropdown:visible .ant-select-item-option[title="Reject"]')
      .click()
    await field(drawer, 'reason').fill('Report lacks evidence')
    const dismissal = response(operator, 'POST', tasks + '/' + report.task_id + '/decisions')
    await button(drawer, 'Save decision').click()
    expect((await dismissal).status()).toBe(200)
    await expect(drawer).not.toBeVisible()

    async function pendingReview(name) {
      const res = await post(student, web, schoolReviews, {
        kind: review.kind,
        target_kind: review.target_kind,
        target_id: review.target_id,
        term_id: review.term_id,
        teacher_ids: review.teacher_ids,
        ratings: review.ratings,
        body: 'Synthetic notes for ' + name,
        title: name,
      })
      expect(res.status()).toBe(200)
      const item = await res.json()
      expect(item.state).toBe('pending')
      return item
    }
    const extra = [await pendingReview('Batch one'), await pendingReview('Batch two')]
    await operator.setViewportSize({ width: 1350, height: 900 })
    await operator.goto(admin + '/moderation/queue?school=west')
    await expect(operator.getByText('Waiting tasks at this school: 2')).toBeVisible()
    const tickets = operator.locator('tbody tr.ant-table-row')
    await expect(tickets).toHaveCount(2)
    await operator.keyboard.press('j')
    await expect(detail).toContainText('Batch one')
    await operator.keyboard.press('j')
    await expect(detail).toContainText('Batch two')
    await operator.keyboard.press('k')
    await expect(detail).toContainText('Batch one')
    await button(detail, 'Cancel').click()
    await tickets.nth(0).getByRole('checkbox').check()
    await tickets.nth(1).getByRole('checkbox').check()
    const batch = operator.getByTestId('moderation-batch')
    await button(batch, 'Preview each item').click()
    await expect(field(batch, 'reason')).toHaveJSProperty('required', true)
    await expect(button(batch, 'Submit batch decisions')).toHaveCount(0)
    await field(batch, 'reason').fill('Reviewed both reports')
    await button(batch, 'Preview each item').click()
    await expect(batch.getByText('Ready', { exact: true })).toHaveCount(2)
    const batched = response(operator, 'POST', tasks + '/batch')
    await button(batch, 'Submit batch decisions').click()
    const saved = await batched
    expect(saved.status()).toBe(200)
    expect(saved.request().headers()['idempotency-key']).toBeTruthy()
    expect((await saved.json()).map((x) => x.target_id).sort()).toEqual(
      extra.map((x) => x.id).sort(),
    )
    await expect(batch.getByText('Decision saved', { exact: true })).toHaveCount(2)
    await expect(batch.getByText('Published', { exact: true })).toHaveCount(2)
    await expect(operator.getByText('Waiting tasks at this school: 0')).toBeVisible()

    // A held follow-up and a proposed replacement each have their own diff.
    await student.goto(web + '/me/reviews/' + extra[0].id)
    const followup = student.locator('.review-followup-form')
    await followup.locator('textarea').fill('Updated experiment notes')
    const appended = response(student, 'POST', 'reviews/' + extra[0].short_code + '/actions')
    await followup.locator('button[type=submit]').click()
    const draft = await (await appended).json()
    expect(draft.state).toBe('pending')
    await expect(student.getByText('已提交，等待审核。')).toBeVisible()
    const proposal = await post(student, web, 'reviews/' + extra[1].short_code + '/actions', {
      action: 'request_edit',
      body: 'Edited notes for Batch two',
      reason: 'Fix typo',
    })
    expect(proposal.status()).toBe(200)
    const correction = await proposal.json()
    await operator.reload()
    await expect(operator.getByText('Waiting tasks at this school: 2')).toBeVisible()
    await operator.keyboard.press('j')
    await expect(detail.locator('ins')).toContainText('Updated experiment notes')
    await expect(detail.getByRole('checkbox')).toBeChecked()
    await operator.keyboard.press('a')
    await field(detail, 'reason').fill('Follow-up verified')
    const appendDecision = response(operator, 'POST', tasks + '/' + draft.task_id + '/decisions')
    await button(detail, 'Save decision').click()
    expect((await appendDecision).status()).toBe(200)
    await expect(detail.locator('ins')).toContainText('Edited')
    await expect(detail.locator('del')).toContainText('Synthetic')
    await detail.locator('h3').click()
    await operator.keyboard.press('a')
    await field(detail, 'reason').fill('Correction verified')
    const editDecision = response(operator, 'POST', tasks + '/' + correction.task_id + '/decisions')
    await button(detail, 'Save decision').click()
    expect((await editDecision).status()).toBe(200)
    await expect(operator.getByText('Waiting tasks at this school: 0')).toBeVisible()
    const revised = await reader.request.get(web + api + 'reviews/' + extra[1].short_code)
    expect((await revised.json()).body).toBe('Edited notes for Batch two')

    const contentPath = '/moderation/content?school=west'
    await operator.goto(admin + contentPath)
    const contentRow = operator.getByRole('row').filter({ hasText: title })
    await button(contentRow, 'Open').click()
    await expect(detail).toContainText(review.body)
    await expect(detail.getByRole('checkbox')).not.toBeChecked()
    const reads = []
    operator.on('request', (req) => {
      if (req.method() === 'GET' && new URL(req.url()).pathname === api + adminReview)
        reads.push(req.url())
    })
    async function directAction(label, reason, state, revision) {
      await detail.locator('.ant-select-selector').first().click()
      await operator
        .locator('.ant-select-dropdown:visible .ant-select-item-option')
        .filter({ hasText: label })
        .click()
      await field(detail, 'reason').fill(reason)
      const action = response(operator, 'POST', adminReview + '/moderate')
      await button(detail, 'Save decision').click()
      const result = await action
      expect(result.status()).toBe(200)
      const receipt = await result.json()
      expect(receipt).toMatchObject({
        target_id: review.id,
        target_revision: revision + 1,
        target_state: state,
      })
      await expect(detail.locator('.ant-descriptions')).toContainText(
        state === 'hidden' ? 'Hidden' : 'Published',
      )
      return receipt.target_revision
    }
    const hidden = await directAction(
      'Hide content',
      'Temporary hold',
      'hidden',
      published.target_revision,
    )
    expect((await reader.request.get(web + api + 'reviews/' + review.short_code)).status()).toBe(
      404,
    )
    await directAction('Restore visibility', 'Verified content', 'published', hidden)
    expect(reads).toEqual([])
    expect((await reader.request.get(web + api + 'reviews/' + review.short_code)).status()).toBe(
      200,
    )
    await detail.getByText('History for this content').click()
    const history = detail.locator('.ant-timeline-item')
    await expect(history).toHaveCount(4)
    for (const [index, reason] of [
      'Verified content',
      'Temporary hold',
      'Report lacks evidence',
      'Approved by campus moderator',
    ].entries()) {
      await expect(history.nth(index)).toContainText(reason)
    }

    await page.goto(admin + contentPath)
    await button(page.getByRole('row').filter({ hasText: title }), 'Open').click()
    const rootDetail = page.getByTestId('moderation-split-detail')
    await expect(rootDetail).toContainText(title)
    await expect(rootDetail).not.toContainText(author.username)
    await button(rootDetail, 'Reveal anonymous author').click()
    const dialog = page.getByRole('dialog')
    await field(dialog, 'reason').fill('Investigate synthetic report')
    const lookup = response(page, 'POST', reveal)
    await button(dialog, 'Confirm reveal').click()
    const identity = await lookup
    expect(identity.status()).toBe(200)
    expect(identity.headers()['cache-control']).toBe('no-store')
    await expect(dialog).toContainText('@' + author.username)
    await expect(dialog).toContainText(author.display_name)
    await page.keyboard.press('Escape')
    await expect(dialog).not.toBeVisible()
    await expect(rootDetail).not.toContainText(author.username)
    expect(await (await page.request.get(admin + api + adminReview)).text()).not.toContain(
      author.username,
    )
    await nav.getByText('Audit Logs').click()
    const log = page.getByRole('row').filter({ hasText: 'reviews.author.read' })
    await expect(log).toContainText(review.id)
    await expect(log).toContainText('Investigate synthetic report')

    const final = await pendingReview('Revocation check')
    const last = response(operator, 'GET', tasks)
    await operator.goto(admin + '/moderation/queue?school=west')
    const openTask = (await (await last).json()).items[0]
    expect(openTask.target_id).toBe(final.id)
    await operator.keyboard.press('j')
    await expect(detail).toContainText(final.title)
    await operator.keyboard.press('a')
    await field(detail, 'reason').fill('Access should be gone')
    const menus = operator.getByRole('navigation').getByRole('link')
    await expect(menus).toHaveCount(2)
    await operator.keyboard.press('Control+k')
    const palette = operator.getByTestId('command-palette-modal')
    await expect(palette.getByRole('option')).toHaveCount(2)
    await operator.keyboard.press('Escape')
    await expect(palette).not.toBeVisible()
    await page.goto(admin + '/bindings?school=west&campus=north&module=reviews&group_id=*')
    await revoke(page, page.getByRole('row').filter({ hasText: 'campus_moderator' }))
    const denied = response(operator, 'POST', tasks + '/' + openTask.id + '/decisions')
    await button(detail, 'Save decision').click()
    expect((await denied).status()).toBe(403)
    await expect(operator.getByText('Access denied')).toBeVisible()
    expect(await operator.evaluate(() => window.l1Empty())).toBe(true)
    await expect(detail).toHaveCount(0)
    await expect(menus).toHaveCount(0)
    await expect(operator.getByTestId('tabs').getByRole('link')).toHaveCount(0)
    await operator.keyboard.press('Control+k')
    await expect(palette).toBeVisible()
    await expect(palette.getByRole('option')).toHaveCount(0)
    await expect(palette).not.toContainText('Moderation queue')
    await expect(palette).not.toContainText('Content management')
    expect(errors).toEqual([])
  } finally {
    await Promise.all([student.close(), operator.close(), reader.close()])
  }
})

test('M3a • resource taxonomy, uploads, queue, previews, search, ZIP, RTL and revocation', async ({
  page,
  browser,
}) => {
  test.setTimeout(110000)
  const member = await browser.newPage()
  const reader = await browser.newPage()
  const title = 'Calculus workbook'
  const errors = []
  for (const tab of [page, member, reader]) {
    tab.setDefaultTimeout(9000)
    tab.on('pageerror', (e) => errors.push(e.message))
    tab.on('response', (r) => {
      if (r.status() >= 500) errors.push(r.url())
    })
  }
  try {
    await page.goto(admin + '/resources/categories?school=east')
    await login(page, 'admin')
    const csrf = (await page.context().cookies()).find((c) => c.name === 'stuhelper_csrf').value
    const headers = { Origin: admin, 'X-CSRF-Token': csrf }
    async function create(path, data) {
      const result = await page.request.post(admin + '/api/v1/admin/' + path, {
        headers: { ...headers, 'Idempotency-Key': crypto.randomUUID() },
        data,
      })
      expect(result.status()).toBe(200)
      return result.json()
    }
    for (let i = 1; i <= 61; i++)
      await create('schools/east/courses', { name: 'Resource lab ' + i })
    await field(page, 'slug').fill('workbook')
    await expect(field(page, 'ar-EG')).toHaveCount(0)
    await page.locator('main form .ant-select').first().click()
    await page.locator('.ant-select-dropdown:visible .ant-select-item-option').last().click()
    await field(page, 'ar-EG').fill('محاضرات')
    await field(page, 'zh-CN').fill('讲义')
    await button(page, '添加字段').click()
    const attribute = page.locator('main form .ant-card')
    await attribute.getByPlaceholder('标识符').fill('year')
    await attribute.getByPlaceholder('zh-CN').fill('年份')
    await choose(page, attribute.locator('.ant-select').nth(1), '整数')
    await attribute.locator('.ant-checkbox-input').first().check()
    const category = response(page, 'POST', 'admin/schools/east/resource-categories')
    await page.locator('main form button[type=submit]').click()
    expect((await category).status()).toBe(200)
    await page.goto(admin + '/resources/directories?school=east')
    const picker = page.locator('main .ant-select').first()
    await picker.click()
    const lookup = page.waitForResponse(
      (r) =>
        r.url().includes('/resource-courses?') &&
        new URL(r.url()).searchParams.get('q') === 'MATH101',
    )
    await picker.locator('input').fill('MATH101')
    expect(new URL((await lookup).url()).searchParams.get('limit')).toBe('30')
    await page
      .locator('.ant-select-item-option-content')
      .filter({ hasText: '高等数学' })
      .first()
      .click()
    await field(page, 'zh-CN').fill('期末复习')
    const directory = response(page, 'POST', 'admin/schools/east/resource-directories')
    await page.locator('main form button[type=submit]').click()
    expect((await directory).status()).toBe(200)
    await member.goto(web + '/courses')
    await login(member, 'member')
    await acceptTermsIfRequired(member)
    const courses = []
    const folders = []
    member.on('request', (request) => {
      const url = new URL(request.url())
      if (url.pathname === '/api/v1/schools/east/courses') courses.push(url.searchParams)
      if (url.pathname.endsWith('/resources/directories'))
        folders.push(url.searchParams.get('course_id'))
    })
    const list = await (
      await member.request.get(web + '/api/v1/schools/east/courses?limit=1')
    ).json()
    expect(list.total).toBeGreaterThan(60)
    await member.goto(web + '/resources/new?school=east')
    await field(member, 'resource-title').fill(title)
    expect(courses.length).toBeLessThanOrEqual(1)
    expect(folders).toEqual([])
    await member.locator('.page-back').click()
    await expect(member.getByRole('dialog')).toContainText('尚未保存')
    await button(member.getByRole('dialog'), '取消').click()
    await field(member, 'resource-course').click()
    const matches = member.waitForResponse(
      (r) => r.url().includes('/courses?') && new URL(r.url()).searchParams.get('q') === 'MATH101',
    )
    await member.locator('.app-search-input').fill('MATH101')
    expect(new URL((await matches).url()).searchParams.get('limit')).toBe('20')
    await member.getByRole('option', { name: '高等数学', exact: true }).click()
    await chooseOption(member, field(member, 'resource-teacher'), '张示例')
    await chooseOption(member, field(member, 'resource-term'), 'Spring 2026')
    await chooseOption(member, field(member, 'resource-category'), '讲义')
    const tag = member.locator('.tag-entry')
    await tag.fill('Limits')
    await tag.press('Enter')
    await expect(member.locator('.tag-chip')).toContainText('Limits')
    const year = member.getByRole('spinbutton', { name: '年份' })
    await year.fill('2026')
    await chooseOption(member, field(member, 'resource-directory'), '期末复习')
    await button(member, '下一页').click()
    const text = 'Fundamental theorem of calculus'
    const pdf = await reader.pdf()
    await member.locator('input[type=file]').setInputFiles([
      { name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from(text) },
      { name: 'notes.pdf', mimeType: 'application/pdf', buffer: pdf },
    ])
    await expect(member.locator('.file')).toHaveCount(2)
    const created = response(member, 'POST', 'schools/east/resources')
    await button(member, '提交').click()
    const saved = await created
    expect(saved.status()).toBe(200)
    const resource = await saved.json()
    await expect(member).toHaveURL(web + '/me/resources')
    await expect(member.locator('article').filter({ hasText: title })).toContainText('待审核')
    const mine = await member.request.get(
      web + '/api/v1/me/resources?short_code=' + resource.short_code,
    )
    expect(mine.status()).toBe(200)
    const [stored] = (await mine.json()).items
    expect(stored.version.attributes.year).toBe(2026)
    expect(stored.version.tags).toEqual(['Limits'])
    expect(stored.term_id).toBeTruthy()
    expect(stored.teacher_id).toBeTruthy()
    expect(folders).toEqual([stored.course_id])
    await button(member, '加载更多').click()
    await expect(member.locator('article')).toHaveCount(32)
    async function task(name) {
      await page.goto(admin + '/moderation/queue?school=east&module=resources')
      const row = page.locator('tr[data-row-key]').filter({ hasText: name }).first()
      await row.getByRole('button').last().click()
      const detail = page.getByTestId('moderation-split-detail')
      await expect(detail).toContainText(title)
      return detail
    }
    const pdfScripts = (tab) =>
      tab.evaluate(() =>
        performance
          .getEntriesByType('resource')
          .filter((entry) => /\/assets\/pdf(?:Canvas)?-.*\.js$/.test(entry.name))
          .map((entry) => new URL(entry.name).origin),
      )
    const pending = await task('新资料')
    await expect(pending.locator('a[target=_blank]')).toHaveCount(0)
    const approvedPreview = page.waitForResponse((r) => r.url().endsWith('/preview'))
    await button(pending, 'notes.txt').click()
    const modal = page.getByRole('dialog')
    await expect(modal.locator('pre')).toHaveText(text)
    expect((await approvedPreview).headers()['content-security-policy']).toContain('sandbox')
    await expect.poll(() => modal.evaluate((el) => el.contains(document.activeElement))).toBe(true)
    await page.keyboard.press('Escape')
    await expect(modal).not.toBeVisible()
    expect(await pdfScripts(page)).toEqual([])
    await button(pending, 'notes.pdf').click()
    const canvas = modal.locator('canvas')
    await expect.poll(() => canvas.evaluate((c) => c.width)).toBeGreaterThan(0)
    expect(await pdfScripts(page)).toEqual([admin, admin])
    const surface = await canvas.elementHandle()
    const sibling = await page.context().newPage()
    await sibling.goto(admin + '/resources?school=east')
    await sibling.getByTestId('account').click()
    await sibling.getByRole('menuitem', { name: '退出登录' }).click()
    await expect(modal).toHaveCount(0)
    expect(await surface.evaluate((c) => c.width)).toBe(0)
    await sibling.close()
    await login(page, 'admin')
    const panel = await task('新资料')
    await panel.locator('h3').first().click()
    const approved = page.waitForResponse(
      (r) => r.url().endsWith('/decisions') && r.request().method() === 'POST',
    )
    await page.keyboard.press('a')
    expect((await approved).status()).toBe(200)
    // Supersede the first version so the scoped operator must use a historical file.
    await member.goto(web + '/resources/' + resource.short_code + '/edit?school=east')
    await expect(field(member, 'resource-course')).toHaveText('高等数学')
    await member.getByLabel('简介').fill('Second edition')
    await button(member, '下一页').click()
    await button(member, '提交').click()
    await expect(member).toHaveURL(web + '/me/resources')
    const update = await task('资料更新')
    await update.locator('h3').first().click()
    const published = page.waitForResponse(
      (r) => r.url().endsWith('/decisions') && r.request().method() === 'POST',
    )
    await page.keyboard.press('a')
    expect((await published).status()).toBe(200)
    headers['X-CSRF-Token'] = (await page.context().cookies()).find(
      (c) => c.name === 'stuhelper_csrf',
    ).value
    const role = await create('roles', {
      code: 'resource_operator',
      permissions: ['resources.moderate'],
    })
    const binding = await create('bindings', {
      username: 'member',
      role_id: role.id,
      school: 'east',
      campus: 'main',
      module: 'resources',
      group_id: '*',
    })
    const operator = await browser.newPage()
    operator.setDefaultTimeout(9000)
    try {
      await operator.goto(admin + '/resources?school=east')
      await login(operator, 'member')
      expect((await (await operator.request.get(admin + session)).json()).permissions).toEqual([
        'resources.moderate',
      ])
      const table = operator.locator('main tbody tr[data-row-key]')
      await expect(table).toHaveCount(30)
      await button(operator, '加载更多').click()
      await expect(table).toHaveCount(33)
      await button(table.filter({ hasText: title }), '版本与管理').click()
      const drawer = operator.locator('.ant-drawer-content')
      await expect(button(drawer, '隐藏内容')).toBeDisabled()
      await field(drawer, 'reason').fill('   ')
      await expect(button(drawer, '隐藏内容')).toBeDisabled()
      await field(drawer, 'reason').fill('Check history')
      await expect(button(drawer, '隐藏内容')).toBeEnabled()
      const previous = drawer.locator('.ant-card').filter({ hasText: '#1' })
      await expect(previous).toContainText('历史版本')
      const file = stored.version.files.find((f) => f.display_name === 'notes.pdf')
      const historical = response(
        operator,
        'GET',
        `admin/resources/${resource.id}/versions/${stored.version.id}/files/${file.id}/preview`,
      )
      await button(previous.locator('p').filter({ hasText: 'notes.pdf' }), '预览').click()
      expect((await historical).status()).toBe(200)
      await expect
        .poll(() => operator.locator('.ant-modal canvas').evaluate((c) => c.width))
        .toBeGreaterThan(0)
      await operator.locator('.ant-modal-close').click()
      expect(
        (
          await page.request.delete(admin + '/api/v1/admin/bindings/' + binding.id, {
            headers,
            data: {},
          })
        ).status(),
      ).toBe(204)
      const denied = operator.waitForResponse((r) => r.url().endsWith('/preview'))
      await button(previous.locator('p').filter({ hasText: 'notes.txt' }), '预览').click()
      expect((await denied).status()).toBe(403)
      await expect(operator.locator('.ant-modal')).toHaveCount(0)
      await expect(drawer).toHaveCount(0)
    } finally {
      await operator.close()
    }
    await reader.goto(web + '/courses')
    await login(reader, 'admin')
    await acceptTermsIfRequired(reader)
    await reader.goto(web + '/search?q=calclus&kind=resource')
    await reader.getByText(title, { exact: true }).first().click()
    await expect(reader.locator('pre')).toContainText(text)
    const download = await reader.locator('.resources a[download]').getAttribute('href')
    const part = await reader.request.get(web + download, { headers: { Range: 'bytes=1-4' } })
    expect(part.status()).toBe(206)
    expect(await part.text()).toBe(text.slice(1, 5))
    expect(await pdfScripts(reader)).toEqual([])
    await button(reader, 'notes.pdf').click()
    await expect(reader.locator('.resources canvas')).toBeVisible()
    expect(await pdfScripts(reader)).toEqual([web, web])
    const opened = []
    reader.on('request', (r) => {
      const url = new URL(r.url())
      if (url.pathname === '/api/v1/schools/east/courses') opened.push(url.searchParams)
    })
    await reader.goto(web + '/resources?school=east')
    await expect(reader.locator('article')).toHaveCount(30)
    expect(opened.length).toBeLessThanOrEqual(1)
    await button(reader, '加载更多').click()
    await expect(reader.locator('article')).toHaveCount(33)
    await reader.locator('aside .app-select-trigger').first().click()
    await reader.locator('.app-search-input').fill('MATH101')
    await reader.getByRole('option', { name: '高等数学', exact: true }).click()
    await chooseOption(reader, reader.locator('aside .app-select-trigger').nth(1), '期末复习')
    await button(reader, '讲义').click()
    await chooseOption(reader, reader.locator('aside .app-select-trigger').nth(2), '标题')
    await chooseOption(reader, reader.locator('aside .app-select-trigger').nth(3), '年份')
    await reader.locator('aside input[aria-label="年份"]').fill('2026')
    await reader.locator('aside input[type=search]').fill('workbook')
    await expect(reader).toHaveURL(/q=workbook/)
    const shared = reader.url()
    expect(Object.fromEntries(new URL(shared).searchParams)).toMatchObject({
      course_id: stored.course_id,
      directory_id: stored.directory_id,
      category_id: stored.version.category_id,
      q: 'workbook',
      field: 'year',
      value: '2026',
      sort: 'title',
    })
    opened.length = 0
    await reader.reload()
    await expect(reader.locator('aside .app-select-trigger').first()).toHaveText('高等数学')
    expect(opened.map((p) => p.get('id'))).toEqual([stored.course_id])
    const card = reader.locator('article').filter({ hasText: title })
    await card.getByText(title).click()
    await expect(reader.locator('pre')).toContainText(text)
    await reader.locator('.page-back').click()
    await expect(reader).toHaveURL(shared)
    await card.getByRole('checkbox').first().check()
    await card.getByRole('checkbox').last().check()
    const archive = reader.waitForEvent('download')
    await reader.getByRole('button', { name: /打包下载/ }).click()
    const zip = await archive
    expect(await zip.failure()).toBeNull()
    expect(zip.suggestedFilename()).toMatch(/\.zip$/)
    await reader.setViewportSize({ width: 375, height: 812 })
    await changeLanguage(reader, 'ar-EG')
    await expect(reader.locator('html')).toHaveAttribute('dir', 'rtl')
    await noOverflow(reader)
    await card.getByText(title).click()
    await expect(reader.locator('pre')).toContainText(text)
    await noOverflow(reader)
    await changeLanguage(reader, 'zh-CN')
    await button(reader, '举报').click()
    await reader.getByRole('dialog').locator('textarea').fill('M3a test')
    const reported = response(reader, 'POST', 'resources/' + resource.id + '/requests')
    await button(reader.getByRole('dialog'), '提交').click()
    expect((await reported).status()).toBe(200)
    await page.goto(admin + '/moderation/queue?school=east&module=resources&state=all')
    const queue = page.locator('tr[data-row-key]')
    await expect(queue.filter({ hasText: '新资料' })).toHaveCount(1)
    await expect(queue.filter({ hasText: '资料举报' })).toHaveCount(1)
    async function filterQueue(field, label, expected) {
      const select = page
        .locator('.ant-select')
        .filter({ has: page.locator('#moderationview-field-' + field) })
      await select.locator('.ant-select-selector').click()
      const result = response(page, 'GET', 'admin/moderation/tasks')
      await page.locator('.ant-select-dropdown:visible').getByText(label, { exact: true }).click()
      const filtered = await result
      expect(filtered.status()).toBe(200)
      expect(new URL(filtered.url()).searchParams.get('content_kind')).toBe('resource_report')
      await expect(page).toHaveURL(/content_kind=resource_report/)
      await expect(queue).toHaveCount(expected)
    }
    await filterQueue('2', '资料举报', 1)
    await expect(queue).toContainText('资料举报')
    await filterQueue('1', '待处理', 1)
    await filterQueue('category', '违法违规', 0)
    const report = await task('资料举报')
    await report.locator('h3').first().click()
    await page.keyboard.press('h')
    const hidden = page.waitForResponse(
      (r) => r.url().endsWith('/decisions') && r.request().method() === 'POST',
    )
    await button(report, '保存处理决定').click()
    expect((await hidden).status()).toBe(200)
    expect((await reader.request.get(web + download)).status()).toBe(404)
    expect((await reader.request.get(zip.url())).status()).toBe(404)
    await reader.evaluate(() => window.dispatchEvent(new Event('focus')))
    await expect(reader.locator('.resources [role=alert]')).toBeVisible()
    await expect(reader.locator('.preview')).toHaveCount(0)

    await member.goto(web + '/resources/new?school=east&course_id=' + stored.course_id)
    const disposable = 'Temporary worksheet'
    await field(member, 'resource-title').fill(disposable)
    await chooseOption(member, field(member, 'resource-category'), '讲义')
    const optional = member.getByRole('spinbutton', { name: '年份' })
    await optional.fill('2025')
    await optional.fill('')
    await button(member, '下一页').click()
    await member
      .locator('input[type=file]')
      .setInputFiles({ name: 'draft.txt', mimeType: 'text/plain', buffer: Buffer.from(disposable) })
    const creating = response(member, 'POST', 'schools/east/resources')
    await button(member, '提交').click()
    const draft = await (await creating).json()
    await expect(member).toHaveURL(web + '/me/resources')
    const personal = member.locator('article').filter({ hasText: disposable })
    const confirmation = member.getByRole('dialog')
    for (const [name, method, path] of [
      ['撤回', 'POST', '/withdraw'],
      ['删除', 'DELETE', ''],
    ]) {
      await button(personal, name).click()
      await expect(confirmation).toContainText(disposable)
      await button(confirmation, '取消').click()
      await expect(confirmation).not.toBeVisible()
      await button(personal, name).click()
      const changed = response(member, method, 'resources/' + draft.id + path)
      await button(confirmation, '确认').click()
      expect((await changed).status()).toBe(200)
      await expect(confirmation).not.toBeVisible()
      if (name === '撤回') {
        const draftList = await member.request.get(
          web + '/api/v1/me/resources?short_code=' + draft.short_code,
        )
        expect((await draftList.json()).items[0].version.attributes ?? {}).not.toHaveProperty(
          'year',
        )
      }
    }
    await expect(personal).toHaveCount(0)
    const manager = await create('roles', {
      code: 'directory_operator',
      permissions: ['resources.manage'],
    })
    const managed = await create('bindings', {
      username: 'member',
      role_id: manager.id,
      school: 'east',
      campus: '*',
      module: 'resources',
      group_id: '*',
    })
    await member.goto(admin + '/resources/directories?school=east&course_id=' + stored.course_id)
    await expect(member.locator('main .ant-select-selection-item').first()).toHaveText('高等数学')
    await button(member, '期末复习').click()
    const remove = button(member.locator('main form'), '删除')
    await field(member, 'reason').fill('  ')
    await expect(remove).toBeDisabled()
    await expect(member.locator('main form button[type=submit]')).toBeDisabled()
    await field(member, 'reason').fill('Inspect confirmation')
    await expect(member.locator('main form button[type=submit]')).toBeEnabled()
    await remove.click()
    await expect(member.locator('.ant-popconfirm')).toContainText('确定删除此目录')
    await button(member.locator('.ant-popconfirm'), '取消').click()
    expect(
      (
        await page.request.delete(admin + '/api/v1/admin/bindings/' + managed.id, {
          headers,
          data: {},
        })
      ).status(),
    ).toBe(204)
    expect(errors).toEqual([])
  } finally {
    await Promise.all([member.close(), reader.close()])
  }
})

async function writeFixture(page, origin, method, path, data, expected = 200) {
  const csrf = (await page.context().cookies()).find((c) => c.name === 'stuhelper_csrf').value
  const result = await page.request[method](origin + '/api/v1/' + path, {
    headers: { Origin: origin, 'X-CSRF-Token': csrf, 'Idempotency-Key': crypto.randomUUID() },
    data,
  })
  expect(result.status(), path + ' ' + (await result.text())).toBe(expected)
  if (expected !== 204) return result.json()
}

async function signOutWeb(page) {
  await page.getByTestId('account').click()
  const logout = response(page, 'POST', 'auth/logout')
  await page.getByRole('menuitem', { name: '退出登录' }).click()
  expect((await logout).status()).toBe(204)
  await expect(page.locator('.favorite-button')).toHaveCount(0)
}

test('M3b • batched favorites, folder migration, bulk actions and account isolation', async ({
  page,
}) => {
  test.setTimeout(50000)
  await page.goto(web + '/courses')
  await login(page, 'member')
  await acceptTermsIfRequired(page)
  const batches = []
  page.on('request', (r) => {
    const url = new URL(r.url())
    if (url.pathname === '/api/v1/favorites/items' && url.searchParams.get('kind') === 'resource')
      batches.push(url.searchParams)
  })
  await page.goto(web + '/resources?school=east')
  const buttons = page.locator('article .favorite-button')
  await expect(buttons).toHaveCount(30)
  await expect(buttons.last()).toBeEnabled()
  expect(batches).toHaveLength(1)
  expect(batches[0].get('limit')).toBe('100')
  expect(new Set(batches[0].get('target_ids').split(',')).size).toBe(30)
  for (const index of [0, 1]) {
    await buttons.nth(index).click()
    await expect(buttons.nth(index)).toHaveAttribute('aria-pressed', 'true')
  }
  await signOutWeb(page)
  await login(page, 'admin')
  await expect(buttons.first()).toBeEnabled()
  await expect(buttons.first()).toHaveAttribute('aria-pressed', 'false')
  await expect(page.locator('.favorite-button[aria-pressed=true]')).toHaveCount(0)
  await signOutWeb(page)
  await login(page, 'member')
  await expect(buttons.first()).toHaveAttribute('aria-pressed', 'true')
  await buttons.first().click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('默认收藏夹')
  await page.keyboard.press('Escape')
  await page.goto(web + '/me/favorites')
  const items = page.locator('.favorites article')
  await expect(items).toHaveCount(2)
  const save = async (name) => {
    await field(dialog, 'folder-name').fill(name)
    await button(dialog, '确认').click()
    await expect(dialog).not.toBeVisible()
  }
  const selectBoth = async () => {
    const checkboxes = items.getByRole('checkbox')
    await expect(checkboxes).toHaveCount(2)
    for (const index of [0, 1]) await checkboxes.nth(index).check()
  }
  await button(page, '新建收藏夹').click()
  await save('Books')
  await selectBoth()
  const bulk = page.locator('.favorites section > .tools').filter({ hasText: '2 / 100' })
  await button(bulk, '移至收藏夹').click()
  const moved = response(page, 'POST', 'favorites/items/batch-move')
  await button(dialog, 'Books').click()
  expect((await moved).status()).toBe(200)
  await expect(dialog).not.toBeVisible()
  await button(page, 'Books').click()
  await expect(items).toHaveCount(2)
  await button(page, '重命名').click()
  await save('Reading')
  await expect(button(page, 'Reading')).toHaveAttribute('aria-pressed', 'true')
  await button(page, '删除收藏夹').click()
  await expect(dialog).toContainText('默认收藏夹')
  await button(dialog, '确认').click()
  await expect(button(page, 'Reading')).toHaveCount(0)
  await button(page, '默认收藏夹').click()
  await expect(items).toHaveCount(2)
  await expect(button(page, '删除收藏夹')).toHaveCount(0)
  const refreshed = page.waitForResponse((r) => r.url().endsWith('/refresh'))
  await button(items.first(), '刷新').click()
  expect((await refreshed).status()).toBe(200)
  await page.setViewportSize({ width: 360, height: 760 })
  await changeLanguage(page, 'ar-EG')
  await expect(items).toHaveCount(2)
  await noOverflow(page)
  await changeLanguage(page, 'zh-CN')
  await selectBoth()
  await button(bulk, '取消收藏').click()
  const removed = response(page, 'POST', 'favorites/items/batch-remove')
  await button(dialog, '确认').click()
  expect((await removed).status()).toBe(200)
  await expect(items).toHaveCount(0)
})

test('M3b • anonymous community, audited queue, managed previews, comments, reports and RTL', async ({
  page,
  browser,
}) => {
  test.setTimeout(110000)
  const member = await browser.newPage()
  const reader = await browser.newPage()
  const operator = await browser.newPage()
  const errors = []
  for (const tab of [page, member, reader, operator]) {
    tab.setDefaultTimeout(8500)
    tab.on('pageerror', (e) => errors.push(e.message))
    tab.on('response', (r) => {
      if (r.status() >= 500) errors.push(r.url())
    })
  }
  const write = (path, data) => writeFixture(page, admin, 'post', 'admin/' + path, data)
  const policy = (value, expected_revision) =>
    writeFixture(page, admin, 'put', 'admin/policies/community.default_moderation_mode', {
      school: 'east',
      expected_revision,
      value,
    })
  const title = 'M3b library courier'
  let binding, scopedBinding
  try {
    await page.goto(admin + '/community?school=east')
    await login(page, 'admin')
    await policy('pending', 0)
    for (const [tab, user] of [
      [member, 'member'],
      [reader, 'admin'],
    ]) {
      await tab.goto(web + '/courses')
      await login(tab, user)
      await acceptTermsIfRequired(tab)
    }
    await member.goto(web + '/community?school=east&zone=mutual_aid')
    await expect(member.locator('.subnav a[href="/resources?school=east"]')).toBeVisible()
    await button(member, '发布帖子').click()
    const composer = member.locator('.d-drawer')
    await expect(composer).toContainText('审核')
    await field(composer, 'post-title').fill(title)
    await field(composer, 'post-body').fill('Please return this book')
    await field(composer, 'post-location').fill('Library')
    await field(composer, 'post-time').fill('Friday')
    await field(composer, 'post-contact').fill('Desk A')
    await field(composer, 'post-anonymous').check()
    await chooseOption(member, field(composer, 'linked-kind'), '课程')
    await field(composer, 'linked-id').click()
    const lookup = member.waitForResponse(
      (r) => r.url().includes('/courses?') && new URL(r.url()).searchParams.get('q') === 'MATH101',
    )
    await member.locator('.app-search-input').fill('MATH101')
    expect(new URL((await lookup).url()).searchParams.get('limit')).toBe('20')
    await member.getByRole('option', { name: '高等数学', exact: true }).click()
    const uploaded = member.waitForResponse(
      (r) => r.url().endsWith('/content') && r.request().method() === 'PATCH',
    )
    await field(composer, 'post-images').setInputFiles({
      name: 'library.png',
      mimeType: 'image/png',
      buffer: await reader.screenshot({ clip: { x: 0, y: 0, width: 32, height: 32 } }),
    })
    const asset = (await (await uploaded).json()).asset_id
    expect(asset).toBeTruthy()
    await expect(composer).toContainText('library.png')
    const created = response(member, 'POST', 'schools/east/community/posts')
    await button(composer, '提交').click()
    const sent = await created
    expect(sent.status()).toBe(200)
    const post = await sent.json()
    expect(post.state).toBe('pending')
    await expect(member).toHaveURL(web + '/me/posts')
    await expect(member.locator('article').filter({ hasText: title })).toContainText('待审核')
    const endpoint = 'community/posts/' + post.short_code
    const detailPath = web + '/' + endpoint
    const image = web + '/api/v1/' + endpoint + '/images/' + asset
    const queue = 'admin/community/posts/' + post.id
    const preview = queue + '/images/' + asset + '/preview'
    const contact = 'Library desk B'
    await button(member.locator('article').filter({ hasText: title }), '编辑帖子').click()
    await expect(field(composer, 'linked-id')).toHaveText('高等数学')
    await expect(field(composer, 'post-contact')).toHaveValue('Desk A')
    await field(composer, 'post-contact').fill(contact)
    const revised = response(member, 'PATCH', endpoint)
    await button(composer, '提交').click()
    const updated = await (await revised).json()
    expect(updated.state).toBe('pending')
    await expect(composer).not.toBeVisible()
    await page.goto(admin + '/community?school=east')
    await button(page.locator('tr[data-row-key="' + post.id + '"]'), '管理').click()
    const managedPost = page.locator('.ant-drawer-content')
    for (const text of ['待接单', 'Library', 'Friday', '联系方式', contact])
      await expect(managedPost).toContainText(text)
    async function approve(receipt, reveal = false) {
      await page.goto(admin + '/moderation/queue?school=east&module=community')
      const row = page.locator('tr[data-row-key="' + receipt.task_id + '"]')
      await row.getByRole('button').last().click()
      const detail = page.getByTestId('moderation-split-detail')
      await expect(detail).toContainText(title)
      await expect(detail).toContainText('联系方式')
      await expect(detail).toContainText(contact)
      if (reveal) {
        await expect(detail.locator('a[target=_blank]')).toHaveCount(0)
        const request = response(page, 'GET', preview)
        await button(detail, asset).click()
        expect((await request).status()).toBe(200)
        const modal = page.getByRole('dialog')
        await expect(modal.locator('img')).toHaveAttribute('src', /^blob:/)
        await page.locator('.ant-modal-close').click()
        await expect(modal).not.toBeVisible()
        await button(detail, '查看匿名作者').click()
        await field(modal, 'reason').fill('Synthetic audit')
        const identity = response(page, 'POST', queue + '/author-reveal')
        await button(modal, '确认查看').click()
        expect((await identity).headers()['cache-control']).toBe('no-store')
        await expect(modal).toContainText('@member')
        await page.keyboard.press('Escape')
        await expect(modal).not.toBeVisible()
        await expect(detail).not.toContainText('@member')
      }
      await detail.locator('h3').first().click()
      const decision = response(
        page,
        'POST',
        'admin/moderation/tasks/' + receipt.task_id + '/decisions',
      )
      await page.keyboard.press('a')
      expect((await decision).status()).toBe(200)
    }
    await approve(updated, true)
    await reader.goto(web + '/search?kind=post&q=courier')
    await reader.getByText(title, { exact: true }).click()
    await expect(reader).toHaveURL(detailPath)
    await expect(reader.locator('.community-post-card a[href^="/courses/"]')).toContainText('高等数学')
    await expect(reader.locator('.community-post-card')).toContainText(contact)
    await reader.locator('.community-post-card .favorite-button').click()
    await expect(reader.locator('.favorite-button')).toHaveAttribute('aria-pressed', 'true')
    const like = button(reader, '点赞')
    for (const value of ['true', 'false']) {
      await like.click()
      await expect(like).toHaveAttribute('aria-pressed', value)
    }
    await member.setViewportSize({ width: 360, height: 300 })
    const images = []
    member.on('request', (r) => {
      if (r.url() === image) images.push(r)
    })
    await member.goto(web + '/community?school=east')
    const thumb = member.locator('.community-thumb').first()
    await expect(thumb).toBeAttached()
    await expect(thumb).not.toBeInViewport()
    expect(images).toHaveLength(0)
    await thumb.scrollIntoViewIfNeeded()
    await expect(thumb.locator('img')).toHaveAttribute('src', /^blob:/)
    expect(images).toHaveLength(1)
    await thumb.click()
    await expect(member.locator('.lightbox')).toBeVisible()
    await member.keyboard.press('Escape')
    await member.setViewportSize({ width: 360, height: 800 })
    await changeLanguage(member, 'ar-EG')
    await expect(member.locator('.community-thumb img').first()).toBeVisible()
    await expect(member.locator('.tabbar a')).toHaveCount(5)
    await noOverflow(member)
    await changeLanguage(member, 'zh-CN')
    await expect(thumb.locator('img')).toBeVisible()
    const blob = await thumb.locator('img').getAttribute('src')
    await signOutWeb(member)
    await expect(member.locator('.community-thumb img')).toHaveCount(0)
    expect(
      await member.evaluate(async (src) => {
        const img = new Image()
        img.src = src
        return img.decode().then(
          () => true,
          () => false,
        )
      }, blob),
    ).toBe(false)
    await member.setViewportSize({ width: 1280, height: 800 })
    await login(member, 'member')
    await member.goto(detailPath)
    const status = response(member, 'PATCH', endpoint + '/mutual-aid-status')
    await chooseOption(member, field(member, 'aid-status'), '进行中')
    expect(await (await status).json()).toMatchObject({ state: 'published' })
    await expect(field(member, 'aid-status')).toHaveText('进行中')
    const completed = response(member, 'PATCH', endpoint + '/mutual-aid-status')
    await chooseOption(member, field(member, 'aid-status'), '已完成')
    expect((await completed).status()).toBe(200)
    await expect(field(member, 'aid-status')).toHaveText('已完成')
    await expect(member.locator('.community-post-card')).toContainText(contact)
    await reader.reload()
    await expect(reader.locator('.community-post-card')).toContainText('已完成')
    await expect(reader.locator('.community-post-card')).not.toContainText(contact)
    await button(member, '编辑帖子').click()
    await field(composer, 'post-body').fill('Updated request')
    const edited = response(member, 'PATCH', endpoint)
    await button(composer, '提交').click()
    const pending = await (await edited).json()
    expect(pending.state).toBe('pending')
    await expect(member).toHaveURL(web + '/me/posts')
    expect((await reader.request.get(image)).status()).toBe(404)
    await approve(pending)
    await policy('published', 1)
    await member.goto(detailPath)
    const comments = member.locator('#comments')
    async function comment(text, anon) {
      await field(comments, 'comment-body').fill(text)
      await field(comments, 'comment-anonymous').setChecked(anon)
      const result = response(member, 'POST', endpoint + '/comments')
      await button(comments, '提交').click()
      const entry = await (await result).json()
      expect(entry.state).toBe('published')
      await expect(comments).toContainText(text)
      return entry
    }
    const first = await comment('First anonymous message', true)
    await expect(comments.locator('article').first()).toContainText('楼主')
    await button(comments, '回复').click()
    await comment('Signed answer', false)
    await expect(comments.locator('.child')).not.toContainText('楼主')
    for (let n = 3; n <= 21; n++)
      await writeFixture(member, web, 'post', endpoint + '/comments', {
        body: 'Comment ' + n,
        anonymous: true,
        parent_id: first.id,
      })
    await member.reload()
    await expect(comments.locator('article')).toHaveCount(20)
    const next = response(member, 'GET', endpoint + '/comments')
    await button(comments, '加载更多').click()
    expect(new URL((await next).url()).searchParams.get('cursor')).toBeTruthy()
    await expect(comments.locator('.child')).toHaveCount(20)
    await expect(comments.locator('.child').last()).toContainText('Comment 21')
    const labels = await comments.locator('article bdi').allTextContents()
    expect(new Set(labels).size).toBe(21)
    const role = await write('roles', {
      code: 'community_operator',
      permissions: ['community.moderate'],
    })
    binding = await write('bindings', {
      username: 'member',
      role_id: role.id,
      school: 'east',
      campus: '*',
      module: 'community',
      group_id: '*',
    })
    scopedBinding = await write('bindings', {
      username: 'member',
      role_id: role.id,
      school: 'west',
      campus: 'north',
      module: 'community',
      group_id: '*',
    })
    await operator.goto(admin + '/community?school=east')
    await login(operator, 'member')
    expect((await (await operator.request.get(admin + session)).json()).permissions).toEqual([
      'community.moderate',
    ])
    const campus = operator.getByPlaceholder('校区', { exact: true })
    await campus.fill('main')
    const scoped = operator.waitForResponse((r) => {
      const url = new URL(r.url())
      return url.pathname.endsWith('/admin/community/posts') && url.searchParams.get('school') === 'west'
    })
    await switchSchool(operator, 'west')
    const west = await scoped
    expect(west.status()).toBe(200)
    expect(new URL(west.url()).searchParams.get('campus')).toBe('north')
    await expect(campus).toBeDisabled()
    await expect(campus).toHaveValue('north')
    await switchSchool(operator, 'east')
    await expect(campus).toBeEnabled()
    await expect(campus).toHaveValue('')
    const row = operator.locator('tr[data-row-key="' + post.id + '"]')
    const drawer = operator.locator('.ant-drawer-content')
    async function manage(label) {
      await button(row, '管理').click()
      await expect(button(drawer, '查看匿名作者')).toHaveCount(0)
      if (label === '置顶') {
        const managed = response(
          operator,
          'GET',
          'admin/community/managed/' + post.id + '/images/' + asset + '/preview',
        )
        await drawer.getByRole('button', { name: /预览/ }).click()
        expect((await managed).status()).toBe(200)
        await expect(operator.locator('.ant-modal img')).toHaveAttribute('src', /^blob:/)
        await operator.locator('.ant-modal-close').click()
        expect((await operator.request.get(admin + '/api/v1/' + preview)).status()).toBe(403)
      }
      await expect(button(drawer, label)).toBeDisabled()
      await field(drawer, 'reason').fill('Check community access')
      const result = response(operator, 'POST', queue + '/moderate')
      await button(drawer, label).click()
      const res = await result
      expect(res.status()).toBe(200)
      expect(res.request().headers()['idempotency-key']).toBeTruthy()
      await expect(drawer).not.toBeVisible()
    }
    // Direct comment management and an appeal only visible to its author.
    await operator.getByRole('tab', { name: '评论' }).click()
    const commentRow = operator.locator('tr[data-row-key="' + first.id + '"]')
    await button(commentRow, '管理').click()
    await expect(button(drawer, '置顶')).toHaveCount(0)
    await field(drawer, 'reason').fill('Investigate a comment')
    const hiddenComment = response(
      operator,
      'POST',
      'admin/community/comments/' + first.id + '/moderate',
    )
    await button(drawer, '隐藏内容').click()
    expect((await hiddenComment).status()).toBe(200)
    await expect(drawer).not.toBeVisible()
    await member.reload()
    const mine = comments.locator('article').filter({ hasText: 'First anonymous message' })
    await button(mine, '申诉').click()
    const appeal = member.getByRole('dialog')
    await appeal.locator('textarea').fill('Review the hidden comment')
    const submitted = response(member, 'POST', 'community/comments/' + first.id + '/requests')
    await button(appeal, '提交').click()
    expect((await submitted).status()).toBe(200)
    await operator.getByRole('tab', { name: '帖子' }).click()
    await manage('置顶')
    await manage('锁定')
    await member.reload()
    await expect(field(comments, 'comment-body')).toBeDisabled()
    await manage('解锁')
    await manage('隐藏内容')
    expect((await member.request.get(image)).status()).toBe(404)
    await manage('恢复公开')
    expect((await member.request.get(image)).status()).toBe(200)
    await reader.reload()
    await button(reader.locator('.community-post-card'), '举报').click()
    const dialog = reader.getByRole('dialog')
    await dialog.locator('textarea').fill('Synthetic moderation report')
    const report = response(reader, 'POST', endpoint + '/requests')
    await button(dialog, '提交').click()
    expect((await report).status()).toBe(200)
    await manage('隐藏内容')
    expect((await reader.request.get(image)).status()).toBe(404)
    const favorites = response(reader, 'GET', 'favorites/items')
    await reader.goto(web + '/me/favorites?kind=post')
    expect((await (await favorites).json()).items[0]).toMatchObject({
      available: false,
      title_snapshot: title,
    })
    const unavailable = reader.locator('.favorites article').filter({ hasText: title })
    await expect(unavailable).toContainText('内容已不可用')
    const checked = reader.waitForResponse((r) => r.url().endsWith('/refresh'))
    await button(unavailable, '刷新').click()
    expect(await (await checked).json()).toMatchObject({ available: false, title_snapshot: title })
    await button(unavailable, '取消收藏').click()
    await expect(unavailable).toHaveCount(0)
    await member.goto(web + '/me/posts')
    await button(member.locator('article').filter({ hasText: title }), '申诉').click()
    await appeal.locator('textarea').fill('Review the post')
    const appealPost = response(member, 'POST', endpoint + '/requests')
    await button(appeal, '提交').click()
    expect((await appealPost).status()).toBe(200)
    expect(errors).toEqual([])
  } finally {
    for (const grant of [scopedBinding, binding]) {
      if (grant) await writeFixture(page, admin, 'delete', 'admin/bindings/' + grant.id, {}, 204)
    }
    await Promise.all([member.close(), reader.close(), operator.close()])
  }
})

test('M3b • linked filters survive reload and authors can rescue unavailable posts', async ({
  page,
  browser,
}) => {
  test.setTimeout(50000)
  const author = await browser.newPage()
  const reader = await browser.newPage()
  const courses = 'admin/schools/east/courses'
  const title = 'Stargazing field notes'
  const unavailable = '关联内容已不可用'
  const uuid = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i
  try {
    await page.goto(admin + '/community?school=east')
    await login(page, 'admin')
    const course = await writeFixture(page, admin, 'post', courses, { name: 'Observational astronomy' })
    for (const [tab, user] of [
      [author, 'member'],
      [reader, 'admin'],
    ]) {
      await tab.goto(web + '/courses?school=east')
      await login(tab, user)
      await acceptTermsIfRequired(tab)
    }
    const post = await writeFixture(author, web, 'post', 'schools/east/community/posts', {
      zone: 'square',
      channel: 'course',
      title,
      body: 'Bring a telescope',
      linked_kind: 'course',
      linked_id: course.id,
    })
    expect(post.state).toBe('published')
    const endpoint = 'community/posts/' + post.short_code
    const detail = web + '/' + endpoint
    const cards = reader.locator('.community-post-card')
    for (const query of ['linked_id=bad&linked_kind=bogus', 'linked_id=bad']) {
      const feed = response(reader, 'GET', 'schools/east/community/posts')
      await reader.goto(web + '/community?' + query)
      const result = await feed
      expect(result.status()).toBe(200)
      const params = new URL(result.url()).searchParams
      expect(params.has('linked_kind')).toBe(false)
      expect(params.has('linked_id')).toBe(false)
      await expect(cards.filter({ hasText: title })).toBeVisible()
      await expect(field(reader, 'linked-id')).toHaveCount(0)
      await expect(reader.locator('body')).not.toContainText('search.kinds.bogus')
    }
    async function reloadFilter(kind, id, label) {
      await reader.goto(web + '/community?linked_kind=' + kind + '&linked_id=' + id)
      await reader.reload()
      await expect(field(reader, 'linked-id')).toHaveText(label)
      await expect(reader.locator('body')).not.toContainText(uuid)
    }
    for (const kind of ['teacher', 'resource']) {
      const list = await reader.request.get(web + '/api/v1/schools/east/' + kind + 's?limit=1')
      const [target] = (await list.json()).items
      await reloadFilter(kind, target.id, target.name ?? target.version.title)
    }
    await reloadFilter('course', course.id, course.name)
    await expect(cards.locator('a[href="/courses/' + course.short_code + '"]')).toContainText(course.name)
    await writeFixture(page, admin, 'patch', courses + '/' + course.id, {
      revision: course.revision,
      status: 'inactive',
    })
    await reader.goto(detail)
    await expect(reader.getByText(unavailable, { exact: false })).toBeVisible()
    await expect(reader.locator('body')).not.toContainText(title)
    await page.reload()
    const adminRow = page.locator('tr[data-row-key="' + post.id + '"]')
    await expect(adminRow).toContainText(title)
    await expect(adminRow).toContainText(unavailable)
    await author.goto(detail)
    await expect(author.locator('.notice-warning')).toContainText(unavailable)
    await expect(button(author, '编辑帖子')).toBeVisible()
    await expect(button(author, '撤回')).toBeVisible()
    await expect(button(author, '点赞')).toBeDisabled()
    await expect(author.locator('#comments')).toHaveCount(0)
    await author.goto(web + '/me/posts')
    const row = author.locator('article').filter({ hasText: title })
    await expect(row.locator('.tag-warning')).toContainText(unavailable)
    await expect(button(row, '撤回')).toBeVisible()
    await button(row, '编辑帖子').click()
    const composer = author.locator('.d-drawer')
    await expect(field(composer, 'linked-id')).toHaveText(course.name)
    await chooseOption(author, field(composer, 'linked-kind'), '不指定')
    const saved = response(author, 'PATCH', endpoint)
    await button(composer, '提交').click()
    const result = await saved
    expect(result.status()).toBe(200)
    expect((await result.json()).state).toBe('published')
    await expect(row.locator('.tag-warning')).toHaveCount(0)
    const recovered = response(reader, 'GET', endpoint)
    await reader.reload()
    const restored = await (await recovered).json()
    expect(restored.title).toBe(title)
    for (const key of ['unavailable_reason', 'linked_kind', 'linked_id', 'linked_title'])
      expect(restored).not.toHaveProperty(key)
    await expect(cards).toContainText('Bring a telescope')
    await reader.goto(web + '/community?school=east&q=Stargazng')
    await expect(cards.filter({ hasText: title })).toBeVisible()
  } finally {
    await Promise.all([author.close(), reader.close()])
  }
})

const inboxPath = '/me/notifications'
const bell = (page) => page.locator('.nav-tools a[href="' + inboxPath + '"]')
const badge = (page) => bell(page).locator('.d-unread')
const notificationRows = (page) => page.locator('.notification-row')
const notificationPoll = { intervals: [50, 100, 200, 400], timeout: 10000 }
async function noticeLogin(page, user) {
  await page.goto(web + '/courses')
  await login(page, user, 'demo-member')
  await expect(page.locator('.consent-gate')).toBeVisible()
  await expect(bell(page)).toHaveCount(0)
  const initial = response(page, 'GET', 'notifications/unread-count')
  await acceptTermsIfRequired(page)
  expect((await initial).status()).toBe(200)
  await expect(bell(page)).toBeVisible()
}
async function noticePost(page, title) {
  const post = await writeFixture(page, web, 'post', 'schools/east/community/posts', {
    zone: 'square',
    channel: 'campus',
    title,
    body: 'Synthetic campus post for notifications',
  })
  expect(post.state).toBe('published')
  return 'community/posts/' + post.short_code
}
async function notices(page) {
  const list = await page.request.get(web + '/api/v1/notifications')
  expect(list.status()).toBe(200)
  expect(list.headers()['cache-control']).toContain('no-store')
  return (await list.json()).items
}
function trackUnreadRequests(page) {
  const requests = []
  page.on('request', (r) => {
    if (r.url().endsWith('/notifications/unread-count')) requests.push(r.url())
  })
  return requests
}

test('M3c • River aggregation, deduplication, live bell and immediate read receipts', async ({
  page,
  browser,
}) => {
  test.setTimeout(45000)
  const peer = await browser.newPage()
  try {
    // Advance only the browser refresh interval. River and PostgreSQL run on real time.
    await page.clock.install()
    await Promise.all([noticeLogin(page, 'notice_author'), noticeLogin(peer, 'notice_peer')])
    const title = 'Campus observatory trip'
    const post = await noticePost(page, title)
    await expect(badge(page)).toHaveCount(0)
    for (const method of ['put', 'delete', 'put'])
      await writeFixture(peer, web, method, post + '/like')
    for (const body of ['Which evening?', 'Can I bring a friend?'])
      await writeFixture(peer, web, 'post', post + '/comments', { body, anonymous: true })
    await expect
      .poll(
        async () => (await notices(page)).map((item) => [item.title_key, item.actor_count]).sort(),
        notificationPoll,
      )
      .toEqual([
        ['interaction.like', 1],
        ['interaction.reply', 2],
      ])

    const refreshed = response(page, 'GET', 'notifications/unread-count')
    await page.clock.fastForward(61000)
    expect(await (await refreshed).json()).toEqual({
      count: 2,
      latest_updated_at: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T/),
      by_box: { interaction: 2, review: 0, system: 0 },
    })
    await expect(badge(page)).toHaveText('2')
    await expect(bell(page)).toHaveAccessibleName('通知中心，2 条未读')
    await bell(page).click()
    await expect(page).toHaveURL(web + inboxPath)
    const rows = notificationRows(page)
    await expect(rows).toHaveCount(2)
    await expect(page.locator('.d-chip .num')).toHaveText(['2', '2'])
    const reply = rows.filter({ hasText: '新评论或回复' })
    await expect(reply).toContainText('共 2 次互动')
    await expect(reply).toContainText(title)
    await expect(reply).not.toContainText('notice_peer')

    // A delivery into the same unread aggregate changes neither badge.
    await writeFixture(peer, web, 'post', post + '/comments', {
      body: 'Where should we meet?',
      anonymous: true,
    })
    await expect
      .poll(
        async () =>
          (await notices(page)).find((item) => item.title_key === 'interaction.reply')?.actor_count,
        notificationPoll,
      )
      .toBe(3)
    const aggregate = response(page, 'GET', 'notifications/unread-count')
    await page.clock.fastForward(61000)
    expect((await (await aggregate).json()).count).toBe(2)
    await expect(reply).toContainText('共 3 次互动')
    await expect(page.locator('.d-chip .num')).toHaveText(['2', '2'])

    const requests = trackUnreadRequests(page)
    const read = page.waitForResponse(
      (r) => r.url().endsWith('/read') && r.request().method() === 'POST',
    )
    await reply.locator('.note').click()
    const receipt = await read
    expect(receipt.request().headers()['idempotency-key']).toBeTruthy()
    expect((await receipt.json()).count).toBe(1)
    await expect(page).toHaveURL(web + '/' + post)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(title)
    await expect(badge(page)).toHaveText('1')
    expect(requests).toEqual([])

    await page.getByTestId('account').click()
    await page.getByRole('menuitem', { name: '通知中心' }).click()
    await page.locator('.d-chip').filter({ hasText: '互动' }).click()
    await field(page, 'unread_only').check()
    await expect(page).toHaveURL(web + inboxPath + '?box=interaction&unread_only=true')
    await expect(rows).toHaveCount(1)
    await expect(rows).toContainText('有人赞了你的内容')
    await button(rows, '标为已读').click()
    await expect(page.getByText('没有未读通知')).toBeVisible()
    await expect(badge(page)).toHaveCount(0)
    await expect(button(page, '全部标为已读')).toBeDisabled()
    expect(requests).toEqual([])
  } finally {
    await peer.close()
  }
})

test('M3c • preference conflicts, moderation privacy, role notices and author recovery', async ({
  page,
  browser,
}) => {
  test.setTimeout(55000)
  const owner = await browser.newPage()
  const reporter = await browser.newPage()
  let grant
  try {
    await page.goto(admin)
    await login(page, 'admin')
    await owner.clock.install()
    await Promise.all([
      noticeLogin(owner, 'notice_owner'),
      noticeLogin(reporter, 'notice_reporter'),
    ])
    const title = 'Restricted night seminar'
    const post = await noticePost(owner, title)
    await bell(owner).click()
    await button(owner, '通知设置').click()
    const sheet = owner.getByRole('dialog')
    const reply = field(sheet, 'reply_enabled')
    const like = field(sheet, 'like_enabled')
    await expect(reply).toBeChecked()
    await expect(like).toBeChecked()
    await reply.uncheck()
    const preferences = 'notifications/preferences'
    await writeFixture(owner, web, 'put', preferences, {
      expected_revision: 0,
      like_enabled: false,
      reply_enabled: true,
    })
    const conflict = response(owner, 'PUT', preferences)
    const latest = response(owner, 'GET', preferences)
    await button(sheet, '保存设置').click()
    expect((await conflict).status()).toBe(409)
    expect((await (await latest).json()).revision).toBe(1)
    await expect(sheet.getByRole('alert')).toContainText('已加载最新设置')
    await expect(reply).toBeChecked()
    await expect(like).not.toBeChecked()
    await reply.uncheck()
    await expect(sheet.getByRole('alert')).toHaveCount(0)
    await like.check()
    const saved = response(owner, 'PUT', preferences)
    await button(sheet, '保存设置').click()
    expect(await (await saved).json()).toEqual({
      revision: 2,
      reply_enabled: false,
      like_enabled: true,
    })
    await expect(sheet).not.toBeVisible()

    await writeFixture(reporter, web, 'post', post + '/comments', { body: 'Muted comment' })
    await writeFixture(reporter, web, 'put', post + '/like')
    const report = await writeFixture(reporter, web, 'post', post + '/requests', {
      kind: 'report',
      category: 'spam',
      reason: 'Check this post',
    })
    await writeFixture(
      page,
      admin,
      'post',
      'admin/moderation/tasks/' + report.task_id + '/decisions',
      {
        expected_revision: 1,
        action: 'hide',
      },
    )
    const role = await writeFixture(page, admin, 'post', 'admin/roles', {
      code: 'notice_reader',
      permissions: ['catalog.read'],
    })
    grant = await writeFixture(page, admin, 'post', 'admin/bindings', {
      role_id: role.id,
      username: 'notice_owner',
      school: 'east',
      campus: '*',
      module: 'catalog',
      group_id: '*',
    })
    await expect
      .poll(async () => (await notices(owner)).map((n) => n.title_key).sort(), notificationPoll)
      .toEqual(['content.hidden', 'interaction.like', 'system.role_granted'])
    await expect
      .poll(() => notices(reporter), notificationPoll)
      .toMatchObject([
        {
          title_key: 'report.resolved',
          target_status: 'unavailable',
          target_title: '',
          target_code: '',
        },
      ])
    const hidden = (await notices(owner)).find((n) => n.title_key === 'content.hidden')
    expect(hidden).toMatchObject({
      target_status: 'owner_only',
      target_title: title,
      reason_code: 'spam',
    })
    await owner.clock.fastForward(61000)
    await expect(badge(owner)).toHaveText('3')
    const rows = notificationRows(owner)
    const system = rows.filter({ hasText: '新角色' })
    for (const code of ['notice_reader', 'east', 'catalog'])
      await expect(system).toContainText(code)
    const requests = trackUnreadRequests(owner)
    await owner.locator('.d-chip').filter({ hasText: '系统' }).click()
    await expect(rows).toHaveCount(1)
    const readAll = response(owner, 'POST', 'notifications/read-all')
    await button(owner, '全部标为已读').click()
    const receipt = await readAll
    expect(receipt.request().headers()['idempotency-key']).toBeTruthy()
    expect(await receipt.json()).toEqual({
      count: 2,
      latest_updated_at: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T/),
      by_box: { interaction: 1, review: 1, system: 0 },
    })
    await expect(badge(owner)).toHaveText('2')
    await expect(button(owner, '全部标为已读')).toBeDisabled()
    await owner.locator('.d-chip').filter({ hasText: '互动' }).click()
    await expect(rows).toHaveCount(1)
    await expect(rows).toContainText('有人赞了你的内容')
    await button(rows, '删除通知').click()
    await expect(badge(owner)).toHaveText('1')
    await expect(rows).toHaveCount(0)
    await owner.locator('.d-chip').filter({ hasText: '审核' }).click()
    await expect(rows).toContainText('仅作者可见')
    await expect(rows).toContainText('广告垃圾')
    await expect(rows).toContainText(title)
    await rows.locator('.note').click()
    await expect(owner).toHaveURL(web + '/me/posts')
    await expect(button(owner.locator('article').filter({ hasText: title }), '申诉')).toBeVisible()
    await expect(badge(owner)).toHaveCount(0)
    expect(requests).toEqual([])
    expect((await notices(owner)).map((n) => n.title_key).sort()).toEqual([
      'content.hidden',
      'system.role_granted',
    ])

    const inbox = response(reporter, 'GET', 'notifications')
    await reporter.goto(web + inboxPath)
    expect(await (await inbox).text()).not.toContain(title)
    const resolved = notificationRows(reporter)
    await expect(resolved).toContainText('你的举报已处理')
    await expect(resolved).toContainText('相关内容已无法查看')
    await expect(reporter.locator('body')).not.toContainText(title)
    await expect(badge(reporter)).toHaveText('1')
    await resolved.locator('.note').click()
    await expect(resolved.locator('.dot')).toHaveCount(0)
    await expect(badge(reporter)).toHaveCount(0)
    await expect(reporter).toHaveURL(web + inboxPath)
    await expect(resolved).toBeVisible()
  } finally {
    if (grant) await writeFixture(page, admin, 'delete', 'admin/bindings/' + grant.id, {}, 204)
    await Promise.all([owner.close(), reporter.close()])
  }
})

test('M3c • a fresh inbox reconciles a zero badge and opens a hidden comment for appeal', async ({
  page,
  browser,
}) => {
  const author = await browser.newPage()
  try {
    await page.goto(admin)
    await login(page, 'admin')
    await noticeLogin(author, 'notice_comment')
    await author.locator('.nav-links a[href="/campus"]').click()
    await expect(author).toHaveURL(web + '/campus')
    await expect(badge(author)).toHaveCount(0)
    const requests = trackUnreadRequests(author)
    const post = await noticePost(author, 'Comment appeal')
    const body = 'A moderated comment'
    const comment = await writeFixture(author, web, 'post', post + '/comments', { body })
    await writeFixture(page, admin, 'post', 'admin/community/comments/' + comment.id + '/moderate', {
      action: 'hide',
      expected_revision: 1,
    })
    await expect.poll(() => notices(author), notificationPoll).toMatchObject([
      { title_key: 'content.hidden', target_status: 'owner_only', target_kind: 'community_comment' },
    ])
    expect(requests).toEqual([])
    await bell(author).click()
    const rows = notificationRows(author)
    await expect(rows).toContainText('Comment appeal')
    await expect(button(author, '全部标为已读')).toBeEnabled()
    await expect(badge(author)).toHaveText('1')
    await expect(author.locator('.d-chip .num')).toHaveText(['1', '1'])
    await expect(author.locator('.d-chip .num').last()).toHaveAttribute('aria-label', '1 条未读')
    expect(requests).toHaveLength(1)
    await rows.locator('.note').click()
    await expect(author).toHaveURL(web + '/' + post + '#comments')
    await expect(badge(author)).toHaveCount(0)
    const moderated = author.locator('#comments article').filter({ hasText: body })
    await button(moderated, '申诉').click()
    const dialog = author.getByRole('dialog')
    await dialog.locator('textarea').fill('Please review this comment')
    const appealed = response(author, 'POST', 'community/comments/' + comment.id + '/requests')
    await button(dialog, '提交').click()
    expect((await appealed).status()).toBe(200)
    expect(requests).toHaveLength(1)
  } finally {
    await author.close()
  }
})

test('M3c • retention, signed cursor, Arabic mobile inbox and shared computer logout', async ({
  page,
  browser,
}) => {
  test.setTimeout(45000)
  const reader = await browser.newPage({ viewport: { width: 360, height: 780 } })
  try {
    await noticeLogin(reader, 'notice_history')
    await expect(badge(reader)).toHaveText('99+')
    await expect(bell(reader)).toHaveAccessibleName('通知中心，101 条未读')
    await bell(reader).click()
    const rows = notificationRows(reader)
    await expect(rows).toHaveCount(20)
    const more = response(reader, 'GET', 'notifications')
    await button(reader, '加载更多').click()
    const params = new URL((await more).url()).searchParams
    expect(params.get('cursor')).toBeTruthy()
    expect(params.get('limit')).toBe('20')
    await expect(rows).toHaveCount(40)
    await changeLanguage(reader, 'ar-EG')
    await expect(reader.locator('html')).toHaveAttribute('dir', 'rtl')
    await expect(rows.first()).toContainText('تم إلغاء طلب إغلاق حسابك')
    await expect(reader.locator('.tabbar a')).toHaveCount(5)
    await expect(reader.locator('.nav-tools .bar-setting')).toHaveCount(2)
    await noOverflow(reader)
    await button(reader, 'إعدادات الإشعارات').click()
    await expect(reader.getByRole('dialog').getByRole('switch')).toHaveCount(2)
    await noOverflow(reader)
    await reader.keyboard.press('Escape')
    await expect(reader.getByRole('dialog')).not.toBeVisible()
    await changeLanguage(reader, 'zh-CN')

    await page.goto(admin)
    await login(page, 'admin')
    await expect(page.locator('.policy-card')).toHaveCount(18)
    const key = 'notifications.unread_retention_days'
    const card = page.getByTestId(key)
    await card.getByRole('spinbutton').fill('1')
    await page.getByTestId('policy-save-' + key).click()
    const modal = page.getByTestId('policy-diff-modal')
    await field(modal, 'reason').fill('Expire historical inbox fixtures')
    const saved = response(page, 'PUT', 'admin/policies/' + key)
    await button(modal, '确认提交').click()
    expect((await saved).status()).toBe(200)
    await expect(card.getByText('已保存', { exact: true })).toBeVisible()
    // The old page still shows rows which expired while it was open.
    const expired = reader.waitForResponse(
      (r) => r.url().endsWith('/read') && r.request().method() === 'POST',
    )
    await button(rows.last(), '标为已读').click()
    expect((await expired).status()).toBe(404)
    await expect(rows).toHaveCount(1)
    await expect(badge(reader)).toHaveText('1')
    await expect(reader.locator('.notice-error')).toBeVisible()
    await field(reader, 'unread_only').check()
    await expect(reader.locator('.notice-error')).toHaveCount(0)
    await field(reader, 'unread_only').uncheck()

    await signOutWeb(reader)
    await expect(bell(reader)).toHaveCount(0)
    await expect(rows).toHaveCount(0)
    expect(await reader.evaluate(() => window.sessionCached())).toBe(false)
    await login(reader, 'notice_empty', 'demo-member')
    await expect(reader.locator('.consent-gate')).toBeVisible()
    await expect(bell(reader)).toHaveCount(0)
    await reader.getByRole('checkbox').check()
    await button(reader, '同意并继续').click()
    await expect(bell(reader)).toHaveAccessibleName('通知中心')
    await expect(badge(reader)).toHaveCount(0)
    await expect(reader.getByText('暂无通知')).toBeVisible()
  } finally {
    await reader.close()
  }
})
