// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { t, button, field, testId, set, mount } from './adminTestHarness'
import { deferred } from '../../../../packages/test-utils/deferred'
import PolicyCenterView from './policies/PolicyCenterView.vue'
import AuditView from './access/AuditView.vue'
import AdminShell from '../shell/AdminShell.vue'
import CommandPalette from '../shell/CommandPalette.vue'
import OpenPlatform from './openplatform/Manage.vue'
import Taxonomy from './resources/Taxonomy.vue'
import { adminTokens } from '@stuhelper/design-tokens'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { validInteger } from './openplatform/api'
import { retryPages } from '../shared/editing'

it('E04-031 G03-004/012 separates quota reasons, validates bounds and makes overdue failures retryable', async () => {
  const app = {
    id: 'r',
    client_id: 'test',
    name: 'Revoked',
    state: 'revoked',
    revision: 3,
    daily_quota: 200,
    redirect_uris: [],
    allowed_scopes: [],
    client_type: 'public',
  }
  const requests: URL[] = []
  let updated: unknown
  let overdueReads = 0
  const { host } = await mount(
    OpenPlatform,
    async (url, req) => {
      requests.push(url)
      if (url.pathname.endsWith('/overdue-notices')) {
        if (++overdueReads === 1) return Response.json({ code: 'invalid' }, { status: 422 })
        return Response.json([])
      }
      if (req.method === 'PATCH') {
        updated = await req.json()
        return Response.json({ ...app, revision: 4, daily_quota: 400 })
      }
      return Response.json({ items: [app] })
    },
    { superAdmin: false, path: '/?tab=notices&overdue=true' },
  )
  await vi.waitFor(() => expect(host.querySelector('.order-first [role=alert]')).toBeTruthy())
  button(host, 'page.common.retry').click()
  await vi.waitFor(() => expect(overdueReads).toBe(2))
  expect(requests[0].searchParams.has('state')).toBe(false)
  button(host, 'openPlatform.manage').click()
  await nextTick()
  const save = () => button(host, 'openPlatform.saveQuota')
  expect(save().disabled).toBe(true)
  expect(host.querySelectorAll('aside input[name=reason]')).toHaveLength(1)
  set(field(host, 'aside input[name=reason]'), 'Quota only')
  const quota = field(host, 'aside .ant-input-number-input')
  set(quota, '')
  await nextTick()
  expect(save().disabled).toBe(true)
  set(quota, '1000001')
  await nextTick()
  expect(save().disabled).toBe(true)
  set(quota, '400')
  await nextTick()
  expect(save().disabled).toBe(false)
  save().click()
  await vi.waitFor(() =>
    expect(updated).toEqual({ daily_quota: 400, reason: 'Quota only', expected_revision: 3 }),
  )
})
it('G01-006 requests pending apps from the overview drill-down', async () => {
  const calls: URL[] = []
  const app = {
    id: 'app',
    client_id: 'client',
    name: 'Sample',
    state: 'pending',
    revision: 1,
    daily_quota: 200,
    redirect_uris: [],
    allowed_scopes: [],
    client_type: 'public',
  }
  const { host } = await mount(
    OpenPlatform,
    (url) => {
      calls.push(url)
      return Response.json(url.pathname.endsWith('/apps') ? { items: [app] } : [])
    },
    { path: '/?state=pending' },
  )
  await vi.waitFor(() => expect(button(host, 'openPlatform.manage')).toBeTruthy())
  expect(calls.find((url) => url.pathname.endsWith('/apps'))?.searchParams.get('state')).toBe(
    'pending',
  )
  button(host, 'openPlatform.manage').click()
  await nextTick()
  const approve = button(host, 'openPlatform.actions.approve')
  const danger = button(host, 'openPlatform.actions.revoke').closest('section')!
  expect(approve.disabled).toBe(false)
  expect(danger.textContent).toContain(t('openPlatform.revokeHint'))
  expect(danger.contains(approve)).toBe(false)
})
it('G03-012 accepts only whole quotas and whole notice days', () => {
  expect([null, 0, 1, 1.5, 365, 366].map((n) => validInteger(n, 1, 365))).toEqual([
    false,
    false,
    true,
    false,
    true,
    false,
  ])
  expect([99, 100, 101.5, 1000000, 1000001].map((n) => validInteger(n, 100, 1000000))).toEqual([
    false,
    true,
    false,
    true,
    false,
  ])
})
it('E04-042 retries the failed cursor without replacing earlier pages', async () => {
  const pages = {
    isFetchNextPageError: ref(true),
    fetchNextPage: vi.fn(async () => 1),
    refetch: vi.fn(async () => 2),
  }
  expect(await retryPages(pages)).toBe(1)
  expect(pages.refetch).not.toHaveBeenCalled()
  pages.isFetchNextPageError.value = false
  expect(await retryPages(pages)).toBe(2)
})

