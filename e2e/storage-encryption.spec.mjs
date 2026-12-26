import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  button,
  chooseOption,
  field,
  login,
  publishUploadLicense,
  response,
  web,
  writeFixture,
} from './helpers.mjs'

test('R5a • restricted SHCE v1 encrypted upload, cross-chunk Range download, preview and KEK rewrap', async ({
  page,
  browser,
}) => {
  test.setTimeout(90000)
  const member = await browser.newPage()
  const errors = []
  for (const tab of [page, member]) {
    tab.setDefaultTimeout(10000)
    tab.on('pageerror', (e) => errors.push(e.message))
    tab.on('response', (r) => {
      if (r.status() >= 500) errors.push(`${r.status()} ${r.url()}`)
    })
  }
  try {
    await page.goto(admin + '/storage')
    await login(page, 'admin')
    await publishUploadLicense(page)
    await expect(page.getByTestId('storage-active-key-id')).toBeVisible()

    // Upload a 1.25 MiB (> 1 MiB chunk boundary) text file via real Web UI.
    await member.goto(web + '/resources/new?school=east')
    await login(member, 'member')
    await acceptTermsIfRequired(member)

    await field(member, 'resource-title').fill('Encrypted Analysis Notes')
    await field(member, 'resource-course').click()
    await member.locator('.app-search-input').fill('MATH101')
    await member.getByRole('option', { name: '高等数学', exact: true }).click()
    await chooseOption(member, field(member, 'resource-category'), '课件')
    await chooseOption(member, field(member, 'resource-access'), '受限')
    await button(member, '下一页').click()
    await field(member, 'upload-license').check()

    const line = 'ENCRYPTED-CHUNK-LINE-0123456789\n'
    const targetLen = 1048576 + 262144 // 1.25 MiB (spans chunk 0 and chunk 1)
    const buf = Buffer.from(line.repeat(Math.ceil(targetLen / line.length)).slice(0, targetLen))
    await member.locator('input[type=file]').setInputFiles({
      name: 'encrypted-notes.txt',
      mimeType: 'text/plain',
      buffer: buf,
    })
    await expect(member.locator('.file')).toHaveCount(1)
    const createdPromise = response(member, 'POST', 'schools/east/resources')
    await button(member, '提交').click()
    const saved = await createdPromise
    expect(saved.status()).toBe(200)
    const created = await saved.json()

    // Approve via Admin moderation queue.
    await page.goto(admin + '/moderation/queue?school=east&module=resources')
    const row = page.locator('tr[data-row-key]').filter({ hasText: '新资料' }).first()
    await row.getByRole('button').last().click()
    const detail = page.getByTestId('moderation-split-detail')
    await expect(detail).toContainText('Encrypted Analysis Notes')
    await detail.locator('h3').first().click()
    const approved = page.waitForResponse(
      (r) => r.url().endsWith('/decisions') && r.request().method() === 'POST',
    )
    await page.keyboard.press('a')
    expect((await approved).status()).toBe(200)

    // Fetch published resource detail and verify preview + full download + cross-chunk Range download.
    const resourceResp = await member.request.get(web + '/api/v1/resources/' + created.short_code)
    expect(resourceResp.status()).toBe(200)
    const resource = await resourceResp.json()
    expect(resource).toMatchObject({ access: 'restricted', version: { access: 'restricted' } })
    const fileID = resource.version.files[0].id
    const dlUrl = `${web}/api/v1/resources/${created.short_code}/files/${fileID}/download`
    const previewUrl = `${web}/api/v1/resources/${created.short_code}/files/${fileID}/preview`

    const previewResp = await member.request.get(previewUrl, {
      headers: { Range: 'bytes=0-63' },
    })
    expect(previewResp.status()).toBe(206)
    expect(previewResp.headers()['content-range']).toBe(`bytes 0-63/${targetLen}`)
    expect((await previewResp.body()).equals(buf.subarray(0, 64))).toBe(true)

    // Cross 1 MiB chunk boundary Range request
    const crossStart = 1048576 - 16
    const crossEnd = 1048576 + 31
    const crossResp = await member.request.get(dlUrl, {
      headers: { Range: `bytes=${crossStart}-${crossEnd}` },
    })
    expect(crossResp.status()).toBe(206)
    expect(crossResp.headers()['content-range']).toBe(`bytes ${crossStart}-${crossEnd}/${targetLen}`)
    expect((await crossResp.body()).equals(buf.subarray(crossStart, crossEnd + 1))).toBe(true)

    // Full download returns exact 1.25 MiB plaintext
    const fullResp = await member.request.get(dlUrl)
    expect(fullResp.status()).toBe(200)
    expect((await fullResp.body()).equals(buf)).toBe(true)

    // Out-of-bounds Range returns 416
    const oobResp = await member.request.get(dlUrl, {
      headers: { Range: `bytes=${targetLen + 10}-${targetLen + 20}` },
    })
    expect(oobResp.status()).toBe(416)

    // Verify Admin Storage page shows encrypted status and executes KEK envelope rotation cleanly,
    // including delegated non-superadmin reason gating.
    const mgrRole = await writeFixture(page, admin, 'post', 'admin/roles', {
      code: 'e2e_storage_mgr',
      permissions: ['storage.read', 'storage.manage'],
    })
    const mgrBinding = await writeFixture(page, admin, 'post', 'admin/bindings', {
      username: 'member',
      role_id: mgrRole.id,
      school: '*',
      campus: '*',
      module: '*',
      group_id: '*',
    })
    try {
      await member.goto(admin + '/storage')
      await expect(member.getByTestId('storage-active-key-id')).toBeVisible()
      const rewrapBtn = member.getByTestId('storage-rewrap-btn')
      await expect(rewrapBtn).toBeDisabled()
      await field(member, 'reason').fill('E2E scheduled KEK rotation')
      await expect(rewrapBtn).toBeEnabled()
      const rewrapCall = response(member, 'POST', 'admin/storage/rewrap-keys')
      await rewrapBtn.click()
      expect((await rewrapCall).status()).toBe(200)
      await expect(member.getByTestId('storage-rewrap-result')).toBeVisible()
    } finally {
      await writeFixture(page, admin, 'delete', 'admin/bindings/' + mgrBinding.id, {}, 204)
    }

    expect(errors).toEqual([])
  } finally {
    await member.close()
  }
})
