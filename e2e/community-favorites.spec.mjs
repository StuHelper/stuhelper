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
  session,
  signOutWeb,
  switchSchool,
  temporaryPolicy,
  web,
  writeFixture,
} from './helpers.mjs'

test('M3b • batched favorites, folder migration, bulk actions and account isolation', async ({
  page,
}) => {
  test.setTimeout(50000)
  await page.goto(web + '/courses')
  await login(page, 'member')
  await acceptTermsIfRequired(page)
  const batches = []
  page.on('request', (r) => {
    const url = new URL(r.url())
    if (url.pathname === '/api/v1/favorites/items' && url.searchParams.get('kind') === 'resource')
      batches.push(url.searchParams)
  })
  await page.goto(web + '/resources?school=east')
  const buttons = page.locator('article .favorite-button')
  await expect(buttons).toHaveCount(30)
  await expect(buttons.last()).toBeEnabled()
  expect(batches).toHaveLength(1)
  expect(batches[0].get('limit')).toBe('100')
  expect(new Set(batches[0].get('target_ids').split(',')).size).toBe(30)
  for (const index of [0, 1]) {
    await buttons.nth(index).click()
    await expect(buttons.nth(index)).toHaveAttribute('aria-pressed', 'true')
  }
  await signOutWeb(page)
  await login(page, 'admin')
  await acceptTermsIfRequired(page)
  await expect(buttons.first()).toBeEnabled()
  await expect(buttons.first()).toHaveAttribute('aria-pressed', 'false')
  await expect(page.locator('.favorite-button[aria-pressed=true]')).toHaveCount(0)
  await signOutWeb(page)
  await login(page, 'member')
  await expect(buttons.first()).toHaveAttribute('aria-pressed', 'true')
  await buttons.first().click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('默认收藏夹')
  await page.keyboard.press('Escape')
  await page.goto(web + '/me/favorites')
  const items = page.locator('.favorites article')
  await expect(items).toHaveCount(2)
  const save = async (name) => {
    await field(dialog, 'folder-name').fill(name)
    await button(dialog, '确认').click()
    await expect(dialog).not.toBeVisible()
  }
  const selectBoth = async () => {
    const checkboxes = items.getByRole('checkbox')
    await expect(checkboxes).toHaveCount(2)
    for (const index of [0, 1]) await checkboxes.nth(index).check()
  }
  await button(page, '新建收藏夹').click()
  await save('Books')
  await selectBoth()
  const bulk = page.locator('.favorites section > .tools').filter({ hasText: '2 / 100' })
  await button(bulk, '移至收藏夹').click()
  const moved = response(page, 'POST', 'favorites/items/batch-move')
  await button(dialog, 'Books').click()
  expect((await moved).status()).toBe(200)
  await expect(dialog).not.toBeVisible()
  await button(page, 'Books').click()
  await expect(items).toHaveCount(2)
  await button(page, '重命名').click()
  await save('Reading')
  await expect(button(page, 'Reading')).toHaveAttribute('aria-pressed', 'true')
  await button(page, '删除收藏夹').click()
  await expect(dialog).toContainText('默认收藏夹')
  await button(dialog, '确认').click()
  await expect(button(page, 'Reading')).toHaveCount(0)
  await button(page, '默认收藏夹').click()
  await expect(items).toHaveCount(2)
  await expect(button(page, '删除收藏夹')).toHaveCount(0)
  const refreshed = page.waitForResponse((r) => r.url().endsWith('/refresh'))
  await button(items.first(), '刷新').click()
  expect((await refreshed).status()).toBe(200)
  await page.setViewportSize({ width: 360, height: 760 })
  await changeLanguage(page, 'ar-EG')
  await expect(items).toHaveCount(2)
  await noOverflow(page)
  await changeLanguage(page, 'zh-CN')
  await selectBoth()
  await button(bulk, '取消收藏').click()
  const removed = response(page, 'POST', 'favorites/items/batch-remove')
  await button(dialog, '确认').click()
  expect((await removed).status()).toBe(200)
  await expect(items).toHaveCount(0)
})

