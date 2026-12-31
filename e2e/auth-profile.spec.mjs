import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  addPermission,
  admin,
  adminLanguage,
  bind,
  button,
  changeLanguage,
  choose,
  chooseOption,
  csrfCookie,
  expandAdminMenu,
  field,
  filterBy,
  login,
  noOverflow,
  response,
  revoke,
  session,
  switchSchool,
  web,
  webTheme,
  writeFixture,
} from './helpers.mjs'

test('Web • all languages, RTL layout, strong validators and real 304', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 810 })
  await page.goto(web)
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN')
  await expect(page.locator('.nav-bar')).toBeVisible()
  await expect(page.locator('.tabbar')).toHaveCount(0)
  await expect(page.locator('.lp-tile')).toHaveCount(4)
  await expect(page.locator('.lp-tile').first()).toBeVisible()
  await expect(page.locator('.lp-name')).toBeVisible()
  await expect(page.locator('[aria-labelledby="portal-campus"] .lp-point')).toHaveCount(4)
  await expect(page.locator('.nav-tools .bar-setting')).toHaveCount(2)
  await expect(page.locator('.nav-tools .bar-setting:visible')).toHaveCount(0)
  await expect(page.locator('.footer-settings')).toBeVisible()
  await expect(webTheme(page)).toBeVisible()
  await expect(page.locator('.footer-settings .locale')).toBeVisible()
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
  await expect(page.locator('.sheet')).toBeVisible()
  await expect(page.locator('.login button[type=submit]')).toBeVisible()
  await page.locator('[name=username]').fill('member')
  await page.locator('[name=password]').fill('invalid')
  await page.locator('button[type=submit]').click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.locator('.lp-tile')).toHaveCount(4)
  await login(page, 'member')
  await page.getByTestId('account').click()
  await expect(page.getByRole('menu')).toContainText('Demo member')
  await expect(page.getByRole('menu')).toContainText('@member')
  await expect(page.getByRole('menuitem', { name: '公开主页' })).toHaveAttribute('href', '/@member')
  const cookies = await page.context().cookies()
  const token = cookies.find((c) => c.name === 'stuhelper_session')
  expect(token.httpOnly).toBe(true)
  expect((await csrfCookie(page)).httpOnly).toBe(false)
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

