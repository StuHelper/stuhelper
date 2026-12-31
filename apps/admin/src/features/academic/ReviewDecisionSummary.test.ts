// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { expect, it, vi } from 'vitest'
import type { components } from '@stuhelper/client-core'
import { createShell } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import ReviewDecisionSummary from './ReviewDecisionSummary.vue'

it('omits missing term and teacher separators in mentor history', async () => {
  vi.stubGlobal('matchMedia', () => ({
    matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {},
  }))
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  const request = vi.fn(async () => Response.json([
    { revision: 1, target_id: 'mentor', teacher_ids: [], created_at: '2026-01-01T00:00:00Z', change_origin: 'reassign' },
  ]))
  vi.stubGlobal('fetch', request)
  const entry = { id: 'review', kind: 'mentor', state: 'published', revision: 2 } as components['schemas']['Review']
  const root = defineComponent(() => () => h(ReviewDecisionSummary, { entry }))
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'common.home' } }], admin, {})
  const host = document.createElement('div')
  app.mount(host)
  try {
    expect(request).not.toHaveBeenCalled()
    host.querySelectorAll<HTMLElement>('[role=tab]')[1].click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="review-history-item"] p')?.textContent)
      .toBe(admin['zh-CN']['reassign.target'] + ' · mentor'))
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
