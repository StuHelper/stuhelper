import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  addPermission,
  admin,
  adminLanguage,
  bind,
  button,
  changeLanguage,
  chooseOption,
  field,
  filterBy,
  login,
  noOverflow,
  response,
  revoke,
  web,
  webTheme,
  writeFixture,
} from './helpers.mjs'

test('Catalog • school filters, short links, search and private 304', async ({ page }) => {
  const api = web + '/api/v1'
  const east = api + '/schools/east'
  const url = east + '/courses?campus=main&q=' + encodeURIComponent('高数')
  expect((await page.request.get(url)).status()).toBe(401)
  await page.goto(web)
  await page.getByTestId('sign-in').click()
  await login(page, 'member')
  const terms = await (await page.request.get(api + '/auth/consents')).json()
  await writeFixture(page, web, 'post', 'auth/consents', {
    documents: terms.documents.map((d) => ({ document_key: d.document_key, version: d.version })),
  })
  const response = await page.request.get(url)
  expect(response.status()).toBe(200)
  expect(response.headers()['cache-control']).toBe('private, no-cache')
  const { items, total } = await response.json()
  expect(total).toBe(1)
  expect(items[0].short_code).toMatch(/^[1-9][0-9]{9}$/)
  const headers = { 'If-None-Match': response.headers().etag }
  expect((await page.request.get(url, { headers })).status()).toBe(304)
  const link = api + '/catalog/courses/' + items[0].short_code
  const detail = await (await page.request.get(link)).json()
  expect(detail.school.slug).toBe('east')
  expect(detail.course.id).toBe(items[0].id)
  const search = await page.request.get(east + '/search?q=' + detail.teachers[0].short_code)
  expect((await search.json()).items).toMatchObject([
    { kind: 'teacher', id: detail.teachers[0].id },
  ])
  const wrong = api + '/schools/west/courses/' + items[0].short_code
  expect((await page.request.get(wrong)).status()).toBe(404)
})

