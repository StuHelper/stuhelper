import { readFileSync } from 'node:fs'
import { afterEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { Binding, screen } from '../../runtime/page'
import type { Schema } from '../../runtime/session'

const pages = {
  publicProfile: () => import('./publicProfile'),
  devices: () => import('./devices'),
  legalReading: () => import('./legalReading'),
  profile: () => import('./profile'),
  consent: () => import('../../pages/consent'),
  auth: () => import('../../pages/auth'),
}
const member: Schema['Principal'] = {
  id: 'member',
  username: 'synthetic',
  display_name: 'Alex',
  grants: [],
  permissions: [],
  closure_effective_at: null,
  consent_required: false,
  is_super_admin: false,
}
const profile = {
  username: member.username, display_name: 'Alex', avatar_url: '/api/v1/users/synthetic/avatar',
  avatar_asset_id: 'asset', bio: 'Saved', preferred_school: 'east', preferred_locale: 'fr-FR',
  privacy_settings: { show_bio: true }, group_card_consent: { name: false }, profile_revision: 1,
}
const guide = {
  slug: 'guide', locale: 'zh-CN', title: 'Guide', html: '<p>Hello</p>',
  version: 'v2', digest: 'a'.repeat(64), status: 'published', requires_reading: true,
  effective_date: '2026-01-01', fallback: false,
}
const old = { ...guide, title: 'Older', version: 'v1.0', digest: 'b'.repeat(64), status: 'archived' }
const device = {
  id: 'current', client_kind: 'native', device_label: 'Phone', current: true,
  created_at: '2026-01-01T00:00:00Z', expires_at: '2026-02-01T00:00:00Z',
}
type Request = { path: string; query: URLSearchParams; body?: unknown; method: string }
type Reply = [number, unknown, string?]
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.resetModules()
})
async function mount(
  name: keyof typeof pages,
  respond: (r: Request) => Reply | Promise<Reply>,
  query: Record<string, string> = {},
  principal: Schema['Principal'] | null = member,
  capabilities = ['auth.wechat_mp', 'legal'],
) {
  const requests: Request[] = []
  const register = vi.fn<(p: ReturnType<typeof screen> & Binding) => void>()
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [{}, {}])
  vi.stubGlobal('wx', {
    navigateTo: vi.fn(), navigateBack: vi.fn(), showToast: vi.fn(), reLaunch: vi.fn(),
    removeStorageSync: vi.fn(), login: vi.fn(), setStorageSync: vi.fn(),
    request(o: WechatRequestOptions) {
      const url = new URL(o.url)
      const request = {
        path: url.pathname, query: url.searchParams,
        method: o.header['X-HTTP-Method-Override'] || o.method,
        body: o.data && JSON.parse(new TextDecoder().decode(o.data)),
      }
      requests.push(request)
      void Promise.resolve(request.path.endsWith('/auth/session') ? [200, member] : respond(request))
        .then(([statusCode, data, policy = 'no-store']) => o.success({
          statusCode: Number(statusCode),
          header: { 'Content-Type': 'application/json', 'Cache-Control': String(policy) },
          data: new TextEncoder().encode(JSON.stringify(data)).buffer,
        }))
      return { abort: vi.fn() }
    },
  })
  const { session, clearViews } = await import('../../runtime/session')
  const { t } = await import('../../runtime/i18n')
  Object.assign(session, { principal: principal ?? undefined, capabilities, school: 'east' })
  await pages[name]()
  const entry = register.mock.calls[0][0]
  const state: Record<string, unknown> = {}
  const page = Object.assign(entry, {
    query: {}, busy: false,
    createSelectorQuery() {
      return {
        select() { return this },
        boundingClientRect() { return this },
        exec(cb: (nodes: unknown[]) => void) {
          cb([{ height: 200, bottom: 200 }, { height: 180, bottom: 180 }])
        },
      } as unknown as WechatMiniprogram.SelectorQuery
    },
    setData(data: Record<string, unknown>, ready?: () => void) {
      Object.assign(state, data)
      ready?.()
    },
  })
  page.onLoad(query)
  page.onShow()
  await vi.waitFor(() => {
    expect(state.loadState).toMatch(/^(ready|error)$/)
    expect(state.busy).toBe(false)
  }, { interval: 5 })
  const model = () => state.model as Record<string, unknown>
  return { page, state, model, requests, session, clearViews, t }
}

