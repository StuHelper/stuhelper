import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  button,
  changeLanguage,
  choose,
  chooseOption,
  field,
  login,
  noOverflow,
  publishUploadLicense,
  response,
  session,
  web,
  writeFixture,
} from './helpers.mjs'

test('M3a • resource taxonomy, uploads, queue, admin previews, search, ZIP, RTL and revocation', async ({
  page,
  browser,
}) => {
  test.setTimeout(110000)
  const member = await browser.newPage()
  const reader = await browser.newPage()
  const title = 'Calculus workbook'
  const errors = []
  for (const tab of [page, member, reader]) {
    tab.setDefaultTimeout(9000)
    tab.on('pageerror', (e) => errors.push(e.message))
    tab.on('response', (r) => {
      if (r.status() >= 500) errors.push(r.url())
    })
  }
  try {
    await page.goto(admin + '/resources/categories?school=east')
    await login(page, 'admin')
    const version = await publishUploadLicense(page)
    const create = (path, data) => writeFixture(page, admin, 'post', 'admin/' + path, data)
    for (let i = 1; i <= 61; i++)
      await create('schools/east/courses', { name: 'Resource lab ' + i })
    await field(page, 'slug').fill('workbook')
    await expect(field(page, 'ar-EG')).toHaveCount(0)
    await page.locator('main form .ant-select').first().click()
    await page.locator('.ant-select-dropdown:visible .ant-select-item-option').last().click()
    await field(page, 'ar-EG').fill('محاضرات')
    await field(page, 'zh-CN').fill('讲义')
    await button(page, '添加字段').click()
    const attribute = page.locator('main form .ant-card')
    await attribute.getByPlaceholder('标识符').fill('year')
    await attribute.getByPlaceholder('zh-CN').fill('年份')
    await choose(page, attribute.locator('.ant-select').nth(1), '整数')
    await attribute.locator('.ant-checkbox-input').first().check()
    const category = response(page, 'POST', 'admin/schools/east/resource-categories')
    await page.locator('main form button[type=submit]').click()
    expect((await category).status()).toBe(200)
    await page.goto(admin + '/resources/directories?school=east')
    const picker = page.locator('main .ant-select').first()
    await picker.click()
    const lookup = page.waitForResponse(
      (r) =>
        r.url().includes('/resource-courses?') &&
        new URL(r.url()).searchParams.get('q') === 'MATH101',
    )
    await picker.locator('input').fill('MATH101')
    expect(new URL((await lookup).url()).searchParams.get('limit')).toBe('30')
    await page
      .locator('.ant-select-item-option-content')
      .filter({ hasText: '高等数学' })
      .first()
      .click()
    await field(page, 'zh-CN').fill('期末复习')
    const directory = response(page, 'POST', 'admin/schools/east/resource-directories')
    await page.locator('main form button[type=submit]').click()
    expect((await directory).status()).toBe(200)
    await member.goto(web + '/courses')
    await login(member, 'member')
    await acceptTermsIfRequired(member)
    const courses = []
    const folders = []
    member.on('request', (request) => {
      const url = new URL(request.url())
      if (url.pathname === '/api/v1/schools/east/courses') courses.push(url.searchParams)
      if (url.pathname.endsWith('/resources/directories'))
        folders.push(url.searchParams.get('course_id'))
    })
    const list = await (
      await member.request.get(web + '/api/v1/schools/east/courses?limit=1')
    ).json()
    expect(list.total).toBeGreaterThan(60)
    await member.goto(web + '/resources/new?school=east')
    await field(member, 'resource-title').fill(title)
    expect(courses.length).toBeLessThanOrEqual(1)
    expect(folders).toEqual([])
    await member.locator('.page-back').click()
    await expect(member.getByRole('dialog')).toContainText('未保存的修改')
    await button(member.getByRole('dialog'), '取消').click()
    await field(member, 'resource-course').click()
    const matches = member.waitForResponse(
      (r) => r.url().includes('/courses?') && new URL(r.url()).searchParams.get('q') === 'MATH101',
    )
    await member.locator('.app-search-input').fill('MATH101')
    expect(new URL((await matches).url()).searchParams.get('limit')).toBe('20')
    await member.getByRole('option', { name: '高等数学', exact: true }).click()
    await chooseOption(member, field(member, 'resource-teacher'), '张示例')
    await chooseOption(member, field(member, 'resource-term'), 'Spring 2026')
    await chooseOption(member, field(member, 'resource-category'), '讲义')
    const tag = member.locator('.tag-entry')
    await tag.fill('Limits')
    await tag.press('Enter')
    await expect(member.locator('.tag-chip')).toContainText('Limits')
    const year = member.getByRole('spinbutton', { name: '年份' })
    await year.fill('2026')
    await chooseOption(member, field(member, 'resource-directory'), '期末复习')
    await button(member, '下一页').click()
    await expect(member.getByRole('link', { name: '阅读正文' })).toHaveAttribute(
      'href', '/legal/upload-license/versions/' + version,
    )
    await expect(field(member, 'upload-license')).not.toBeChecked()
    const text = 'Fundamental theorem of calculus'
    const pdf = await reader.pdf()
    await member.locator('input[type=file]').setInputFiles([
      { name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from(text) },
      { name: 'notes.pdf', mimeType: 'application/pdf', buffer: pdf },
    ])
    await expect(member.locator('.file')).toHaveCount(2)
    await expect(button(member, '提交')).toBeDisabled()
    await field(member, 'upload-license').check()
    const created = response(member, 'POST', 'schools/east/resources')
    await button(member, '提交').click()
    const saved = await created
    expect(saved.status()).toBe(200)
    const resource = await saved.json()
    await expect(member).toHaveURL(web + '/me/resources?school=east')
    await expect(member.locator('article').filter({ hasText: title })).toContainText('待审核')
    const mine = await member.request.get(
      web + '/api/v1/me/resources?short_code=' + resource.short_code,
    )
    expect(mine.status()).toBe(200)
    const [stored] = (await mine.json()).items
    expect(stored.version.attributes.year).toBe(2026)
    expect(stored.version.tags).toEqual(['Limits'])
    expect(stored.term_id).toBeTruthy()
    expect(stored.teacher_id).toBeTruthy()
    expect(folders).toEqual([stored.course_id])
    await button(member, '加载更多').click()
    await expect(member.locator('article')).toHaveCount(32)
    async function task(name) {
      await page.goto(admin + '/moderation/queue?school=east&module=resources')
      const row = page.locator('tr[data-row-key]').filter({ hasText: name }).first()
      await row.getByRole('button').last().click()
      const detail = page.getByTestId('moderation-split-detail')
      await expect(detail).toContainText(title)
      return detail
    }
    const pdfScripts = (tab) =>
      tab.evaluate(() =>
        performance
          .getEntriesByType('resource')
          .filter((entry) => /\/assets\/pdf(?:Canvas)?-.*\.js$/.test(entry.name))
          .map((entry) => new URL(entry.name).origin),
      )
    const pending = await task('新资料')
    await expect(pending.locator('a[target=_blank]')).toHaveCount(0)
    const approvedPreview = page.waitForResponse((r) => r.url().endsWith('/preview'))
    await button(pending, 'notes.txt').click()
    const modal = page.getByRole('dialog')
    await expect(modal.locator('pre')).toHaveText(text)
    expect((await approvedPreview).headers()['content-security-policy']).toContain('sandbox')
    await expect.poll(() => modal.evaluate((el) => el.contains(document.activeElement))).toBe(true)
    await page.keyboard.press('Escape')
    await expect(modal).not.toBeVisible()
    expect(await pdfScripts(page)).toEqual([])
    await button(pending, 'notes.pdf').click()
    const canvas = modal.locator('canvas')
    await expect.poll(() => canvas.evaluate((c) => c.width)).toBeGreaterThan(0)
    expect(await pdfScripts(page)).toEqual([admin, admin])
    const surface = await canvas.elementHandle()
    const sibling = await page.context().newPage()
    await sibling.goto(admin + '/resources?school=east')
    await sibling.getByTestId('account').click()
    await sibling.getByRole('menuitem', { name: '退出登录' }).click()
    await expect(modal).toHaveCount(0)
    expect(await surface.evaluate((c) => c.width)).toBe(0)
    await sibling.close()
    await login(page, 'admin')
    const panel = await task('新资料')
    await panel.locator('h3').first().click()
    const approved = page.waitForResponse(
      (r) => r.url().endsWith('/decisions') && r.request().method() === 'POST',
    )
    await page.keyboard.press('a')
    expect((await approved).status()).toBe(200)
    // Supersede the first version so the scoped operator must use a historical file.
    await member.goto(web + '/resources/' + resource.short_code + '/edit?school=east')
    await expect(field(member, 'resource-course')).toHaveText('高等数学')
    await member.getByLabel('简介').fill('Second edition')
    await button(member, '下一页').click()
    await field(member, 'upload-license').check()
    await button(member, '提交').click()
    await expect(member).toHaveURL(web + '/me/resources?school=east')
    const update = await task('资料更新')
    await update.locator('h3').first().click()
    const published = page.waitForResponse(
      (r) => r.url().endsWith('/decisions') && r.request().method() === 'POST',
    )
    await page.keyboard.press('a')
    expect((await published).status()).toBe(200)
    const role = await create('roles', {
      code: 'resource_operator',
      permissions: ['resources.moderate'],
    })
    const binding = await create('bindings', {
      username: 'member',
      role_id: role.id,
      school: 'east',
      campus: 'main',
      module: 'resources',
      group_id: '*',
    })
    const operator = await browser.newPage()
    operator.setDefaultTimeout(9000)
    try {
      await operator.goto(admin + '/resources?school=east')
      await login(operator, 'member')
      expect((await (await operator.request.get(admin + session)).json()).permissions).toEqual([
        'resources.moderate',
      ])
      const table = operator.locator('main tbody tr[data-row-key]')
      await expect(table).toHaveCount(30)
      await button(operator, '加载更多').click()
      await expect(table).toHaveCount(33)
      await button(table.filter({ hasText: title }), '版本与管理').click()
      const drawer = operator.locator('.ant-drawer-content')
      await expect(button(drawer, '隐藏内容')).toBeDisabled()
      await field(drawer, 'reason').fill('   ')
      await expect(button(drawer, '隐藏内容')).toBeDisabled()
      await field(drawer, 'reason').fill('Check history')
      await expect(button(drawer, '隐藏内容')).toBeEnabled()
      const previous = drawer.locator('.ant-card').filter({ hasText: '#1' })
      await expect(previous).toContainText('历史版本')
      const file = stored.version.files.find((f) => f.display_name === 'notes.pdf')
      const historical = response(
        operator,
        'GET',
        `admin/resources/${resource.id}/versions/${stored.version.id}/files/${file.id}/preview`,
      )
      await button(previous.locator('p').filter({ hasText: 'notes.pdf' }), '预览').click()
      expect((await historical).status()).toBe(200)
      await expect
        .poll(() => operator.locator('.ant-modal canvas').evaluate((c) => c.width))
        .toBeGreaterThan(0)
      await operator.locator('.ant-modal-close').click()
      await writeFixture(page, admin, 'delete', 'admin/bindings/' + binding.id, {}, 204)
      const denied = operator.waitForResponse((r) => r.url().endsWith('/preview'))
      await button(previous.locator('p').filter({ hasText: 'notes.txt' }), '预览').click()
      expect((await denied).status()).toBe(403)
      await expect(operator.locator('.ant-modal')).toHaveCount(0)
      await expect(drawer).toHaveCount(0)
    } finally {
      await operator.close()
    }
    await reader.goto(web + '/courses')
    await login(reader, 'admin')
    await acceptTermsIfRequired(reader)
    reader.on('request', (request) => {
      if (/^\/api\/v1\/resources\/[^/]+\/files\/[^/]+\/preview$/.test(new URL(request.url()).pathname))
        errors.push(request.url())
    })
    await reader.goto(web + '/search?q=calclus&kind=resource')
    await reader.getByText(title, { exact: true }).first().click()
    await expect(button(reader, 'notes.txt')).toBeVisible()
    const ticketRes = reader.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().endsWith('/download-ticket'),
    )
    const textDownload = reader.waitForEvent('download')
    await button(reader.locator('.resources'), '下载').click()
    const ticket = await ticketRes
    expect(ticket.status()).toBe(200)
    expect((await textDownload).suggestedFilename()).toBe('notes.txt')
    const { download_path: download } = await ticket.json()
    const part = await reader.request.get(web + download, { headers: { Range: 'bytes=1-4' } })
    expect(part.status()).toBe(206)
    expect(await part.text()).toBe(text.slice(1, 5))
    expect(await pdfScripts(reader)).toEqual([])
    await button(reader, 'notes.pdf').click()
    await expect(reader.locator('.resources .chosen')).toHaveText('notes.pdf')
    const pdfDownload = reader.waitForEvent('download')
    await button(reader.locator('.resources'), '下载').click()
    expect((await pdfDownload).suggestedFilename()).toBe('notes.pdf')
    await expect(reader.locator('.resources canvas, .resources pre')).toHaveCount(0)
    expect(await pdfScripts(reader)).toEqual([])
    const opened = []
    reader.on('request', (r) => {
      const url = new URL(r.url())
      if (url.pathname === '/api/v1/schools/east/courses') opened.push(url.searchParams)
    })
    await reader.goto(web + '/resources?school=east')
    await expect(reader.locator('article')).toHaveCount(30)
    expect(opened.length).toBeLessThanOrEqual(1)
    await button(reader, '加载更多').click()
    await expect(reader.locator('article')).toHaveCount(33)
    await reader.locator('aside .app-select-trigger').first().click()
    await reader.locator('.app-search-input').fill('MATH101')
    await reader.getByRole('option', { name: '高等数学', exact: true }).click()
    await chooseOption(reader, reader.locator('aside .app-select-trigger').nth(1), '期末复习')
    await button(reader, '讲义').click()
    await chooseOption(reader, reader.locator('.browse-toolbar .sort .app-select-trigger'), '标题')
    await chooseOption(reader, reader.locator('aside .app-select-trigger').nth(2), '年份')
    await reader.locator('aside input[aria-label="年份"]').fill('2026')
    await reader.locator('.browse-toolbar').getByRole('searchbox').fill('workbook')
    await expect(reader).toHaveURL(/q=workbook/)
    const shared = reader.url()
    expect(Object.fromEntries(new URL(shared).searchParams)).toMatchObject({
      course_id: stored.course_id,
      directory_id: stored.directory_id,
      category_id: stored.version.category_id,
      q: 'workbook',
      field: 'year',
      value: '2026',
      sort: 'title',
    })
    opened.length = 0
    await reader.reload()
    await expect(reader.locator('aside .app-select-trigger').first()).toHaveText('高等数学')
    expect(opened.map((p) => p.get('id'))).toEqual([stored.course_id])
    const card = reader.locator('article').filter({ hasText: title })
    await card.getByText(title).click()
    await expect(button(reader, 'notes.txt')).toBeVisible()
    await reader.locator('.page-back').click()
    await expect(reader).toHaveURL(shared)
    await expect(card.getByRole('checkbox')).toHaveCount(0)
    await button(reader, '批量下载').click()
    await expect(card.getByRole('checkbox')).toHaveCount(2)
    await card.getByRole('checkbox').first().check()
    await card.getByRole('checkbox').last().check()
    const archive = reader.waitForEvent('download')
    await reader.getByRole('button', { name: /打包下载/ }).click()
    const zip = await archive
    expect(await zip.failure()).toBeNull()
    expect(zip.suggestedFilename()).toMatch(/\.zip$/)
    await reader.setViewportSize({ width: 375, height: 812 })
    await changeLanguage(reader, 'ar-EG')
    await expect(reader.locator('html')).toHaveAttribute('dir', 'rtl')
    await noOverflow(reader)
    await card.getByText(title).click()
    await expect(button(reader, 'notes.txt')).toBeVisible()
    await noOverflow(reader)
    await changeLanguage(reader, 'zh-CN')
    await button(reader, '举报').click()
    await reader.getByRole('dialog').locator('textarea').fill('M3a test')
    const reported = response(reader, 'POST', 'resources/' + resource.id + '/requests')
    await button(reader.getByRole('dialog'), '提交').click()
    expect((await reported).status()).toBe(200)
    await page.goto(admin + '/moderation/queue?school=east&module=resources&state=all')
    const queue = page.locator('tr[data-row-key]')
    await expect(queue.filter({ hasText: '新资料' })).toHaveCount(1)
    await expect(queue.filter({ hasText: '资料举报' })).toHaveCount(1)
    async function filterQueue(field, label, expected) {
      const select = page
        .locator('.ant-select')
        .filter({ has: page.locator('#moderationview-field-' + field) })
      await select.locator('.ant-select-selector').click()
      const result = response(page, 'GET', 'admin/moderation/tasks')
      await page.locator('.ant-select-dropdown:visible').getByText(label, { exact: true }).click()
      const filtered = await result
      expect(filtered.status()).toBe(200)
      expect(new URL(filtered.url()).searchParams.get('content_kind')).toBe('resource_report')
      await expect(page).toHaveURL(/content_kind=resource_report/)
      await expect(queue).toHaveCount(expected)
    }
    await filterQueue('2', '资料举报', 1)
    await expect(queue).toContainText('资料举报')
    await filterQueue('1', '待处理', 1)
    await filterQueue('category', '违法违规', 0)
    const report = await task('资料举报')
    await report.locator('h3').first().click()
    await page.keyboard.press('h')
    const hidden = page.waitForResponse(
      (r) => r.url().endsWith('/decisions') && r.request().method() === 'POST',
    )
    await button(report, '保存处理决定').click()
    expect((await hidden).status()).toBe(200)
    expect((await reader.request.get(web + download)).status()).toBe(404)
    expect((await reader.request.get(zip.url())).status()).toBe(404)
    await reader.evaluate(() => window.dispatchEvent(new Event('focus')))
    await expect(reader.locator('.resources [role=alert]')).toBeVisible()
    await expect(button(reader, '下载')).toHaveCount(0)

    await member.goto(web + '/resources/new?school=east&course_id=' + stored.course_id)
    const disposable = 'Temporary worksheet'
    await field(member, 'resource-title').fill(disposable)
    await chooseOption(member, field(member, 'resource-category'), '讲义')
    const optional = member.getByRole('spinbutton', { name: '年份' })
    await optional.fill('2025')
    await optional.fill('')
    await button(member, '下一页').click()
    await field(member, 'upload-license').check()
    await member
      .locator('input[type=file]')
      .setInputFiles({ name: 'draft.txt', mimeType: 'text/plain', buffer: Buffer.from(disposable) })
    const creating = response(member, 'POST', 'schools/east/resources')
    await button(member, '提交').click()
    const draft = await (await creating).json()
    await expect(member).toHaveURL(web + '/me/resources?school=east')
    const personal = member.locator('article').filter({ hasText: disposable })
    const confirmation = member.getByRole('dialog')
    for (const [name, method, path] of [
      ['撤回', 'POST', '/withdraw'],
      ['删除', 'DELETE', ''],
    ]) {
      await button(personal, name).click()
      await expect(confirmation).toContainText(disposable)
      await button(confirmation, '取消').click()
      await expect(confirmation).not.toBeVisible()
      await button(personal, name).click()
      const changed = response(member, method, 'resources/' + draft.id + path)
      await button(confirmation, '确认').click()
      expect((await changed).status()).toBe(200)
      await expect(confirmation).not.toBeVisible()
      if (name === '撤回') {
        const draftList = await member.request.get(
          web + '/api/v1/me/resources?short_code=' + draft.short_code,
        )
        expect((await draftList.json()).items[0].version.attributes ?? {}).not.toHaveProperty(
          'year',
        )
      }
    }
    await expect(personal).toHaveCount(0)
    const manager = await create('roles', {
      code: 'directory_operator',
      permissions: ['resources.manage'],
    })
    const managed = await create('bindings', {
      username: 'member',
      role_id: manager.id,
      school: 'east',
      campus: '*',
      module: 'resources',
      group_id: '*',
    })
    await member.goto(admin + '/resources/directories?school=east&course_id=' + stored.course_id)
    await expect(member.locator('main .ant-select-selection-item').first()).toHaveText('高等数学')
    await button(member, '期末复习').click()
    const remove = button(member.locator('main form'), '删除')
    await field(member, 'reason').fill('  ')
    await expect(remove).toBeDisabled()
    await expect(member.locator('main form button[type=submit]')).toBeDisabled()
    await field(member, 'reason').fill('Inspect confirmation')
    await expect(member.locator('main form button[type=submit]')).toBeEnabled()
    await remove.click()
    await expect(member.locator('.ant-popconfirm')).toContainText('删除此目录吗？')
    await button(member.locator('.ant-popconfirm'), '取消').click()
    await writeFixture(page, admin, 'delete', 'admin/bindings/' + managed.id, {}, 204)
    expect(errors).toEqual([])
  } finally {
    await Promise.all([member.close(), reader.close()])
  }
})
