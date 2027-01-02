import { test as base, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  button,
  expandAdminMenu,
  field,
  login,
  noOverflow,
  response,
  temporaryPolicy,
  web,
  writeFixture,
} from './helpers.mjs'

const overview = admin + '/admin/'
const phone = { width: 390, height: 844 }
const desktop = { width: 1440, height: 900 }
const accounts = {}
const test = base.extend({
  page: async ({ page }, use) => {
    const errors = []
    page.on('pageerror', (error) => errors.push(page.url() + ' ' + error.message))
    page.on('console', (message) => {
      if (message.type() === 'error' || message.text().includes('[intlify]'))
        errors.push(page.url() + ' ' + message.text())
    })
    await use(page)
    expect(errors).toEqual([])
  },
})

// Sign in once through the real UI. Each matrix cell has its own browser
// context, locale, theme and compare list, with no unauthenticated bootstrap.
test.beforeAll(async ({ browser }) => {
  const member = await browser.newPage()
  const root = await browser.newPage()
  try {
    await member.goto(web + '/courses')
    await login(member, 'member')
    await acceptTermsIfRequired(member)
    await root.goto(overview)
    await login(root, 'admin')
    // The Wiki administration browser reads the member-visible directory.
    await root.goto(web + '/courses')
    await acceptTermsIfRequired(root)
    accounts.member = await member.context().cookies()
    accounts.admin = await root.context().cookies()

    // A school-scoped overview has no global cards. Create a real waiting
    // item so both the card link and the triage actions are exercised.
    const mode = await temporaryPolicy(root, admin, 'community.posting', 'east')
    try {
      await mode.update({ moderation: 'pending' }, 'Exercise school-scoped overview')
      await writeFixture(member, web, 'post', 'schools/east/community/posts', {
        title: 'Campus layout check', body: 'Synthetic queue entry',
        zone: 'square', channel: 'campus', anonymous: true,
      })
    } finally {
      await mode.restore()
    }
  } finally {
    await member.close()
    await root.close()
  }
})

async function prepare(page, account, locale) {
  await page.context().addCookies(accounts[account])
  await page.addInitScript((lang) => localStorage.setItem('locale', lang), locale)
}

async function checkPage(page, locale, theme) {
  const html = page.locator('html')
  await expect(html).toHaveAttribute('lang', locale)
  await expect(html).toHaveAttribute('dir', locale === 'ar-EG' ? 'rtl' : 'ltr')
  await expect(html).toHaveAttribute('data-theme', theme)
  await noOverflow(page)
}