it('links the saved username and exposes only the public response to guests', async () => {
  for (const file of ['../../pages/me', './profile']) {
    const source = readFileSync(new URL(file + '.wxml', import.meta.url), 'utf8')
    expect(source).toContain('data-route="publicProfile"')
    expect(source).toContain('data-username=')
  }
  const { page, model, requests } = await mount('publicProfile', () => [200, {
    username: 'synthetic', display_name: 'Public', bio: 'Bio', preferred_school: '',
    avatar_url: '/api/v1/users/synthetic/avatar', show_grade: false, grade: 'Hidden',
    show_badge: true, badge: 'Verified', pending_display_name: 'Private',
  }], { username: 'synthetic' }, null)
  expect(requests.map((r) => r.path)).toEqual(['/api/v1/users/synthetic'])
  expect(model()).toMatchObject({ displayName: 'Public', avatar: expect.stringMatching(/\/users\/synthetic\/avatar$/) })
  expect(JSON.stringify(model())).not.toMatch(/Hidden|Private/)
  await page.perform('avatarFailed')
  expect(model()).toMatchObject({ avatar: '', initial: 'P' })
  page.onUnload()
})
it('localizes a visible identity and school without revealing a hidden badge', async () => {
  const { session } = await import('../../runtime/session')
  session.schools = [{ slug: 'east', name: 'East Campus' } as typeof session.schools[number]]
  let visible = true
  const { page, model, t } = await mount('publicProfile', () => [200, {
    username: 'synthetic', display_name: 'Member', preferred_school: 'east', avatar_url: '',
    show_badge: visible, badge: 'student',
  }], { username: 'synthetic' }, null)
  expect(model()).toMatchObject({ school: 'East Campus', badge: t('mp.badge.student') })
  visible = false
  await page.perform('load')
  expect(model().badge).toBe('')
  page.onUnload()
})
it('rejects a malformed username before making a request', async () => {
  const { page, state, requests } = await mount('publicProfile', () => [200, {}], { username: '../me' }, null)
  expect(requests).toEqual([])
  expect(state.loadState).toBe('error')
  page.onUnload()
})
it('keeps a draft while saving one privacy field and clearing the hosted avatar', async () => {
  const writes: unknown[] = []
  const { page, state, model } = await mount('profile', ({ method, body }) => {
    if (method === 'GET') return [200, profile]
    writes.push(body)
    return [200, { ...profile, profile_revision: 1 + writes.length, privacy_settings: { show_bio: false },
      ...(writes.length > 1 ? { avatar_asset_id: '', avatar_url: '' } : {}) }]
  })
  page.context!.fill({ bio: 'Draft' }, { show_bio: false })
  await page.perform('privacy', { field: 'show_bio', value: 'false' })
  await page.perform('clearAvatar')
  expect(writes).toEqual([
    { expected_revision: 1, privacy_settings: { show_bio: false } },
    { expected_revision: 2, clear_avatar: true },
  ])
  expect(state.form).toMatchObject({ bio: 'Draft', preferred_locale: 'fr-FR' })
  expect(model().avatar).toBe('')
  await page.perform('save')
  expect(writes[2]).toEqual({ expected_revision: 3, bio: 'Draft' })
  page.onUnload()
})
it('restores the last confirmed group card field on failure, hides group card without extension, and enforces closure trim/cooling_days', async () => {
  const { registerMiniProgramExtensions } = await import('../../runtime/extensions')
  const { page, state, requests, t, model, session } = await mount('profile', ({ method, path }) => {
    if (path.endsWith('/closure')) return [200, { status: 'none', cooling_days: 14 }]
    return method === 'GET' ? [200, profile] : [422, { code: 'invalid' }]
  })
  // H-22: hidden and blocked without groupCardCapability extension
  expect(model().showGroupCard).toBe(false)
  // H-47: real cooling_days from backend + H-46: in-place no-quotes hint + trim
  expect(model().grace).toBe(t('security.closure.coolingDays', { days: 14 }))
  expect(model().typeHint).toBe(t('security.closure.typeHint', { phrase: t('security.closure.phrase') }))
  page.context!.fill({ phrase: '  ' + t('security.closure.phrase') + '  ' }, { gc_name: true })
  await page.perform('edited')
  expect(model().phraseMatch).toBe(true)
  const beforeClose = requests.length
  await page.perform('close')
  expect(requests).toHaveLength(beforeClose)
  await page.perform('privacy', { field: 'gc_name', value: 'true' })
  expect(requests).toHaveLength(beforeClose)
  registerMiniProgramExtensions([{ id: 'ext.test', groupCardCapability: 'ext.groups' }])
  session.capabilities.push('ext.groups')
  await page.perform('project')
  expect(model().showGroupCard).toBe(true)
  await page.perform('privacy', { field: 'gc_name', value: 'true' })
  expect(requests.at(-1)?.body).toEqual({ expected_revision: 1, group_card_consent: { name: true } })
  expect(state.flags).toMatchObject({ gc_name: false })
  expect(state.error).toBeTruthy()
  registerMiniProgramExtensions([])
  page.onUnload()
})
it('forgets a bind code at expiry, before revoking, and after a late background response', async () => {
  vi.useFakeTimers()
  const issued: Reply = [200, { bind_code: 'SYNTHETIC', expires_in: 2 }]
  let release!: (r: Reply) => void
  const late = new Promise<Reply>((resolve) => { release = resolve })
  let count = 0
  const { page, model, requests, clearViews } = await mount('devices', ({path}) => {
    if (path.endsWith('bind-code')) return ++count === 3 ? late : issued
    if (path.endsWith('revoke-others')) return [200, {}]
    return [200, [device, { ...device, current: false, id: 'other' }]]
  })
  await Promise.all([page.perform('bind'), page.perform('bind')])
  expect(count).toBe(1)
  expect(model().code).toBe('SYNTHETIC')
  vi.advanceTimersByTime(2000)
  expect(model().code).toBeFalsy()
  await page.perform('bind')
  await page.perform('revoke', { id: 'current' })
  expect(requests.some((r) => r.method === 'DELETE')).toBe(false)
  await page.perform('others')
  expect(model().code).toBeFalsy()
  const pending = page.perform('bind')
  await vi.waitFor(() => expect(count).toBe(3))
  clearViews('background')
  release(issued)
  await pending
  expect(model().code).toBeFalsy()
  page.onUnload()
  expect(vi.getTimerCount()).toBe(0)
})
it.each([true, false])('does not issue a code while closing or disabled (%s)', async (closing) => {
  const { page, model, requests } = await mount('devices', () => [200, [device]], {}, closing
    ? { ...member, closure_effective_at: '2030-01-01T00:00:00Z' } : member, closing ? ['auth.wechat_mp'] : [])
  await page.perform('bind')
  await page.perform('others')
  expect(model().wechat).toBe(false)
  expect(requests).toHaveLength(1)
  page.onUnload()
})
it('displays version history and pinned published or archived versions strictly read-only', async () => {
  const { page, requests, model } = await mount('legalReading', ({path}) =>
    [200, path.endsWith('/versions') ? [guide, old] : path.endsWith('/v2') ? guide : old],
    { slug: 'guide', section: 'history' })
  expect(model().versions).toHaveLength(2)
  for (const doc of [guide, old]) {
    await page.perform('version', { version: doc.version })
    expect(model()).toMatchObject({ doc, readOnly: true })
    await page.perform('measure')
    await page.perform('confirmReading')
    await page.perform('history')
  }
  expect(requests.every((r) => r.method === 'GET' && r.path.includes('/documents/guide/versions'))).toBe(true)
  expect(requests[1].query.get('locale')).toBe('zh-CN')
  await page.perform('version', { version: '../a' })
  expect(requests.at(-1)?.path).toMatch(/\/versions$/)
  page.onUnload()
})
it('uses the current reading receipt, never confirms twice, and checks the full identity', async () => {
  const { page, requests, model } = await mount('legalReading', ({path}) => {
    if (path.endsWith('/start')) return [200, { ...guide, available_at: '2020-01-01T00:00:00Z' }]
    if (path.includes('/reading/')) return [200, { ...guide, confirmed: true }]
    return [200, guide]
  }, { slug: 'guide' })
  await page.perform('refreshStatus')
  expect(model()).toMatchObject({ confirmed: true, readOnly: true })
  await page.perform('confirmReading')
  expect(requests.some((r) => r.method === 'PUT')).toBe(false)
  expect(requests.at(-1)?.path).toMatch(/\/reading\/guide$/)
  page.onUnload()
})
it('never starts a reading for a guest and rejects mismatched pinned documents', async () => {
  const { page, requests, model, state } = await mount('legalReading', ({path}) =>
    [200, path.endsWith('/versions') ? [old] : guide], { slug: 'guide' }, null)
  await page.perform('refreshStatus')
  await page.perform('history')
  await page.perform('version', { version: old.version })
  expect(state.error).toBeTruthy()
  expect(model().doc).toBeFalsy()
  expect(requests.every((r) => r.method === 'GET' && r.path.includes('/documents/'))).toBe(true)
  page.onUnload()
})
it('does not send an unavailable login method even from a stale tap', async () => {
  const { page, requests } = await mount('auth', () => [200, { enabled: [] }], {}, null)
  await page.perform('local')
  await page.perform('wechat')
  expect(wx.login).not.toHaveBeenCalled()
  expect(requests).toHaveLength(1)
  page.onUnload()
})

