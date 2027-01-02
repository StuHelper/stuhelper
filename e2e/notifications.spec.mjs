import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  button,
  changeLanguage,
  field,
  login,
  noOverflow,
  response,
  signOutWeb,
  temporaryPolicy,
  web,
  writeFixture,
} from './helpers.mjs'

const inboxPath = '/me/notifications'
const bell = (page) => page.locator('.nav-tools a[href="' + inboxPath + '"]')
const badge = (page) => bell(page).locator('.d-unread')
const notificationRows = (page) => page.locator('.notification-row')
const notificationPoll = { intervals: [50, 100, 200, 400], timeout: 10000 }
async function noticeLogin(page, user) {
  await page.goto(web + '/courses')
  await login(page, user, 'demo-member')
  await expect(page.locator('.consent-gate')).toBeVisible()
  await expect(bell(page)).toHaveCount(0)
  const initial = response(page, 'GET', 'notifications/unread-count')
  await acceptTermsIfRequired(page)
  expect((await initial).status()).toBe(200)
  await expect(bell(page)).toBeVisible()
}
async function noticePost(page, title) {
  const post = await writeFixture(page, web, 'post', 'schools/east/community/posts', {
    zone: 'square',
    channel: 'campus',
    title,
    body: 'Synthetic campus post for notifications',
  })
  expect(post.state).toBe('published')
  return 'community/posts/' + post.short_code
}
async function notices(page) {
  const list = await page.request.get(web + '/api/v1/notifications')
  expect(list.status()).toBe(200)
  expect(list.headers()['cache-control']).toContain('no-store')
  return (await list.json()).items
}
function trackUnreadRequests(page) {
  const requests = []
  page.on('request', (r) => {
    if (r.url().endsWith('/notifications/unread-count')) requests.push(r.url())
  })
  return requests
}

test('M3c • River aggregation, deduplication, live bell and immediate read receipts', async ({
  page,
  browser,
}) => {
  test.setTimeout(45000)
  const peer = await browser.newPage()
  try {
    // Advance only the browser refresh interval. River and PostgreSQL run on real time.
    await page.clock.install()
    await Promise.all([noticeLogin(page, 'notice_author'), noticeLogin(peer, 'notice_peer')])
    const title = 'Campus observatory trip'
    const post = await noticePost(page, title)
    await expect(badge(page)).toHaveCount(0)
    for (const method of ['put', 'delete', 'put'])
      await writeFixture(peer, web, method, post + '/like')
    for (const body of ['Which evening?', 'Can I bring a friend?'])
      await writeFixture(peer, web, 'post', post + '/comments', { body, anonymous: true })
    await expect
      .poll(
        async () => (await notices(page)).map((item) => [item.title_key, item.actor_count]).sort(),
        notificationPoll,
      )
      .toEqual([
        ['interaction.like', 1],
        ['interaction.reply', 2],
      ])

    const refreshed = response(page, 'GET', 'notifications/unread-count')
    await page.clock.fastForward(61000)
    expect(await (await refreshed).json()).toEqual({
      count: 2,
      latest_updated_at: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T/),
      by_box: { interaction: 2, review: 0, verification: 0, system: 0 },
    })
    await expect(badge(page)).toHaveText('2')
    await expect(bell(page)).toHaveAccessibleName('通知中心，2 条未读')
    await bell(page).click()
    await expect(page).toHaveURL(web + inboxPath)
    const rows = notificationRows(page)
    await expect(rows).toHaveCount(2)
    await expect(page.locator('.d-chip .num')).toHaveText(['2', '2'])
    const reply = rows.filter({ hasText: '新评论或回复' })
    await expect(reply).toContainText('共 2 次互动')
    await expect(reply).toContainText(title)
    await expect(reply).not.toContainText('notice_peer')

    // A delivery into the same unread aggregate changes neither badge.
    await writeFixture(peer, web, 'post', post + '/comments', {
      body: 'Where should we meet?',
      anonymous: true,
    })
    await expect
      .poll(
        async () =>
          (await notices(page)).find((item) => item.title_key === 'interaction.reply')?.actor_count,
        notificationPoll,
      )
      .toBe(3)
    const aggregate = response(page, 'GET', 'notifications/unread-count')
    await page.clock.fastForward(61000)
    expect((await (await aggregate).json()).count).toBe(2)
    await expect(reply).toContainText('共 3 次互动')
    await expect(page.locator('.d-chip .num')).toHaveText(['2', '2'])

    const requests = trackUnreadRequests(page)
    const read = page.waitForResponse(
      (r) => r.url().endsWith('/read') && r.request().method() === 'POST',
    )
    await reply.locator('.note').click()
    const receipt = await read
    expect(receipt.request().headers()['idempotency-key']).toBeTruthy()
    expect((await receipt.json()).count).toBe(1)
    await expect(page).toHaveURL(web + '/' + post)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(title)
    await expect(badge(page)).toHaveText('1')
    expect(requests).toEqual([])

    await page.getByTestId('account').click()
    await page.getByRole('menuitem', { name: '通知中心' }).click()
    await page.locator('.d-chip').filter({ hasText: '互动' }).click()
    await field(page, 'unread_only').check()
    await expect(page).toHaveURL(web + inboxPath + '?box=interaction&unread_only=true')
    await expect(rows).toHaveCount(1)
    await expect(rows).toContainText('有人赞了你的内容')
    await button(rows, '标为已读').click()
    await expect(page.getByText('没有未读通知')).toBeVisible()
    await expect(badge(page)).toHaveCount(0)
    await expect(button(page, '全部标为已读')).toBeDisabled()
    expect(requests).toEqual([])
  } finally {
    await peer.close()
  }
})