async function fits(locator) {
  await expect(locator).toBeVisible()
  expect(await locator.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
}

async function checkInlineOrder(start, end, locale) {
  const [first, last] = locale === 'ar-EG' ? [end, start] : [start, end]
  const left = await first.boundingBox()
  expect(left.x + left.width).toBeLessThanOrEqual((await last.boundingBox()).x)
}

async function checkCampus(page, locale, mobile) {
  await expect(page.locator('main')).toHaveCount(1)
  if (mobile) {
    const tabs = page.locator('.tabbar a:visible')
    await expect(tabs).toHaveCount(5)
    expect(await tabs.evaluateAll((links) => links.map((link) => link.pathname))).toEqual([
      '/campus', '/courses', '/teachers', '/resources', '/me',
    ])
    if (locale === 'zh-CN') await expect(tabs).toHaveText(['发现', '课程', '教师', '资料', '我的'])
  } else {
    const row = page.locator('.subnav-row')
    const cta = page.locator('.subnav .launcher-bar')
    await fits(row)
    await expect(cta).toBeVisible()
    expect(await row.locator('a').evaluateAll((links) => links.map((link) => link.pathname))).toEqual([
      '/campus', '/courses', '/teachers', '/resources', '/wiki', '/community', '/groups',
    ])
    await checkInlineOrder(row, cta, locale)
  }
  const checkboxes = page.locator('input[type=checkbox]:visible, [role=checkbox]:visible')
  for (const box of await checkboxes.all())
    expect((await box.boundingBox()).width).toBeLessThanOrEqual(28)
}

const campusCopy = {
  'zh-CN': ['课程、教师、资料与对比', '课程与教师评价、学习资料与选课对比'],
  'en-US': ['Courses, teachers, resources, and comparisons', 'Course and teacher reviews, study resources, and course comparisons'],
  'ar-EG': ['المقررات والأساتذة والمواد الدراسية والمقارنات', 'تقييمات المقررات والأساتذة والمواد الدراسية ومقارنة المقررات'],
}

async function checkWeb(page, locale, theme, mobile) {
  await prepare(page, 'member', locale)
  const protectedContent = page.locator('[data-protected-content]')
  for (const path of ['/legal/terms', '/legal/privacy']) {
    await page.goto(web)
    const [tag, tile] = campusCopy[locale]
    await expect(page.locator('#portal-campus + .lp-tag')).toHaveText(tag)
    await expect(page.locator('.lp-tile[href="/campus"] p')).toHaveText(tile)
    await expect(protectedContent).toHaveCount(0)
    await checkPage(page, locale, theme)
    await page.locator('footer a[href="' + path + '"]').click()
    await expect(page).toHaveURL(web + path)
    await expect(page.locator('.legal-html')).toBeVisible()
    await expect(protectedContent).toHaveCount(0)
    await checkPage(page, locale, theme)
  }

  for (const [path, ready] of [
    ['/campus', '.shortcuts'],
    ['/courses', 'li.line .name'],
    ['/teachers', '.row-title'],
    ['/resources', '.resources .card-title'],
    ['/community', '.community :is(.empty-state, .feed)'],
  ]) {
    await test.step(path, async () => {
      await page.goto(web + path)
      await expect(page.locator(ready).first()).toBeVisible()
      if (path === '/campus' && !mobile) await fits(page.locator('.shortcuts'))
      if (path === '/resources') {
        await page.locator('.browse-toolbar button[aria-pressed]').click()
        await expect(page.locator('.file input[type=checkbox]').first()).toBeVisible()
      }
      await checkCampus(page, locale, mobile)
      await checkPage(page, locale, theme)
    })
  }

  await page.goto(web + '/me')
  await expect(page.locator('.profile-head')).toBeVisible()
  await expect(protectedContent).toHaveCount(0)
  if (!mobile) {
    const sidebar = page.locator('nav.me-nav')
    await expect(sidebar).toBeVisible()
    await checkInlineOrder(sidebar, page.locator('.me-content'), locale)
    await expect(page.locator('.phone-menu:visible')).toHaveCount(0)
    const cards = page.locator('.overview-stat')
    await expect(cards.locator('strong')).toHaveText([/\p{N}/u, /\p{N}/u, /\p{N}/u])
    for (const card of await cards.all()) await fits(card)
    await fits(page.locator('.overview-stats'))
  }
  await checkPage(page, locale, theme)

  await page.goto(web + '/compare')
  const compare = page.locator('.compare-page')
  const tabs = compare.getByRole('tab')
  await expect(tabs).toHaveCount(2)
  if (locale === 'zh-CN') await expect(tabs).toHaveText([/^课程/, /^教师/])
  const range = compare.locator('.range .app-select-trigger')
  await expect(range).toBeEnabled()
  if (locale === 'zh-CN') {
    await expect(range).toHaveAccessibleName('统计范围')
    await expect(range).toHaveText('全部时间')
  }
  const search = compare.getByRole('searchbox')
  await expect(search).toBeEnabled()
  for (const [index, kind] of ['courses', 'teachers'].entries()) {
    await tabs.nth(index).click()
    await expect(compare.locator('.empty-state a')).toHaveAttribute('href', '/' + kind + '?school=east')
    await search.fill(index ? '张示例' : 'MATH101')
    await compare.locator('.picker .group-row button').click()
    await expect(compare.locator('.compare-table')).toContainText(index ? '张示例' : '高等数学')
    await checkPage(page, locale, theme)
  }

  if (mobile) {
    await page.goto(web + '/me/profile')
    const bio = field(page, 'bio')
    const actions = page.locator('.profile-form .save')
    await bio.fill('Unsaved changes')
    await expect(actions.locator('button')).toBeEnabled()
    await expect(actions.locator('.subtle')).toBeVisible()
    await bio.evaluate((el) => el.scrollIntoView({ block: 'end', behavior: 'instant' }))
    await expect(bio).toBeInViewport()
    const box = await bio.boundingBox()
    expect(box.y + box.height).toBeLessThanOrEqual((await actions.boundingBox()).y)
    await checkPage(page, locale, theme)
  }
}

test('Web • 375×812 subject actions stay in the header and leave content clickable', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await prepare(page, 'member', 'zh-CN')
  await page.goto(web + '/courses?school=east')
  await expect(page.locator('.launcher-fab')).toBeVisible()
  const school = web + '/api/v1/schools/east'
  const { items: [course] } = await (await page.request.get(school + '/courses?q=MATH101')).json()
  const { teachers: [teacher] } = await (await page.request.get(
    web + '/api/v1/catalog/courses/' + course.short_code,
  )).json()

  for (const [kind, subject] of [['course', course], ['teacher', teacher]]) {
    await page.goto(web + '/' + kind + 's/' + subject.short_code)
    await expect(page.locator('.subject-head h1')).toHaveText(subject.name)
    await expect(page.locator('.launcher-phone, .launcher-fab, .has-review-launcher')).toHaveCount(0)
    const actions = page.locator('.subject-head.page-header .page-actions')
    const resources = 'a[href^="/resources"]'
    await expect(page.locator('main ' + resources)).toHaveCount(kind === 'course' ? 1 : 0)
    if (kind === 'course') {
      const link = actions.locator(resources)
      await expect(link).toBeVisible()
      const url = new URL(await link.getAttribute('href'), web)
      expect(Object.fromEntries(url.searchParams)).toEqual({ course_id: course.id, school: 'east' })
    }
    // Test the actual text hit target in the body, including the rightmost tab.
    const tab = page.locator('.subject-layout [role=tab]').last()
    await tab.evaluate((el) => el.scrollIntoView({ block: 'center', inline: 'nearest', behavior: 'instant' }))
    await expect(tab).toBeInViewport()
    await expect.poll(() => tab.evaluate((el) => {
      const text = document.createRange()
      text.selectNodeContents(el)
      const box = text.getBoundingClientRect()
      return box.width > 0 && el.contains(document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2))
    })).toBe(true)
    await tab.click()
    await expect(tab).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('.related .card-title').first()).toBeVisible()
    await noOverflow(page)
    const composer = response(page, 'GET', 'schools/east/reviews/composer')
    await actions.locator('.write').click()
    const result = await composer
    expect(result.status()).toBe(200)
    expect(Object.fromEntries(new URL(result.url()).searchParams)).toEqual({
      target_id: subject.id, target_kind: kind,
    })
    await expect(page.locator('form.editor h2')).toHaveText(kind === 'course' ? '发布评课' : '写导师评价')
    await expect(page.locator('.launcher-input')).toHaveCount(0)
  }
})

