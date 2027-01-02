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
  const entry = { id: 'review', kind: 'mentor', state: 'published', revision: 2, is_anonymous: true, is_root_author: true, anonymous_seq: 0 } as components['schemas']['Review']
  const root = defineComponent(() => () => h(ReviewDecisionSummary, { entry }))
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'common.home' } }], admin, {})
  const host = document.createElement('div')
  app.mount(host)
  try {
    expect(request).not.toHaveBeenCalled()
    const link = host.querySelector<HTMLAnchorElement>('a[href*="anonymous_seq"]')!
    expect(link.getAttribute('href')).toContain('root_id=review')
    expect(link.getAttribute('href')).toContain('anonymous_seq=0')
    expect(host.textContent).toContain(admin['zh-CN']['page.moderation.reviewAuthor'])
    host.querySelectorAll<HTMLElement>('[role=tab]')[1].click()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="review-history-item"] p')?.textContent)
      .toBe(admin['zh-CN']['reassign.target'] + ' · mentor'))
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('links thread anonymous author filter to /moderation/content when mounted inside the queue', async () => {
  vi.stubGlobal('matchMedia', () => ({
    matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {},
  }))
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  const entry = {
    id: 'reply-1', root_id: 'root-1', school: 'east', campus: 'north', kind: 'reply', state: 'published',
    revision: 1, is_anonymous: true, is_root_author: false, anonymous_seq: 1, anonymous_label: 'Alice',
  } as components['schemas']['Review']
  const root = defineComponent(() => () => h(ReviewDecisionSummary, { entry }))
  const app = createShell(root, [
    { path: '/moderation/queue', component: root, meta: { title: 'page.moderation.queueTitle' } },
    { path: '/moderation/content', component: root, meta: { title: 'page.moderation.contentTitle' } },
  ], admin, {})
  const host = document.createElement('div')
  app.mount(host)
  try {
    const link = host.querySelector<HTMLAnchorElement>('a[href*="anonymous_seq"]')!
    const href = link.getAttribute('href') ?? ''
    expect(href).toContain('/moderation/content')
    expect(href).toContain('school=east')
    expect(href).toContain('campus=north')
    expect(href).toContain('root_id=root-1')
    expect(href).toContain('anonymous_seq=1')
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