test('M3b • anonymous community, audited queue, managed previews, comments, reports and RTL', async ({
  page,
  browser,
}) => {
  test.setTimeout(110000)
  const member = await browser.newPage()
  const reader = await browser.newPage()
  const operator = await browser.newPage()
  const errors = []
  for (const tab of [page, member, reader, operator]) {
    tab.setDefaultTimeout(8500)
    tab.on('pageerror', (e) => errors.push(e.message))
    tab.on('response', (r) => {
      if (r.status() >= 500) errors.push(r.url())
    })
  }
  const write = (path, data) => writeFixture(page, admin, 'post', 'admin/' + path, data)
  let mode
  const title = 'M3b library courier'
  let binding, scopedBinding
  try {
    await page.goto(admin + '/community?school=east')
    await login(page, 'admin')
    mode = await temporaryPolicy(page, admin, 'community.posting', 'east')
    await mode.update({ moderation: 'pending' }, 'Exercise community moderation')
    for (const [tab, user] of [
      [member, 'member'],
      [reader, 'admin'],
    ]) {
      await tab.goto(web + '/courses')
      await login(tab, user)
      await acceptTermsIfRequired(tab)
    }
    await member.goto(web + '/community?school=east&zone=mutual_aid')
    await expect(member.locator('.subnav a[href="/resources?school=east"]')).toBeVisible()
    await button(member, '发布帖子').click()
    const composer = member.locator('.d-drawer')
    await expect(composer).toContainText('审核')
    await field(composer, 'post-title').fill(title)
    await field(composer, 'post-body').fill('Please return this book')
    await field(composer, 'post-location').fill('Library')
    await field(composer, 'post-time').fill('Friday')
    await field(composer, 'post-contact').fill('Desk A')
    await field(composer, 'post-anonymous').check()
    await chooseOption(member, field(composer, 'linked-kind'), '课程')
    await field(composer, 'linked-id').click()
    const lookup = member.waitForResponse(
      (r) => r.url().includes('/courses?') && new URL(r.url()).searchParams.get('q') === 'MATH101',
    )
    await member.locator('.app-search-input').fill('MATH101')
    expect(new URL((await lookup).url()).searchParams.get('limit')).toBe('20')
    await member.getByRole('option', { name: '高等数学', exact: true }).click()
    const uploaded = member.waitForResponse(
      (r) => r.url().endsWith('/content') && r.request().method() === 'PATCH',
    )
    await field(composer, 'post-images').setInputFiles({
      name: 'library.png',
      mimeType: 'image/png',
      buffer: await reader.screenshot({ clip: { x: 0, y: 0, width: 32, height: 32 } }),
    })
    const asset = (await (await uploaded).json()).asset_id
    expect(asset).toBeTruthy()
    await expect(composer).toContainText('library.png')
    const created = response(member, 'POST', 'schools/east/community/posts')
    await button(composer, '提交').click()
    const sent = await created
    expect(sent.status()).toBe(200)
    const post = await sent.json()
    expect(post.state).toBe('pending')
    await expect(member).toHaveURL(web + '/me/posts')
    await expect(member.locator('article').filter({ hasText: title })).toContainText('待审核')
    const endpoint = 'community/posts/' + post.short_code
    const detailPath = web + '/' + endpoint
    const image = web + '/api/v1/' + endpoint + '/images/' + asset
    const queue = 'admin/community/posts/' + post.id
    const preview = queue + '/images/' + asset + '/preview'
    const contact = 'Library desk B'
    await button(member.locator('article').filter({ hasText: title }), '编辑帖子').click()
    await expect(field(composer, 'linked-id')).toHaveText('高等数学')
    await expect(field(composer, 'post-contact')).toHaveValue('Desk A')
    await field(composer, 'post-contact').fill(contact)
    const revised = response(member, 'PATCH', endpoint)
    await button(composer, '提交').click()
    const updated = await (await revised).json()
    expect(updated.state).toBe('pending')
    await expect(composer).not.toBeVisible()
    await page.goto(admin + '/community?school=east')
    await button(page.locator('tr[data-row-key="' + post.id + '"]'), '管理').click()
    const managedPost = page.locator('.ant-drawer-content')
    for (const text of ['待接单', 'Library', 'Friday', '联系方式', contact])
      await expect(managedPost).toContainText(text)
    async function approve(receipt, reveal = false) {
      await page.goto(admin + '/moderation/queue?school=east&module=community')
      const row = page.locator('tr[data-row-key="' + receipt.task_id + '"]')
      await row.getByRole('button').last().click()
      const detail = page.getByTestId('moderation-split-detail')
      await expect(detail).toContainText(title)
      await expect(detail).toContainText('联系方式')
      await expect(detail).toContainText(contact)
      if (reveal) {
        await expect(detail.locator('a[target=_blank]')).toHaveCount(0)
        const request = response(page, 'GET', preview)
        await button(detail, '图片 1').click()
        expect((await request).status()).toBe(200)
        const modal = page.getByRole('dialog')
        await expect(modal.locator('img')).toHaveAttribute('src', /^blob:/)
        await page.locator('.ant-modal-close').click()
        await expect(modal).not.toBeVisible()
        await button(detail, '查看匿名作者').click()
        await field(modal, 'reason').fill('Synthetic audit')
        const identity = response(page, 'POST', queue + '/author-reveal')
        await button(modal, '确认查看').click()
        expect((await identity).headers()['cache-control']).toBe('no-store')
        await expect(modal).toContainText('@member')
        await page.keyboard.press('Escape')
        await expect(modal).not.toBeVisible()
        await expect(detail).not.toContainText('@member')
      }
      await detail.locator('h3').first().click()
      const decision = response(
        page,
        'POST',
        'admin/moderation/tasks/' + receipt.task_id + '/decisions',
      )
      await page.keyboard.press('a')
      expect((await decision).status()).toBe(200)
    }
    await approve(updated, true)
    await reader.goto(web + '/search?kind=post&q=courier')
    await reader.getByText(title, { exact: true }).click()
    await expect(reader).toHaveURL(detailPath)
    await expect(reader.locator('.community-post-card a[href^="/courses/"]')).toContainText('高等数学')
    await expect(reader.locator('.community-post-card')).toContainText(contact)
    await reader.locator('.community-post-card .favorite-button').click()
    await expect(reader.locator('.favorite-button')).toHaveAttribute('aria-pressed', 'true')
    const like = button(reader, '点赞')
    for (const value of ['true', 'false']) {
      await like.click()
      await expect(like).toHaveAttribute('aria-pressed', value)
    }
    await member.setViewportSize({ width: 360, height: 300 })
    const images = []
    member.on('request', (r) => {
      if (r.url() === image) images.push(r)
    })
    await member.goto(web + '/community?school=east')
    const thumb = member.locator('.community-thumb').first()
    await expect(thumb).toBeAttached()
    await expect(thumb).not.toBeInViewport()
    expect(images).toHaveLength(0)
    await thumb.scrollIntoViewIfNeeded()
    await expect(thumb.locator('img')).toHaveAttribute('src', /^blob:/)
    expect(images).toHaveLength(1)
    await thumb.click()
    await expect(member.locator('.lightbox')).toBeVisible()
    await member.keyboard.press('Escape')
    await member.setViewportSize({ width: 360, height: 800 })
    await changeLanguage(member, 'ar-EG')
    await expect(member.locator('.community-thumb img').first()).toBeVisible()
    await expect(member.locator('.tabbar a')).toHaveCount(5)
    await noOverflow(member)
    await changeLanguage(member, 'zh-CN')
    await expect(thumb.locator('img')).toBeVisible()
    const blob = await thumb.locator('img').getAttribute('src')
    await signOutWeb(member)
    await expect(member.locator('.community-thumb img')).toHaveCount(0)
    expect(
      await member.evaluate(async (src) => {
        const img = new Image()
        img.src = src
        return img.decode().then(
          () => true,
          () => false,
        )
      }, blob),
    ).toBe(false)
    await member.setViewportSize({ width: 1280, height: 800 })
    await login(member, 'member')
    await member.goto(detailPath)
    const status = response(member, 'PATCH', endpoint + '/mutual-aid-status')
    await chooseOption(member, field(member, 'aid-status'), '进行中')
    expect(await (await status).json()).toMatchObject({ state: 'published' })
    await expect(field(member, 'aid-status')).toHaveText('进行中')
    const completed = response(member, 'PATCH', endpoint + '/mutual-aid-status')
    await chooseOption(member, field(member, 'aid-status'), '已完成')
    expect((await completed).status()).toBe(200)
    await expect(field(member, 'aid-status')).toHaveText('已完成')
    await expect(member.locator('.community-post-card')).toContainText(contact)
    await reader.reload()
    await expect(reader.locator('.community-post-card')).toContainText('已完成')
    await expect(reader.locator('.community-post-card')).not.toContainText(contact)
    await button(member, '编辑帖子').click()
    await field(composer, 'post-body').fill('Updated request')
    const edited = response(member, 'PATCH', endpoint)
    await button(composer, '提交').click()
    const pending = await (await edited).json()
    expect(pending.state).toBe('pending')
    await expect(member).toHaveURL(web + '/me/posts')
    expect((await reader.request.get(image)).status()).toBe(404)
    await approve(pending)
    await mode.restore()
    await member.goto(detailPath)
    const comments = member.locator('#comments')
    async function comment(text, anon) {
      await field(comments, 'comment-body').fill(text)
      await field(comments, 'comment-anonymous').setChecked(anon)
      const result = response(member, 'POST', endpoint + '/comments')
      await button(comments, '提交').click()
      const entry = await (await result).json()
      expect(entry.state).toBe('published')
      await expect(comments).toContainText(text)
      return entry
    }
    const first = await comment('First anonymous message', true)
    await expect(comments.locator('article').first()).toContainText('楼主')
    await button(comments, '回复').click()
    await comment('Signed answer', false)
    await expect(comments.locator('.child')).not.toContainText('楼主')
    for (let n = 3; n <= 21; n++)
      await writeFixture(member, web, 'post', endpoint + '/comments', {
        body: 'Comment ' + n,
        anonymous: true,
        parent_id: first.id,
      })
    await member.reload()
    await expect(comments.locator('article')).toHaveCount(20)
    const next = response(member, 'GET', endpoint + '/comments')
    await button(comments, '加载更多').click()
    expect(new URL((await next).url()).searchParams.get('cursor')).toBeTruthy()
    await expect(comments.locator('.child')).toHaveCount(20)
    await expect(comments.locator('.child').last()).toContainText('Comment 21')
    const labels = await comments.locator('article bdi').allTextContents()
    expect(new Set(labels).size).toBe(21)
    const role = await write('roles', {
      code: 'community_operator',
      permissions: ['community.moderate'],
    })
    binding = await write('bindings', {
      username: 'queue_reviewer',
      role_id: role.id,
      school: 'east',
      campus: '*',
      module: 'community',
      group_id: '*',
    })
    scopedBinding = await write('bindings', {
      username: 'queue_reviewer',
      role_id: role.id,
      school: 'west',
      campus: 'north',
      module: 'community',
      group_id: '*',
    })
    await operator.goto(admin + '/community?school=east')
    await login(operator, 'queue_reviewer', 'demo-member')
    expect((await (await operator.request.get(admin + session)).json()).permissions).toEqual([
      'community.moderate',
    ])
    const campus = operator
      .locator('.ant-select')
      .filter({ has: operator.getByRole('combobox', { name: '校区' }) })
    await expect(campus).not.toHaveClass(/ant-select-disabled/)
    await campus.click()
    await operator.locator('.ant-select-dropdown:visible .ant-select-item-option').nth(1).click()
    const scoped = operator.waitForResponse((r) => {
      const url = new URL(r.url())
      return url.pathname.endsWith('/admin/community/posts') && url.searchParams.get('school') === 'west'
    })
    await switchSchool(operator, 'west')
    const west = await scoped
    expect(west.status()).toBe(200)
    expect(new URL(west.url()).searchParams.get('campus')).toBe('north')
    await expect(campus).toHaveClass(/ant-select-disabled/)
    await expect(campus).toContainText(/north|北校区/)
    await switchSchool(operator, 'east')
    await expect(campus).not.toHaveClass(/ant-select-disabled/)
    await expect(campus).toContainText('全部校区')
    const row = operator.locator('tr[data-row-key="' + post.id + '"]')
    const drawer = operator.locator('.ant-drawer-content')
    async function manage(label) {
      await button(row, '管理').click()
      await expect(button(drawer, '查看匿名作者')).toHaveCount(0)
      if (label === '置顶') {
        const managed = response(
          operator,
          'GET',
          'admin/community/managed/' + post.id + '/images/' + asset + '/preview',
        )
        await drawer.getByRole('button', { name: /预览/ }).click()
        expect((await managed).status()).toBe(200)
        await expect(operator.locator('.ant-modal img')).toHaveAttribute('src', /^blob:/)
        await operator.locator('.ant-modal-close').click()
        expect((await operator.request.get(admin + '/api/v1/' + preview)).status()).toBe(403)
      }
      await expect(button(drawer, label)).toBeDisabled()
      await field(drawer, 'reason').fill('Check community access')
      const result = response(operator, 'POST', queue + '/moderate')
      await button(drawer, label).click()
      const res = await result
      expect(res.status()).toBe(200)
      expect(res.request().headers()['idempotency-key']).toBeTruthy()
      await expect(drawer).not.toBeVisible()
    }
    // Direct comment management and an appeal only visible to its author.
    await operator.getByRole('tab', { name: '评论' }).click()
    const commentRow = operator.locator('tr[data-row-key="' + first.id + '"]')
    await button(commentRow, '管理').click()
    await expect(button(drawer, '置顶')).toHaveCount(0)
    await field(drawer, 'reason').fill('Investigate a comment')
    const hiddenComment = response(
      operator,
      'POST',
      'admin/community/comments/' + first.id + '/moderate',
    )
    await button(drawer, '隐藏内容').click()
    expect((await hiddenComment).status()).toBe(200)
    await expect(drawer).not.toBeVisible()
    await member.reload()
    const mine = comments.locator('article').filter({ hasText: 'First anonymous message' })
    await button(mine, '申诉').click()
    const appeal = member.getByRole('dialog')
    await appeal.locator('textarea').fill('Review the hidden comment')
    const submitted = response(member, 'POST', 'community/comments/' + first.id + '/requests')
    await button(appeal, '提交').click()
    expect((await submitted).status()).toBe(200)
    await operator.getByRole('tab', { name: '帖子' }).click()
    await manage('置顶')
    await manage('锁定')
    await member.reload()
    await expect(field(comments, 'comment-body')).toBeDisabled()
    await manage('解锁')
    await manage('隐藏内容')
    expect((await member.request.get(image)).status()).toBe(404)
    await manage('恢复公开')
    expect((await member.request.get(image)).status()).toBe(200)
    await reader.reload()
    await button(reader.locator('.community-post-card'), '举报').click()
    const dialog = reader.getByRole('dialog')
    await dialog.locator('textarea').fill('Synthetic moderation report')
    const report = response(reader, 'POST', endpoint + '/requests')
    await button(dialog, '提交').click()
    expect((await report).status()).toBe(200)
    await manage('隐藏内容')
    expect((await reader.request.get(image)).status()).toBe(404)
    const favorites = response(reader, 'GET', 'favorites/items')
    await reader.goto(web + '/me/favorites?kind=post')
    expect((await (await favorites).json()).items[0]).toMatchObject({
      available: false,
      title_snapshot: title,
    })
    const unavailable = reader.locator('.favorites article').filter({ hasText: title })
    await expect(unavailable).toContainText('内容已不可用')
    const checked = reader.waitForResponse((r) => r.url().endsWith('/refresh'))
    await button(unavailable, '刷新').click()
    expect(await (await checked).json()).toMatchObject({ available: false, title_snapshot: title })
    await button(unavailable, '取消收藏').click()
    await expect(unavailable).toHaveCount(0)
    await member.goto(web + '/me/posts')
    await button(member.locator('article').filter({ hasText: title }), '申诉').click()
    await appeal.locator('textarea').fill('Review the post')
    const appealPost = response(member, 'POST', endpoint + '/requests')
    await button(appeal, '提交').click()
    const submittedPost = await appealPost
    expect(submittedPost.status()).toBe(200)
    const appealed = await submittedPost.json()
    expect(appealed.task_id).toBeTruthy()
    // The moderator who hid the post cannot bypass an open appeal by restoring it directly.
    await writeFixture(operator, admin, 'post', queue + '/moderate', {
      action: 'restore', expected_revision: appealed.revision, reason: 'Recusal check',
    }, 403)
    const resolved = await writeFixture(
      page, admin, 'post', 'admin/moderation/tasks/' + appealed.task_id + '/decisions',
      { action: 'approve', expected_revision: 1, reason: 'Independent appeal review' },
    )
    expect(resolved.target_state).toBe('published')
    expect(resolved.decision_id).toBeTruthy()
    expect((await reader.request.get(image)).status()).toBe(200)
    expect(errors).toEqual([])
  } finally {
    await mode?.restore()
    for (const grant of [scopedBinding, binding]) {
      if (grant) await writeFixture(page, admin, 'delete', 'admin/bindings/' + grant.id, {}, 204)
    }
    await Promise.all([member.close(), reader.close(), operator.close()])
  }
})

