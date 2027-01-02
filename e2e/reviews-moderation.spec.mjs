import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  addPermission,
  admin,
  adminLanguage,
  bind,
  button,
  changeLanguage,
  choose,
  chooseOption,
  expandAdminMenu,
  field,
  filterBy,
  login,
  noOverflow,
  response,
  revoke,
  session,
  temporaryPolicy,
  web,
  writeFixture,
} from './helpers.mjs'

test('Reviews • publishing, draft conflicts, private identity, interaction and RTL', async ({
  page,
  browser,
}) => {
  test.setTimeout(90000)
  page.setDefaultTimeout(8500)
  const reader = await browser.newPage()
  reader.setDefaultTimeout(8500)
  const api = web + '/api/v1/'
  async function enter(p, user) {
    await p.goto(web + '/courses')
    await login(p, user)
    await acceptTermsIfRequired(p)
    await p.goto(web + '/courses?school=east')
  }
  async function submit(p, method, path, trigger, status = 200) {
    await expect(trigger).toBeEnabled()
    const result = response(p, method, path)
    await trigger.click()
    const res = await result
    expect(res.status(), path).toBe(status)
    return res.json()
  }
  let threshold, editWindow, foldThreshold
  try {
    await enter(page, 'member')
    await enter(reader, 'admin')
    const author = await (await page.request.get(web + session)).json()
    const clientErrors = []
    for (const client of [page, reader]) {
      client.on('pageerror', (err) => clientErrors.push(err.message))
      client.on('response', (res) => {
        if (res.status() >= 500) clientErrors.push(new URL(res.url()).pathname)
      })
    }
    threshold = await temporaryPolicy(reader, web, 'reviews.recommendation')
    await threshold.update({ min_reviews: 2, average_at: 2.5, recommended_at: 3.5, strongly_recommended_at: 4.5 }, 'Review threshold test')
    const line = page.locator('li.line').filter({ hasText: '高等数学' })
    const name = line.locator('a.name')
    const coursePath = await name.getAttribute('href')
    await name.click()
    const editor = page.locator('form.editor.card')
    async function compose(title, signed) {
      await page.locator('.subject-head .write').click()
      await editor.getByRole('group', { name: '评课学期' }).locator('.choice').first().click()
      await editor.getByRole('group', { name: '任课教师' }).locator('.choice').first().click()
      for (const [i, value] of [5, 4, 3, 2, 1].entries()) {
        await editor
          .locator('.rating-group')
          .nth(i)
          .locator('.rating-option')
          .nth(value - 1)
          .click()
      }
      await editor.locator('input.input').first().fill(title)
      await editor.locator('textarea').fill('Synthetic body ' + title)
      await editor.locator('.grade-input .choice').filter({ hasText: '百分制' }).click()
      await editor.locator('.grade-percent').fill('92')
      await chooseOption(page, editor.locator('.app-select-trigger'), '闭卷考试')
      if (signed) await editor.locator('.check.switch').click()
    }
    await compose('Anonymous course notes', false)
    const root = await submit(page, 'POST', 'schools/east/reviews', button(editor, '发布'))
    expect(root).toMatchObject({
      signed: false,
      state: 'published',
      grade: { scale: 'percent', value: 92 },
      assessment_method: 'closed_book',
      ratings: { recommendation: 5, quality: 4, difficulty: 3, workload: 2, grading: 1 },
    })
    expect(root).not.toHaveProperty('author')
    const path = 'reviews/' + root.short_code
    await expect(page.locator('.stats')).toContainText('数据较少')
    // Check the reader's entire subject view before there are any signed contributions.
    await reader.goto(web + coursePath)
    await expect(reader.locator('.review-name')).toHaveText('评价作者')
    await expect(reader.locator('.review-anonymous')).toHaveText('匿名')
    const publicDOM = await reader.locator('main').innerHTML()
    const publicPage = await (
      await reader.request.get(
        api + 'schools/east/reviews?target_kind=course&target_id=' + root.target_id,
      )
    ).json()
    expect(publicPage.items).toHaveLength(1)
    for (const secret of [author.id, author.username, author.display_name]) {
      expect(secret).toBeTruthy()
      expect(publicDOM).not.toContain(secret)
      expect(JSON.stringify(publicPage)).not.toContain(secret)
    }
    await page.locator('.subnav a[href^="/courses"]').click()
    await expect(line.locator('.cell.small').last()).toHaveText('1')
    await expect(line.locator('.rec .d-level')).toHaveCount(0)
    await name.click()
    await compose('Signed course notes', true)
    const draft = await submit(page, 'POST', 'me/review-drafts', button(editor, '保存草稿'))
    const draftPath = 'me/review-drafts/' + draft.id
    await expect(editor).toContainText('草稿已保存')
    const other = await page.context().newPage()
    await other.goto(web + '/me/reviews?tab=drafts')
    await button(other, '继续编辑').click()
    const newer = other.locator('form.editor')
    await newer.locator('textarea').fill('A newer saved version')
    const changed = await submit(other, 'PATCH', draftPath, button(newer, '保存草稿'))
    expect(changed.revision).toBe(draft.revision + 1)
    await expect(button(newer, '保存草稿')).toBeEnabled()
    await other.close()
    await editor.locator('textarea').fill('Preserve my text')
    await submit(page, 'PATCH', draftPath, button(editor, '保存草稿'), 409)
    await button(editor, '查看已保存版本').click()
    await expect(editor).toContainText('A newer saved version')
    await button(editor, '保留当前输入').click()
    const signed = await submit(page, 'POST', draftPath + '/publish', button(editor, '发布'))
    expect(signed).toMatchObject({
      signed: true,
      body: 'Preserve my text',
      author: { username: author.username },
    })
    expect((await (await page.request.get(api + 'me/review-drafts')).json()).items).toEqual([])
    await expect(page.locator('.stats .radar .shape')).toHaveCount(1)
    await expect(page.locator('.stats .dist li')).toHaveCount(5)
    await expect(page.locator('.stats .trend')).toBeVisible()
    await expect(page.locator('.stats')).toContainText('闭卷考试')
    await page.locator('.subnav a[href^="/courses"]').click()
    await expect(line.locator('.cell.small').last()).toHaveText('2')
    await expect(line.locator('.rec .d-level')).toHaveText('强烈推荐')
    for (const label of ['评价最多', '最推荐']) {
      await chooseOption(page, page.getByRole('combobox', { name: '排序' }), label)
      await expect(page.locator('li.line .name').first()).toHaveText('高等数学')
    }
    await line.locator('.peek').click()
    await expect(page.locator('.d-drawer .verdict-level')).toHaveText('强烈推荐')
    await button(page.locator('.d-drawer'), '关闭').click()
    await page.goto(web + '/me/reviews')
    await page.locator('.own-rows .row-title').filter({ hasText: root.title }).click()
    await expect(page).toHaveURL(web + '/me/reviews/' + root.id)
    const own = page.locator('article.review').first()
    await button(own, '编辑').click()
    await own.locator('.review-panel textarea').fill('Edited while the window is open')
    const edited = await submit(
      page,
      'PATCH',
      path,
      own.locator('.review-panel button[type=submit]'),
    )
    expect(edited.revision).toBe(2)
    await expect(own.locator('.review-body')).toHaveText(edited.body)
    await expect(own.locator('.review-followup-form')).toHaveCount(0)
    await writeFixture(page, web, 'post', path + '/actions', {
      action: 'append', expected_revision: edited.revision, body: 'Too early',
    }, 409)
    editWindow = await temporaryPolicy(reader, web, 'reviews.edit_window_minutes', 'east')
    await editWindow.update(0, 'Close direct editing before appending')
    await page.reload()
    await own.locator('.review-followup-form textarea').fill('An extra note')
    await submit(page, 'POST', path + '/actions', own.locator('.review-followup-form button'))
    await expect(own.locator('.review-append')).toHaveText('An extra note')
    await editWindow.restore()
    foldThreshold = await temporaryPolicy(reader, web, 'reviews.low_score_fold_threshold', 'east')
    await foldThreshold.update(-1, 'Exercise low-score handling with a single voter')
    await reader.goto(web + '/' + path)
    await expect(reader).toHaveURL(
      web + coursePath + (coursePath.includes('?') ? '&review=' : '?review=') + root.short_code,
    )
    const card = reader.locator('.pinned > article')
    await expect(card.locator('.review-name')).toHaveText('评价作者')
    const detail = await (await reader.request.get(api + path)).json()
    expect(detail).not.toHaveProperty('author')
    expect(detail).not.toHaveProperty('author_id')
    for (const secret of [author.id, author.username, author.display_name].filter(Boolean)) {
      expect(JSON.stringify(detail)).not.toContain(secret)
      expect(await card.evaluate((node) => node.outerHTML)).not.toContain(secret)
    }
    for (const [side, vote] of [
      ['up', 1],
      ['down', -1],
      ['down', 0],
      ['up', 1],
    ]) {
      const voted = await submit(reader, 'PUT', path + '/vote', card.locator('.vote.' + side))
      expect(voted.vote).toBe(vote)
      await expect(card.locator('.vote-score')).toHaveText(String(vote))
      await expect(card.locator('.review-warning')).toHaveCount(vote === -1 ? 1 : 0)
    }
    await card.locator('.reply-action').click()
    const inline = card.locator('.editor.inline')
    await expect(inline.getByRole('checkbox')).toHaveCount(1)
    await inline.locator('textarea').fill('Synthetic reply')
    const reply = await submit(
      reader,
      'POST',
      path + '/replies',
      inline.locator('button[type=submit]'),
    )
    await expect(card.locator('.thread .review-body')).toHaveText(reply.body)
    await expect(card.locator(':scope > .review-foot .reply-action')).toContainText('1')
    expect((await (await reader.request.get(api + path)).json()).reply_count).toBe(1)
    await card.locator('.thread .reply-action').click()
    await inline.locator('textarea').fill('Nested synthetic reply')
    const nested = await submit(
      reader,
      'POST',
      path + '/replies',
      inline.locator('button[type=submit]'),
    )
    expect(nested).toMatchObject({ parent_id: reply.id, root_id: root.id })
    await expect(card.locator('.thread-children .review-body')).toHaveText(nested.body)
    await reader.goto(web + '/reviews/' + nested.short_code)
    await expect(card.locator('.thread-children article.focused')).toContainText(nested.body)
    // The last three replies form a branch entirely beyond the embedded first page.
    let parent = root
    const chain = []
    for (let n = 3; n <= 23; n++) {
      const item = await writeFixture(reader, web, 'post', path + '/replies', {
        parent_id: parent.id, body: 'M7 reply ' + n,
      })
      if (n >= 21) {
        parent = item
        chain.push(parent)
      }
    }
    const focused = reader.waitForResponse(
      (r) =>
        new URL(r.url()).pathname.endsWith('/replies') &&
        new URL(r.url()).searchParams.get('focus_id') === parent.id,
    )
    await reader.goto(web + '/' + path + '?focus_id=' + parent.id)
    expect((await (await focused).json()).focused_chain.map((r) => r.id)).toEqual(
      chain.map((r) => r.id),
    )
    const branch = card
      .locator('.thread-group')
      .filter({ has: reader.locator('#review-' + parent.id) })
    await expect(branch.locator('article')).toHaveCount(3)
    await expect(branch.locator('.thread-children article.focused')).toContainText(parent.body)
    const next = reader.waitForResponse((r) => {
      const url = new URL(r.url())
      return url.pathname.endsWith('/replies') && !!url.searchParams.get('cursor')
    })
    await button(card, '加载更多回复').click()
    expect(new URL((await next).url()).searchParams.get('limit')).toBe('20')
    await expect(card.locator('.thread article')).toHaveCount(23)
    await expect(branch.locator('.focused')).toHaveCount(1)
    await expect(button(card, '加载更多回复')).toHaveCount(0)
    await card.locator(':scope > .review-head .corner-action').click()
    await card.locator('.violation-trigger').click()
    await reader.locator('.violation-option').filter({ hasText: '教师或课程对应错误' }).click()
    await card.locator('.review-panel textarea').fill('Review report')
    const report = await submit(
      reader,
      'POST',
      path + '/actions',
      card.locator('.review-panel button[type=submit]'),
    )
    expect(report.task_id).toBeTruthy()
    await reader.goto(web + '/me/votes')
    await expect(reader.locator('main a[href="/' + path + '"]')).toBeVisible()
    await submit(reader, 'PUT', path + '/vote', button(reader, '取消投票'))
    await expect(reader.locator('main a[href="/' + path + '"]')).toHaveCount(0)
    await page.goto(web + coursePath)
    await page.getByRole('tab', { name: '任课教师' }).click()
    await page.locator('.related a').filter({ hasText: '张示例' }).click()
    await expect(page.locator('.feed .review-title')).toHaveCount(2)
    await page.getByRole('tab', { name: '导师评价' }).click()
    await expect(page.locator('.feed')).toContainText('暂无导师评价')
    await page.locator('.subject-head .write').click()
    await expect(editor).toBeVisible()
    await expect(editor.getByRole('group', { name: '评课学期' })).toHaveCount(0)
    await expect(editor.locator('.rating-group, .grade-input, .app-select-trigger')).toHaveCount(0)
    await editor.locator('input.input').first().fill('Synthetic mentor')
    await editor.locator('textarea').fill('Synthetic supervision')
    const mentor = await submit(page, 'POST', 'schools/east/reviews', button(editor, '发布'))
    expect(mentor).toMatchObject({
      kind: 'mentor',
      target_kind: 'teacher',
      target_id: root.teacher_ids[0],
    })
    for (const key of ['term_id', 'ratings', 'grade', 'assessment_method', 'enrollment_status'])
      expect(mentor).not.toHaveProperty(key)
    await expect(page.locator('.feed .review-title')).toHaveText(mentor.title)
    await page.locator('.launcher-bar').click()
    await page.locator('.launcher-input').fill('MATH101')
    await page.locator('.launcher-row').filter({ hasText: '高等数学' }).click()
    await expect(editor).toBeVisible()
    await button(editor, '取消').click()
    await expect(page).toHaveURL(web + coursePath)
    await page.setViewportSize({ width: 375, height: 810 })
    await page.locator('main').press('Control+Home')
    await changeLanguage(page, 'ar-EG')
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
    await expect(page.locator('.stats .dist')).toBeVisible()
    await expect(page.locator('.stats .radar')).toBeVisible()
    await expect(page.locator('.feed .review-title')).toHaveCount(2)
    await noOverflow(page)
    expect(clientErrors).toEqual([])
  } finally {
    await foldThreshold?.restore()
    await editWindow?.restore()
    await threshold?.restore()
    await reader.close()
  }
})

