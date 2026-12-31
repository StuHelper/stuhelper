import { expect, test } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  button,
  chooseOption,
  field,
  login,
  response,
  temporaryPolicy,
  web,
  writeFixture,
} from './helpers.mjs'

const desk = admin + (process.env.VITE_BASE || '/')
const home = web + '/schools/east/wiki'
const api = 'schools/east/wiki'
const queue = desk + 'moderation/queue?school=east'
const cm = (page) => page.locator('.cm-content')
async function add(page, text) {
  await cm(page).click()
  await page.keyboard.press('Control+End')
  await page.keyboard.press('Enter')
  await page.keyboard.insertText(text)
}
async function pick(page, selector, text) {
  const control = (await selector.evaluate((el) => el.matches('input')))
    ? selector.locator('xpath=ancestor::div[contains(@class,"ant-select-selector")][1]')
    : selector
  await control.click()
  await page
    .locator('.ant-select-dropdown:visible .ant-select-item-option')
    .filter({ hasText: text })
    .first()
    .click()
}
async function waitImage(locator) {
  await expect(locator).toHaveAttribute('src', /^blob:/)
  await expect.poll(() => locator.evaluate((img) => img.naturalWidth)).toBeGreaterThan(0)
}
async function ok(promise, status = 200) {
  const res = await promise
  expect(res.status(), await res.text()).toBe(status)
  expect(res.headers()['cache-control']).toBe('no-store')
  return res.json()
}
async function act(page, control, path, method = 'POST') {
  const result = response(page, method, path)
  await control.click()
  const res = await result
  expect(res.request().headers()['idempotency-key']).toBeTruthy()
  return ok(res)
}