test('Web • campus, directories, detail, search, private cache and Arabic RTL', async ({
  page,
  browser,
}) => {
  await page.goto(web + '/campus')
  await expect(page.locator('.intro li')).toHaveCount(3)
  const callback = response(page, 'GET', 'auth/oidc/callback')
  await page.locator('main a[href*="oidc/login"]').click()
  expect((await callback).status()).toBe(302)
  await page.waitForURL(web + '/campus')
  const principal = await acceptTermsIfRequired(page)
  expect(principal.display_name).toBeTruthy()
  await expect(page.locator('.hello')).toContainText(principal.display_name)
  await expect(page.locator('.recent-course').filter({ hasText: '高等数学' })).toBeVisible()
  await chooseOption(page, page.locator('.school-picker button'), '西部示例学校')
  await expect(page.locator('.recent-course')).toContainText('基础物理')
  await chooseOption(page, page.locator('.school-picker button'), '东部示例学校')
  await page.locator('.subnav').getByRole('link', { name: '课程', exact: true }).click()
  await expect(page).toHaveURL(web + '/courses?school=east')
  await expect(page.locator('li.line .name')).toHaveCount(3)
  await expect(page.locator('.subnav')).toBeVisible()
  await page.locator('.d-chip').filter({ hasText: '基础课' }).click()
  await expect(page.locator('li.line .name')).toHaveCount(2)
  await expect(page.locator('.d-chip').filter({ hasText: '专业课' })).toContainText('1')
  await page.locator('.line button[aria-label*="快速查看"]').first().click()
  const quickDrawer = page.locator('.d-drawer')
  await expect(quickDrawer).toBeVisible()
  await expect(quickDrawer.getByRole('link', { name: '查看详情' })).toBeVisible()
  await quickDrawer.getByRole('button', { name: '关闭' }).click()
  await expect(quickDrawer).toHaveCount(0)
  await chooseOption(page, page.getByRole('combobox', { name: '开课学院' }), '数学系')
  await page.getByRole('searchbox').fill('高数')
  await expect(page.locator('li.line .name')).toHaveText(['高等数学'])
  await button(page, '按学院').click()
  await expect(page.locator('.group-head')).toContainText('数学系')
  const courseLink = page.locator('.masonry .line a')
  const courseHref = await courseLink.getAttribute('href')
  const coursePath = new URL(courseHref, web).pathname
  expect(coursePath).toMatch(/^\/courses\/[1-9]\d{9}$/)
  const url = web + '/api/v1/catalog' + coursePath
  const initial = page.waitForResponse(url)
  await expect(courseLink).toBeVisible()
  await courseLink.click()
  await expect(page).toHaveURL(web + courseHref)
  const tag = (await initial).headers().etag
  expect(tag).toMatch(/^"[0-9a-f]{64}"$/)
  const headers = { 'If-None-Match': tag, 'Accept-Language': 'zh-CN' }
  expect((await page.request.get(url, { headers })).status()).toBe(304)
  const differentLocale = await page.request.get(url, {
    headers: { ...headers, 'Accept-Language': 'ja-JP' },
  })
  expect(differentLocale.status()).toBe(200)
  expect(differentLocale.headers().etag).not.toBe(tag)
  const member = await browser.newPage()
  try {
    await member.goto(web + '/courses')
    await login(member, 'member')
    await acceptTermsIfRequired(member)
    const other = await member.request.get(url, { headers })
    expect(other.status()).toBe(200)
    expect(other.headers().etag).not.toBe(tag)
  } finally {
    await member.close()
  }
  await expect(page.locator('.facts-card')).toContainText('MATH101')
  await expect(page.locator('.facts-card')).toContainText('必修')
  await expect(page.locator('a[href^="/resources?"][href*="course_id="]')).toBeVisible()
  await expect(page.locator('.subject-layout [role=tab]')).toHaveCount(2)
  await page.getByRole('tab', { name: '任课教师' }).click()
  await expect(page.locator('.subject-head .favorite-button')).toBeVisible()
  await page.locator('.related a').filter({ hasText: '张示例' }).click()
  await expect(page).toHaveURL(/\/teachers\/\d{10}$/)
  await expect(page.locator('h1')).toHaveText('张示例')
  const teacherCode = new URL(page.url()).pathname.split('/').at(-1)
  await page.getByRole('tab', { name: '教授过的课程' }).click()
  const cached = page.waitForResponse((r) => r.url() === url && r.status() === 304)
  await page.locator('.related a').filter({ hasText: '高等数学' }).click()
  expect((await cached).request().headers()['if-none-match']).toBe(tag)
  await page.locator('.subnav a[href="/teachers"]').click()
  await expect(page.locator('.row-title')).toHaveCount(2)
  await page.locator('.row-title').filter({ hasText: '张示例' }).click()
  await expect(page.locator('h1')).toHaveText('张示例')
  await page.keyboard.press('Meta+k')
  await expect(page.locator('.palette')).toBeVisible()
  await page.keyboard.press('Escape')
  await page.keyboard.press('Control+k')
  await expect(page.locator('.palette')).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByTestId('search-trigger').click()
  const paletteInput = page.locator('.palette input')
  await paletteInput.fill('高')
  await expect(page.locator('.palette [role="option"]')).toContainText('高等数学')
  await button(page.locator('.palette'), '查看全部结果').click()
  await expect(page).toHaveURL(/\/search\?q=%E9%AB%98$/)
  const input = page.getByRole('searchbox')
  await expect(page.locator('.group-row')).toContainText('高等数学')
  await page.getByRole('tab', { name: '教师' }).click()
  await expect(button(page, '清除筛选')).toBeVisible()
  await input.fill(teacherCode)
  await button(page, '搜索').click()
  await expect(page.locator('.group-row')).toContainText('讲师')
  await page.getByRole('tab', { name: '学校' }).click()
  await input.fill('东部')
  await input.press('Enter')
  await page.locator('.group-row').filter({ hasText: '东部示例学校' }).click()
  await expect(page).toHaveURL(web + '/courses?school=east')
  await page.setViewportSize({ width: 375, height: 810 })
  await changeLanguage(page, 'ar-EG')
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await expect(page.locator('li.line .name')).toHaveCount(3)
  await noOverflow(page)
  await webTheme(page).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.getByTestId('search-trigger').click()
  await paletteInput.fill('MATH101')
  await button(page.locator('.palette'), 'عرض كل النتائج').click()
  await expect(page).toHaveURL(web + '/search?q=MATH101')
  const filters = button(page, 'تصفية')
  await expect(filters).toHaveAttribute('aria-expanded', 'false')
  await filters.click()
  await expect(filters).toHaveAttribute('aria-expanded', 'true')
  const schoolFilter = page.locator('#search-options .app-select-trigger').first()
  await chooseOption(page, schoolFilter, '西部示例学校')
  await chooseOption(page, schoolFilter, '东部示例学校')
  await chooseOption(
    page,
    page.locator('#search-options .app-select-trigger').last(),
    'main campus',
  )
  await input.fill('高数')
  await input.press('Enter')
  await expect(page.locator('.group-row')).toContainText('高等数学')
  await noOverflow(page)
})

