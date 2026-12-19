import { test, expect } from '@playwright/test'

test('Pure OIDC • direct return links without local credentials', async ({ page }) => {
  for (const [port, path] of [
    [4311, '/campus'],
    [4311, '/me'],
    [4311, '/me/profile'],
    [4311, '/me/privacy'],
    [4311, '/me/account'],
    [4311, '/courses/1234567890'],
    [4311, '/teachers/1234567890'],
    [4311, '/courses?school=east'],
    [4311, '/teachers'],
    [4311, '/search'],
    [4312, '/'],
    [4312, '/catalog?school=west'],
    [4312, '/bindings?school=east&campus=north&module=reviews&group_id=g1'],
  ]) {
    await page.goto('http://127.0.0.1:' + port + path)
    const url = '/api/v1/auth/oidc/login?return_to=' + encodeURIComponent(path)
    await expect(page.locator('main a[href*="oidc/login"]')).toHaveAttribute('href', url)
    await expect(page.locator('input[type=password]')).toHaveCount(0)
    if (port === 4312) await expect(page.locator('form.login')).toHaveCount(0)
    if (port === 4311) await expect(page.getByTestId('sign-in')).toHaveAttribute('href', url)
  }
})
