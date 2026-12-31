import { createHash } from 'node:crypto'
import http from 'node:http'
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

test('M3d-2 • open platform developer portal, admin approval, OAuth 2.1 PKCE consent, Open API & revocation', async ({
  page,
  request,
}) => {
  test.setTimeout(60000)

  // Spin up a real local loopback OAuth callback receiver on 127.0.0.2 (M3D-14 loopback parity, zero page.route).
  let capturedRedirect = ''
  const cbServer = http.createServer((req, res) => {
    capturedRedirect = req.url ?? ''
    res.writeHead(200, { 'Content-Type': 'text/plain' })
    res.end('oauth-callback-ok')
  })
  await new Promise((resolve) => cbServer.listen(0, '127.0.0.2', resolve))
  const cbAddr = cbServer.address()
  const redirectURI = `http://127.0.0.2:${cbAddr.port}/cb`
  try {
    // 1) Member opens /developers, verifies create sheet opens & closes cleanly (M3D-10),
    //    creates a confidential app (one-time secret banner) and a public native app on 127.0.0.2.
    await page.goto(web + '/developers')
    await login(page, 'member')
    await acceptTermsIfRequired(page)
    await page.goto(web + '/developers')
    await expect(page.getByRole('heading', { name: '开发者应用' })).toBeVisible()

    // M3D-10: verify Create App sheet closes via close button.
    await button(page, '创建应用').click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.locator('[role="dialog"] .sheet-close').click()
    await expect(page.getByRole('dialog')).toHaveCount(0)

    await button(page, '创建应用').click()
    let dialog = page.getByRole('dialog')
    await dialog.locator('input[type="text"]').first().fill('E2E Confidential App')
    await dialog.locator('textarea').nth(1).fill('https://confidential.example.org/cb')
    const createdConf = response(page, 'POST', 'me/developer-apps')
    await button(dialog, '创建应用').click()
    const confRes = await createdConf
    expect(confRes.status()).toBe(200)
    const confData = await confRes.json()
    expect(confData.state).toBe('pending')
    expect(confData.client_secret.startsWith('shs_')).toBe(true)
    await expect(page.getByTestId('one-time-secret')).toContainText(confData.client_secret)

    // Create public app for RFC 8252 loopback PKCE S256 consent & token flow.
    await button(page, '创建应用').click()
    dialog = page.getByRole('dialog')
    await dialog.locator('input[type="text"]').first().fill('E2E Study Bot')
    await chooseOption(page, dialog.locator('.app-select-trigger').first(), '公开客户端')
    await dialog.locator('textarea').nth(1).fill(redirectURI)
    const created = response(page, 'POST', 'me/developer-apps')
    await button(dialog, '创建应用').click()
    const createRes = await created
    expect(createRes.status()).toBe(200)
    const appData = await createRes.json()
    expect(appData.state).toBe('pending')
    expect(appData.client_type).toBe('public')
    expect(appData.client_id.startsWith('shc_')).toBe(true)

    // Mobile 360px Arabic RTL zero overflow on /developers.
    await page.setViewportSize({ width: 360, height: 760 })
    await changeLanguage(page, 'ar-EG')
    await noOverflow(page)
    await changeLanguage(page, 'zh-CN')
    await page.setViewportSize({ width: 1280, height: 800 })

    // 2) Admin signs in on Admin /open-platform and approves the pending app.
    await signOutWeb(page)
    await page.goto(admin + '/open-platform')
    await login(page, 'admin')
    await page.goto(admin + '/open-platform')
    await expect(page.getByText('E2E Study Bot')).toBeVisible()
    const row = page.locator('tr', { hasText: 'E2E Study Bot' })
    await button(row, '管理').click()
    const drawer = page.locator('.ant-drawer-content')
    await expect(drawer).toBeVisible()
    await field(drawer, 'reason').first().fill('Approved in E2E')
    const approved = response(page, 'POST', 'admin/open-platform/apps/' + appData.id + '/state')
    await button(drawer, '批准启用').click()
    expect((await approved).status()).toBe(200)
    await expect(row.getByText('已启用')).toBeVisible()

    // 3) Member signs in on Web and completes OAuth 2.1 Authorization Code + PKCE S256 consent screen.
    await page.goto(web + '/developers')
    await signOutWeb(page)
    await login(page, 'member')
    const principal = await acceptTermsIfRequired(page)

    const verifier = 'e2e-pkce-verifier-000000000000000000000000000000001'
    const challenge = createHash('sha256').update(verifier).digest('base64url')
    // M3D-13: opaque state with leading/trailing spaces must round-trip verbatim!
    const rawState = ' e2e-oauth-state-01 '
    const authQuery = new URLSearchParams({
      client_id: appData.client_id,
      redirect_uri: redirectURI,
      response_type: 'code',
      scope: 'profile:read catalog:read',
      state: rawState,
      code_challenge: challenge,
      code_challenge_method: 'S256',
    })

    await page.goto(web + '/oauth/authorize?' + authQuery.toString())
    await expect(page.getByText('E2E Study Bot')).toBeVisible()

    const decided = response(page, 'POST', 'oauth/authorize')
    await button(page, '同意所选权限').click()
    const decideRes = await decided
    expect(decideRes.status()).toBe(200)
    await expect.poll(() => capturedRedirect).toContain('code=')

    const cbUrl = new URL(capturedRedirect, redirectURI)
    const code = cbUrl.searchParams.get('code') ?? ''
    expect(code.length).toBeGreaterThan(10)
    expect(cbUrl.searchParams.get('state')).toBe(rawState)

    // 4) Real OAuth 2.1 Token Exchange (public client + PKCE verifier) + Bearer Open API /api/v1/open/me.
    const apiBase = web + '/api/v1'
    const tokRes = await request.post(apiBase + '/oauth/token', {
      headers: {
        'Content-Type': 'application/x-www-form-urlencoded',
      },
      form: {
        grant_type: 'authorization_code',
        client_id: appData.client_id,
        code,
        redirect_uri: redirectURI,
        code_verifier: verifier,
      },
    })
    expect(tokRes.status()).toBe(200)
    const tokBody = await tokRes.json()
    expect(typeof tokBody.access_token).toBe('string')

    const openMeRes = await request.get(apiBase + '/open/me', {
      headers: { Authorization: `Bearer ${tokBody.access_token}` },
    })
    expect(openMeRes.status()).toBe(200)
    const openMe = await openMeRes.json()
    expect(openMe.sub).toMatch(/^sub_[0-9a-f-]{36}$/)
    expect(openMe.sub).not.toBe(principal.id)
    expect(openMe.sub).not.toBe(principal.username)
    expect(openMe).not.toHaveProperty('id')
    expect(openMe).not.toHaveProperty('username')
    expect(JSON.stringify(openMe).toLowerCase()).not.toContain(principal.username.toLowerCase())

    // 5) Member opens /me/apps, verifies authorized app & Arabic RTL zero overflow, then revokes access.
    const listed = response(page, 'GET', 'me/oauth-grants')
    await page.goto(web + '/me/apps')
    const grant = (await (await listed).json()).find((item) => item.app_id === appData.id)
    expect(grant.grant_id).toBeTruthy()
    await expect(page.getByText('E2E Study Bot')).toBeVisible()
    await page.setViewportSize({ width: 360, height: 760 })
    await changeLanguage(page, 'ar-EG')
    await noOverflow(page)
    await changeLanguage(page, 'zh-CN')
    await page.setViewportSize({ width: 1280, height: 800 })

    const revoked = response(page, 'DELETE', 'me/oauth-grants/' + appData.id)
    await button(page, '撤销授权').click()
    const revocation = await revoked
    expect(new URL(revocation.url()).searchParams.get('grant_id')).toBe(grant.grant_id)
    expect(revocation.status()).toBe(204)
    await expect(page.getByText('你尚未授权任何第三方应用')).toBeVisible()

    // 6) Revoked Bearer token immediately fails with 401!
    const openMeAfter = await request.get(apiBase + '/open/me', {
      headers: { Authorization: `Bearer ${tokBody.access_token}` },
    })
    expect(openMeAfter.status()).toBe(401)
  } finally {
    await new Promise((resolve) => cbServer.close(resolve))
  }
})