it('only offers explicitly exempt, enabled home services during pending consent', async () => {
  const { registerMiniProgramExtensions } = await import('../../runtime/extensions')
  registerMiniProgramExtensions([{
    id: 'test',
    routes: {
      exempt: { path: '/pages/exempt', title: 'help.title', member: true, consentExempt: true },
      restricted: { path: '/pages/restricted', title: 'profile.title', member: true },
      disabled: { path: '/pages/disabled', title: 'feedback.title', capability: 'absent', consentExempt: true },
    },
    entries: ['exempt', 'restricted', 'disabled'].map((route, order) => ({
      slot: 'home.services', icon: 'book', route, order,
    })),
  }])
  const { page, model } = await mount('consent', () => [200, {
    version: 'v1', documents: [], accepted: false,
  }], {}, { ...member, consent_required: true })
  expect(model().services).toEqual([expect.objectContaining({ value: 'exempt' })])
  page.onUnload()
})
it('opens account management from the account notification section', async () => {
  const { page, model } = await mount('profile', () => [200, profile], { section: 'account' })
  expect(model().accountOnly).toBe(true)
  page.onUnload()
})

it('rejects a cacheable bind-code response', async () => {
  const { page, state, model } = await mount('devices', ({ path }) => path.endsWith('/bind-code')
    ? [200, { bind_code: 'MUST-NOT-RENDER', expires_in: 60 }, 'private']
    : [200, [device]])
  await page.perform('bind')
  expect(model().code).toBeFalsy()
  expect(state.error).toBeTruthy()
  page.onUnload()
})
it('cancels a late document when leaving and ignores public reads after a denial', async () => {
  let release!: (r: Reply) => void
  const late = new Promise<Reply>((resolve) => { release = resolve })
  const { page, requests, model, clearViews } = await mount('legalReading', ({ path }) => path.endsWith('/versions')
    ? [200, [old]] : late, { slug: 'guide', section: 'history' })
  const pending = page.perform('version', { version: old.version })
  await vi.waitFor(() => expect(requests).toHaveLength(2))
  clearViews('forbidden')
  release([200, old])
  await pending
  expect(model()).not.toHaveProperty('doc')
  page.onUnload()
})