test('Web • 1440×900 account navigation indicates overflow and reveals the last keyboard link', async ({ page }) => {
  await page.setViewportSize(desktop)
  await prepare(page, 'member', 'zh-CN')
  await page.goto(web + '/me')
  const sidebar = page.locator('.me-sidebar')
  const links = sidebar.getByRole('link')
  const last = links.last()
  await expect(last).toHaveAttribute('href', '/me/feedback')
  await expect(last).toBeInViewport({ ratio: 1 })
  await expect(sidebar.locator('.me-scroll-down, .me-scroll-up')).toHaveCount(0)

  // The public menu fits at normal text size. Exercise genuine overflow at
  // the same viewport with enlarged text, without adding links or changing the nav.
  await page.addStyleTag({ content: ':root { font-size: 150% }' })
  await expect(sidebar.locator('.me-scroll-down')).toBeInViewport()
  await expect(sidebar.locator('.me-scroll-up')).toHaveCount(0)
  await expect(last).not.toBeInViewport({ ratio: 1 })
  await links.first().focus()
  const count = await links.count()
  for (let i = 1; i < count; i++) await page.keyboard.press('Tab')
  await expect(last).toBeFocused()
  await expect(last).toBeInViewport({ ratio: 1 })
  await expect(sidebar.locator('.me-scroll-up')).toBeInViewport()
  await expect(sidebar.locator('.me-scroll-down')).toHaveCount(0)
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(web + '/me/feedback')
  await expect(last).toHaveAttribute('aria-current', 'page')
})