it('G01-004/013 distinguishes school overrides and shows zero matches on search', async () => {
  const policy = {
    key: 'reviews.min_reviews_for_rating',
    kind: 'int',
    revision: 2,
    effective: 3,
    default: 3,
    configured: 3,
    min: 1,
    max: 30,
    school: true,
    title: 'policy.reviews.min_reviews_for_rating.title',
    description: 'policy.reviews.min_reviews_for_rating.description',
  }
  const { host } = await mount(PolicyCenterView, () => Response.json([policy]))
  await vi.waitFor(() => expect(testId(host, policy.key)).toBeTruthy())
  await vi.waitFor(() =>
    expect(testId(host, policy.key).textContent).toContain(
      t('scope.school') + ' · 3 / ' + t('policyCenter.scope.global'),
    ),
  )
  set(field(host, '.ant-input-number-input'), '4')
  const search = field(host, 'input[placeholder="' + t('policyCenter.searchPlaceholder') + '"]')
  set(search, 'absent')
  await nextTick()
  expect(host.textContent).toContain(t('page.moderation.empty'))
  set(search, '')
  await nextTick()
  expect(field(host, '.ant-input-number-input').value).toBe('4')
})
it('G01-007/010 validates actor UUIDs, retries corrected inputs and keeps expanded audit values in context', async () => {
  const queries: URL[] = []
  const { host } = await mount(AuditView, (url) => {
    queries.push(url)
    if (!url.searchParams.has('actor')) return Response.json({ code: 'invalid' }, { status: 422 })
    return Response.json({
      items: [
        {
          id: 'one',
          action: 'test',
          actor_id: 'actor',
          created_at: '2026-01-02T03:04:05Z',
          reason: 'reason',
          target_type: 'target',
          target_id: 'id',
          school: 'east',
          campus: '*',
          module: '*',
          group_id: '*',
          before_value: { old: 1 },
          after_value: { next: 2 },
        },
      ],
    })
  })
  await vi.waitFor(() => expect(button(host, 'page.common.retry')).toBeTruthy())
  const actor = field(host, 'input[name=actor]')
  set(actor, 'staff')
  await nextTick()
  expect(field(host, '[data-testid=audit-search] button[type=submit]').disabled).toBe(true)
  set(actor, '01944000-0000-7000-8000-000000000001')
  set(field(host, 'input[name=from]'), '2026-04-01T08:00')
  await nextTick()
  button(host, 'page.common.retry').click()
  await vi.waitFor(() => expect(queries.at(-1)?.searchParams.get('actor')).toBe(actor.value))
  expect(queries.at(-1)?.searchParams.get('from')).toBe('2026-04-01T00:00:00.000Z')
  await vi.waitFor(() => expect(field(host, '.ant-table-row-expand-icon')).toBeTruthy())
  field(host, '.ant-table-row-expand-icon').click()
  await nextTick()
  const values = host.querySelector('.audit-values')!
  expect(values.textContent).toContain('reason')
  expect(values.querySelectorAll('pre')).toHaveLength(2)
})
it('G01-012 hides the empty sidebar and keyboard palette on a confirmed access denial', async () => {
  const view = defineComponent(() => () => h(AdminShell, { menus: [], ready: true }))
  const { host } = await mount(view, () => Response.json([]), { superAdmin: false })
  expect(host.textContent).toContain(t('error.forbidden'))
  expect(host.querySelector('nav')).toBeNull()
  expect(host.querySelector('a[href="/"]')).toBeTruthy()
  expect(host.textContent).not.toContain(t('shell.command.trigger'))
})
it('E04-037/038 follows the selected grouping through a rename without clearing a later selection', async () => {
  const values = ['alpha', 'beta'].map((name) => ({
    id: name,
    slug: name,
    names: { 'zh-CN': name },
    status: 'active',
    group_by_field: 'field',
    fields_schema: [{ key: 'field', names: { 'zh-CN': 'field' }, groupable: true, type: 'text' }],
  }))
  let input: unknown
  const saved = deferred<Response>()
  const { host, rt } = await mount(Taxonomy, async (_, req) => {
    if (req.method === 'PUT') {
      input = await req.json()
      return saved.promise
    }
    return Response.json(values)
  })
  const select = (label: string) =>
    [...host.querySelectorAll('button')].find((b) => b.textContent === label)!
  await vi.waitFor(() => expect(select('alpha')).toBeTruthy())
  select('alpha').click()
  await nextTick()
  const key = field(host, 'form input[placeholder="' + t('resources.slug') + '"]')
  set(key, 'renamed')
  await nextTick()
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() =>
    expect(input).toMatchObject({ group_by_field: 'renamed', fields_schema: [{ key: 'renamed' }] }),
  )
  select('beta').click()
  await nextTick()
  saved.resolve(Response.json(values[0]))
  await vi.waitFor(() => expect(rt.client.isMutating()).toBe(0))
  expect(field(host, 'input[name=slug]').value).toBe('beta')
  button(host, 'resources.delete').click()
  await nextTick()
  expect(host.textContent).toContain(t('catalog.unassigned'))
})
it.each(['light', 'dark'] as const)(
  'E04-008 G01-011 uses high-contrast text for %s tabs, links and metric labels',
  (mode) => {
    const palette = adminTokens[mode]
    function luminance(color: string) {
      const channels = [1, 3, 5].map((start) => {
        const v = parseInt(color.slice(start, start + 2), 16) / 255
        return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
      })
      return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2]
    }
    const theme = readFileSync(resolve(import.meta.dirname, '../styles/theme.css'), 'utf8')
    const rules = theme.split('}').filter((s) => s.includes('color: var(--foreground)'))
    for (const selector of ['.ant-btn-link', '.ant-tabs-tab-active', '.ant-statistic-title'])
      expect(rules.some((s) => s.includes(selector))).toBe(true)
    for (const bg of [palette.background, palette.muted, palette.accent]) {
      const a = luminance(palette.foreground)
      const b = luminance(bg)
      expect((Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)).toBeGreaterThanOrEqual(4.5)
    }
  },
)

it('E04-009 lets a focused result handle Enter and leaves IME composition alone', async () => {
  const component = defineComponent(() => () => null)
  const menus = [
    { path: '/', component, meta: { title: 'common.home' } },
    { path: '/schools', component, meta: { title: 'catalog.schools' } },
  ]
  const view = defineComponent(
    () => () => h(CommandPalette, { open: true, menus, target: (path: string) => path }),
  )
  const { host, rt } = await mount(view, () => Response.json({}))
  const input = field(host, 'input')
  const ime = new KeyboardEvent('keydown', {
    key: 'Enter',
    isComposing: true,
    bubbles: true,
    cancelable: true,
  })
  input.dispatchEvent(ime)
  expect(ime.defaultPrevented).toBe(false)
  const second = field(host, '#admin-cmd-1')
  second.focus()
  await nextTick()
  expect(second.getAttribute('aria-selected')).toBe('true')
  const enter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
  second.dispatchEvent(enter)
  expect(enter.defaultPrevented).toBe(false)
  second.click()
  await vi.waitFor(() => expect(rt.router.currentRoute.value.path).toBe('/schools'))
})