it('selects an active school on the consent page, preserving preferences and pending destination', async () => {
  const { registerMiniProgramExtensions } = await import('../../runtime/extensions')
  registerMiniProgramExtensions([{
    id: 'test',
    routes: {
      docs: { path: '/subpackages/docs/help', title: 'legal.title', member: true,
        consentExempt: true, requireSchool: true },
    },
    entries: [{ route: 'docs', slot: 'home.services', icon: 'book', order: 1, params: { tab: 'history' } }],
  }])
  const { page, model, session } = await mount('consent', () => [200, {
    version: 'v2', accepted: false, documents: [],
  }], {}, { ...member, consent_required: true })
  const { rememberIntent, pendingIntent } = await import('../../runtime/intent')
  session.school = ''
  session.schools = [
    { slug: 'east', name: 'East', status: 'active' },
    { slug: 'hidden', name: 'Hidden', status: 'disabled' },
    { slug: 'west', name: 'West', status: 'active' },
  ] as Schema['SchoolSummary'][]
  rememberIntent('profile', {}, '')
  const target = pendingIntent()
  await page.perform('service', { route: 'docs' })
  expect(model().schools).toEqual([{ slug: 'east', name: 'East' }, { slug: 'west', name: 'West' }])
  await page.perform('service', { route: 'docs', school: 'hidden' })
  expect(wx.navigateTo).not.toHaveBeenCalled()
  await page.perform('service', { route: 'docs', school: 'west' })
  expect(wx.navigateTo).toHaveBeenCalledWith({ url: '/subpackages/docs/help?tab=history&school=west' })
  expect(wx.reLaunch).not.toHaveBeenCalled()
  expect(wx.setStorageSync).not.toHaveBeenCalled()
  expect(pendingIntent()).toEqual(target)
  expect(session.school).toBe('')
  page.onUnload()
})