test('Web • the school directory keeps both options after switching west', async ({ page }) => {
  await prepare(page, 'member', 'zh-CN')
  for (const width of [320, 375, 1280, 1440]) {
    await page.setViewportSize({ width, height: width < 760 ? 812 : 900 })
    await page.goto(web + '/campus?school=east')
    const picker = page.locator('.school-picker button')
    for (const [school, label, course] of [
      ['west', '西部示例学校', '基础物理'],
      ['east', '东部示例学校', '高等数学'],
    ]) {
      await picker.click()
      const options = page.getByRole('option')
      await expect(options).toHaveCount(2)
      await expect(options).toHaveText(['东部示例学校', '西部示例学校'])
      await page.getByRole('option', { name: label, exact: true }).click()
      await expect(page).toHaveURL(web + '/campus?school=' + school)
      await expect(picker).toContainText(label)
      await expect(page.locator('.recent-course').filter({ hasText: course })).toBeVisible()
    }
  }
})

test('Web • protected review and download-only resource', async ({ page }) => {
  await prepare(page, 'member', 'zh-CN')
  const school = web + '/api/v1/schools/east'
  const { items: [course] } = await (await page.request.get(school + '/courses?q=MATH101')).json()
  const [term] = await (await page.request.get(school + '/terms')).json()
  const review = await writeFixture(page, web, 'post', 'schools/east/reviews', {
    kind: 'course', target_kind: 'course', target_id: course.id, term_id: term.id,
    teacher_ids: [course.teacher_ids[0]], body: 'Synthetic course review',
    ratings: { recommendation: 5, quality: 4, difficulty: 3, workload: 2, grading: 1 },
    assessment_method: 'mixed',
  })
  expect(review.state).toBe('published')
  await page.goto(web + '/courses/' + course.short_code)
  await expect(page.locator('article.review[data-protected-content]')).toContainText(review.body)
  await page.goto(web + '/resources?school=east')
  await page.getByRole('link', { name: 'Limits and continuity' }).click()
  await expect(button(page.locator('.resources'), '下载')).toBeVisible()
  await expect(page.locator('.resources pre, .resources canvas')).toHaveCount(0)
})

for (const theme of ['light', 'dark']) {
  for (const viewport of [desktop, { width: 1280, height: 800 }, phone]) {
    test.describe(`Web • ${viewport.width} ${theme}`, () => {
      test.use({ viewport, colorScheme: theme, reducedMotion: 'reduce' })
      for (const locale of Object.keys(campusCopy)) {
        test(locale, async ({ page }) => {
          await checkWeb(page, locale, theme, viewport === phone)
        })
      }
    })
  }
}

// Let Chromium resolve CSS colors and composite translucent fills (including
// outline buttons) over their actual ancestors, then use WCAG relative luminance.
function lowContrast(buttons) {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 1
  const ctx = canvas.getContext('2d', { willReadFrequently: true })
  function paint(color) {
    ctx.fillStyle = color
    ctx.fillRect(0, 0, 1, 1)
  }
  function luminance() {
    const [r, g, b] = Array.from(
      ctx.getImageData(0, 0, 1, 1).data, (byte) => {
        const c = byte / 255
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
      },
    )
    return 0.2126 * r + 0.7152 * g + 0.0722 * b
  }
  const failures = []
  for (const el of buttons) {
    const layers = []
    for (let node = el; node; node = node.parentElement)
      layers.push(getComputedStyle(node).backgroundColor)
    paint('white')
    layers.reverse().forEach(paint)
    const bg = luminance()
    paint(getComputedStyle(el).color)
    const fg = luminance()
    const ratio = (Math.max(fg, bg) + 0.05) / (Math.min(fg, bg) + 0.05)
    if (ratio < 4.5)
      failures.push({ label: el.innerText, ratio, color: getComputedStyle(el).color, fill: layers.at(-1) })
  }
  return failures
}

