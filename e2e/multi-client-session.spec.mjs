import { test, expect } from '@playwright/test'
import { createHash, randomBytes } from 'node:crypto'
import { HttpClient } from '../packages/client-core/src/http.ts'
import { acceptTermsIfRequired, button, response, web } from './helpers.mjs'

test.use({ viewport: { width: 375, height: 812 } })
test('Mobile OIDC PKCE → web remote sign-out → foreground L1 purge', async ({ page, browser }) => {
  test.setTimeout(90000)
  const mobile = await browser.newPage({ viewport: { width: 375, height: 812 } })
  const verifier = randomBytes(32).toString('base64url')
  const state = crypto.randomUUID()
  const redirect = web + '/campus'
  const params = new URLSearchParams({
    client_kind: 'native',
    redirect_uri: redirect,
    state,
    code_challenge_method: 'S256',
    code_challenge: createHash('sha256').update(verifier).digest('base64url'),
  })
  const callback = response(mobile, 'GET', 'auth/oidc/callback')
  await mobile.goto(web + '/api/v1/auth/oidc/mobile/login?' + params)
  const location = new URL((await callback).headers().location)
  expect(location.origin + location.pathname).toBe(redirect)
  expect([...location.searchParams.keys()].sort()).toEqual(['code', 'state'])
  expect(location.searchParams.get('state')).toBe(state)
  expect((await mobile.context().cookies()).some((c) => c.name === 'stuhelper_session')).toBe(false)
  await mobile.close()

  let tokens
  const denied = []
  let refreshes = 0
  const http = new HttpClient({
    baseUrl: web,
    authMode: 'bearer',
    getAccessToken: () => tokens?.access_token,
    scope: () => ({ principal: 'phone', school: 'east', locale: 'zh-CN' }),
    onAuthError: (status) => {
      denied.push(status)
      tokens = undefined
    },
    refreshAccessToken: async (signal) => {
      refreshes++
      const result = await http
        .api()
        .POST('/api/v1/auth/tokens/refresh', {
          body: { refresh_token: tokens.refresh_token },
          signal,
        })
      tokens = result.data
      return tokens.access_token
    },
  })
  tokens = (
    await http.api().POST('/api/v1/auth/tokens/exchange', {
      body: {
        code: location.searchParams.get('code'),
        client_kind: 'native',
        redirect_uri: redirect,
        code_verifier: verifier,
        device_label: 'E2E phone',
      },
    })
  ).data
  const principal = (await http.api().GET('/api/v1/auth/session')).data
  await page.goto(web + '/api/v1/auth/oidc/login?return_to=%2Fme%2Faccount')
  expect((await acceptTermsIfRequired(page)).id).toBe(principal.id)
  await http.api().GET('/api/v1/profile/me')
  expect(http.cache.size).toBeGreaterThan(0)
  const device = page.locator('.devices li').filter({ hasText: 'E2E phone' })
  await expect(device).toBeVisible()
  const revoked = page.waitForResponse(
    (r) => r.request().method() === 'DELETE' && r.url().includes('/auth/sessions/'),
  )
  await device.getByRole('button').click()
  await button(page.getByRole('dialog'), '确认').click()
  expect((await revoked).status()).toBe(204)
  await expect(device).toHaveCount(0)
  await expect(http.api().GET('/api/v1/auth/session')).rejects.toMatchObject({ status: 401 })
  expect(denied).toEqual([401])
  expect(refreshes).toBe(1)
  expect(http.cache.size).toBe(0)
  expect(tokens).toBeUndefined()
})