test('Wiki collaboration • drafts, scoped review, conflicts, patrol and governance', async ({
  page,
  browser,
}) => {
  test.setTimeout(150000)
  const root = await browser.newPage()
  const reviewer = await browser.newPage()
  const manager = await browser.newPage()
  const other = await page.context().newPage()
  const errors = []
  for (const tab of [page, root, reviewer, manager, other]) {
    tab.setDefaultTimeout(10000)
    tab.on('pageerror', (error) => errors.push(error.message))
  }
  const grants = []
  const write = (path, data) => writeFixture(root, admin, 'post', 'admin/' + path, data)
  async function grant(username, permissions, group_id) {
    const role = await write('roles', { code: username + '_scope', permissions })
    grants.push(
      await write('bindings', {
        username,
        role_id: role.id,
        school: 'east',
        campus: '*',
        module: 'wiki',
        group_id,
      }),
    )
  }
  async function consent(tab) {
    await writeFixture(tab, admin, 'post', 'auth/consents', {
      documents: [
        { document_key: 'terms', version: 'v2026-01' },
        { document_key: 'privacy', version: 'v2026-01' },
      ],
    })
  }
  await root.goto(queue)
  await login(root, 'admin')
  await consent(root)
  const policy = await temporaryPolicy(root, admin, 'wiki.edit_mode', 'east')
  try {
    const scripts = []
    page.on('request', (req) => {
      if (req.resourceType() === 'script') scripts.push(req.url())
    })
    await page.goto(web + '/courses?school=east')
    await login(page, 'member')
    await acceptTermsIfRequired(page)
    await page.goto(home)
    await page.getByRole('navigation', { name: '词条目录' }).getByText('校园服务手册').click()
    await expect(page.getByRole('heading', { name: '校园服务手册', exact: true })).toBeVisible()
    expect(scripts.some((s) => /cm-view-|WikiCodeMirror-/.test(s))).toBe(false)
    const code = new URL(page.url()).pathname.split('/').at(-2)
    const path = api + '/pages/' + code
    const read = home + '/p/' + code
    const edit = read + '/edit'
    const entry = await (await page.request.get(web + '/api/v1/' + path)).json()
    const group = 'wiki.' + entry.section.id
    await grant('wiki_reviewer', ['moderation.decide', 'wiki.moderate'], group)
    await grant('wiki_manager', ['wiki.manage'], '*')
    await reviewer.goto(queue + '&module=*&group_id=*')
    await login(reviewer, 'wiki_reviewer', 'demo-member')
    await consent(reviewer)
    // Simulate a missing editor chunk only. All HTTP APIs still use the real backend.
    const editorChunk = /\/WikiCodeMirror-[^/]+\.js$/
    await other.route(editorChunk, route => route.abort())
    await other.goto(edit)
    const fallback = other.locator('textarea[aria-label="Markdown"]')
    await expect(fallback).toBeVisible()
    await other.unroute(editorChunk)
    await fallback.press('Control+End')
    await fallback.press('Enter')
    await fallback.pressSequentially('parallel note')
    await button(other, '重试 CodeMirror').click()
    await expect(cm(other)).toContainText('parallel note')
    await field(other, 'summary').fill('concurrent edit')
    await page.getByRole('link', { name: '编辑词条' }).click()
    await add(page, 'edited by member')
    const search = response(page, 'GET', api + '/search')
    await page.keyboard.press('Enter')
    await page.keyboard.insertText('[[借阅')
    expect((await search).status()).toBe(200)
    await page.locator('.cm-tooltip-autocomplete li').filter({ hasText: '借阅常见问题' }).click()
    await expect(cm(page)).toContainText('[借阅常见问题](wiki://')
    await page.keyboard.press('Enter')
    const png = await page.screenshot({ clip: { x: 0, y: 0, width: 32, height: 32 } })
    const uploaded = response(page, 'POST', 'media/uploads')
    const preview = page.waitForResponse(
      async (r) => r.url().endsWith('/wiki/preview') && r.ok() && (await r.json()).images.length === 1,
    )
    await page
      .locator('input[type=file]')
      .setInputFiles({ name: 'guide.png', mimeType: 'image/png', buffer: png })
    expect((await uploaded).status()).toBe(200)
    await ok(preview)
    const rendered = page.getByTestId('wiki-preview')
    await waitImage(rendered.locator('img'))
    await expect(rendered.locator('script')).toHaveCount(0)
    await field(page, 'summary').fill('update with image')
    const draft = page.waitForResponse(
      (r) => r.url().includes('/wiki/me/drafts/') && r.request().method() === 'PUT',
    )
    const draftImage = page.waitForResponse(
      (r) => r.url().includes('/wiki/me/drafts/') && r.url().includes('/images/'),
    )
    await button(page, '保存草稿').click()
    await ok(draft)
    expect((await draftImage).headers()['cache-control']).toBe('no-store')
    await waitImage(rendered.locator('img'))
    const submission = await act(page, button(page, '提交审核'), path + '/submissions')
    expect(submission.state).toBe('waiting')
    await expect(page.getByTestId('wiki-proposal')).toContainText('待审核')
    await page.getByTestId('wiki-proposal').locator('summary').click()
    await waitImage(page.getByTestId('wiki-proposal').locator('img'))

    // The reviewer holds a single board delegation. An unfiltered Wiki queue
    // must retain its module, while an unauthorized board clears both filters.
    const triage = desk + 'moderation/triage?school=east&module=wiki'
    for (const board of ['', '&group_id=wiki.00000000-0000-4000-8000-000000000001']) {
      const tasks = response(reviewer, 'GET', 'admin/moderation/tasks')
      await reviewer.goto(triage + board)
      const res = await tasks
      const params = new URL(res.url()).searchParams
      expect(params.get('module')).toBe(board ? null : 'wiki')
      expect(params.has('group_id')).toBe(false)
      expect((await ok(res)).items.map((item) => item.id)).toEqual([submission.task_id])
      await expect(reviewer.getByTestId('triage-card')).toContainText('edited by member')
    }

    async function expectOptionalCategory(label = '驳回') {
      await button(reviewer, label).click()
      const sheet = reviewer.locator('.ant-drawer-content:visible')
      await field(sheet, 'reason').fill('review without a violation')
      await expect(button(sheet, '保存处理决定')).toBeEnabled()
      await sheet.locator('.ant-drawer-close').click()
      await expect(sheet).toBeHidden()
    }
    await expectOptionalCategory()
    await reviewer.goto(queue + '&module=*&group_id=*')
    await pick(reviewer, reviewer.locator('#moderationview-field-module'), '知识库')
    const scoped = (kind) =>
      reviewer.waitForResponse((r) => {
        const url = new URL(r.url())
        return url.pathname.endsWith('/moderation/' + kind) && url.searchParams.get('group_id') === group
      })
    const filtered = [scoped('tasks'), scoped('summary')]
    await pick(reviewer, reviewer.getByTestId('wiki-section-filter'), '校园服务')
    for (const res of filtered) await ok(res)
    const taskImage = reviewer.waitForResponse((r) =>
      r.url().includes('/wiki/tasks/' + submission.task_id + '/images/'),
    )
    const row = reviewer.locator('tr').filter({ hasText: '词条提案' })
    await button(row, '处理').click()
    const detail = reviewer.getByTestId('moderation-split-detail')
    await expect(detail.getByTestId('text-diff')).toContainText('edited by member')
    await expect(detail).toContainText('update with image')
    await waitImage(detail.getByTestId('wiki-task-image'))
    expect((await taskImage).headers()['cache-control']).toBe('no-store')
    async function decide(action, id) {
      await pick(reviewer, reviewer.locator('#decisionpanel-field-1'), action)
      await field(detail, 'reason').fill('reviewed revision')
      await act(reviewer, button(detail, '保存处理决定'), 'admin/moderation/tasks/' + id + '/decisions')
      await expect(detail).toHaveCount(0)
    }
    await decide('通过', submission.task_id)
    await page.goto(read)
    await expect(page.locator('article')).toContainText('edited by member')
    await page.getByRole('link', { name: '历史版本' }).click()
    await chooseOption(page, field(page, 'from'), '第 1 版')
    await chooseOption(page, field(page, 'to'), '第 2 版')
    await expect(page.getByTestId('text-diff')).toContainText('edited by member')
    await button(page, '第 2 版').click()
    await waitImage(page.locator('article img'))

    const stale = response(other, 'POST', path + '/submissions')
    await button(other, '提交审核').click()
    expect((await ok(stale, 409)).code).toBe('wiki_base_changed')
    const comparison = other.getByTestId('wiki-conflict').getByTestId('text-diff')
    await expect(comparison).toContainText('edited by member')
    await expect(comparison).toContainText('parallel note')
    await add(other, 'merged with edited by member')
    const merged = await act(other, button(other, '提交审核'), path + '/submissions')
    expect(merged.state).toBe('waiting')
    await act(other, button(other, '撤回'), api + '/me/submissions/' + merged.submission_id + '/withdraw')
    await grant('member', ['wiki.edit.trusted', 'wiki.moderate'], group)
    await policy.update('trusted_publish', 'Verify trusted publication')
    await page.goto(edit)
    await expect(field(page, 'request_review')).not.toBeChecked()
    await add(page, 'trusted update')
    await field(page, 'summary').fill('fast revision')
    const published = await act(page, button(page, '直接发布'), path + '/submissions')
    expect(published.state).toBe('published')
    await expect(page.locator('article')).toContainText('trusted update')
    async function patrol(tab) {
      await tab.goto(desk + 'wiki?school=east&tab=patrol&code=' + code)
      await expect(tab.getByRole('tab', { name: '发布后复核' })).toHaveAttribute('aria-selected', 'true')
      await expect(tab.getByText(/待复核 1 篇，最长已等待/)).toBeVisible()
      await button(tab, '对比修订').click()
      await expect(tab.getByTestId('text-diff')).toContainText('trusted update')
    }
    await patrol(other)
    await expect(button(other, '复核通过')).toBeDisabled()
    await expect(other.getByText('不可复核本人修订')).toBeVisible()
    await patrol(reviewer)
    await expect(button(reviewer, '复核通过')).toBeDisabled()
    await field(reviewer, 'reason').fill('independent check')
    await act(reviewer, button(reviewer, '复核通过'), 'admin/' + path + '/checks')
    await reviewer.getByRole('tab', { name: '词条治理' }).click()
    await expect(field(reviewer, 'short_code')).toHaveValue(code)
    const dialog = reviewer.getByRole('dialog')
    await button(reviewer, '隐藏词条').click()
    await field(dialog, 'reason').fill('check hidden rollback')
    await act(reviewer, button(dialog, '隐藏词条'), 'admin/' + path + '/visibility')
    await expect(button(reviewer, '恢复词条')).toBeVisible()
    await button(reviewer, '恢复此版本').first().click()
    await expect(dialog).toContainText('系统将用第 2 版创建新修订并发布。词条会重新显示，请核对所属学校和校区。')
    await field(dialog, 'reason').fill('restore verified source')
    await field(dialog, 'summary').fill('restore v2')
    const rolled = await act(reviewer, button(dialog, '恢复并重新发布'), 'admin/' + path + '/rollbacks')
    expect(rolled.checked_from_revision_id).toBeTruthy()
    await page.goto(read + '/history')
    await expect(button(page, '第 4 版')).toBeVisible()
    await expect(page.getByText(/restore v2/)).toBeVisible()
    await button(page, '与上一版比较').click()
    await expect(page.getByTestId('text-diff')).toContainText('trusted update')

    await page.goto(read)
    await button(page, '举报内容').click()
    const report = page.getByRole('dialog')
    await chooseOption(page, field(report, 'category'), '广告垃圾')
    await field(report, 'reason').fill('check reported revision')
    const ticket = await act(page, button(report, '提交'), path + '/reports')
    await expect(report).toContainText('待审核')
    await page.keyboard.press('Escape')
    await expect(report).toBeHidden()
    await button(page, '举报内容').click()
    await expect(field(report, 'reason')).toHaveValue('')
    await page.keyboard.press('Escape')
    await reviewer.goto(triage + '&group_id=' + group)
    await expect(reviewer.getByTestId('triage-card')).toContainText('check reported revision')
    await expectOptionalCategory('驳回举报并保留词条')
    await reviewer.goto(queue + '&module=wiki&group_id=' + group)
    const reportRow = reviewer.locator('tr').filter({ hasText: '词条举报' })
    await expect(reportRow.getByRole('checkbox')).toBeDisabled()
    await button(reportRow, '处理').click()
    await expect(detail).toContainText('check reported revision')
    await expect(detail).toContainText('被举报版本号')
    await expect(detail).toContainText(entry.section.names['zh-CN'])
    await expect(detail).not.toContainText(group)
    await expect(detail).not.toContainText('spam')
    await expect(detail.getByText('check reported revision', { exact: false })).toHaveCount(1)
    await decide('驳回举报并保留词条', ticket.id)

    await reviewer.goto(desk + 'wiki?school=east')
    await field(reviewer, 'short_code').fill(code)
    await button(reviewer, '按短码查询').click()
    await button(reviewer, '调整保护等级').click()
    await pick(reviewer, dialog.getByTestId('wiki-level'), '仅审核员')
    await field(dialog, 'reason').fill('protect')
    await act(reviewer, button(dialog, '调整保护等级'), 'admin/' + path + '/protection', 'PUT')
    await manager.goto(desk + 'wiki/sections?school=east')
    await login(manager, 'wiki_manager', 'demo-member')
    await consent(manager)
    await button(manager, '新建板块').click()
    const create = manager.getByRole('dialog')
    await field(create, 'slug').fill('guides')
    await field(create, 'zh-CN').fill('指南汇编')
    await field(create, 'reason').fill('new section')
    const section = await act(manager, button(create, '新建板块'), 'admin/' + api + '/sections')
    await pick(manager, manager.getByTestId('wiki-quick-select'), code)
    await expect(field(manager, 'short_code')).toHaveValue(code)
    await expect(manager.getByTestId('wiki-destination')).toBeVisible()
    await manager.goto(desk + 'wiki/sections?school=east&code=' + code)
    await expect(field(manager, 'short_code')).toHaveValue(code)
    await expect(manager.getByTestId('wiki-destination')).toBeVisible()
    await pick(manager, manager.getByTestId('wiki-destination'), '指南汇编')
    await field(manager, 'reason').fill('relocate')
    await act(manager, button(manager, '移动词条'), 'admin/' + path + '/move')
    expect(await (await page.request.get(web + '/api/v1/' + path)).json()).toMatchObject({
      protection: 'reviewers',
      section: { id: section.id },
    })
    expect(errors).toEqual([])
  } finally {
    for (const grant of grants)
      await writeFixture(root, admin, 'delete', 'admin/bindings/' + grant.id, {}, 204)
    await policy.restore()
    await Promise.all([root.close(), reviewer.close(), manager.close()])
  }
})