test('M3b • linked filters survive reload and authors can rescue unavailable posts', async ({
  page,
  browser,
}) => {
  test.setTimeout(50000)
  const author = await browser.newPage()
  const reader = await browser.newPage()
  const courses = 'admin/schools/east/courses'
  const title = 'Stargazing field notes'
  const unavailable = '关联内容已不可用'
  const uuid = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i
  try {
    await page.goto(admin + '/community?school=east')
    await login(page, 'admin')
    const course = await writeFixture(page, admin, 'post', courses, { name: 'Observational astronomy' })
    for (const [tab, user] of [
      [author, 'member'],
      [reader, 'admin'],
    ]) {
      await tab.goto(web + '/courses?school=east')
      await login(tab, user)
      await acceptTermsIfRequired(tab)
    }
    const post = await writeFixture(author, web, 'post', 'schools/east/community/posts', {
      zone: 'square',
      channel: 'course',
      title,
      body: 'Bring a telescope',
      linked_kind: 'course',
      linked_id: course.id,
    })
    expect(post.state).toBe('published')
    const endpoint = 'community/posts/' + post.short_code
    const detail = web + '/' + endpoint
    const cards = reader.locator('.community-post-card')
    for (const query of ['linked_id=bad&linked_kind=bogus', 'linked_id=bad']) {
      const feed = response(reader, 'GET', 'schools/east/community/posts')
      await reader.goto(web + '/community?' + query)
      const result = await feed
      expect(result.status()).toBe(200)
      const params = new URL(result.url()).searchParams
      expect(params.has('linked_kind')).toBe(false)
      expect(params.has('linked_id')).toBe(false)
      await expect(cards.filter({ hasText: title })).toBeVisible()
      await expect(field(reader, 'linked-id')).toHaveCount(0)
      await expect(reader.locator('body')).not.toContainText('search.kinds.bogus')
    }
    async function reloadFilter(kind, id, label) {
      await reader.goto(web + '/community?linked_kind=' + kind + '&linked_id=' + id)
      await reader.reload()
      await expect(field(reader, 'linked-id')).toHaveText(label)
      await expect(reader.locator('body')).not.toContainText(uuid)
    }
    for (const kind of ['teacher', 'resource']) {
      const list = await reader.request.get(web + '/api/v1/schools/east/' + kind + 's?limit=1')
      const [target] = (await list.json()).items
      await reloadFilter(kind, target.id, target.name ?? target.version.title)
    }
    await reloadFilter('course', course.id, course.name)
    await expect(cards.locator('a[href="/courses/' + course.short_code + '"]')).toContainText(course.name)
    await writeFixture(page, admin, 'patch', courses + '/' + course.id, {
      revision: course.revision,
      status: 'inactive',
    })
    await reader.goto(detail)
    await expect(reader.getByText(unavailable, { exact: false })).toBeVisible()
    await expect(reader.locator('body')).not.toContainText(title)
    await page.reload()
    const adminRow = page.locator('tr[data-row-key="' + post.id + '"]')
    await expect(adminRow).toContainText(title)
    await expect(adminRow).toContainText(unavailable)
    await author.goto(detail)
    await expect(author.locator('.notice-warning')).toContainText(unavailable)
    await expect(button(author, '编辑帖子')).toBeVisible()
    await expect(button(author, '撤回')).toBeVisible()
    await expect(button(author, '点赞')).toBeDisabled()
    await expect(author.locator('#comments')).toHaveCount(0)
    await author.goto(web + '/me/posts')
    const row = author.locator('article').filter({ hasText: title })
    await expect(row.locator('.tag-warning')).toContainText(unavailable)
    await expect(button(row, '撤回')).toBeVisible()
    await button(row, '编辑帖子').click()
    const composer = author.locator('.d-drawer')
    await expect(field(composer, 'linked-id')).toHaveText(course.name)
    await chooseOption(author, field(composer, 'linked-kind'), '不指定')
    const saved = response(author, 'PATCH', endpoint)
    await button(composer, '提交').click()
    const result = await saved
    expect(result.status()).toBe(200)
    expect((await result.json()).state).toBe('published')
    await expect(row.locator('.tag-warning')).toHaveCount(0)
    const recovered = response(reader, 'GET', endpoint)
    await reader.reload()
    const restored = await (await recovered).json()
    expect(restored.title).toBe(title)
    for (const key of ['unavailable_reason', 'linked_kind', 'linked_id', 'linked_title'])
      expect(restored).not.toHaveProperty(key)
    await expect(cards).toContainText('Bring a telescope')
    await reader.goto(web + '/community?school=east&q=Stargazng')
    await expect(cards.filter({ hasText: title })).toBeVisible()
  } finally {
    await Promise.all([author.close(), reader.close()])
  }
})
