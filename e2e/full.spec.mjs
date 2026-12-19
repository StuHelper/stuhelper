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
    await expect(page.locator('li')).toHaveCount(5)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  }
  await page.getByTestId('theme').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  const revalidation = page.waitForResponse(
    (r) => r.url().endsWith('/capabilities') && r.status() === 304,
  )
  await picker.selectOption('en-US')
  expect((await revalidation).request().headers()['if-none-match']).toMatch(/^"[0-9a-f]{64}"$/)
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.getByTestId('theme').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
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
  await expect(page.locator('li')).toHaveCount(5)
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
  await page.goto(web + '/profile')
  await languages(page).selectOption('en-US')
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
  await expect(page).toHaveURL(web + '/profile')
  await expect(page.getByText(/2026-01/)).toBeVisible()
  expect(profileRequests).toEqual([])
  const consent = response(page, 'POST', 'auth/consents')
  const sessionAfterConsent = response(page, 'GET', 'auth/session')
  await button(page, 'Agree and continue').click()
  expect((await consent).status()).toBe(200)
  expect(await (await sessionAfterConsent).json()).toMatchObject({
    username: 'alice_stu',
    consent_required: false,
  })
  await expect(field(page, 'username')).toHaveValue('alice_stu')
  expect(profileRequests).toEqual(['GET'])
  await field(page, 'username').fill('member')
  const conflict = response(page, 'PATCH', 'profile/me')
  await button(page, 'Save profile').click()
  expect((await conflict).status()).toBe(409)
  await expect(page.getByRole('alert')).toContainText('taken')
  await field(page, 'username').fill('alice_stu')
  await field(page, 'display_name').fill('Alice A.')
  await field(page, 'bio').fill('Field notes')
  await field(page, 'avatar_url').fill('https://example.org/new.png')
  await field(page, 'preferred_school').fill('East')
  await field(page, 'preferred_locale').selectOption('fr-FR')
  await button(page, 'Save profile').click()
  await expect(page.getByRole('status')).toHaveText('Profile saved')
  const privacy = response(page, 'PATCH', 'profile/me')
  await page.getByTestId('show_avatar').click()
  expect(await (await privacy).json()).toMatchObject({
    bio: 'Field notes',
    privacy_settings: { show_avatar: false, show_school: true, show_bio: true },
  })
  await expect(page.getByTestId('show_avatar')).toHaveAttribute('aria-checked', 'false')
  await expect(page.getByTestId('show_avatar')).toHaveAttribute('data-state', 'unchecked')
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
    await noOverflow(anonymous)
    await anonymous.goto(web + '/@unknown_stu')
    await expect(anonymous.getByRole('alert')).toContainText('404')
  } finally {
    await anonymous.close()
  }
  await page.getByRole('navigation').getByText('My profile').click()
  const closing = response(page, 'POST', 'profile/closure')
  await button(page, 'Request closure').click()
  const { closure_effective_at } = await (await closing).json()
  expect(Date.parse(closure_effective_at)).toBeGreaterThan(Date.now())
  const effective = await page.evaluate(
    (at) => new Date(at).toLocaleString('en-US'),
    closure_effective_at,
  )
  await expect(page.getByText(/Closure takes effect/)).toContainText(effective)
  const cancel = response(page, 'DELETE', 'profile/closure')
  await button(page, 'Cancel closure').click()
  expect((await cancel).status()).toBe(204)
  await expect(button(page, 'Request closure')).toBeEnabled()
  await page.setViewportSize({ width: 375, height: 810 })
  // Unsaved draft survives locale change, and privacy toggle status stays scoped to its own card.
  await field(page, 'bio').fill('Unsaved Arabic check')
  await languages(page).selectOption('ar-EG')
  await expect(field(page, 'display_name')).toHaveValue('Alice A.')
  await expect(field(page, 'bio')).toHaveValue('Unsaved Arabic check')
  await noOverflow(page)
  await languages(page).selectOption('en-US')
  await field(page, 'bio').fill('Field notes')
  // Verify rename cooldown (429) on the synthetic OIDC user without touching seeded admin.
  await field(page, 'username').fill('alice_next')
  await button(page, 'Save profile').click()
  await expect(page.getByText(/Last changed on/)).toBeVisible()
  await field(page, 'username').fill('alice_third')
  const limited = response(page, 'PATCH', 'profile/me')
  await button(page, 'Save profile').click()
  expect((await limited).status()).toBe(429)
  await expect(page.getByRole('alert')).toContainText('must wait')
})