test('M3c • preference conflicts, moderation privacy, role notices and author recovery', async ({
  page,
  browser,
}) => {
  test.setTimeout(55000)
  const owner = await browser.newPage()
  const reporter = await browser.newPage()
  let grant
  try {
    await page.goto(admin)
    await login(page, 'admin')
    await owner.clock.install()
    await Promise.all([
      noticeLogin(owner, 'notice_owner'),
      noticeLogin(reporter, 'notice_reporter'),
    ])
    const title = 'Restricted night seminar'
    const post = await noticePost(owner, title)
    await bell(owner).click()
    await button(owner, '通知设置').click()
    const sheet = owner.getByRole('dialog')
    const reply = field(sheet, 'reply_enabled')
    const like = field(sheet, 'like_enabled')
    await expect(reply).toBeChecked()
    await expect(like).toBeChecked()
    await reply.uncheck()
    const preferences = 'notifications/preferences'
    await writeFixture(owner, web, 'put', preferences, {
      expected_revision: 0,
      like_enabled: false,
      reply_enabled: true,
    })
    const conflict = response(owner, 'PUT', preferences)
    const latest = response(owner, 'GET', preferences)
    await button(sheet, '保存设置').click()
    expect((await conflict).status()).toBe(409)
    expect((await (await latest).json()).revision).toBe(1)
    await expect(sheet.getByRole('alert')).toContainText('已加载最新设置')
    await expect(reply).toBeChecked()
    await expect(like).not.toBeChecked()
    await reply.uncheck()
    await expect(sheet.getByRole('alert')).toHaveCount(0)
    await like.check()
    const saved = response(owner, 'PUT', preferences)
    await button(sheet, '保存设置').click()
    expect(await (await saved).json()).toEqual({
      revision: 2,
      reply_enabled: false,
      like_enabled: true,
    })
    await expect(sheet).not.toBeVisible()

    await writeFixture(reporter, web, 'post', post + '/comments', { body: 'Muted comment' })
    await writeFixture(reporter, web, 'put', post + '/like')
    const report = await writeFixture(reporter, web, 'post', post + '/requests', {
      kind: 'report',
      category: 'spam',
      reason: 'Check this post',
    })
    await writeFixture(
      page,
      admin,
      'post',
      'admin/moderation/tasks/' + report.task_id + '/decisions',
      {
        expected_revision: 1,
        action: 'hide',
      },
    )
    const role = await writeFixture(page, admin, 'post', 'admin/roles', {
      code: 'notice_reader',
      permissions: ['catalog.read'],
    })
    grant = await writeFixture(page, admin, 'post', 'admin/bindings', {
      role_id: role.id,
      username: 'notice_owner',
      school: 'east',
      campus: '*',
      module: 'catalog',
      group_id: '*',
    })
    await expect
      .poll(async () => (await notices(owner)).map((n) => n.title_key).sort(), notificationPoll)
      .toEqual(['content.hidden', 'interaction.like', 'system.role_granted'])
    await expect
      .poll(() => notices(reporter), notificationPoll)
      .toMatchObject([
        {
          title_key: 'report.resolved',
          target_status: 'unavailable',
          target_title: '',
          target_code: '',
        },
      ])
    const hidden = (await notices(owner)).find((n) => n.title_key === 'content.hidden')
    expect(hidden).toMatchObject({
      target_status: 'owner_only',
      target_title: title,
      reason_code: 'spam',
    })
    await owner.clock.fastForward(61000)
    await expect(badge(owner)).toHaveText('3')
    const rows = notificationRows(owner)
    const system = rows.filter({ hasText: '新角色' })
    for (const code of ['notice_reader', 'east', 'catalog'])
      await expect(system).toContainText(code)
    const requests = trackUnreadRequests(owner)
    await owner.locator('.d-chip').filter({ hasText: '系统' }).click()
    await expect(rows).toHaveCount(1)
    const readAll = response(owner, 'POST', 'notifications/read-all')
    await button(owner, '全部标为已读').click()
    const receipt = await readAll
    expect(receipt.request().headers()['idempotency-key']).toBeTruthy()
    expect(await receipt.json()).toEqual({
      count: 2,
      latest_updated_at: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T/),
      by_box: { interaction: 1, review: 1, verification: 0, system: 0 },
    })
    await expect(badge(owner)).toHaveText('2')
    await expect(button(owner, '全部标为已读')).toBeDisabled()
    await owner.locator('.d-chip').filter({ hasText: '互动' }).click()
    await expect(rows).toHaveCount(1)
    await expect(rows).toContainText('有人赞了你的内容')
    await button(rows, '删除通知').click()
    await expect(badge(owner)).toHaveText('1')
    await expect(rows).toHaveCount(0)
    await owner.locator('.d-chip').filter({ hasText: '审核' }).click()
    await expect(rows).toContainText('仅作者可见')
    await expect(rows).toContainText('广告垃圾')
    await expect(rows).toContainText(title)
    await rows.locator('.note').click()
    await expect(owner).toHaveURL(web + '/me/posts')
    await expect(button(owner.locator('article').filter({ hasText: title }), '申诉')).toBeVisible()
    await expect(badge(owner)).toHaveCount(0)
    expect(requests).toEqual([])
    expect((await notices(owner)).map((n) => n.title_key).sort()).toEqual([
      'content.hidden',
      'system.role_granted',
    ])

    const inbox = response(reporter, 'GET', 'notifications')
    await reporter.goto(web + inboxPath)
    expect(await (await inbox).text()).not.toContain(title)
    const resolved = notificationRows(reporter)
    await expect(resolved).toContainText('你的举报已处理')
    await expect(resolved).toContainText('相关内容已无法查看')
    await expect(reporter.locator('body')).not.toContainText(title)
    await expect(badge(reporter)).toHaveText('1')
    await resolved.locator('.note').click()
    await expect(resolved.locator('.dot')).toHaveCount(0)
    await expect(badge(reporter)).toHaveCount(0)
    await expect(reporter).toHaveURL(web + inboxPath)
    await expect(resolved).toBeVisible()
  } finally {
    if (grant) await writeFixture(page, admin, 'delete', 'admin/bindings/' + grant.id, {}, 204)
    await Promise.all([owner.close(), reporter.close()])
  }
})