test('Moderation • teacher sorting and revisioned academic terms', async ({ page }) => {
  await page.goto(web + '/courses')
  await login(page, 'admin')
  await acceptTermsIfRequired(page)
  await page.goto(web + '/teachers?school=east')
  await expect(page.locator('.teacher-row .row-title').first()).toBeVisible()
  for (const [label, sort] of [
    ['评价最多', 'reviews'],
    ['最推荐', 'recommend'],
  ]) {
    const list = response(page, 'GET', 'schools/east/teachers')
    await chooseOption(page, page.getByRole('combobox', { name: '排序' }), label)
    const result = await list
    expect(result.status()).toBe(200)
    expect(new URL(result.url()).searchParams.get('sort')).toBe(sort)
    await expect(page.locator('.teacher-row .row-title').first()).toHaveText(
      (await result.json()).items[0].name,
    )
  }
  const path = 'admin/schools/east/terms'
  const terms = response(page, 'GET', path)
  await page.goto(admin + '/schools?school=east')
  await page.getByRole('tab', { name: '学期', exact: true }).click()
  expect((await terms).status()).toBe(200)
  await button(page, '新建学期').click()
  const modal = page.getByRole('dialog')
  for (const [key, value] of Object.entries({
    name: 'Spring term',
    code: 'S2031',
    starts_on: '2031-02-10',
    ends_on: '2031-06-15',
    reason: 'Calendar setup',
  })) {
    await field(modal, key).fill(value)
  }
  const create = response(page, 'POST', path)
  await button(modal, '保存').click()
  const created = await create
  expect(created.status()).toBe(200)
  expect(created.request().headers()['idempotency-key']).toBeTruthy()
  const term = await created.json()
  expect(term).toMatchObject({ revision: 1, code: 'S2031', starts_on: '2031-02-10' })
  const row = page.getByRole('row').filter({ hasText: 'S2031' })
  await expect(row).toContainText('Spring term')
  await button(row, '编辑').click()
  await field(modal, 'name').fill('Spring semester')
  await field(modal, 'ends_on').fill('2031-06-18')
  const patch = response(page, 'PATCH', path + '/' + term.id)
  await button(modal, '保存').click()
  const changed = await patch
  expect(changed.status()).toBe(200)
  expect(await changed.json()).toMatchObject({
    revision: 2,
    name: 'Spring semester',
    ends_on: '2031-06-18',
  })
  await expect(row).toContainText('Spring semester')
})