it('a direct version link uses only the pinned document API even for a signed-in reader', async () => {
  const { page, model, requests } = await mount('legalReading', () => [200, old], {
    slug: 'guide', version: old.version,
  })
  await page.perform('confirmReading')
  expect(requests.map((r) => r.path)).toEqual(['/api/v1/legal/documents/guide/versions/v1.0'])
  expect(model()).toMatchObject({ doc: old, readOnly: true })
  page.onUnload()
})
it('a malformed direct version link never falls through to the current reading attempt', async () => {
  const { page, state, requests } = await mount('legalReading', () => [200, guide], {
    slug: 'guide', version: '../bad',
  })
  expect(state.loadState).toBe('error')
  expect(requests).toHaveLength(0)
  page.onUnload()
})
it('requires media capability and commits only a completed profile avatar, without a school', async () => {
  const { page, session, requests, state } = await mount('profile', ({ method, path }) => {
    if (path.endsWith('/uploads')) return [200, { id: 'upload', asset_id: 'approved' }]
    return [200, method === 'GET' ? profile : { ...profile, profile_revision: 2, avatar_asset_id: 'approved' }]
  })
  const chooseMedia = vi.fn(async () => ({ tempFiles: [{ tempFilePath: 'local/avatar.png', size: 3 }] }))
  Object.assign(wx, { chooseMedia })
  await page.perform('uploadAvatar')
  expect(chooseMedia).not.toHaveBeenCalled()
  session.capabilities.push('media')
  await page.perform('uploadAvatar')
  const uploadReq = requests.find((r) => r.path.endsWith('/media/uploads'))!
  expect(uploadReq).toBeTruthy()
  expect(uploadReq.query.has('school')).toBe(false)
  expect(uploadReq.body).toMatchObject({ purpose: 'profile_avatar', declared_size: 3 })
  expect(requests.find((r) => r.method === 'PATCH')?.body).toEqual({
    expected_revision: 1,
    avatar_asset_id: 'approved',
  })
  expect(state.error).toBe('')
  page.onUnload()
})

it('checks existing reading status before opening a guide voluntarily', async () => {
  const { page, model, requests } = await mount('legalReading', ({ path }) =>
    [200, path.includes('/reading/') ? { ...guide, confirmed: true } : guide],
    { slug: 'guide', section: 'status' })
  expect(requests.map((r) => r.method)).toEqual(['GET', 'GET'])
  expect(model()).toMatchObject({ confirmed: true, readOnly: true })
  page.onUnload()
})

it('upload cancellation never attaches a late avatar and discards progress', async () => {
  let release!: (reply: Reply) => void
  const late = new Promise<Reply>((done) => { release = done })
  const { page, requests, model } = await mount('profile', ({path}) =>
    path.endsWith('/uploads') ? late : [200, profile], {}, member, ['media'])
  Object.assign(wx, { chooseMedia: async () => ({ tempFiles: [{ tempFilePath: 'example.png', size: 3 }] }) })
  const pending = page.perform('uploadAvatar')
  await vi.waitFor(() => expect(requests.some((r) => r.path.endsWith('/uploads'))).toBe(true))
  void page.handlers?.cancelUpload?.({})
  release([200, { id: 'upload', asset_id: 'abandoned' }])
  await pending
  expect(requests.some((r) => r.method === 'PATCH')).toBe(false)
  expect(model().uploading).toBe(false)
  page.onUnload()
})

it('limits rendered sessions and reveals the remaining rows without a duplicate request', async () => {
  const rows = Array.from({ length: 23 }, (_, i) => ({
    ...device, id: 'session-' + i, current: i === 0,
  }))
  const { page, model, requests } = await mount('devices', () => [200, rows])
  expect(model().items).toHaveLength(20)
  expect(model().more).toBe(true)
  await page.perform('more')
  expect(model().items).toHaveLength(23)
  expect(model().more).toBe(false)
  expect(requests).toHaveLength(1)
  page.onUnload()
})

it('rejects the right legal version with a different digest before showing its contents', async () => {
  const { page, requests, model, state } = await mount('legalReading', () => [200, old], {
    slug: 'guide', version: old.version, digest: guide.digest,
  })
  expect(requests.map((r) => r.path)).toEqual(['/api/v1/legal/documents/guide/versions/v1.0'])
  expect(model().doc).toBeNull()
  expect(state.loadState).toBe('error')
  page.onUnload()
})