test('Wiki collaboration • mobile new page, private draft and same-account stale save', async ({ page }) => {
  test.setTimeout(60000)
  await page.setViewportSize({ width: 375, height: 812 })
  const editorScripts = []
  page.on('request', (req) => {
    if (req.resourceType() === 'script' && /cm-view-|WikiCodeMirror-/.test(req.url()))
      editorScripts.push(req.url())
  })
  await page.goto(web + '/courses?school=east')
  await login(page, 'member')
  await acceptTermsIfRequired(page)
  await page.goto(home)
  await page.getByRole('link', { name: '新建词条' }).click()
  const source = page.getByRole('textbox', { name: 'Markdown' })
  await field(page, 'title').fill('Mobile guide')
  await source.fill('# Mobile guide\n\n<script>alert(1)</script>\n\nPublic note')
  await expect(page.getByTestId('wiki-preview')).toContainText('Public note')
  await expect(page.getByTestId('wiki-preview').locator('script')).toHaveCount(0)
  await expect(cm(page)).toHaveCount(0)
  const first = await act(page, button(page, '保存草稿'), api + '/pages')
  const edit = home + '/p/' + first.page.short_code + '/edit'
  await expect(page).toHaveURL(edit)
  await expect(source).toHaveValue(/Public note/)
  const second = await page.context().newPage()
  await second.setViewportSize({ width: 375, height: 812 })
  await second.goto(home)
  await second.getByText('我的草稿与提案').click()
  const mine = second.locator('details').getByRole('link', { name: /Mobile guide/ })
  await expect(mine.locator('time')).toHaveAttribute('datetime', /T/)
  await mine.click()
  await expect(second).toHaveURL(edit)
  const otherSource = second.getByRole('textbox', { name: 'Markdown' })
  await otherSource.fill('stale copy')
  await second.locator('.page-back').click()
  const dialog = second.getByRole('dialog')
  await expect(dialog).toContainText('未保存的修改')
  await button(dialog, '取消').click()
  await expect(otherSource).toHaveValue('stale copy')
  await button(second, '删除草稿').click()
  await expect(dialog).toContainText('Mobile guide')
  await expect(dialog).toContainText('最后更新于')
  await field(page, 'title').fill('New mobile guide')
  await source.fill('mobile revision')
  const png = await page.screenshot({ clip: { x: 0, y: 0, width: 32, height: 32 } })
  await page.locator('input[type=file]').setInputFiles({ name: 'mobile.png', mimeType: 'image/png', buffer: png })
  await expect(source).toHaveValue(/wiki-asset:/)
  const save = api + '/me/drafts/' + first.draft.id
  const saved = response(page, 'PUT', save)
  await button(page, '保存草稿').click()
  const updated = await ok(saved)
  const staleDelete = response(second, 'DELETE', save)
  await button(dialog, '确认').click()
  expect((await ok(staleDelete, 409)).code).toBe('wiki_draft_changed')
  await expect(otherSource).toHaveValue('stale copy')
  const image = second.waitForResponse((r) => r.url().includes(save + '/images/'))
  await button(second, '放弃修改并重新加载').click()
  await expect(otherSource).toHaveValue(updated.markdown)
  await expect(field(second, 'title')).toHaveValue('New mobile guide')
  expect((await image).status()).toBe(200)
  await waitImage(second.getByTestId('wiki-preview').locator('img'))
  await otherSource.fill('stale copy')
  await field(page, 'summary').fill('another edit')
  await page.context().setOffline(true)
  try {
    await button(page, '保存草稿').click()
    await expect(page.locator('.stack-lg > [role=alert]').first()).toBeVisible()
    await expect(button(page, '放弃修改并重新加载')).toHaveCount(0)
    await expect(field(page, 'summary')).toHaveValue('another edit')
    await expect(source).toHaveValue(updated.markdown)
  } finally {
    await page.context().setOffline(false)
  }
  const again = response(page, 'PUT', save)
  await button(page, '保存草稿').click()
  await ok(again)
  const stale = response(second, 'PUT', save)
  await button(second, '保存草稿').click()
  expect((await ok(stale, 409)).code).toBe('wiki_draft_changed')
  await expect(second.getByRole('alert')).toContainText('草稿在别处改过')
  await expect(second.getByRole('textbox', { name: 'Markdown' })).toHaveValue('stale copy')
  await second.close()
  await button(page, '删除草稿').click()
  const deleted = response(page, 'DELETE', save)
  await button(page.getByRole('dialog'), '确认').click()
  expect((await deleted).status()).toBe(204)
  await expect(page).toHaveURL(home)
  expect(editorScripts).toEqual([])
})