async function checkAdmin(page, locale, theme) {
  await expect(page.locator('main .ant-skeleton, main .ant-spin-spinning, main [aria-busy=true]')).toHaveCount(0)
  await expect(page.locator('main .ant-alert-error')).toHaveCount(0)
  await checkPage(page, locale, theme)
  const labels = page.locator(
    ':is(h1,h2,h3,h4,h5,h6,[role=heading],.ant-card-head-title,.ant-statistic-title,.ant-statistic-content,button,[role=button]):visible',
  )
  const raw = (await labels.allInnerTexts()).filter((label) =>
    /\b[a-zA-Z_][\w-]*(?:\.[a-zA-Z_][\w-]*)+\b/.test(label),
  )
  expect.soft(raw, page.url()).toEqual([])
  const buttons = page.locator('button:is(.ant-btn-primary,.ant-btn-dangerous,.bg-primary,.bg-destructive):enabled:visible')
  expect.soft(await buttons.evaluateAll(lowContrast), page.url()).toEqual([])
}

async function checkVersions(page, locale) {
  const name = locale === 'zh-CN' ? '查看不可变版本' : 'Inspect immutable version'
  const tables = page.locator('.ant-table-content:has(tr[data-row-key])')
  await expect(tables.first()).toBeVisible()
  for (const table of await tables.all()) {
    expect(await table.evaluate((el) =>
      ['auto', 'scroll'].includes(getComputedStyle(el).overflowX) && el.scrollWidth > el.clientWidth,
    )).toBe(true)
    for (const row of await table.locator('tr[data-row-key]').all()) {
      const view = button(row, name)
      await view.scrollIntoViewIfNeeded()
      await expect(view).toBeInViewport({ ratio: 1 })
      await view.click()
      await expect(page.locator('.ant-drawer-content:visible .ant-drawer-body form')).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.locator('.ant-drawer-content:visible')).toHaveCount(0)
    }
  }
}

async function checkModules(page) {
  const select = page.locator('.ant-select:has(#moderationview-field-module) .ant-select-selector')
  const choices = page.locator('.ant-select-dropdown:visible .ant-select-item-option:not(.ant-select-item-option-disabled)')
  await select.click()
  await expect(choices.nth(2)).toBeVisible()
  const initial = await choices.allInnerTexts()
  // Index zero is the unfiltered option. Wait for the filtered summary before
  // comparing, so a stale pre-selection list cannot satisfy the assertion.
  for (const index of [1, 2]) {
    const summary = response(page, 'GET', 'admin/moderation/summary')
    await choices.nth(index).click()
    const result = await summary
    expect(result.status()).toBe(200)
    const module = new URL(result.url()).searchParams.get('module')
    expect(module).toBeTruthy()
    await expect(page).toHaveURL((url) => url.searchParams.get('module') === module)
    await expect(select).toContainText(initial[index])
    await select.click()
    await expect(choices).toHaveText(initial)
  }
  await page.keyboard.press('Escape')
}