test('M3c • a fresh inbox reconciles a zero badge and opens a hidden comment for appeal', async ({
  page,
  browser,
}) => {
  const author = await browser.newPage()
  try {
    await page.goto(admin)
    await login(page, 'admin')
    await noticeLogin(author, 'notice_comment')
    await author.locator('.nav-links a[href="/campus"]').click()
    await expect(author).toHaveURL(web + '/campus')
    await expect(badge(author)).toHaveCount(0)
    const requests = trackUnreadRequests(author)
    const post = await noticePost(author, 'Comment appeal')
    const body = 'A moderated comment'
    const comment = await writeFixture(author, web, 'post', post + '/comments', { body })
    await writeFixture(page, admin, 'post', 'admin/community/comments/' + comment.id + '/moderate', {
      action: 'hide',
      expected_revision: 1,
    })
    await expect.poll(() => notices(author), notificationPoll).toMatchObject([
      { title_key: 'content.hidden', target_status: 'owner_only', target_kind: 'community_comment' },
    ])
    expect(requests).toEqual([])
    await bell(author).click()
    const rows = notificationRows(author)
    await expect(rows).toContainText('Comment appeal')
    await expect(button(author, '全部标为已读')).toBeEnabled()
    await expect(badge(author)).toHaveText('1')
    await expect(author.locator('.d-chip .num')).toHaveText(['1', '1'])
    await expect(author.locator('.d-chip .num').last()).toHaveAttribute('aria-label', '1 条未读')
    expect(requests).toHaveLength(1)
    await rows.locator('.note').click()
    await expect(author).toHaveURL(web + '/' + post + '#comments')
    await expect(badge(author)).toHaveCount(0)
    const moderated = author.locator('#comments article').filter({ hasText: body })
    await button(moderated, '申诉').click()
    const dialog = author.getByRole('dialog')
    await dialog.locator('textarea').fill('Please review this comment')
    const appealed = response(author, 'POST', 'community/comments/' + comment.id + '/requests')
    await button(dialog, '提交').click()
    expect((await appealed).status()).toBe(200)
    expect(requests).toHaveLength(1)
  } finally {
    await author.close()
  }
})

