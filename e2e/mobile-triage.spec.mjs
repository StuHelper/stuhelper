import { expect, test } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  button,
  changeLanguage,
  chooseOption,
  csrfCookie,
  field,
  login,
  noOverflow,
  response,
  temporaryPolicy,
  web,
  writeFixture,
} from './helpers.mjs'

const viewport = { width: 375, height: 812 }
test.use({ viewport, hasTouch: true })
test('Portrait triage, revocation, and scoped web actions across all languages', async ({
  page,
  browser,
}) => {
  test.setTimeout(150000)
  page.setDefaultTimeout(8000)
  const root = await browser.newPage({ viewport })
  root.setDefaultTimeout(8000)
  const member = await browser.newPage({ viewport })
  const write = (path, data) => writeFixture(root, admin, 'post', 'admin/' + path, data)
  await root.goto(admin + '/moderation/queue?school=east')
  await login(root, 'admin')
  const mode = await temporaryPolicy(root, admin, 'community.posting', 'east')
  await mode.update({ moderation: 'pending' }, 'Mobile queue')
  await member.goto(web + '/courses')
  await login(member, 'member')
  await acceptTermsIfRequired(member)
  const png = await member.screenshot({ clip: { x: 0, y: 0, width: 32, height: 32 } })
  const upload = await writeFixture(member, web, 'post', 'media/uploads?school=east', {
    purpose: 'community_image',
    filename: 'proof.png',
    declared_size: png.length,
  })
  const uploaded = await member.request.patch(
    web + '/api/v1/media/uploads/' + upload.id + '/content',
    {
      headers: {
        Origin: web,
        'X-CSRF-Token': (await csrfCookie(member)).value,
        'Content-Type': 'application/octet-stream',
        'Upload-Offset': '0',
      },
      data: png,
    },
  )
  expect(uploaded.status()).toBe(200)
  const asset = (await uploaded.json()).asset_id
  const create = (title, images = []) =>
    writeFixture(member, web, 'post', 'schools/east/community/posts', {
      title,
      body: 'Synthetic mobile check',
      zone: 'square',
      channel: 'campus',
      anonymous: true,
      media_asset_ids: images,
    })
  const first = await create('Triage one', [asset])
  const second = await create('Triage two')
  const third = await create('Triage three')
  const role = await write('roles', {
    code: 'triage_reviewer',
    permissions: ['moderation.decide', 'community.author.read'],
  })
  const binding = await write('bindings', {
    username: 'queue_reviewer',
    role_id: role.id,
    school: 'east',
    campus: '*',
    module: 'community',
    group_id: '*',
  })
  await page.goto(admin + '/moderation/queue?school=east&module=community')
  await login(page, 'queue_reviewer', 'demo-member')
  await page.getByRole('main').getByRole('link', { name: '竖屏轻审核' }).first().click()
  const card = page.getByTestId('triage-card')
  await expect(card).toContainText('Triage one')
  const summarySchools = []
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname === '/api/v1/admin/moderation/summary')
      summarySchools.push(url.searchParams.get('school'))
  })
  await page.goto(admin + '/moderation/triage')
  await expect(page).toHaveURL(admin + '/moderation/triage?school=east')
  await expect(card).toContainText('Triage one')
  expect(summarySchools).toEqual(['east'])
  await noOverflow(page)
  const preview = response(
    page,
    'GET',
    'admin/community/posts/' + first.id + '/images/' + asset + '/preview',
  )
  await button(card, '图片 1').click()
  expect((await preview).headers()['cache-control']).toBe('no-store')
  const modal = page.getByRole('dialog')
  await expect(modal.locator('img')).toHaveAttribute('src', /^blob:/)
  await page.locator('.ant-modal-close').click()
  await expect(modal).not.toBeVisible()
  await button(card, '查看匿名作者').click()
  await field(modal, 'reason').fill('Triage audit')
  const identity = response(page, 'POST', 'admin/community/posts/' + first.id + '/author-reveal')
  await button(modal, '确认查看').click()
  expect((await identity).headers()['cache-control']).toBe('no-store')
  await expect(modal).toContainText('@member')
  await page.locator('.ant-modal-close').click()
  await expect(modal).not.toBeVisible()
  await expect(card).not.toContainText('@member')
  await button(page, '跳过').click()
  await expect(card).toContainText('Triage two')
  await button(page, '上一条').click()
  await expect(card).toContainText('Triage one')
  await button(page, '驳回或隐藏').click()
  const sheet = page.locator('.ant-drawer-content:visible')
  const save = button(sheet, '保存处理决定')
  await field(sheet, 'reason').fill('Inspect')
  await expect(save).toBeDisabled()
  await sheet.locator('.ant-select-selector').last().click()
  await page.locator('.ant-select-item-option-content').first().click()
  await expect(save).toBeEnabled()
  await sheet.locator('.ant-drawer-close').click()
  await expect(sheet).not.toBeVisible()
  const decision = (id) => 'moderation/tasks/' + id + '/decisions'
  await button(page, '通过').click()
  await expect(save).toBeDisabled()
  await field(sheet, 'reason').fill('Another moderator won')
  await write(decision(first.task_id), { action: 'approve', expected_revision: 1 })
  const conflict = response(page, 'POST', 'admin/' + decision(first.task_id))
  await save.click()
  expect((await conflict).status()).toBe(409)
  await expect(card).toContainText('Triage two')
  await button(page, '通过').click()
  await field(sheet, 'reason').fill('Triage decision')
  const approved = response(page, 'POST', 'admin/' + decision(second.task_id))
  await save.click()
  expect((await approved).status()).toBe(200)
  await expect(card).toContainText('Triage three')
  await button(page, '通过').click()
  await field(sheet, 'reason').fill('Permission removed')
  await writeFixture(root, admin, 'delete', 'admin/bindings/' + binding.id, {}, 204)
  const denied = response(page, 'POST', 'admin/' + decision(third.task_id))
  await save.click()
  expect((await denied).status()).toBe(403)
  await expect(card).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => window.l1Empty())).toBe(true)

  await root.goto(web + '/community/posts/' + first.short_code)
  await acceptTermsIfRequired(root)
  const menu = root.locator('.community-post-card .quick-menu button')
  const drawer = root.locator('.d-drawer')
  for (const locale of ['zh-CN', 'en-US', 'fr-FR', 'ru-RU', 'ja-JP', 'ko-KR', 'es-ES', 'ar-EG']) {
    if (locale !== 'zh-CN') await changeLanguage(root, locale)
    await expect(root.locator('html')).toHaveAttribute('dir', locale === 'ar-EG' ? 'rtl' : 'ltr')
    await noOverflow(root)
    const lookup = response(root, 'GET', 'admin/moderation/tasks')
    await menu.click()
    await root.getByRole('menuitem').click()
    const result = await lookup
    expect(result.headers()['cache-control']).toBe('no-store')
    expect(Object.fromEntries(new URL(result.url()).searchParams)).toMatchObject({
      target_id: first.id,
      state: 'waiting',
    })
    await expect(drawer.locator('a[href*="/admin/moderation/triage"]')).toBeVisible()
    await noOverflow(root)
    expect(await drawer.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    await root.keyboard.press('Escape')
    await expect(drawer).not.toBeVisible()
  }
  await changeLanguage(root, 'en-US')
  await menu.click()
  await root.getByRole('menuitem', { name: 'Moderate' }).click()
  await button(drawer, 'Reveal author').click()
  await button(
    root.getByRole('dialog').filter({ hasText: 'Viewing the author’s identity will be logged' }),
    'Confirm',
  ).click()
  await expect(drawer).toContainText('@member')
  await chooseOption(root, drawer.locator('.app-select-trigger').first(), 'Pin')
  const pinned = response(root, 'POST', 'admin/community/posts/' + first.id + '/moderate')
  await button(drawer, 'Confirm').click()
  expect((await pinned).status()).toBe(200)
  await expect(drawer).not.toBeVisible()
  const report = await writeFixture(
    root,
    web,
    'post',
    'community/posts/' + first.short_code + '/requests',
    {
      kind: 'report',
      reason: 'Contextual review',
    },
  )
  await menu.click()
  await root.getByRole('menuitem', { name: 'Moderate' }).click()
  await expect(drawer).not.toContainText('@member')
  await drawer.getByRole('button', { name: /Pending task/ }).click()
  await expect(drawer).toContainText('Contextual review')
  await chooseOption(root, drawer.locator('.app-select-trigger').first(), 'Hide')
  await expect(button(drawer, 'Confirm')).toBeDisabled()
  await chooseOption(root, drawer.locator('.app-select-trigger').last(), 'Spam or ads')
  await expect(button(drawer, 'Confirm')).toBeEnabled()
  await chooseOption(root, drawer.locator('.app-select-trigger').first(), 'Reject')
  await expect(drawer.getByRole('combobox', { name: 'Violation category' })).toHaveCount(0)
  await expect(button(drawer, 'Confirm')).toBeEnabled()
  const decided = response(root, 'POST', 'admin/' + decision(report.task_id))
  await button(drawer, 'Confirm').click()
  const dismissal = await decided
  expect(dismissal.status()).toBe(200)
  expect((await dismissal.json()).target_state).toBe('published')
  const audit = await root.request.get(web + '/api/v1/admin/audit-logs?school=east&module=community')
  const entry = (await audit.json()).items.find((item) => item.target_id === report.task_id)
  expect(entry.after_value).toMatchObject({ action: 'reject', category: '' })
  await expect(drawer).not.toBeVisible()
  await member.close()
  await root.close()
})