async function switchSchool(page, school) {
  await field(page, 'school').fill(school)
  await button(page, 'Switch school').click()
  await expect(page).toHaveURL(new RegExp('school=' + school + '$'))
}
async function choose(page, container, label) {
  await container.locator('.ant-select-selector').click()
  await page.locator('.ant-select-item-option-content').filter({ hasText: label }).click()
}
async function filterBy(page, campus, module, group) {
  await field(page, 'campus').fill(campus)
  await field(page, 'module').fill(module)
  await field(page, 'group_id').fill(group)
  await button(page, 'Apply filters').click()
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
test('Admin • scoped roles, four dimensions, policy reasons and immediate revocation', async ({
  page,
  browser,
}) => {
  await page.goto(admin + '/roles?school=east')
  await expect(page.locator('a[href*="/auth/oidc/login"]')).toHaveAttribute(
    'href',
    '/api/v1/auth/oidc/login?return_to=%2Froles%3Fschool%3Deast',
  )
  await page.goto(admin)
  await expect(languages(page).locator('option')).toHaveCount(2)
  for (const [lang, label] of [
    ['en-US', 'Sign in'],
    ['zh-CN', '登录'],
    ['en-US', 'Sign in'],
  ]) {
    await languages(page).selectOption(lang)
    await expect(page.locator('h1')).toHaveText(label)
  }
  await login(page, 'admin')
  const nav = page.getByRole('navigation')
  const tabs = page.getByTestId('tabs')
  await expect(nav.getByRole('link')).toHaveCount(4)
  await button(page, 'Toggle sidebar').click()
  await expect(nav).toHaveCount(0)
  await button(page, 'Toggle sidebar').click()
  await languages(page).selectOption('zh-CN')
  await expect(nav.getByText('角色管理')).toBeVisible()
  await languages(page).selectOption('en-US')
  await page.getByTestId('theme').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  const cooldown = page.getByTestId('profile.username_change_cooldown_days')
  await expect(cooldown.locator('input[type=number]')).toHaveAttribute('min', '0')
  await expect(cooldown.locator('input[type=number]')).toHaveAttribute('max', '365')
  await expect
    .poll(() =>
      cooldown
        .locator('input[type=number]')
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
    await page.locator('input[value="' + permission + '"]').check()
  }
  const created = response(page, 'POST', 'admin/roles')
  await button(page, 'Save').click()
  expect((await created).status()).toBe(200)
  await expect(page.getByTestId('review_lead')).toBeVisible()
  await button(page, 'New role').click()
  await field(page, 'code').fill('reader')
  await page.locator('input[value="profiles.pii.read"]').check()
  await button(page, 'Save').click()
  await button(page.getByTestId('reader'), 'Edit').click()
  await field(page, 'code').fill('review_reader')
  await button(page, 'Save').click()
  await expect(page.getByTestId('review_reader')).toBeVisible()
  await switchSchool(page, 'east')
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
  await expect(field(page, 'school')).toHaveValue('east')
  await page.getByTestId('theme').click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await filterBy(page, 'north', 'reviews', 'g1')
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
  await revoke(page, row)
  await filterBy(page, '*', '*', '*')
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
    await languages(member).selectOption('en-US')
    const reads = []
    member.on('response', (r) => {
      if (r.url().endsWith('/admin/policies'))
        reads.push([r.status(), r.request().headers()['x-school-id']])
    })
    await login(member, 'member')
    await expect(member).toHaveURL(admin + '/?school=east')
    const key = 'reviews.default_moderation_mode'
    const card = member.getByTestId(key)
    await expect(card).toBeVisible()
    expect(reads).toEqual([[200, 'east']])
    await expect(member.getByRole('navigation').getByText('Roles', { exact: true })).toHaveCount(0)
    await choose(member, card, 'Pending')
    await button(card, 'Save').click()
    expect(await field(card, 'reason').evaluate((input) => input.validity.valueMissing)).toBe(true)
    const missing = await member.request.put(admin + '/api/v1/admin/policies/' + key, {
      headers: {
        Origin: admin,
        'X-School-ID': 'east',
        'X-CSRF-Token': (await member.context().cookies()).find((c) => c.name === 'stuhelper_csrf')
          .value,
        'Idempotency-Key': crypto.randomUUID(),
      },
      data: { school: 'east', value: 'pending', expected_revision: 0 },
    })
    expect(missing.status()).toBe(422)
    expect(await missing.json()).toMatchObject({ code: 'invalid' })
    await field(card, 'reason').fill('Semester review')
    const update = response(member, 'PUT', 'admin/policies/' + key)
    await button(card, 'Save').click()
    expect((await update).status()).toBe(200)
    await expect(card.getByRole('status')).toHaveText('Saved')
    await member.reload()
    await expect(card).toContainText('Pending')
    await member.getByRole('navigation').getByText('Audit Logs').click()
    await expect(member.locator('article').filter({ hasText: key })).toContainText(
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
    await filterBy(member, 'north', 'reviews', 'g2')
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
    const denied = member.waitForResponse(
      (r) => r.url().endsWith('/admin/policies') && r.request().headers()['x-school-id'] === 'west',
    )
    await switchSchool(member, 'west')
    expect((await denied).status()).toBe(403)
    await expect(member.getByText('Access denied')).toBeVisible()
    await switchSchool(member, 'east')
    await expect(card).toBeVisible()
    expect(reads.filter(([, school]) => school === 'west')).toEqual([[403, 'west']])
    await revoke(page, row)
    await field(card, 'reason').fill('After revocation')
    const forbidden = response(member, 'PUT', 'admin/policies/' + key)
    const recheck = response(member, 'GET', 'auth/session')
    await button(card, 'Save').click()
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
  await filterBy(page, 'north', 'reviews', 'g1')
  await expect(page.locator('article')).toHaveCount(2)
  await expect(page.locator('article').first()).toContainText('binding.delete')
  await expect(page.locator('article').last()).toContainText('binding.create')
  await nav.getByText('Roles').click()
  // Create a non-policy delegated role to verify / auto-redirects to the first allowed page
  // and that an unauthorized ScopeFilter keeps the filter mounted so the user can recover.
  await button(page, 'New role').click()
  await field(page, 'code').fill('audit_only')
  await page.locator('input[value="platform.audit.read"]').check()
  await button(page, 'Save').click()
  await expect(page.getByTestId('audit_only')).toBeVisible()
  await nav.getByText('Role bindings').click()
  await filterBy(page, 'north', '*', '*')
  await bind(page, 'audit_only')
  const auditor = await browser.newPage()
  try {
    await auditor.goto(admin)
    await languages(auditor).selectOption('en-US')
    await login(auditor, 'member')
    await expect(auditor).toHaveURL(admin + '/audit?school=east')
    await expect(auditor.getByRole('heading', { name: 'Audit Logs' })).toBeVisible()
    const deniedAudit = auditor.waitForResponse(
      (r) =>
        new URL(r.url()).pathname === '/api/v1/admin/audit-logs' &&
        new URL(r.url()).searchParams.get('campus') === 'south',
    )
    await filterBy(auditor, 'south', '*', '*')
    expect((await deniedAudit).status()).toBe(403)
    await expect(auditor.getByText('Access denied')).toBeVisible()
    await expect(field(auditor, 'campus')).toBeVisible()
    await filterBy(auditor, 'north', '*', '*')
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
})
