import { test, expect } from '@playwright/test'
import {
  acceptTermsIfRequired,
  admin,
  adminLanguage,
  button,
  changeLanguage,
  chooseOption,
  login,
  noOverflow,
  response,
  web,
} from './helpers.mjs'

async function publishLegalVersion(page, { slug, version, effectiveDate, requireReread, title, markdown }) {
  await page.getByTestId('legal-new-draft-btn').click()
  const modal = page.locator('.ant-modal-content:visible')
  await expect(modal).toBeVisible()
  if (slug !== 'terms') {
    await modal.getByTestId('legal-draft-slug').click()
    await page
      .locator('.ant-select-dropdown:visible .ant-select-item-option')
      .filter({ hasText: slug })
      .first()
      .click()
  }
  await modal.getByTestId('legal-draft-version').fill(version)
  await modal.locator('input[placeholder="2026-03-01"]').fill(effectiveDate)
  if (requireReread) {
    await modal.locator('.ant-switch').click()
  }
  const created = response(page, 'POST', `admin/legal/documents/${slug}/versions`)
  await modal.locator('.ant-modal-footer .ant-btn-primary').click()
  expect((await created).status()).toBe(200)

  const drawer = page.locator('.ant-drawer-content:visible')
  await expect(drawer.getByTestId('legal-title-zh-CN')).toBeVisible()
  await drawer.getByTestId('legal-title-zh-CN').fill(title)
  await drawer.getByTestId('legal-md-zh-CN').fill(markdown)
  await drawer.getByTestId('legal-fill-locales-btn').click()

  const saved = response(page, 'PUT', `admin/legal/documents/${slug}/versions/${version}`)
  await drawer.getByTestId('legal-save-draft-btn').click()
  expect((await saved).status()).toBe(200)

  const previewed = response(page, 'POST', `admin/legal/documents/${slug}/versions/${version}/preview`)
  await drawer.getByTestId('legal-preview-btn').click()
  const prevRes = await previewed
  expect(prevRes.status()).toBe(200)
  expect((await prevRes.json()).ready_to_publish).toBe(true)

  const publishBtn = drawer.getByTestId('legal-publish-btn')
  await expect(publishBtn).toBeVisible()
  const published = response(page, 'POST', `admin/legal/documents/${slug}/versions/${version}/publish`)
  await publishBtn.click()
  expect((await published).status()).toBe(200)

  await drawer.locator('.ant-drawer-close').click()
  await expect(drawer).toHaveCount(0)
}

test('R1a • immutable Legal CMS, re-consent gate, review-faq 20s reading gate & Arabic RTL', async ({
  page,
  browser,
}) => {
  test.setTimeout(120000)
  const member = await browser.newPage()
  try {
    // 1) Public legal document + versions + Arabic RTL 360px zero overflow.
    await member.setViewportSize({ width: 360, height: 780 })
    await member.goto(web + '/legal/terms')
    await expect(member.locator('.legal-html')).toBeVisible()
    await expect(member.locator('.legal-digest')).toContainText(/[0-9a-f]{64}/)
    await changeLanguage(member, 'ar-EG')
    await expect(member.locator('html')).toHaveAttribute('dir', 'rtl')
    await noOverflow(member)
    await changeLanguage(member, 'zh-CN')
    await member.setViewportSize({ width: 1280, height: 800 })
    await member.getByRole('link', { name: '历史版本' }).click()
    await expect(member).toHaveURL(web + '/legal/terms/versions')
    await expect(member.locator('main')).toContainText('v2026-01')

    // Sign the old publication and leave the authorized tab open.
    await member.goto(web + '/courses?school=east')
    await login(member, 'member')
    await expect(member.locator('.consent-gate')).toContainText('v2026-01')
    await acceptTermsIfRequired(member)
    await expect(member.locator('li.line a.name').first()).toBeVisible()

    // 2) Admin creates & atomically publishes terms v2026-02 and review-faq v1 (require_reread).
    await page.goto(admin + '/legal')
    await adminLanguage(page, 'en-US')
    await login(page, 'admin')
    await expect(page.getByTestId('legal-new-draft-btn')).toBeVisible()

    await publishLegalVersion(page, {
      slug: 'terms',
      version: 'v2026-02',
      effectiveDate: '2026-03-01',
      requireReread: false,
      title: '服务条款 v2026-02',
      markdown: '# 服务条款 {{document_version}}\n\n请遵守社区评课与资料共享规范。',
    })

    const longFaq = Array.from(
      { length: 18 },
      (_, i) => `## 规则 ${i + 1}\n\n请客观真实地评价课程内容、教学质量与考核方式，避免人身攻击与不实信息。`,
    ).join('\n\n')

    await publishLegalVersion(page, {
      slug: 'review-faq',
      version: 'v1',
      effectiveDate: '2026-03-01',
      requireReread: true,
      title: '评课指南与常见问题',
      markdown: longFaq,
    })

    await member.reload()
    await expect(member.locator('.consent-gate')).toContainText('v2026-02')
    await acceptTermsIfRequired(member)
    await expect(member).toHaveURL(web + '/courses?school=east')

    // Public versions page now lists both v2026-02 (published) and v2026-01 (archived).
    await member.goto(web + '/legal/terms/versions')
    await expect(member.locator('main')).toContainText('v2026-02')
    await expect(member.locator('main')).toContainText('v2026-01')

    // 4) Member attempts to submit a review -> 403 reading_required opens 20s ReadingGateModal.
    await member.goto(web + '/courses?school=east')
    await member.locator('li.line').filter({ hasText: '高等数学' }).locator('a.name').click()
    const editor = member.locator('form.editor.card')
    await member.locator('.subject-head .write').click()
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
    await editor.locator('input.input').first().fill('Review gated by FAQ')
    await editor.locator('textarea').fill('Detailed review submitted after reading review-faq.')
    await chooseOption(member, editor.locator('.app-select-trigger'), '闭卷考试')

    const started = response(member, 'POST', 'legal/reading/review-faq/start')
    const blocked = response(member, 'POST', 'schools/east/reviews')
    await button(editor, '发布').click()
    const blockedRes = await blocked
    expect(blockedRes.status()).toBe(403)
    expect(blockedRes.headers()['x-reading-slug']).toBe('review-faq')

    const scrollBox = member.getByTestId('reading-gate-scroll')
    const confirmBtn = member.getByTestId('reading-gate-confirm')
    await expect(scrollBox).toBeVisible()
    await expect(confirmBtn).toBeDisabled()

    // Scroll to the bottom of the FAQ document.
    await scrollBox.evaluate((el) => {
      el.scrollTop = el.scrollHeight
      el.dispatchEvent(new Event('scroll'))
    })
    const reading = await started
    expect(reading.status()).toBe(200)
    const timing = await reading.json()
    expect(timing.min_read_seconds).toBe(20)
    expect(Date.parse(timing.available_at) - Date.parse(timing.started_at)).toBe(20000)
    await expect(confirmBtn).toBeDisabled()
    // Wait for the real server-enforced 20s countdown to finish.
    await expect(confirmBtn).toBeEnabled({ timeout: 28000 })

    const confirmed = response(member, 'PUT', 'legal/reading/review-faq/confirm')
    const submitted = response(member, 'POST', 'schools/east/reviews')
    await confirmBtn.click()
    expect((await confirmed).status()).toBe(200)
    expect((await submitted).status()).toBe(200)
    await expect(scrollBox).toHaveCount(0)
    await expect(member.locator('main')).toContainText('Review gated by FAQ')
  } finally {
    await member.close()
  }
})