test('Web • accessible notices can be read without a route and teacher links use the projected school', async ({ page }) => {
  await noticeLogin(page, 'notice_projection')
  await expect.poll(() => notices(page), notificationPoll).toHaveLength(2)
  await page.goto(web + '/campus?school=west')
  await expect(page.locator('.school-picker button')).toContainText('西部示例学校')
  const list = response(page, 'GET', 'notifications')
  await bell(page).click()
  const { items } = await (await list).json()
  const teacher = items.find((item) => item.target_kind === 'teacher_homepage')
  const unlinked = items.find((item) => item.target_kind === 'campus_notice')
  expect(teacher).toMatchObject({
    title_key: 'teacher_homepage.request_approved', target_status: 'accessible',
    target_code: expect.stringMatching(/^[1-9]\d{9}$/), params: { school: 'east' }, read_at: null,
  })
  expect(unlinked).toMatchObject({ target_status: 'accessible', target_code: '', read_at: null })
  await expect(badge(page)).toHaveText('2')
  const rows = notificationRows(page)
  await expect(rows).toHaveCount(2)
  const plain = rows.filter({ hasText: '你的内容已通过审核' })
  await expect(plain).not.toContainText('相关内容已无法查看')
  const markOnly = plain.locator('.note')
  await expect(markOnly).toHaveAttribute('title', '标为已读')
  const first = response(page, 'POST', 'notifications/' + unlinked.id + '/read')
  await markOnly.click()
  expect((await (await first).json()).count).toBe(1)
  await expect(markOnly).toBeDisabled()
  await expect(page).toHaveURL(web + inboxPath)
  await expect(plain).not.toContainText('相关内容已无法查看')

  const linked = rows.filter({ hasText: '你的教师官方主页修改申请已通过审核并生效' })
  await expect(linked).toContainText(teacher.target_title)
  await expect(linked.locator('.dot')).toBeVisible()
  const receipt = response(page, 'POST', 'notifications/' + teacher.id + '/read')
  const detail = response(page, 'GET', 'catalog/teachers/' + teacher.target_code)
  await linked.locator('.note').click()
  expect((await (await receipt).json()).count).toBe(0)
  expect((await (await detail).json()).teacher.id).toBe(teacher.target_id)
  await expect(page).toHaveURL(web + '/teachers/' + teacher.target_code + '?school=east')
  await expect(page.locator('.subject-head h1')).toHaveText(teacher.target_title)
  await expect(badge(page)).toHaveCount(0)
})