test('Admin • school structure, course revisions, lifecycle, merge and canonical Web link', async ({
  page,
  browser,
}) => {
  await page.goto(admin + '/schools')
  await login(page, 'admin')
  await expect(page).toHaveURL(admin + '/schools?school=east')
  const selectOption = async (select, name) => {
    await select.locator('.ant-select-selector').click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option-content')
      .filter({ hasText: name })
      .click()
  }
  for (const slug of ['west', 'east']) {
    const picker = page.getByTestId('school').getByRole('combobox')
    await picker.fill('')
    await picker.click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option-content')
      .filter({ hasText: '(' + slug + ')' })
      .click()
    await expect(page).toHaveURL(admin + '/schools?school=' + slug)
    await expect(page.locator('.ant-tabs-tabpane-active')).toContainText(
      slug === 'west' ? 'north campus' : 'main campus',
    )
  }
  const modal = page.locator('.ant-modal:visible')
  const createStructure = async ({ kind, name, path }) => {
    await button(page, '新建' + kind).click()
    if (kind === '校区') await field(modal, 'slug').fill('harbor')
    await field(modal, 'name').fill(name)
    await field(modal, 'reason').fill('Add ' + name)
    const saved = response(page, 'POST', 'admin/schools/east/' + path)
    await button(modal, '保存').click()
    const result = await saved
    expect(result.status()).toBe(200)
    expect(result.request().headers()['idempotency-key']).toBeTruthy()
    await expect(page.locator('.ant-tabs-tabpane-active')).toContainText(name)
    await expect(modal).toHaveCount(0)
  }
  await createStructure({ kind: '校区', name: 'Harbor', path: 'campuses' })
  await page.getByRole('tab', { name: '院系', exact: true }).click()
  await createStructure({ kind: '院系', name: 'Navigation', path: 'departments' })
  for (const [kind, name] of [
    ['课程类别', 'Seamanship'],
    ['课程性质', 'Practical'],
  ]) {
    await page.getByRole('tab', { name: kind, exact: true }).click()
    await createStructure({ kind, name, path: 'taxonomies' })
  }
  await page.getByRole('navigation').getByText('目录维护').click()
  await selectOption(page.getByTestId('catalog-status'), /^已启用$/)
  await expect(page.locator('tbody')).toContainText('高等数学')
  const drawer = page.locator('.ant-drawer-content:visible')
  const row = (name) => page.getByRole('row').filter({ hasText: name })
  const courses = 'admin/schools/east/courses'
  async function createCourse(name, code) {
    await button(page, '新建课程').click()
    await field(drawer, 'name').fill(name)
    await field(drawer, 'course_code').fill(code)
    await selectOption(
      drawer.locator('.ant-form-item').filter({ has: page.locator('#entry-campus') }),
      'Harbor',
    )
    await selectOption(
      drawer.locator('.ant-form-item').filter({ has: page.locator('#entry-department') }),
      'Navigation',
    )
    await field(drawer, 'reason').fill('Create ' + code)
    const created = response(page, 'POST', courses)
    await button(drawer, '保存').click()
    const result = await created
    expect(result.status()).toBe(200)
    expect(result.request().headers()['idempotency-key']).toBeTruthy()
    const course = await result.json()
    expect(course.short_code).toMatch(/^[1-9]\d{9}$/)
    await expect(row(name)).toContainText(course.short_code)
    await expect(row(name)).toContainText('Harbor')
    await expect(row(name)).toContainText('Navigation')
    return course
  }
  const source = await createCourse('Sailing I', 'SEA101')
  const target = await createCourse('Navigation Basics', 'SEA102')
  await button(row('Sailing I'), '编辑').click()
  await field(drawer, 'name').fill('Sailing Fundamentals')
  const updated = response(page, 'PATCH', courses + '/' + source.id)
  await button(drawer, '保存').click()
  expect((await (await updated).json()).revision).toBe(2)
  const sourceRow = row('Sailing Fundamentals')
  await button(sourceRow, '编辑').click()
  await drawer.getByRole('tab', { name: '生命周期与合并' }).click()
  await button(drawer, '停用').click()
  await expect(sourceRow).toHaveCount(0)
  await selectOption(page.getByTestId('catalog-status'), /^已停用$/)
  await button(sourceRow, '编辑').click()
  await drawer.getByRole('tab', { name: '生命周期与合并' }).click()
  await selectOption(drawer.locator('.ant-tabs-tabpane-active'), 'Navigation Basics')
  await field(drawer.locator('.ant-tabs-tabpane-active'), 'reason').fill('Merge duplicate')
  await button(drawer, '确认合并').click()
  const merged = response(page, 'POST', courses + '/' + source.id + '/merge')
  await button(page.locator('.ant-popover:visible'), '确认合并').click()
  const result = await merged
  expect(result.status()).toBe(200)
  expect(await result.json()).toMatchObject({ id: target.id, revision: 2 })
  expect(result.request().headers()['idempotency-key']).toBeTruthy()
  await selectOption(page.getByTestId('catalog-status'), /^已合并$/)
  await expect(sourceRow).toContainText('已合并')
  await expect(button(sourceRow, '编辑')).toHaveCount(0)
  const reader = await browser.newPage()
  try {
    await reader.goto(web + '/courses/' + source.short_code)
    const requests = []
    reader.on('request', (r) => {
      if (r.url().includes('/catalog/courses/')) requests.push(r.url())
    })
    await login(reader, 'member')
    await acceptTermsIfRequired(reader)
    await expect(reader).toHaveURL(web + '/courses/' + target.short_code)
    await expect(reader.locator('h1')).toHaveText('Navigation Basics')
    await expect(reader.getByRole('status')).toContainText('已合并')
    await expect(reader.locator('.facts-card')).toContainText('SEA101')
    expect(requests).toHaveLength(1)
  } finally {
    await reader.close()
  }
})