async function checkAdminRoutes(page, locale, theme, mobile) {
  await prepare(page, 'admin', locale)
  await page.goto(overview)
  const closures = page.getByTestId('overview-card-closures.actionable')
  await expect(closures.locator('.ant-statistic-title')).toHaveText(
    locale === 'zh-CN' ? '冷静期注销工单' : 'Actionable account closures in the cooling-off period',
  )
  await expect(page.locator('main')).not.toContainText('closures.pending')
  await checkAdmin(page, locale, theme)

  await page.goto(overview + '?school=east')
  const card = page.getByTestId('overview-card-moderation.community')
  await expect(card).toBeVisible()
  await checkAdmin(page, locale, theme)
  const cards = page.locator('main a:has([data-testid^="overview-card-"])')
  for (const link of await cards.all())
    expect(new URL(await link.getAttribute('href'), overview).searchParams.get('school')).toBe('east')
  await card.click()
  await expect(page).toHaveURL((url) => url.pathname === '/admin/moderation/queue' &&
    url.searchParams.get('school') === 'east' && url.searchParams.get('module') === 'community')
  await expect(page.locator('tr[data-row-key]').first()).toBeVisible()

  // Discover the public menu from the rendered RouteMeta tree, including
  // collapsed domains. Start from a fresh overview without remembered filters.
  await page.goto(overview + '?school=east')
  if (mobile) await button(page, locale === 'zh-CN' ? '切换侧边栏' : 'Toggle sidebar').click()
  // This matrix requests reduced motion. Opening a group must not animate
  // the position of the next title, even if the pointer happens to hit it.
  const menuTransitions = await page.evaluateHandle(() => {
    const transitions = []
    document.addEventListener('transitionrun', ({ target, propertyName }) => {
      if (propertyName === 'height' && target.closest('nav.admin-navigation'))
        transitions.push(target.id)
    })
    return transitions
  })
  await expandAdminMenu(page)
  expect(await menuTransitions.jsonValue()).toEqual([])
  const links = page.locator('nav.admin-navigation a:visible')
  await expect(links).toHaveCount(28)
  const routes = await links.evaluateAll((items) => items.map((a) => ({
    href: a.href, path: a.pathname, label: a.innerText.trim(),
  })))
  expect(new Set(routes.map((r) => r.path)).size).toBe(routes.length)
  for (const { href, path, label } of routes) {
    expect(href.startsWith(overview)).toBe(true)
    if (path === '/admin/') continue
    await test.step(path, async () => {
      await page.goto(href)
      await expect(page).toHaveURL(href)
      if (path === '/admin/moderation/triage') {
        await expect(page.locator('.triage footer .ant-btn-primary')).toBeEnabled()
        await expect(page.locator('.triage footer .ant-btn-dangerous')).toBeEnabled()
      } else {
        await expect(page.locator('main h1')).toHaveText(label)
      }
      await checkAdmin(page, locale, theme)
      if (path === '/admin/legal' && mobile) await checkVersions(page, locale)
      if (path === '/admin/moderation/queue') await checkModules(page)
      if (path === '/admin/moderation/triage') {
        await page.locator('.triage footer .ant-btn-dangerous').click()
        const dialog = page.locator('.ant-drawer-content:visible')
        await dialog.locator('.ant-select-allow-clear .ant-select-selector').click()
        await page.locator('.ant-select-dropdown:visible .ant-select-item-option').first().click()
        const save = dialog.locator('.ant-btn-primary.ant-btn-dangerous')
        await expect(save).toBeEnabled()
        // The disabled fill can outlive the DOM attribute, even with reduced motion.
        // Measure the enabled foreground and background in the same state.
        await save.evaluate(async (el) => {
          const transitions = el.getAnimations().filter((animation) => animation instanceof CSSTransition)
          await Promise.all(transitions.map((transition) => transition.finished))
        })
        await expect(save).toBeEnabled()
        await checkAdmin(page, locale, theme)
        await page.keyboard.press('Escape')
      }
    })
  }
}

for (const theme of ['light', 'dark']) {
  for (const viewport of [desktop, { width: 1024, height: 768 }, phone]) {
    test.describe(`Admin • ${viewport.width} ${theme}`, () => {
      test.use({ viewport, colorScheme: theme, reducedMotion: 'reduce' })
      for (const locale of ['zh-CN', 'en-US']) {
        test(locale, async ({ page }) => {
          test.setTimeout(90000)
          page.setDefaultTimeout(8000)
          await checkAdminRoutes(page, locale, theme, viewport === phone)
        })
      }
    })
  }
}
