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

test('R5a • restricted SHCE v1 encrypted upload, cross-chunk Range download, admin preview and KEK rewrap', async ({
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
    await expect(page.getByTestId('storage-active-key-id')).toBeVisible()
    const file = process.env.E2E_ROTATION_FILE
    const targetLen = 1048576 + 262144
    const buf = Buffer.alloc(targetLen)
    for (let i = 0; i < targetLen; i += 32)
      buf.write(String(i).padStart(12, '0') + ' ENCRYPTED CONTENT!\n', i, 32, 'ascii')
    expect(buf.subarray(0, 32).equals(buf.subarray(1048576, 1048608))).toBe(false)
    if (!file) {
      await button(page, '存储准入与受限接收').click()
      const switches = page.getByRole('switch')
      await expect(switches).toHaveCount(2)
      for (const enabled of [false, true]) {
        await switches.first().click()
        await switches.last().click()
        const update = response(page, 'PUT', 'admin/storage/intake')
        await button(page, '保存准入设置').click()
        const changed = await update
        expect(changed.status()).toBe(200)
        expect(await changed.json()).toMatchObject({ external_admissions: enabled, restricted_intake: enabled })
      }
      await page.goto(admin + '/storage')
      await publishUploadLicense(page)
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

      // Fetch published resource detail and verify admin preview + full download + cross-chunk Range download.
      const resourceResp = await member.request.get(web + '/api/v1/resources/' + created.short_code)
      expect(resourceResp.status()).toBe(200)
      const resource = await resourceResp.json()
      expect(resource).toMatchObject({ access: 'restricted', version: { access: 'restricted' } })
      const fileID = resource.version.files[0].id
      const dlUrl = `${web}/api/v1/resources/${created.short_code}/files/${fileID}/download`
      const previewUrl = `${admin}/api/v1/admin/resources/${resource.id}/versions/${resource.version.id}/files/${fileID}/preview`

      const previewResp = await page.request.get(previewUrl, {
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

      expect(errors).toEqual([])
      return
    }
    const status = await page.request.get(admin + '/api/v1/admin/storage/status')
    expect(status.status()).toBe(200)
    const initial = await status.json()
    expect(initial.pending_rewrap_blobs).toBe(1)
    expect(initial.active_key_id).not.toBe(process.env.E2E_PREVIOUS_KEY_ID)
    await member.goto(web + '/courses')
    await login(member, 'member')
    await acceptTermsIfRequired(member)
    const dlUrl = web + '/api/v1/resources/' + process.env.E2E_ROTATION_CODE + '/files/' + file + '/download'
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
      const rotated = await rewrapCall
      expect(rotated.status()).toBe(200)
      expect(await rotated.json()).toMatchObject({ active_key_id: initial.active_key_id, rewrapped: 1, remaining: 0, done: true })
      const download = await member.request.get(dlUrl)
      expect(download.status()).toBe(200)
      expect((await download.body()).equals(buf)).toBe(true)
      await expect(member.getByTestId('storage-rewrap-result')).toBeVisible()
    } finally {
      await writeFixture(page, admin, 'delete', 'admin/bindings/' + mgrBinding.id, {}, 204)
    }

    expect(errors).toEqual([])
  } finally {
    await member.close()
  }
})