test('Admin • campus-limited teacher editor, required reason and concurrent revision recovery', async ({
  page,
  browser,
}) => {
  await page.goto(admin + '/roles?school=east')
  await adminLanguage(page, 'en-US')
  await login(page, 'admin')
  await button(page, 'New role').click()
  await field(page, 'code').fill('catalog_operator')
  for (const name of ['catalog.read', 'catalog.manage']) await addPermission(page, name)
  await button(page, 'Save').click()
  await expect(page.getByTestId('catalog_operator')).toBeVisible()
  await page.getByRole('navigation').getByText('Role bindings').click()
  await filterBy(page, { campus: 'main', module: 'catalog', group: '*' })
  await bind(page, 'catalog_operator')
  const editor = await browser.newPage()
  try {
    await editor.goto(admin + '/schools')
    await login(editor, 'member')
    await expect(editor).toHaveURL(admin + '/schools?school=east')
    await expect(editor.locator('.ant-tabs-tabpane-active')).toContainText('main campus')
    await expect(editor.locator('.ant-tabs-tabpane-active')).not.toContainText('south campus')
    await expect(button(editor, '新建校区')).toHaveCount(0)
    await expect(button(editor, '新建学校')).toHaveCount(0)
    const heatRequests = []
    editor.on('request', (request) => {
      if (request.url().endsWith('/admin/search/heat-weights')) heatRequests.push(request.url())
    })
    const list = response(editor, 'GET', 'admin/schools/east/courses')
    await editor.getByRole('navigation').getByText('目录维护').click()
    const result = await list
    expect(result.status()).toBe(200)
    expect(new URL(result.url()).searchParams.get('campus')).toBe('main')
    expect(heatRequests).toEqual([])
    await editor.locator('.ant-radio-group').getByText('教师').click()
    await button(editor, '新建教师').click()
    const drawer = editor.locator('.ant-drawer-content:visible')
    await field(drawer, 'name').fill('North Star')
    await field(drawer, 'title').fill('Lecturer')
    await field(drawer, 'homepage_url').fill('https://example.org/lecturer')
    await button(drawer, '保存').click()
    expect(await field(drawer, 'reason').evaluate((el) => el.validity.valueMissing)).toBe(true)
    await field(drawer, 'reason').fill('New faculty')
    const created = response(editor, 'POST', 'admin/schools/east/teachers')
    await button(drawer, '保存').click()
    const teacher = await (await created).json()
    expect(teacher.short_code).toMatch(/^[1-9]\d{9}$/)
    await button(editor.getByRole('row').filter({ hasText: 'North Star' }), '编辑').click()
    await field(drawer, 'title').fill('Stale draft')
    await field(drawer, 'reason').fill('Revision check')
    const path = 'admin/schools/east/teachers/' + teacher.id
    await writeFixture(page, admin, 'patch', path, {
      revision: teacher.revision, title: 'Professor',
    })
    const conflict = response(editor, 'PATCH', path)
    await button(drawer, '保存').click()
    expect((await conflict).status()).toBe(409)
    await expect(field(drawer, 'title')).toHaveValue('Stale draft')
    await button(drawer, '重新加载').click()
    await expect(field(drawer, 'title')).toHaveValue('Professor')
    await editor.goto(web + '/teachers/' + teacher.short_code)
    await acceptTermsIfRequired(editor)
    await expect(editor.locator('h1')).toHaveText('North Star')
    await expect(
      editor.locator('.facts-card a[href="https://example.org/lecturer"]'),
    ).toHaveAttribute('rel', 'noopener noreferrer')
  } finally {
    await editor.close()
    await revoke(page, page.getByRole('row').filter({ hasText: 'catalog_operator' }))
  }
})

