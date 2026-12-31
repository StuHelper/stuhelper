import { test, expect } from '@playwright/test'
import { admin, response, web } from './helpers.mjs'

test('Pure OIDC • direct return links without local credentials', async ({ page }) => {
  for (const [origin, path] of [
    [web, '/campus'],
    [web, '/me'],
    [web, '/me/profile'],
    [web, '/me/privacy'],
    [web, '/me/account'],
    [web, '/courses/1234567890'],
    [web, '/teachers/1234567890'],
    [web, '/courses?school=east'],
    [web, '/teachers'],
    [web, '/search'],
    [admin, '/'],
    [admin, '/catalog?school=west'],
    [admin, '/bindings?school=east&campus=north&module=reviews&group_id=g1'],
  ]) {
    await page.goto(origin + path)
    const url = '/api/v1/auth/oidc/login?return_to=' + encodeURIComponent(path)
    await expect(page.locator('main a[href*="oidc/login"]')).toHaveAttribute('href', url)
    await expect(page.locator('input[type=password]')).toHaveCount(0)
    if (origin === admin) await expect(page.locator('form.login')).toHaveCount(0)
    if (origin === web) await expect(page.getByTestId('sign-in')).toHaveAttribute('href', url)
  }
})

test('Pure OIDC • primary login returns to the requested route', async ({ page }) => {
  const origin = process.env.E2E_SSO_ORIGIN
  const path = origin === admin ? '/catalog?school=west' : '/courses?school=east'
  await page.goto(origin + path)
  const started = response(page, 'POST', 'auth/oidc/start')
  const authorized = page.waitForRequest(r => new URL(r.url()).pathname === '/authorize')
  const callback = response(page, 'GET', 'auth/oidc/callback')
  await page.locator('main a[href*="oidc/login"]').click()
  const start = await started
  expect(start.status()).toBe(200)
  const destination = new URL((await authorized).url())
  expect(destination.origin).toBe(process.env.STUHELPER_OIDC_ISSUER)
  expect(destination.searchParams.get('redirect_uri')).toBe(origin + '/api/v1/auth/oidc/callback')
  expect(destination.searchParams.get('code_challenge_method')).toBe('S256')
  const returned = await callback
  expect(returned.status()).toBe(302)
  expect(returned.headers().location).toBe(path)
  await expect(page).toHaveURL(origin + path)
  await expect(page.getByTestId('account')).toBeVisible()
  if (origin === web) await expect(page.locator('.consent-gate')).toBeVisible()
  else await expect(page.getByTestId('catalog-status')).toBeVisible()
})
