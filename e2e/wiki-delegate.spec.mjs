import { expect, test } from '@playwright/test'
import { admin, button, field, login, response, temporaryPolicy, web, writeFixture } from './helpers.mjs'

const desk = admin + (process.env.VITE_BASE || '/') + 'wiki/delegations?school=east'
const base = 'schools/east/wiki'
const endpoint = 'admin/' + base + '/delegations'
const target = 'wiki_reviewer'

async function consent(page) {
  await writeFixture(page, admin, 'post', 'auth/consents', {
    documents: [
      { document_key: 'terms', version: 'v2026-01' },
      { document_key: 'privacy', version: 'v2026-01' },
    ],
  })
}
async function read(page, path) {
  const response = await page.request.get(admin + '/api/v1/' + path)
  expect(response.status(), path).toBe(200)
  return response.json()
}
async function select(page, id, ...labels) {
  const menu = page.getByTestId(id)
  await menu.locator('.ant-select-selector').click()
  for (const label of labels)
    await page.locator('.ant-select-dropdown:visible .ant-select-item-option').filter({ hasText: label }).click()
  if (labels.length > 1) await page.keyboard.press('Escape')
}

test('Wiki delegations • preview, grant, approve, publish and revoke one section', async ({ page, browser }) => {
  test.setTimeout(90000)
  const root = await browser.newPage()
  const user = await browser.newPage()
  const errors = []
  for (const tab of [root, user, page]) {
    tab.setDefaultTimeout(10000)
    tab.on('pageerror', (error) => errors.push(error.message))
  }
  await root.goto(desk)
  await login(root, 'admin')
  await consent(root)
  const policy = await temporaryPolicy(root, admin, 'wiki.edit_mode', 'east')
  const role = await writeFixture(root, admin, 'post', 'admin/roles', {
    code: 'wiki_delegator',
    permissions: ['wiki.delegate', 'wiki.moderate', 'moderation.decide', 'wiki.edit.trusted'],
  })
  const operator = await writeFixture(root, admin, 'post', 'admin/bindings', {
    username: 'wiki_manager', role_id: role.id, school: 'east', campus: '*', module: 'wiki', group_id: '*',
  })
  const keys = new Set()
  async function submit(control, suffix) {
    const request = response(page, 'POST', endpoint + suffix)
    await control.click()
    const res = await request
    expect(res.status(), await res.text()).toBe(200)
    expect(res.headers()['cache-control']).toBe('no-store')
    if (suffix !== '/preview') {
      const key = res.request().headers()['idempotency-key']
      expect(key).toBeTruthy()
      expect(keys.has(key)).toBe(false)
      keys.add(key)
    }
    return res.json()
  }
  async function grant(label, ...sections) {
    await button(page, '新建委派').click()
    const form = page.locator('.ant-drawer-content:visible')
    await field(form, 'username').fill(target)
    await select(page, 'grant-template', label)
    await expect(form).toContainText(label === '板块审核员' ? 'moderation.decide' : 'wiki.edit.trusted')
    await select(page, 'grant-sections', ...sections)
    await field(form, 'username').click()
    await expect(button(form, '确认委派')).toHaveCount(0)
    const preview = await submit(button(form, '预览生效范围'), '/preview')
    expect(preview.to_create).toHaveLength(sections.length)
    expect(preview.target.username).toBe(target)
    const plan = page.getByTestId('delegation-preview')
    await expect(plan).toContainText('将新增 (' + sections.length + ')')
    for (const section of sections) await expect(plan).toContainText(section)
    await expect(button(form, '确认委派')).toBeDisabled()
    await field(form, 'reason').fill('Assign selected sections')
    const result = await submit(button(form, '确认委派'), '')
    expect(result.created_bindings).toHaveLength(sections.length)
    await expect(form).toHaveCount(0)
    return result
  }
  try {
    await page.goto(desk)
    await login(page, 'wiki_manager', 'demo-member')
    await consent(page)
    await expect(page.getByRole('heading', { name: '知识库委派' })).toBeVisible()
    await grant('板块审核员', '校园服务')
    const granted = await grant('授权编辑者', '校园服务', '阅读空间')
    expect(granted.bindings).toHaveLength(3)
    await expect(page.locator('tr').filter({ hasText: target })).toHaveCount(3)

    await user.goto(web + '/courses?school=east')
    await login(user, target, 'demo-member')
    await consent(user)
    const { pages } = await read(user, base + '/tree')
    const services = pages.find((p) => p.title === '校园服务手册')
    const reading = pages.find((p) => p.title === '阅览室指南')
    const apiPath = (item) => base + '/pages/' + item.short_code
    const entry = await read(root, apiPath(services))
    const change = await writeFixture(root, admin, 'post', apiPath(services) + '/submissions', {
      title: entry.revision.title, slug: entry.revision.slug, markdown: 'Proposal for section review', summary: 'Update',
      base_revision_id: entry.revision.id, expected_page_revision: 1,
    })
    expect(change.state).toBe('waiting')
    await writeFixture(user, admin, 'post', 'admin/moderation/tasks/' + change.task_id + '/decisions', {
      action: 'approve', reason: 'Checked', expected_revision: 1,
    })
    expect((await read(user, apiPath(services))).revision.origin).toBe('review')
    expect((await user.request.get(admin + '/api/v1/admin/' + apiPath(reading))).status()).toBe(403)
    await policy.update('trusted_publish', 'Verify delegated publication')
    const edit = web + '/' + base + '/p/' + reading.short_code + '/edit'
    await user.goto(edit)
    await user.locator('.cm-content').click()
    await user.keyboard.press('Control+End')
    await user.keyboard.press('Enter')
    await user.keyboard.insertText('Delegated publication')
    await field(user, 'summary').fill('Publish in the reading section')
    const published = response(user, 'POST', apiPath(reading) + '/submissions')
    await button(user, '直接发布').click()
    expect((await (await published).json()).state).toBe('published')
    await expect(user.locator('article')).toContainText('Delegated publication')

    await select(page, 'filter-template', '授权编辑者')
    await expect(page.locator('tr').filter({ hasText: target })).toHaveCount(2)
    await select(page, 'filter-section', '阅读空间')
    const row = page.locator('tr').filter({ hasText: target })
    await expect(row).toHaveCount(1)
    await button(row, '撤销委派').click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toContainText('阅读空间')
    await field(dialog, 'reason').fill('Revoke one section only')
    const after = await submit(button(dialog, '确认撤销'), '/revoke')
    expect(after.remaining_bindings).toHaveLength(2)
    await expect(page.getByText(/仍有 1 个板块获授权/)).toBeVisible()
    await expect(row).toHaveCount(0)
    expect(keys.size).toBe(3)
    await user.goto(edit)
    await expect(button(user, '提交审核')).toBeVisible()
    await expect(button(user, '直接发布')).toHaveCount(0)
    expect((await read(user, apiPath(services) + '/edit-context')).can_direct_publish).toBe(true)
    expect(errors).toEqual([])
  } finally {
    await policy.restore()
    await writeFixture(root, admin, 'delete', 'admin/bindings/' + operator.id, {}, 204)
    await Promise.all([user.close(), root.close()])
  }
})
