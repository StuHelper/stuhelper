import { expect } from '@playwright/test'

export const web = process.env.E2E_WEB
export const admin = process.env.E2E_ADMIN
export const webTheme = (page) => page.locator('.theme:visible')
const webLanguage = (page) => page.locator('.locale:visible .app-select-trigger')
export async function changeLanguage(page, locale) {
  await webLanguage(page).click()
  const options = page.getByRole('option')
  await expect(options).toHaveCount(8)
  await page.locator('[role=option][lang="' + locale + '"]').click()
  await expect(page.locator('html')).toHaveAttribute('lang', locale)
}

export async function chooseOption(page, trigger, label) {
  await trigger.click()
  await page.getByRole('option', { name: label, exact: true }).click()
}

export const session = '/api/v1/auth/session'
export async function login(page, user, password = 'demo-' + user) {
  await page.locator('[name=username]').fill(user)
  await page.locator('[name=password]').fill(password)
  const response = page.waitForResponse((r) => r.url().endsWith(session) && r.status() === 200)
  await page.locator('button[type=submit]').click()
  expect((await response).headers()['cache-control']).toBe('no-store')
}

export const response = (page, method, path) =>
  page.waitForResponse(
    (r) => r.request().method() === method && new URL(r.url()).pathname === '/api/v1/' + path,
  )
export const button = (page, name) => page.getByRole('button', { name, exact: true })
export const field = (page, name) => page.locator('[name="' + name + '"]')
export const noOverflow = async (page) =>
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
export async function adminLanguage(page, lang) {
  await page.getByTestId('language').click()
  const options = page.locator('.ant-dropdown:visible [role=menuitem]')
  await expect(options).toHaveCount(2)
  await options.filter({ has: page.locator('[lang="' + lang + '"]') }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', lang)
}

export async function expandAdminMenu(page, ...groups) {
  const titles = page.locator('nav.admin-navigation .ant-menu-submenu-title')
  const moving = page.locator('nav.admin-navigation .ant-motion-collapse')
  await expect(titles.first()).toBeVisible()
  await expect(moving).toHaveCount(0)
  for (const title of await titles.all()) {
    if (groups.length && !groups.includes((await title.innerText()).trim())) continue
    if (await title.getAttribute('aria-expanded') === 'false') {
      await title.click()
      await expect(title).toHaveAttribute('aria-expanded', 'true')
      // aria-expanded changes before the inline menu finishes moving later titles.
      await expect(moving).toHaveCount(0)
    }
  }
}

export async function switchSchool(page, school) {
  const input = page.getByTestId('school').getByRole('combobox')
  await input.fill(school)
  await input.press('Enter')
  await expect(page).toHaveURL(new RegExp('school=' + school + '$'))
}

export async function choose(page, container, label) {
  await container.locator('.ant-select-selector').click()
  await page.locator('.ant-select-item-option-content').filter({ hasText: label }).click()
}

export async function filterBy(page, { campus, module, group }) {
  await field(page, 'campus').fill(campus)
  await field(page, 'module').fill(module)
  await field(page, 'group_id').fill(group)
  await button(page, 'Apply filters').click()
}

export async function addPermission(page, permission) {
  const input = page.locator('#access-role-capabilities')
  if ((await input.getAttribute('aria-expanded')) !== 'true') await input.click()
  const option = page.locator(
    '.ant-select-dropdown:visible .ant-select-item-option[title="' + permission + '"]',
  )
  await option.click()
  await expect(option).toHaveAttribute('aria-selected', 'true')
  await input.press('Escape')
}

export async function bind(page, role = 'review_lead') {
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

export async function revoke(page, row, reason = '') {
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

export async function acceptTermsIfRequired(page) {
  const current = await page.request.get(web + session)
  expect(current.ok()).toBe(true)
  expect(current.headers()['cache-control']).toBe('no-store')
  const principal = await current.json()
  if (!principal.consent_required) return principal
  await page.getByRole('checkbox').check()
  const accepted = response(page, 'POST', 'auth/consents')
  const refreshed = response(page, 'GET', 'auth/session')
  await button(page, '同意并继续').click()
  expect((await accepted).status()).toBe(200)
  await expect(page.locator('.consent-gate')).toHaveCount(0)
  if (new URL(page.url()).pathname === '/courses')
    await expect(page.locator('li.line .name').first()).toBeVisible()
  const confirmed = await (await refreshed).json()
  expect(confirmed).toMatchObject({ id: principal.id, consent_required: false })
  return confirmed
}

export async function signOutWeb(page) {
  await page.getByTestId('account').click()
  const logout = response(page, 'POST', 'auth/logout')
  await page.getByRole('menuitem', { name: '退出登录' }).click()
  expect((await logout).status()).toBe(204)
  await expect(page.locator('.favorite-button')).toHaveCount(0)
}

export async function csrfCookie(page) {
  const cookie = (await page.context().cookies()).find((c) => c.name === 'stuhelper_csrf')
  expect(cookie, 'session CSRF cookie').toBeDefined()
  return cookie
}

export async function writeFixture(page, origin, method, path, data, expected = 200) {
  const result = await page.request[method](origin + '/api/v1/' + path, {
    headers: {
      Origin: origin,
      'X-CSRF-Token': (await csrfCookie(page)).value,
      'Idempotency-Key': crypto.randomUUID(),
    },
    data,
  })
  expect(result.status(), path + ' ' + (await result.text())).toBe(expected)
  if (expected !== 204) return result.json()
}

// Publish only in the isolated spec database, through the real draft and preview flow.
export async function publishUploadLicense(page) {
  const base = 'admin/legal/documents/upload-license/versions'
  const version = 'e2e-1'
  const reason = 'Synthetic upload license for browser tests'
  const locales = ['zh-CN', 'en-US', 'fr-FR', 'ru-RU', 'ja-JP', 'ko-KR', 'es-ES', 'ar-EG']
  const draft = await writeFixture(page, admin, 'post', base, {
    version,
    effective_date: '2026-02-01',
    reason,
    translations: Object.fromEntries(locales.map((locale) => [
      locale, { title: 'E2E upload license', markdown: 'Synthetic test document (' + locale + ')' },
    ])),
  })
  const path = base + '/' + version
  const preview = await writeFixture(page, admin, 'post', path + '/preview')
  expect(preview.ready_to_publish).toBe(true)
  await writeFixture(page, admin, 'post', path + '/publish', {
    expected_revision: draft.revision,
    publication_digest: preview.publication_digest,
    reason,
  })
  return version
}

// Capture effective values before API or UI edits. Restore only our own
// revisions, so a concurrent edit cannot be silently overwritten.
export async function temporaryPolicy(page, origin, key, school = '') {
  const path = 'admin/policies'
  async function read() {
    const list = await page.request.get(origin + '/api/v1/' + path, { params: { school } })
    expect(list.status()).toBe(200)
    const policy = (await list.json()).find((item) => item.key === key)
    expect(policy, key).toBeDefined()
    return policy
  }
  const original = await read()
  let revision = original.revision
  let dirty = false
  const record = ({ revision: next }) => {
    expect(next).toBe(revision + 1)
    revision = next
    dirty = true
  }
  async function update(value, reason) {
    record(await writeFixture(page, origin, 'put', path + '/' + key, {
      school, expected_revision: revision, value, reason,
    }))
  }
  return {
    update,
    record,
    async restore() {
      if (!dirty) return
      await update(original.effective, 'Restore ' + key)
      expect(await read()).toMatchObject({ revision, effective: original.effective })
      dirty = false
    },
  }
}