test('M3c • retention, signed cursor, Arabic mobile inbox and shared computer logout', async ({
  page,
  browser,
}) => {
  test.setTimeout(45000)
  const reader = await browser.newPage({ viewport: { width: 360, height: 780 } })
  let retention
  try {
    await noticeLogin(reader, 'notice_history')
    await expect(badge(reader)).toHaveText('99+')
    await expect(bell(reader)).toHaveAccessibleName('通知中心，101 条未读')
    await bell(reader).click()
    const rows = notificationRows(reader)
    await expect(rows).toHaveCount(20)
    const more = response(reader, 'GET', 'notifications')
    await button(reader, '加载更多').click()
    const params = new URL((await more).url()).searchParams
    expect(params.get('cursor')).toBeTruthy()
    expect(params.get('limit')).toBe('20')
    await expect(rows).toHaveCount(40)
    await changeLanguage(reader, 'ar-EG')
    await expect(reader.locator('html')).toHaveAttribute('dir', 'rtl')
    await expect(rows.first()).toContainText('تم إلغاء طلب إغلاق حسابك')
    await expect(reader.locator('.tabbar a')).toHaveCount(5)
    await expect(reader.locator('.nav-tools .bar-setting')).toHaveCount(2)
    await noOverflow(reader)
    await button(reader, 'إعدادات الإشعارات').click()
    await expect(reader.getByRole('dialog').getByRole('switch')).toHaveCount(2)
    await noOverflow(reader)
    await reader.keyboard.press('Escape')
    await expect(reader.getByRole('dialog')).not.toBeVisible()
    await changeLanguage(reader, 'zh-CN')

    await page.goto(admin + '/policies')
    await login(page, 'admin')
    const key = 'notifications.lifecycle'
    const card = page.getByTestId(key)
    await expect(card).toBeVisible()
    retention = await temporaryPolicy(page, admin, key)
    await card.getByRole('spinbutton', { name: '未读通知保留天数' }).fill('1')
    await page.getByTestId('policy-save-' + key).click()
    const modal = page.getByTestId('policy-diff-modal')
    await field(modal, 'reason').fill('Expire historical inbox fixtures')
    const saved = response(page, 'PUT', 'admin/policies/' + key)
    await button(modal, '确认提交').click()
    const savedPolicy = await saved
    expect(savedPolicy.status()).toBe(200)
    retention.record(await savedPolicy.json())
    await expect(card.getByText('策略已保存', { exact: true })).toBeVisible()
    // The old page still shows rows which expired while it was open.
    const expired = reader.waitForResponse(
      (r) => r.url().endsWith('/read') && r.request().method() === 'POST',
    )
    await button(rows.last(), '标为已读').click()
    expect((await expired).status()).toBe(404)
    await expect(rows).toHaveCount(1)
    await expect(badge(reader)).toHaveText('1')
    await expect(reader.locator('.notice-error')).toBeVisible()
    await field(reader, 'unread_only').check()
    await expect(reader.locator('.notice-error')).toHaveCount(0)
    await field(reader, 'unread_only').uncheck()

    await signOutWeb(reader)
    await expect(bell(reader)).toHaveCount(0)
    await expect(rows).toHaveCount(0)
    expect(await reader.evaluate(() => window.sessionCached())).toBe(false)
    await login(reader, 'notice_empty', 'demo-member')
    await expect(reader.locator('.consent-gate')).toBeVisible()
    await expect(bell(reader)).toHaveCount(0)
    await reader.getByRole('checkbox').check()
    await button(reader, '同意并继续').click()
    await expect(bell(reader)).toHaveAccessibleName('通知中心')
    await expect(badge(reader)).toHaveCount(0)
    await expect(reader.getByText('暂无通知')).toBeVisible()
  } finally {
    await retention?.restore()
    await reader.close()
  }
})