test('Moderation • cross-app queue, shortcuts, batch, history, audited reveal and revocation', async ({
  page,
  browser,
}) => {
  test.setTimeout(100000)
  const student = await browser.newPage()
  const operator = await browser.newPage()
  const reader = await page.context().newPage()
  const api = '/api/v1/'
  const tasks = 'admin/moderation/tasks'
  const schoolReviews = 'schools/west/reviews'
  const title = 'Anonymous physics lab'
  const errors = []
  for (const client of [student, operator, reader, page]) {
    client.setDefaultTimeout(8000)
    client.on('pageerror', (err) => errors.push(err.message))
    client.on('response', (res) => {
      if (res.status() >= 500) errors.push(res.url())
    })
  }
  let mode, editWindow
  try {
    await page.goto(admin + '/policies?school=west')
    await adminLanguage(page, 'en-US')
    await login(page, 'admin')
    const key = 'reviews.default_moderation_mode'
    mode = await temporaryPolicy(page, admin, key, 'west')
    editWindow = await temporaryPolicy(page, admin, 'reviews.edit_window_minutes', 'west')
    const card = page.getByTestId(key)
    await choose(page, card, 'Pending')
    await button(card, 'Save').click()
    const diff = page.getByTestId('policy-diff-modal')
    await field(diff, 'reason').fill('Moderate lab reviews')
    const update = response(page, 'PUT', 'admin/policies/' + key)
    await button(diff, 'Confirm update').click()
    const updated = await update
    expect(updated.status()).toBe(200)
    mode.record(await updated.json())
    expect(updated.request().headers()['x-school-id']).toBeUndefined()
    await expect(diff).not.toBeVisible()
    const windowCard = page.getByTestId('reviews.edit_window_minutes')
    await windowCard.getByRole('spinbutton').fill('0')
    await button(windowCard, 'Save').click()
    const windowUpdate = response(page, 'PUT', 'admin/policies/reviews.edit_window_minutes')
    await button(diff, 'Confirm update').click()
    const windowSaved = await windowUpdate
    expect(windowSaved.status()).toBe(200)
    editWindow.record(await windowSaved.json())
    const nav = page.getByRole('navigation')
    await expandAdminMenu(page, 'Accounts and permissions')
    await nav.getByText('Roles', { exact: true }).click()
    await button(page, 'New role').click()
    await field(page, 'code').fill('campus_moderator')
    await addPermission(page, 'moderation.decide')
    await addPermission(page, 'reviews.moderate')
    await button(page, 'Save').click()
    await expect(page.getByTestId('campus_moderator')).toBeVisible()
    await nav.getByText('Role bindings').click()
    await filterBy(page, { campus: 'north', module: 'reviews', group: '*' })
    const binding = await bind(page, 'campus_moderator')
    expect(binding).toMatchObject({
      school: 'west',
      campus: 'north',
      module: 'reviews',
      group_id: '*',
    })

    await student.goto(web + '/courses')
    const logged = response(student, 'GET', 'auth/oidc/callback')
    await student.locator('main a[href*="oidc/login"]').click()
    expect((await logged).status()).toBe(302)
    await student.waitForURL(web + '/courses')
    await acceptTermsIfRequired(student)
    const author = await (await student.request.get(web + session)).json()
    await expect(student.locator('li.line .name').first()).toBeVisible()
    await student.goto(web + '/courses?school=west&campus=north&q=SCI101')
    const line = student.locator('li.line').filter({ hasText: '基础物理' })
    await line.locator('a.name').click()
    await student.locator('.subject-head .write').click()
    const course = student.url()
    const editor = student.locator('form.editor.card')
    await editor.getByRole('group', { name: '评课学期' }).locator('.choice').first().click()
    await editor.getByRole('group', { name: '任课教师' }).locator('.choice').first().click()
    for (let i = 0; i < 5; i++)
      await editor.locator('.rating-group').nth(i).locator('.rating-option').nth(3).click()
    await editor.locator('input.input').first().fill(title)
    await editor.locator('textarea').fill('Laboratory and weekly experiments')
    const latestFeed = response(student, 'GET', schoolReviews)
    const submission = response(student, 'POST', schoolReviews)
    await button(editor, '发布').click()
    const sent = await submission
    expect(sent.status()).toBe(200)
    const review = await sent.json()
    expect(review).toMatchObject({ state: 'pending', signed: false, campus: 'north' })
    await expect(editor).not.toBeVisible()
    await expect(student.getByText('已提交，等待审核。')).toBeVisible()
    const refreshed = await latestFeed
    if (refreshed.status() === 304) {
      expect(refreshed.request().headers()['if-none-match']).toBeTruthy()
    } else {
      expect(refreshed.status()).toBe(200)
      expect((await refreshed.json()).items).toHaveLength(0)
    }
    await expect(student.locator('.feed .review-title')).toHaveCount(0)
    await student.goto(web + '/me/reviews')
    await expect(student.locator('.own-rows li').filter({ hasText: title })).toContainText('审核中')
    await student.locator('.own-rows a').filter({ hasText: title }).click()
    await expect(button(student, '撤回')).toBeVisible()
    await expect(button(student, '编辑')).toHaveCount(0)
    await reader.goto(web + '/courses')
    await acceptTermsIfRequired(reader)
    await expect(reader.locator('li.line .name').first()).toBeVisible()
    const feed = response(reader, 'GET', schoolReviews)
    await reader.goto(course)
    await expect(reader.locator('.subject-head')).toBeVisible()
    expect((await (await feed).json()).items).toHaveLength(0)
    await expect(reader.getByText(title)).toHaveCount(0)
    expect((await reader.request.get(web + api + 'reviews/' + review.short_code)).status()).toBe(
      404,
    )
    const adminReview = 'admin/reviews/' + review.id
    const reveal = adminReview + '/author-reveal'
    await operator.goto(admin + '/moderation/queue')
    await adminLanguage(operator, 'en-US')
    const list = response(operator, 'GET', tasks)
    await login(operator, 'member')
    const initial = await list
    expect(initial.status()).toBe(200)
    expect(new URL(initial.url()).searchParams.get('campus')).toBe('north')
    const queue = await initial.json()
    expect(queue.items).toHaveLength(1)
    const task = queue.items[0]
    expect(task.ticket_no).toMatch(/^RV\d{12}$/)
    await expect(operator.getByText('Pending tasks at this school · 1')).toBeVisible()
    await expect(operator.getByText(task.ticket_no)).toBeVisible()
    const detail = operator.getByTestId('moderation-split-detail')
    const taskDetail = response(operator, 'GET', tasks + '/' + task.id)
    const ordinary = response(operator, 'GET', adminReview)
    await operator.keyboard.press('j')
    await expect(detail).toContainText(title)
    await expect(detail.locator('section .ant-tag')).toHaveCount(5)
    const payloads = [
      JSON.stringify(queue),
      await (await taskDetail).text(),
      await (await ordinary).text(),
      await operator.locator('main').innerHTML(),
    ]
    for (const secret of [
      author.id,
      author.username,
      author.display_name,
      'author_id',
      'reporter_id',
      '"username"',
      '"display_name"',
      '"avatar_url"',
    ]) {
      expect(secret).toBeTruthy()
      for (const payload of payloads) expect(payload).not.toContain(secret)
    }
    await expect(button(operator, 'Reveal anonymous author')).toHaveCount(0)
    await writeFixture(operator, admin, 'post', reveal, { reason: 'Permission check' }, 403)
    await operator.keyboard.press('Space')
    await expect(operator.getByTestId('moderation-preview-modal')).toContainText(review.body)
    await operator.keyboard.press('Escape')
    await expect(operator.getByTestId('moderation-preview-modal')).not.toBeVisible()
    await operator.keyboard.press('a')
    await expect(field(detail, 'reason')).toBeFocused()
    await expect(button(detail, 'Save decision')).toBeDisabled()
    await field(detail, 'reason').fill('Approved by campus moderator')
    const approve = response(operator, 'POST', tasks + '/' + task.id + '/decisions')
    await button(detail, 'Save decision').click()
    const approved = await approve
    expect(approved.status()).toBe(200)
    expect(approved.request().headers()['idempotency-key']).toBeTruthy()
    const published = await approved.json()
    expect(published.target_state).toBe('published')
    await expect(operator.getByText('Pending tasks at this school · 0')).toBeVisible()
    await reader.goto(course)
    const visible = reader.locator('#review-' + review.id)
    await expect(visible).toContainText(title)
    await expect(visible.locator('.review-name')).toHaveText('评价作者')
    await student.goto(web + '/courses?school=west&campus=north&q=SCI101')
    await expect(line.locator('.cell.small').last()).toHaveText('1')

    await visible.locator(':scope > .review-head .corner-action').click()
    await visible.locator('.violation-trigger').click()
    await reader.locator('.violation-option').filter({ hasText: '广告垃圾' }).click()
    await visible.locator('.review-panel textarea').fill('Lab report check')
    const reportResult = response(reader, 'POST', 'reviews/' + review.short_code + '/actions')
    await visible.locator('.review-panel button[type=submit]').click()
    const report = await (await reportResult).json()
    expect(report.task_id).toBeTruthy()
    await operator.reload()
    await operator.getByRole('button', { name: /Spam or advertising/ }).click()
    await expect(operator).toHaveURL(/category=spam/)
    await field(operator, 'q').fill('Lab report check')
    await button(operator, 'Search').click()
    await expect(operator).toHaveURL(/q=Lab\+report\+check/)
    await operator.setViewportSize({ width: 760, height: 850 })
    await button(operator.getByRole('row').filter({ hasText: 'Lab report check' }), 'Open').click()
    const drawer = operator.locator('.ant-drawer-content:visible')
    await expect(drawer).toContainText(title)
    await expect(drawer.locator('.ant-alert-description')).toContainText(
      'Original report category · Spam or advertising',
    )
    const category = drawer.locator('.ant-select').filter({
      has: operator.locator('#decisionpanel-field-category'),
    })
    await expect(category.locator('.ant-select-selection-placeholder')).toHaveText('Uncategorized')
    await expect(category.locator('.ant-select-selection-item')).toHaveCount(0)
    await expect(detail).toHaveCount(0)
    await drawer.locator('h3').click()
    await operator.keyboard.press('r')
    await expect(drawer.locator('#decisionpanel-field-category')).toBeFocused()
    await expect(drawer.locator('.ant-select-selection-item').first()).toHaveText('Hide the review')
    await drawer.locator('.ant-select-selector').first().click()
    await operator
      .locator('.ant-select-dropdown:visible .ant-select-item-option[title="Dismiss the report and keep the review"]')
      .click()
    await field(drawer, 'reason').fill('Report lacks evidence')
    const dismissal = response(operator, 'POST', tasks + '/' + report.task_id + '/decisions')
    await button(drawer, 'Save decision').click()
    expect((await dismissal).status()).toBe(200)
    await expect(drawer).not.toBeVisible()

    async function pendingReview(name) {
      const item = await writeFixture(student, web, 'post', schoolReviews, {
        kind: review.kind,
        target_kind: review.target_kind,
        target_id: review.target_id,
        term_id: review.term_id,
        teacher_ids: review.teacher_ids,
        ratings: review.ratings,
        body: 'Synthetic notes for ' + name,
        title: name,
      })
      expect(item.state).toBe('pending')
      return item
    }
    const extra = [await pendingReview('Batch one'), await pendingReview('Batch two')]
    await operator.setViewportSize({ width: 1350, height: 900 })
    await operator.goto(admin + '/moderation/queue?school=west')
    await expect(operator.getByText('Pending tasks at this school · 2')).toBeVisible()
    const tickets = operator.locator('tbody tr.ant-table-row')
    await expect(tickets).toHaveCount(2)
    await operator.keyboard.press('j')
    await expect(detail).toContainText('Batch one')
    await operator.keyboard.press('j')
    await expect(detail).toContainText('Batch two')
    await operator.keyboard.press('k')
    await expect(detail).toContainText('Batch one')
    await button(detail, 'Cancel').click()
    await tickets.nth(0).getByRole('checkbox').check()
    await tickets.nth(1).getByRole('checkbox').check()
    const batch = operator.getByTestId('moderation-batch')
    await expect(button(batch, 'Preview each item')).toBeDisabled()
    await batch.locator('.ant-select-selector').click()
    await operator
      .locator('.ant-select-dropdown:visible .ant-select-item-option[title="Approve"]')
      .click()
    await button(batch, 'Preview each item').click()
    await expect(field(batch, 'reason')).toHaveJSProperty('required', true)
    await expect(button(batch, 'Submit batch decisions')).toHaveCount(0)
    await field(batch, 'reason').fill('Reviewed both reports')
    await button(batch, 'Preview each item').click()
    await expect(batch.getByText('Ready', { exact: true })).toHaveCount(2)
    const batched = response(operator, 'POST', tasks + '/batch')
    await button(batch, 'Submit batch decisions').click()
    const saved = await batched
    expect(saved.status()).toBe(200)
    expect(saved.request().headers()['idempotency-key']).toBeTruthy()
    expect((await saved.json()).map((x) => x.target_id).sort()).toEqual(
      extra.map((x) => x.id).sort(),
    )
    await expect(batch.getByText('Decision saved', { exact: true })).toHaveCount(2)
    await expect(batch.getByText('Published', { exact: true })).toHaveCount(2)
    await expect(operator.getByText('Pending tasks at this school · 0')).toBeVisible()

    // A held follow-up and a proposed replacement each have their own diff.
    await student.goto(web + '/me/reviews/' + extra[0].id)
    const followup = student.locator('.review-followup-form')
    await followup.locator('textarea').fill('Updated experiment notes')
    const appended = response(student, 'POST', 'reviews/' + extra[0].short_code + '/actions')
    await followup.locator('button[type=submit]').click()
    const draft = await (await appended).json()
    expect(draft.state).toBe('pending')
    await expect(student.getByText('已提交，等待审核。')).toBeVisible()
    const correction = await writeFixture(student, web, 'post', 'reviews/' + extra[1].short_code + '/actions', {
      action: 'request_edit',
      body: 'Edited notes for Batch two',
      reason: 'Fix typo',
    })
    await operator.reload()
    await expect(operator.getByText('Pending tasks at this school · 2')).toBeVisible()
    await operator.keyboard.press('j')
    await expect(detail.locator('ins')).toContainText('Updated experiment notes')
    await expect(detail.getByRole('checkbox')).toBeChecked()
    await operator.keyboard.press('a')
    await field(detail, 'reason').fill('Follow-up verified')
    const appendDecision = response(operator, 'POST', tasks + '/' + draft.task_id + '/decisions')
    await button(detail, 'Save decision').click()
    expect((await appendDecision).status()).toBe(200)
    await expect(detail.locator('ins')).toContainText('Edited')
    await expect(detail.locator('del')).toContainText('Synthetic')
    await detail.locator('h3').click()
    await operator.keyboard.press('a')
    await field(detail, 'reason').fill('Correction verified')
    const editDecision = response(operator, 'POST', tasks + '/' + correction.task_id + '/decisions')
    await button(detail, 'Save decision').click()
    expect((await editDecision).status()).toBe(200)
    await expect(operator.getByText('Pending tasks at this school · 0')).toBeVisible()
    const revised = await reader.request.get(web + api + 'reviews/' + extra[1].short_code)
    expect((await revised.json()).body).toBe('Edited notes for Batch two')

    const contentPath = '/moderation/content?school=west'
    await operator.goto(admin + contentPath)
    const contentRow = operator.getByRole('row').filter({ hasText: title })
    await button(contentRow, 'Open').click()
    await expect(detail).toContainText(review.body)
    await expect(detail.getByRole('checkbox')).not.toBeChecked()
    const reads = []
    operator.on('request', (req) => {
      if (req.method() === 'GET' && new URL(req.url()).pathname === api + adminReview)
        reads.push(req.url())
    })
    async function directAction(label, reason, state, revision) {
      // The receipt updates the visible state before list invalidation finishes.
      // Wait for the underlying combobox, as the outer span is always clickable.
      const decision = detail.locator('#decisionpanel-field-1')
      await expect(decision).toBeEnabled()
      await detail.locator('.ant-select-selector').first().click()
      await operator
        .locator('.ant-select-dropdown:visible .ant-select-item-option')
        .filter({ hasText: label })
        .click()
      await field(detail, 'reason').fill(reason)
      const action = response(operator, 'POST', adminReview + '/moderate')
      await button(detail, 'Save decision').click()
      const result = await action
      expect(result.status()).toBe(200)
      const receipt = await result.json()
      expect(receipt).toMatchObject({
        target_id: review.id,
        target_revision: revision + 1,
        target_state: state,
      })
      await expect(detail.locator('.ant-descriptions')).toContainText(
        state === 'hidden' ? 'Hidden' : 'Published',
      )
      return receipt.target_revision
    }
    const hidden = await directAction(
      'Hide content',
      'Temporary hold',
      'hidden',
      published.target_revision,
    )
    expect((await reader.request.get(web + api + 'reviews/' + review.short_code)).status()).toBe(
      404,
    )
    await directAction('Restore visibility', 'Verified content', 'published', hidden)
    expect(reads).toEqual([])
    expect((await reader.request.get(web + api + 'reviews/' + review.short_code)).status()).toBe(
      200,
    )
    await detail.getByText('History for this content').click()
    const history = detail.locator('.ant-timeline-item')
    await expect(history).toHaveCount(4)
    for (const [index, reason] of [
      'Verified content',
      'Temporary hold',
      'Report lacks evidence',
      'Approved by campus moderator',
    ].entries()) {
      await expect(history.nth(index)).toContainText(reason)
    }

    const sameAuthor = operator.waitForResponse((res) => {
      const url = new URL(res.url())
      return url.pathname === api + 'admin/reviews' && url.searchParams.get('root_id') === review.id &&
        url.searchParams.get('anonymous_seq') === '0'
    })
    await detail.getByRole('link', { name: 'Show this anonymous author’s posts in this thread' }).click()
    const filtered = await sameAuthor
    expect(filtered.status()).toBe(200)
    const matching = (await filtered.json()).items
    expect(matching.length).toBeGreaterThan(0)
    for (const item of matching) {
      expect(item.root_id || item.id).toBe(review.id)
      expect(item).toMatchObject({ anonymous_seq: 0, is_root_author: true, is_anonymous: true })
      expect(item).not.toHaveProperty('author_id')
    }
    await button(operator, 'Clear thread author filter').click()
    await expect(operator).not.toHaveURL(/anonymous_seq/)

    await page.goto(admin + contentPath)
    await button(page.getByRole('row').filter({ hasText: title }), 'Open').click()
    const rootDetail = page.getByTestId('moderation-split-detail')
    await expect(rootDetail).toContainText(title)
    await expect(rootDetail).not.toContainText(author.username)
    await button(rootDetail, 'Reveal anonymous author').click()
    const dialog = page.getByRole('dialog')
    await field(dialog, 'reason').fill('Investigate synthetic report')
    const lookup = response(page, 'POST', reveal)
    await button(dialog, 'Confirm reveal').click()
    const identity = await lookup
    expect(identity.status()).toBe(200)
    expect(identity.headers()['cache-control']).toBe('no-store')
    await expect(dialog).toContainText('@' + author.username)
    await expect(dialog).toContainText(author.display_name)
    await page.keyboard.press('Escape')
    await expect(dialog).not.toBeVisible()
    await expect(rootDetail).not.toContainText(author.username)
    expect(await (await page.request.get(admin + api + adminReview)).text()).not.toContain(
      author.username,
    )
    await expandAdminMenu(page, 'Storage and auditing')
    await nav.getByText('Audit Logs').click()
    const log = page.getByRole('row').filter({ hasText: 'reviews.author.read' })
    await expect(log).toContainText(review.id)
    await expect(log).toContainText('Investigate synthetic report')

    const final = await pendingReview('Revocation check')
    const last = response(operator, 'GET', tasks)
    await operator.goto(admin + '/moderation/queue?school=west')
    const openTask = (await (await last).json()).items[0]
    expect(openTask.target_id).toBe(final.id)
    await operator.keyboard.press('j')
    await expect(detail).toContainText(final.title)
    await operator.keyboard.press('a')
    await field(detail, 'reason').fill('Access should be gone')
    const menus = operator.getByRole('navigation').getByRole('link')
    await expect(menus).toHaveCount(3)
    await operator.keyboard.press('Control+k')
    const palette = operator.getByTestId('command-palette-modal')
    await expect(palette.getByRole('option')).toHaveCount(3)
    await operator.keyboard.press('Escape')
    await expect(palette).not.toBeVisible()
    await page.goto(admin + '/bindings?school=west&campus=north&module=reviews&group_id=*')
    await revoke(page, page.getByRole('row').filter({ hasText: 'campus_moderator' }))
    const denied = response(operator, 'POST', tasks + '/' + openTask.id + '/decisions')
    await button(detail, 'Save decision').click()
    expect((await denied).status()).toBe(403)
    await expect(operator.getByText('Access denied')).toBeVisible()
    expect(await operator.evaluate(() => window.l1Empty())).toBe(true)
    await expect(detail).toHaveCount(0)
    await expect(menus).toHaveCount(0)
    await expect(operator.getByTestId('tabs').getByRole('link')).toHaveCount(0)
    await operator.keyboard.press('Control+k')
    await expect(palette).toHaveCount(0)
    expect(errors).toEqual([])
  } finally {
    await Promise.all([mode?.restore(), editWindow?.restore()])
    await Promise.all([student.close(), operator.close(), reader.close()])
  }
})
