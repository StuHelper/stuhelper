import { test, expect } from '@playwright/test'
import { admin, web } from './helpers.mjs'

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