const touchTest = test.extend({ hasTouch: true })
touchTest('Web • OIDC code flow, consent, private and public profile, closure', async ({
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
  await expect(page.getByText(/v2026-01/).first()).toBeVisible()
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
  await page.getByTestId('account').click()
  await page.locator('.menu a[href="/me"]').click()
  await expect(page).toHaveURL(web + '/me')
  await page.locator('.profile-head a[href="/me/profile"]').click()
  await expect(field(page, 'username')).toHaveValue('alice_stu')
  const initial = await (await page.request.get(web + '/api/v1/profile/me')).json()
  expect(initial.profile_revision).toEqual(expect.any(Number))
  const remote = await writeFixture(page, web, 'patch', 'profile/me', {
    expected_revision: initial.profile_revision, bio: 'Changed on another device',
  })
  expect(remote.profile_revision).toBeGreaterThan(initial.profile_revision)
  // The first name is available. Only the stale revision can cause this conflict.
  await field(page, 'username').fill('alice_other')
  const stale = response(page, 'PATCH', 'profile/me')
  const reload = response(page, 'GET', 'profile/me')
  await button(page, 'Save').click()
  const rejected = await stale
  expect(rejected.status()).toBe(409)
  expect(await (await reload).json()).toMatchObject({ profile_revision: remote.profile_revision })
  await expect(page.getByRole('alert')).toContainText('Data changed')
  await expect(field(page, 'bio')).toHaveValue(remote.bio)
  await expect(field(page, 'username')).toHaveValue('alice_other')
  await field(page, 'username').fill('member')
  const conflict = response(page, 'PATCH', 'profile/me')
  await button(page, 'Save').click()
  const duplicate = await conflict
  expect(duplicate.status()).toBe(409)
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
  const savedProfile = response(page, 'PATCH', 'profile/me')
  await button(page, 'Save').click()
  const saved = await savedProfile
  expect(saved.status()).toBe(200)
  const latest = await saved.json()
  expect(latest.profile_revision).toBeGreaterThan(remote.profile_revision)
  await expect(page.getByRole('status')).toHaveText('Changes saved')
  await expect(page.locator('.me .card').first()).toBeVisible()
  await expect(page.locator('.check.switch').first()).toBeVisible()
  await expect(page.getByTestId('show_avatar')).toBeVisible()
  await expect(page.getByTestId('show_avatar')).toBeVisible()
  await field(page, 'bio').fill('Draft during visibility change')
  const privacy = response(page, 'PATCH', 'profile/me')
  await page.getByTestId('show_avatar').click()
  const visibility = await privacy
  const afterPrivacy = await visibility.json()
  expect(afterPrivacy.profile_revision).toBeGreaterThan(latest.profile_revision)
  expect(afterPrivacy).toMatchObject({
    bio: 'Field notes',
    privacy_settings: { show_avatar: false, show_school: true, show_bio: true },
  })
  await expect(page.getByTestId('show_avatar')).toHaveAttribute('aria-checked', 'false')
  await expect(page.getByTestId('show_avatar')).toHaveAttribute('data-state', 'unchecked')
  await expect(field(page, 'bio')).toHaveValue('Draft during visibility change')
  await expect(page.locator('#privacy [role=status]')).toHaveCount(0)
  await field(page, 'bio').fill('Field notes')
  await expect(page.locator('#privacy [role=status]')).toHaveText('Changes saved')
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
      show_badge: true,
      show_department: true,
      show_grade: false,
      show_reviews: true,
      show_resources: true,
    })
    const uuid = /[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}/i
    expect(JSON.stringify(body)).not.toMatch(uuid)
    for (const text of ['@alice_stu', 'Alice A.', 'Field notes', 'East'])
      await expect(anonymous.locator('article')).toContainText(text)
    await expect(anonymous.locator('article img')).toHaveCount(0)
    expect(await anonymous.content()).not.toMatch(uuid)
    await changeLanguage(anonymous, 'ar-EG')
    await expect(anonymous.locator('article h1')).toHaveText('Alice A.')
    await expect(anonymous.locator('.avatar')).toBeVisible()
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
  // On phones the submenu overlaps its trigger. A mouse move between their
  // centers can dismiss the submenu before the click reaches the radio item.
  await page.getByTestId('account').tap()
  await page.getByRole('menuitem', { name: 'Appearance' }).tap()
  await page.getByRole('menuitemradio', { name: 'Dark', exact: true }).tap()
  await expect(page.locator('html')).toHaveClass(/dark/)
  await page.getByTestId('account').tap()
  await page.getByRole('menuitem', { name: 'Language' }).tap()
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
  await expect(page.getByText(/Last username change/)).toBeVisible()
  await field(page, 'username').fill('alice_third')
  const limited = response(page, 'PATCH', 'profile/me')
  await button(page, 'Save').click()
  expect((await limited).status()).toBe(429)
  await expect(page.getByRole('alert')).toContainText('You can’t change your username yet')
})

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