test('Catalog • cursor pages and complete department previews beyond the first page', async ({
  page,
}) => {
  await page.goto(admin + '/catalog?school=west')
  await login(page, 'admin')
  await button(page, '目录导入').click()
  await expect(page.getByText('暂无导入记录')).toBeVisible()
  await page.goto(admin + '/catalog?school=west')
  const api = admin + '/api/v1/admin/schools/west'
  const { departments } = await (await page.request.get(api + '/structure')).json()
  for (let i = 0; i < 32; i++) {
    await writeFixture(page, admin, 'post', 'admin/schools/west/courses', {
      name: 'Navigation Lab ' + i, department_id: departments[0].id,
    })
  }
  await field(page, 'keyword').fill('Navigation Lab')
  await button(page, '搜索').click()
  await expect(page.locator('tbody tr[data-row-key]')).toHaveCount(30)
  await button(page, '加载更多').click()
  await expect(page.locator('tbody tr[data-row-key]')).toHaveCount(32)
  await page.goto(web + '/courses?school=west')
  await acceptTermsIfRequired(page)
  await expect(page.locator('li.line .name')).toHaveCount(30)
  await button(page, '按学院').click()
  await expect(page.locator('.group-head')).toContainText('33')
  await expect(page.locator('.masonry .line')).toHaveCount(5)
  await button(page, '全部展开').click()
  await expect(page.locator('.masonry .line')).toHaveCount(33)
  await button(page, '全部收起').click()
  await expect(page.locator('.masonry .line')).toHaveCount(5)
  await page.locator('.d-seg').getByText('全部').click()
  await button(page, '加载更多').click()
  await expect(page.locator('li.line .name')).toHaveCount(33)
  await chooseOption(page, page.locator('.school-picker button'), '东部示例学校')
  await expect(page.locator('.line').filter({ hasText: 'Navigation Lab' })).toHaveCount(0)
  await expect(page.locator('.line').filter({ hasText: '高等数学' })).toHaveCount(1)
  await page.goto(web + '/search?q=Navigation%20Lab')
  await expect(page.locator('.group-row')).toHaveCount(20)
  await button(page, '加载更多').click()
  await expect(page.locator('.group-row')).toHaveCount(32)
})

test('Admin • new school and revisioned school edits', async ({ page }) => {
  await page.goto(admin + '/schools?school=east')
  await login(page, 'admin')
  await button(page, '新建学校').click()
  const modal = page.locator('.ant-modal:visible')
  await field(modal, 'slug').fill('harbor')
  await field(modal, 'name').fill('Harbor Institute')
  const created = response(page, 'POST', 'admin/schools')
  await button(modal, '保存').click()
  const result = await created
  expect(result.status()).toBe(200)
  expect(result.request().headers()['idempotency-key']).toBeTruthy()
  const row = page.getByRole('row').filter({ hasText: 'Harbor Institute' })
  await button(row, '编辑').click()
  await expect(field(modal, 'slug')).toBeDisabled()
  await field(modal, 'name').fill('Harbor Institute North')
  const changed = response(page, 'PATCH', 'admin/schools/harbor')
  await button(modal, '保存').click()
  expect(await (await changed).json()).toMatchObject({
    revision: 2,
    name: 'Harbor Institute North',
  })
  await expect(row).toContainText('Harbor Institute North')
})

test('Directory absorbs old filters and restores the same history entry after reload', async ({ page }) => {
  await page.goto(web + '/courses?school=east')
  await login(page, 'member')
  await acceptTermsIfRequired(page)
  await page.goto(web + '/courses?school=east&q=MATH101#view=list')
  await expect(page).toHaveURL(web + '/courses?school=east')
  await expect(page.getByRole('searchbox')).toHaveValue('MATH101')
  await expect(page.locator('li.line .name')).toHaveCount(1)
  await page.reload()
  await expect(page.getByRole('searchbox')).toHaveValue('MATH101')
  await page.locator('li.line .name').click()
  await expect(page.locator('.subject-head')).toBeVisible()
  await page.goBack()
  await expect(page.getByRole('searchbox')).toHaveValue('MATH101')
  await expect(page).toHaveURL(web + '/courses?school=east')
  await page.goto(web + '/popular?school=east')
  await expect(page.locator('main form[role="search"]')).toHaveCount(0)
  await expect(page.locator('main h1')).toBeVisible()
})