test('Admin • scoped roles, four dimensions, policy reasons and immediate revocation', async ({
  page,
  browser,
}) => {
  // This journey signs in three times and checks each permission change in a live session.
  test.setTimeout(120000)
  await page.goto(admin + '/roles?school=east')
  await expect(page.locator('a[href*="/auth/oidc/login"]')).toHaveAttribute(
    'href',
    '/api/v1/auth/oidc/login?return_to=%2Froles%3Fschool%3Deast',
  )
  await page.goto(admin + '/policies')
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
  await expect(nav.getByRole('link', { name: 'Policy Center' })).toBeVisible()
  await expandAdminMenu(page, 'Content moderation', 'Accounts and permissions')
  await expect(nav.getByRole('link', { name: 'Moderation queue' })).toHaveAttribute(
    'href',
    '/moderation/queue',
  )
  await expect(nav.getByRole('link', { name: 'Content management' })).toHaveAttribute(
    'href',
    '/moderation/content',
  )
  await expect(page.getByTestId('profile.username_change_cooldown_days')).toBeVisible()
  await expect(page.locator('.ant-layout-sider')).toBeVisible()
  await expect(page.locator('.ant-layout-header')).toBeVisible()
  await button(page, 'Toggle sidebar').click()
  await expect(button(page, 'Toggle sidebar')).toHaveAttribute('aria-expanded', 'false')
  await expect(page.locator('.ant-layout-sider strong')).toHaveCount(0)
  await button(page, 'Toggle sidebar').click()
  await expect(button(page, 'Toggle sidebar')).toHaveAttribute('aria-expanded', 'true')
  await expect(page.locator('.ant-layout-sider strong')).toBeVisible()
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
  await expect(palette.getByRole('option').filter({ hasText: '/bindings' })).toBeVisible()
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
  await expect(page).toHaveURL(admin + '/policies?school=east')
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
  expect(filterTops[0]).toBeLessThan(filterTops[1])
  expect(new Set(filterTops.slice(1)).size).toBe(1)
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
  await expandAdminMenu(page, 'Storage and auditing')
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
    await expect(member).toHaveURL(admin + '/policies?school=east')
    const key = 'reviews.default_moderation_mode'
    const card = member.getByTestId(key)
    await expect(card).toBeVisible()
    expect(reads).toEqual([[200, 'east', null]])
    await expandAdminMenu(member, 'Accounts and permissions')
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
    const missing = await writeFixture(member, admin, 'put', 'admin/policies/' + key, {
      school: 'east', value: 'pending', expected_revision: 0,
    }, 422)
    expect(missing).toMatchObject({ code: 'invalid' })
    await field(diff, 'reason').fill('Semester review')
    await writeFixture(page, admin, 'put', 'admin/policies/' + key, {
      school: 'east', value: 'flagged', expected_revision: 0,
    })
    const stale = response(member, 'PUT', 'admin/policies/' + key)
    await button(diff, 'Confirm update').click()
    expect((await stale).status()).toBe(409)
    await button(diff, 'Reload latest').click()
    await expect(diff.locator('code')).toHaveText(['Flag for review before publication', 'Pending'])
    await expect(field(diff, 'reason')).toHaveValue('Semester review')
    const update = response(member, 'PUT', 'admin/policies/' + key)
    await button(diff, 'Confirm update').click()
    expect((await update).status()).toBe(200)
    await expect(card.getByRole('status')).toHaveText('Policy saved')
    await member.reload()
    await expect(card).toContainText('Pending')
    await expandAdminMenu(member, 'Storage and auditing', 'Accounts and permissions')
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
      .locator('.ant-select-dropdown:visible .ant-select-item-option-content')
      .filter({ hasText: /东部示例学校 \(east\)/ })
      .click()
    await expect(member).toHaveURL(admin + '/policies?school=east')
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
  await expandAdminMenu(page, 'Storage and auditing')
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
  await button(page.getByTestId('audit_only'), 'Delete role').click()
  await button(page.getByRole('dialog'), 'Delete role').click()
  await expect(page.getByTestId('audit_only')).toHaveCount(0)
  await button(page.getByTestId('review_reader'), 'Delete role').click()
  await button(page.getByRole('dialog'), 'Delete role').click()
  await expect(page.getByTestId('review_reader')).toHaveCount(0)
  await page.getByTestId('school').hover()
  await page.getByTestId('school').locator('.ant-select-clear').click()
  await expect(page).toHaveURL(admin + '/roles')
  await page.setViewportSize({ width: 375, height: 810 })
  await expect(button(page, 'Toggle sidebar')).toHaveAttribute('aria-expanded', 'false')
  await button(page, 'Toggle sidebar').click()
  await expect(page.locator('.ant-drawer nav')).toBeVisible()
  await expandAdminMenu(page, 'Platform settings')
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
  await page.goto(admin + '/policies')
  await adminLanguage(page, 'en-US')
  await login(page, 'admin')
  await expect(page.getByTestId('reviews.default_moderation_mode')).toBeVisible()
  await page.getByTestId('account').click()
  try {
    await page.context().setOffline(true)
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page.locator('.policy-card')).toHaveCount(0)
    await expect(page.getByTestId('tabs')).toHaveCount(0)
    expect(await page.evaluate(() => window.sessionCached())).toBe(false)
    await expect(page.getByRole('alert')).toContainText('The server has not confirmed sign-out')
  } finally {
    await page.context().setOffline(false)
  }
  const retry = response(page, 'POST', 'auth/logout')
  await button(page, 'Retry sign out').click()
  expect((await retry).status()).toBe(204)
  await expect(page.getByRole('alert')).toHaveCount(0)
})
