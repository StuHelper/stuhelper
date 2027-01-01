import { applyPatch } from '../../test/set-data'
import { canvasBridge, png, previewResponse } from '../../test/preview'
import { afterEach, expect, it, vi } from 'vitest'
import type { HttpError } from '@stuhelper/client-core'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { Binding, screen } from '../runtime/page'
import type { Schema } from '../runtime/session'
import styles from '../app.wxss?raw'
import notes from '../components/notes.wxml?raw'
import auth from './auth.wxml?raw'
import discover from './discover.wxml?raw'
import feed from './feed.wxml?raw'
import catalog from './catalog.wxml?raw'
import groups from '../subpackages/community/groups.wxml?raw'
import me from './me.wxml?raw'
import status from '../components/status.wxml?raw'
import settings from '../subpackages/account/settings.wxml?raw'
import favorites from '../subpackages/account/favorites.wxml?raw'
import notifications from '../subpackages/account/notifications.wxml?raw'

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.resetModules()
})

const member: Schema['Principal'] = {
  id: 'member',
  display_name: 'Member',
  username: 'member',
  permissions: [],
  grants: [],
  is_super_admin: false,
  consent_required: false,
  closure_effective_at: null,
}
const grant = {
  permission: 'moderation.decide',
  school: 'east',
  campus: 'main',
  module: 'reviews',
  group_id: '*',
}
const day = {
  state: 'empty',
  date: null,
  time_zone: 'Asia/Shanghai',
  today_date: '2026-12-22',
  tomorrow_date: '2026-12-23',
  today_items: [],
  tomorrow_items: [],
  items: [],
}

function respond(request: WechatRequestOptions, body: unknown, statusCode = 200, headers = {}) {
  request.success({
    statusCode,
    header: { 'Content-Type': 'application/json', ...headers },
    data: new TextEncoder().encode(JSON.stringify(body)).buffer,
  })
}
const flush = () => new Promise<void>((done) => setTimeout(done, 0))

// Exercise the registered Page, including the real screen, client and denial lifecycle.
async function mount(
  load: () => Promise<unknown>,
  capabilities: string[] = [],
  principal: Schema['Principal'] | null = member,
) {
  const register = vi.fn<(options: ReturnType<typeof screen> & Binding) => void>()
  const requests: WechatRequestOptions[] = []
  vi.stubGlobal('Page', register)
  vi.stubGlobal('getCurrentPages', () => [])
  vi.stubGlobal('wx', {
    request(request: WechatRequestOptions) {
      requests.push(request)
      return { abort: vi.fn() }
    },
    setStorageSync: vi.fn(),
    removeStorageSync: vi.fn(),
    pageScrollTo: vi.fn(),
    navigateTo: vi.fn(),
    switchTab: vi.fn(),
    showToast: vi.fn(),
  })
  await load()
  const { session, selectSchool } = await import('../runtime/session')
  const { t } = await import('../runtime/i18n')
  session.principal = principal ?? undefined
  session.school = 'east'
  session.schools = ['east', 'west'].map(slug => ({ slug, name: slug, status: 'active', my_schedule_enabled: true })) as typeof session.schools
  session.capabilities = capabilities
  const definition = register.mock.calls[0][0]
  const state: Record<string, unknown> = { ...definition.data }
  const page = Object.assign(definition, {
    busy: false,
    query: {},
    setData(data: Record<string, unknown>, done?: () => void) {
      applyPatch(state, data)
      done?.()
    },
  })
  page.onLoad({})
  page.onShow()
  const reads = (path: string) => requests.filter((r) => new URL(r.url).pathname.endsWith(path))
  const next = async (path: string, index = 0) => {
    await vi.waitFor(() => expect(reads(path).length, path).toBeGreaterThan(index), { interval: 5 })
    return reads(path)[index]
  }
  return { state, page, session, selectSchool, next, reads, requests, t }
}

const home = () =>
  mount(() => import('./discover'), ['catalog', 'community', 'notifications', 'groups'])
async function installAction() {
  const { registerMiniProgramExtensions } = await import('../runtime/extensions')
  const onHttpError = vi.fn((error: HttpError, ctx: { school: string }) => {
    if (error.code === 'eligibility_required' && error.meta?.eligibilityMissing?.includes('sample'))
      return { route: 'sampleAction', label: 'common.confirm', params: { school: ctx.school } }
  })
  registerMiniProgramExtensions([
    {
      id: 'sample',
      onHttpError,
      routes: { sampleAction: { path: '/subpackages/sample/action', title: 'common.confirm' } },
    },
  ])
  return onHttpError
}
const deny = (request: WechatRequestOptions) =>
  respond(request, { code: 'eligibility_required' }, 403, { 'X-Eligibility-Missing': 'sample' })

it.each(['first', 'together'])('keeps the original actionable home denial (%s)', async (order) => {
  const { page, state, t, next, reads } = await home()
  const action = await installAction()
  const schedule = await next('/next-class-day')
  const courses = await next('/courses')
  const posts = await next('/posts')
  deny(schedule)
  if (order === 'first') await next('/auth/session')
  respond(courses, { items: [{ id: 'private' }] })
  respond(posts, { items: [] })
  respond(await next('/auth/session'), member)
  respond(await next('/unread-count'), { count: 3 })
  await flush()
  expect(action).toHaveBeenCalledOnce()
  expect(action.mock.calls[0][0]).toMatchObject({
    status: 403,
    meta: { eligibilityMissing: ['sample'] },
    denial: { status: 403 },
  })
  expect(state).toMatchObject({
    ready: false,
    loadState: 'error',
    unread: 3,
    unreadKnown: true,
    eligibility: true,
    errorAction: { route: 'sampleAction', label: t('common.confirm'), params: { school: 'east' } },
    model: {
      links: expect.arrayContaining([
        expect.objectContaining({ value: 'groups', name: t('groups.title') }),
      ]),
    },
  })
  expect(state.model).not.toHaveProperty('courses')
  expect(state.model).not.toHaveProperty('days')
  page.runErrorAction()
  expect(wx.navigateTo).toHaveBeenCalledWith({ url: '/subpackages/sample/action?school=east' })
  expect(reads('/next-class-day')).toHaveLength(1)
  page.onUnload()
})

it('waits for a later refusal even when another home section has already failed offline', async () => {
  const { state, page, next } = await home()
  await installAction()
  const posts = await next('/posts')
  posts.fail({ errMsg: 'offline' })
  await flush()
  expect(state).toMatchObject({ loading: true, error: '' })
  deny(await next('/courses'))
  respond(await next('/auth/session'), member)
  respond(await next('/unread-count'), { count: 0 })
  await flush()
  expect(state).toMatchObject({
    ready: false,
    unreadKnown: true,
    unread: 0,
    errorAction: { route: 'sampleAction' },
  })
  page.onUnload()
})

it('keeps separate business and transport errors and retries just the failed section', async () => {
  const { state, page, t, next, session } = await home()
  const schedule = await next('/next-class-day')
  schedule.fail({ errMsg: 'offline' })
  respond(await next('/courses'), { code: 'invalid' }, 422)
  respond(await next('/posts'), { items: [] })
  await flush()
  expect(state).toMatchObject({
    ready: true, error: '',
    model: { scheduleError: t('error.network'), coursesError: t('error.invalid'), postsError: '' },
  })
  const retry = page.perform('retrySection', { section: 'schedule' })
  respond(await next('/next-class-day', 1), day)
  await retry
  expect(state.model).toMatchObject({ state: 'empty', scheduleError: '', coursesError: t('error.invalid') })
  session.capabilities = []
  await page.perform('load')
  expect(state.model).toMatchObject({
    scheduleError: '', coursesError: '', resourcesError: '', postsError: '',
  })
  page.onUnload()
})

it('ignores a delayed denial body and stale results after switching schools', async () => {
  const { state, page, next, selectSchool } = await home()
  const action = await installAction()
  let finish!: () => void
  const late = new Promise<void>((resolve) => {
    finish = resolve
  })
  const json = Response.prototype.json
  vi.spyOn(Response.prototype, 'json').mockImplementation(async function (this: Response) {
    if (this.status === 403) await late
    return json.call(this)
  })
  const old = await next('/courses')
  deny(await next('/next-class-day'))
  respond(await next('/auth/session'), member)
  respond(await next('/unread-count'), { count: 3 })
  selectSchool('west')
  respond(await next('/next-class-day', 1), day)
  respond(await next('/courses', 1), { items: [{ id: 'west' }] })
  respond(await next('/posts', 1), { items: [] })
  await flush()
  finish()
  respond(old, { items: [{ id: 'east' }] })
  await flush()
  expect(state).toMatchObject({
    ready: true,
    school: 'west',
    errorAction: null,
    model: { courses: [{ id: 'west' }] },
  })
  expect(action).not.toHaveBeenCalled()
  page.onUnload()
})

it('keeps a completed schedule visible when the community request fails', async () => {
  const { state, page, next, reads, t } = await home()
  respond(await next('/next-class-day'), day)
  respond(await next('/courses'), { items: [] })
  const posts = await next('/posts')
  await flush()
  expect(state).toMatchObject({ loading: true, model: { state: 'empty' } })
  posts.fail({ errMsg: 'offline' })
  await flush()
  expect(state).toMatchObject({
    ready: true, error: '', model: { state: 'empty', postsError: t('error.network') },
  })
  const retry = page.perform('retrySection', { section: 'posts' })
  respond(await next('/posts', 1), { items: [] })
  await retry
  expect(reads('/next-class-day')).toHaveLength(1)
  expect(state.model).toMatchObject({ postsError: '', state: 'empty' })
  page.onUnload()
})

it('keeps stream notices within the page inset and separates gates from ordinary errors', () => {
  for (const root of [discover, catalog, feed]) {
    expect(root).toContain('stream-page')
    expect(root).toContain('components/guest.wxml')
    expect(root).toContain('components/status.wxml')
  }
  expect(styles).toMatch(/\.sh-page\s*>\s*\.stack\s*{[^}]*padding:\s*var\(--space-page\);/)
  expect(styles).toMatch(/\.stream-page\s*>\s*\.card\.error,\s*\.stream-page\s*>\s*\.notice\s*{\s*margin:\s*2px 0 0;\s*}/)
  expect(styles).not.toMatch(/\.stream-page\s+\.(?:card\.error|notice)\b/)
  const gate = status.split('class="card error gate"')[1].split('<view class="card error"')[0]
  expect(gate).toContain('name="shieldCheck"')
  expect(gate).toContain('block theme="primary" bind:tap="runErrorAction"')
  expect(gate).toContain('variant="text" bind:tap="retry"')
  for (const root of [discover, feed]) {
    expect(root).toMatch(/xhs-subtab [^>]*>\{\{item.label\}\}<view wx:if="\{\{form.channel===item.value\}\}" class="tab-mark"/)
  }
  expect(groups).toContain('icon-tile large tile-purple')
  expect(groups).toContain('{{item.member_count}} / {{item.member_limit}}')
})

it('keeps the schedule gated, with no second unread banner', () => {
  const hero = discover.match(/<view [^>]*class="matte-card timeline"[^>]*>/)?.[0]
  expect(hero).toContain('!error && scheduleEnabled && !guest && !missingSchool && model.state')
  expect(discover).not.toContain('unread')
  expect(discover).toMatch(/class="verify-strip eligibility-banner"[\s\S]*bindtap="runErrorAction"/)
  expect(discover).toContain("{{errorAction.message || msg['mobile.verifyTitle']}}")
  expect(discover).toContain("{{errorAction.label || msg['mobile.verify']}}")
  expect(discover).toContain('item.shortName || item.name')
  expect(discover).toContain('data-route="portal" data-section="tools"')
  expect(discover).not.toMatch(/model\.(additional|visits)|home\.entries/)
  expect(auth).toContain(`type="{{model.showPassword?'text':'password'}}"`)
  expect(discover).toContain('inline-meta')
  expect(discover).toContain('components/status.wxml')
  expect(status).toContain('bind:tap="runErrorAction"')
  expect(status).toContain('{{errorAction.label}}')
})

it.each(['denied', 'background'] as const)('remasks the password when auth clears on %s', async (reason) => {
  const { page, state, next } = await mount(() => import('./auth'), [], null)
  respond(await next('/capabilities'), { enabled: ['auth.local'] })
  await flush()
  page.context!.fill({ password: 'test', bind: 'sample' })
  await page.perform('togglePassword')
  expect(state.model).toMatchObject({ showPassword: true })
  const { clearViews } = await import('../runtime/session')
  clearViews(reason)
  expect(state.form).toMatchObject({ password: '', bind: '' })
  expect(state.model).toMatchObject({ showPassword: false })
  await page.perform('togglePassword')
  expect(state.model).toMatchObject({ showPassword: true })
  page.onUnload()
})

it('only reports disabled login after a successful capability read, with retry after a transport failure', async () => {
  const { page, state, t, next } = await mount(() => import('./auth'), [], null)
  const request = await next('/capabilities')
  expect(state).toMatchObject({ ready: false, model: { entries: [], local: false, wechat: false } })
  request.fail({ errMsg: 'offline' })
  await flush()
  expect(state).toMatchObject({ ready: false, error: t('error.network') })
  expect(status).toContain('bind:tap="retry"')
  page.retry()
  respond(await next('/capabilities', 1), { enabled: [] })
  await flush()
  expect(state).toMatchObject({
    ready: true,
    error: '',
    model: { local: false, wechat: false, entries: [] },
  })
  expect(auth).toMatch(
    /wx:if="{{ready && !error && !model.local && !model.wechat && !model.entries.length}}"/,
  )
  page.onUnload()
})

it('does not mistake a malformed capability response for disabled login', async () => {
  const log = vi.spyOn(console, 'error').mockImplementation(() => {})
  const { page, state, t, next } = await mount(() => import('./auth'), [], null)
  respond(await next('/capabilities'), {})
  await flush()
  expect(state).toMatchObject({ ready: false, error: t('error.internal') })
  expect(log).toHaveBeenCalled()
  page.onUnload()
})

it('recovers just the visible scoped workbench after a favorites denial', async () => {
  const user = { ...member, grants: [{ ...grant, school: 'west' }, grant] }
  const { state, page, t, next, reads } = await mount(
    () => import('./me'),
    ['favorites', 'moderation'],
    user,
  )
  const summary = await next('/moderation/summary')
  const scope = { school: 'east', campus: 'main', module: 'reviews' }
  expect(Object.fromEntries(new URL(summary.url).searchParams)).toEqual(scope)
  respond(summary, { waiting: 8 })
  await flush()
  expect(state.model).toMatchObject({ waiting: t('me.waiting', { count: 8 }) })
  respond(await next('/favorites/items'), { code: 'forbidden' }, 403)
  const check = await next('/auth/session')
  expect(state.model).not.toHaveProperty('waiting')
  respond(check, user)
  const restored = await next('/moderation/summary', 1)
  expect(Object.fromEntries(new URL(restored.url).searchParams)).toEqual(scope)
  respond(restored, { waiting: 2 })
  await flush()
  expect(state.model).toMatchObject({ workbench: true, waiting: t('me.waiting', { count: 2 }) })
  expect(state.model).not.toHaveProperty('favorites')
  expect(reads('/favorites/items')).toHaveLength(1)
  expect(me).toContain('class="hero-meta handle"')
  expect(me).toMatch(/<view class="me-sheet" wx:if="{{active}}">\s*<view [^>]*wx:if="{{model.workbench}}"/)
  page.onUnload()
})

it('projects the Wiki board grant and redacts unavailable favorites on the workbench', async () => {
  const group_id = 'wiki.00000000-1111-2222-3333-444444444444'
  const { page, state, next } = await mount(
    () => import('./me'),
    ['moderation', 'favorites', 'wiki'],
    { ...member, grants: [{ ...grant, module: 'wiki', group_id }] },
  )
  const summary = await next('/moderation/summary')
  expect(Object.fromEntries(new URL(summary.url).searchParams)).toEqual({
    school: 'east', campus: 'main', module: 'wiki', group_id,
  })
  respond(summary, { waiting: 1 })
  respond(await next('/favorites/items'), {
    items: [{ target_kind: 'wiki', available: false, title_snapshot: 'secret', target_code: '1234567890' }],
  })
  await flush()
  expect(state.model).toMatchObject({
    workbench: true,
    favorites: [{ target_kind: 'wiki', title_snapshot: '', target_code: '' }],
  })
  page.onUnload()
})

it('recovers a cancelled workbench once, never retrying a refused summary', async () => {
  const user = { ...member, grants: [{ ...grant, campus: '*', module: '*' }] }
  const { page, state, next, reads } = await mount(
    () => import('./me'),
    ['favorites', 'moderation'],
    user,
  )
  const original = await next('/moderation/summary')
  expect(Object.fromEntries(new URL(original.url).searchParams)).toEqual({ school: 'east' })
  respond(await next('/favorites/items'), { code: 'forbidden' }, 403)
  respond(await next('/auth/session'), user)
  respond(await next('/moderation/summary', 1), { code: 'forbidden' }, 403)
  respond(await next('/auth/session', 1), user)
  respond(original, { waiting: 99 })
  await flush()
  expect(state.model).not.toHaveProperty('waiting')
  expect(reads('/moderation/summary')).toHaveLength(2)
  expect(reads('/favorites/items')).toHaveLength(1)
  page.onUnload()
})

it('keeps an unknown workbench count distinct from zero and retries only its scoped read', async () => {
  const { page, state, t, next, reads } = await mount(
    () => import('./me'),
    ['moderation', 'favorites'],
    { ...member, grants: [grant] },
  )
  respond(await next('/favorites/items'), { items: [{ id: 'one' }] })
  const summary = await next('/moderation/summary')
  summary.fail({ errMsg: 'offline' })
  await flush()
  expect(state.model).toMatchObject({
    waiting: '',
    waitingError: t('error.network'),
    favorites: [{ id: 'one' }],
  })
  const retry = page.perform('retryWaiting')
  respond(await next('/moderation/summary', 1), { waiting: 0 })
  await retry
  expect(state.model).toMatchObject({ waiting: t('me.waiting', { count: 0 }), waitingError: '' })
  expect(reads('/favorites/items')).toHaveLength(1)
  page.onUnload()
})

it('does not issue a workbench read outside the current grant', async () => {
  const { page, state, requests } = await mount(() => import('./me'), ['moderation'], {
    ...member,
    grants: [{ ...grant, school: 'west' }],
  })
  await flush()
  expect(state.model).toMatchObject({ workbench: false })
  expect(requests).toHaveLength(0)
  page.onUnload()
})

it('reprojects real settings and keeps the visible section anchored without replacing the view', async () => {
  const { state, page, requests, t } = await mount(
    () => import('../subpackages/account/settings'),
    ['open_platform', 'feedback'],
  )
  await flush()
  const view = Reflect.get(page, 'context')
  page.onPageScroll({ scrollTop: 420 })
  const heights = [-20, 10, -20, -20]
  Object.assign(page, {
    createSelectorQuery: () => ({
      selectAll() {
        return this
      },
      boundingClientRect() {
        return this
      },
      exec(callback: (r: unknown[]) => void) {
        callback([[{ top: heights.shift(), bottom: 140 }]])
      },
    }),
  })
  const { setLocale, setTheme } = await import('../runtime/i18n')
  await setLocale('ar-EG')
  setTheme('dark')
  expect(Reflect.get(page, 'context')).toBe(view)
  expect(state).toMatchObject({
    dir: 'rtl',
    theme: 'dark',
    form: { locale: 'ar-EG', theme: 'dark' },
    model: {
      account: expect.arrayContaining([
        expect.objectContaining({ value: 'devices', name: t('devices.title'), icon: 'smartphone' }),
      ]),
      themes: expect.arrayContaining([{ value: 'dark', label: t('shell.themeDark') }]),
    },
  })
  expect(wx.pageScrollTo).toHaveBeenCalledWith({ scrollTop: 450, duration: 0 })
  expect(settings).not.toContain('<t-cell')
  expect(settings).not.toContain('<t-radio-group')
  await page.perform('choose', { field: 'theme' })
  expect(state.model).toMatchObject({ choosing: 'theme' })
  await page.perform('select', { field: 'theme', value: 'light' })
  expect(state).toMatchObject({ theme: 'light', model: { choosing: '' } })
  await page.perform('choose', { field: 'locale' })
  await page.perform('select', { field: 'locale', value: 'zh-CN' })
  expect(state).toMatchObject({ dir: 'ltr', model: { choosing: '', terms: t('consent.documents.terms').slice(1, -1) } })
  expect(requests).toHaveLength(0)
  page.onUnload()
})

it('gives form fields and standalone inputs a full label row in either direction', () => {
  expect(favorites).toMatch(
    /<t-form-item\b[^>]*\slabel="{{msg\['favorites\.name'\]}} · 20"[^>]*>\s*<t-input\b[^>]*\sdata-field="name"/,
  )
  const templates = import.meta.glob<string>('../**/*.wxml', {
    query: '?raw',
    import: 'default',
    eager: true,
  })
  expect(Object.keys(templates).length).toBeGreaterThan(0)
  const forms = /<t-form(?=[\s>])([^>]*)>([\s\S]*?)<\/t-form\s*>/g
  const labeledInput = /<t-input(?=\s)[^>]*\slabel\s*=[^>]*>/g
  let formCount = 0
  for (const [path, template] of Object.entries(templates)) {
    for (const [, attrs, body] of template.matchAll(forms)) {
      formCount++
      expect(body, path).not.toMatch(labeledInput)
      if (!/<t-form-item\b/.test(body)) continue
      expect(attrs, path).toMatch(/\slabel-align\s*=\s*"top"/)
      expect(attrs, path).toMatch(/\slabel-width\s*=\s*"100%"/)
      expect(attrs, path).toContain(`content-align="{{dir==='rtl'?'right':'left'}}"`)
      expect(body, path).not.toMatch(/<t-form-item\b[^>]*\blabel-width\s*=/)
    }
    for (const [input] of template.replace(forms, '').matchAll(labeledInput)) {
      expect(input, path).toMatch(/\slayout\s*=\s*"vertical"/)
    }
  }
  expect(formCount).toBeGreaterThan(0)
})

it('stacks form children and stretches controls from the logical start of each row', () => {
  const rules = [...styles.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
  function check(selector: string, ...declarations: string[]) {
    const rule = rules.find(([, selectors]) =>
      selectors.split(',').some((s) => s.trim() === selector),
    )
    const properties = rule?.[2].split(';').map((s) => s.trim())
    expect(properties, selector).toEqual(expect.arrayContaining(declarations))
  }
  check(
    '.sh-page .t-form',
    'display: flex',
    'flex-direction: column',
    'min-width: 0',
    'gap: var(--space-item)',
  )
  check(
    '.sh-page .t-form__item.t-form--top',
    'padding-block: 0',
    '--td-form-item-border-color: transparent',
  )
  const controls = '.sh-page .t-form__item--top .t-form__controls-content'
  check(controls, 'justify-content: flex-start')
  for (const host of ['t-input', 't-radio-group', 't-textarea']) {
    check(controls + ' > ' + host, 'flex: 1', 'width: 100%', 'min-width: 0')
    check(controls + ' .' + host, 'flex: 1', 'width: 100%', 'min-width: 0')
  }
  for (const cell of ['t-cell', 't-cell > .t-cell', '.t-cell']) {
    check('.sh-page > .stack > ' + cell, 'overflow: hidden', 'border-radius: var(--radius-sm)')
  }
  const vertical = '.sh-page .t-input--layout-vertical '
  for (const wrap of ['.t-input__wrap--prefix', '.t-input__wrap']) {
    check(vertical + wrap, 'width: 100%', 'min-width: 0')
  }
  check(
    vertical + '.t-input__label:not(:empty)',
    'width: 100%',
    'max-width: 100%',
    'margin-inline: 0',
    'text-align: start',
  )
  check('.sh-page .t-input__control', 'text-align: start')
  check('.sh-page .t-textarea__wrapper-inner', 'text-align: start')
})

it('uses the same default folder label in both pickers and disallows editing only the default', async () => {
  const { state, page, next, requests, t } = await mount(
    () => import('../subpackages/account/favorites'),
    ['favorites'],
  )
  expect(page.data.form).toMatchObject({ folder: '', destination: '', name: '' })
  respond(await next('/favorites/folders'), {
    items: [
      { id: 'default', is_default: true, name: '' },
      { id: 'custom', is_default: false, name: 'Work' },
    ],
  })
  respond(await next('/favorites/items'), { items: [] })
  await flush()
  expect(state.model).toMatchObject({
    folders: [
      { value: 'default', label: t('favorites.default') },
      { value: 'custom', label: 'Work' },
    ],
    editable: false,
  })
  expect(favorites.match(/options="{{model.folders}}"/g)).toHaveLength(2)
  expect(favorites).toMatch(
    /<block wx:if="{{model.editable}}">\s*<t-button [^>]*data-action="rename"[^>]*>.*?\s*<t-button [^>]*data-action="remove"/,
  )
  await page.perform('rename')
  await page.perform('remove')
  expect(requests.every((r) => r.method === 'GET')).toBe(true)
  const target = {
    id: '',
    dataset: { field: 'folder', action: 'list' },
    offsetTop: 0,
    offsetLeft: 0,
  }
  page.change({
    type: 'change',
    timeStamp: 0,
    target,
    currentTarget: target,
    detail: { value: 'custom' },
  })
  respond(await next('/favorites/items', 1), { items: [] })
  await flush()
  expect(state.model).toMatchObject({ editable: true })
  page.onUnload()
})

it('separates notification visibility, navigation and receipts while projecting metadata', async () => {
  const { state, page, next, requests, t } = await mount(
    () => import('../subpackages/account/notifications'),
    ['notifications', 'catalog', 'reviews'],
  )
  const { formatInstant } = await import('@stuhelper/client-core')
  const base: Schema['Notification'] = {
    id: 'interaction',
    title_key: 'interaction.reply',
    kind: 'interaction',
    box: 'interaction',
    source_module: 'reviews',
    target_kind: 'review',
    target_status: 'accessible',
    target_code: '1234567890',
    target_id: 'review',
    target_title: 'Review',
    actor_count: 4,
    read_at: null,
    created_at: '2026-12-20T10:20:00Z',
    updated_at: '2026-12-22T21:22:00Z',
    reason_code: '',
    params: {},
  }
  const items: Schema['Notification'][] = [
    base,
    {
      ...base,
      id: 'role',
      target_kind: 'role_binding',
      kind: 'security',
      box: 'system',
      title_key: 'system.role_granted',
      params: { role_code: 'moderator', school: 'west', module: '*' },
      actor_count: 1,
    },
    {
      ...base,
      id: 'owner',
      target_status: 'owner_only',
      box: 'review',
      kind: 'business',
      title_key: 'content.rejected',
      reason_code: 'duplicate',
      actor_count: 1,
    },
    { ...base, id: 'no-link', target_kind: 'unregistered' },
    { ...base, id: 'owner-no-link', target_kind: 'unregistered', target_status: 'owner_only' },
    { ...base, id: 'gone', target_status: 'unavailable', target_title: '' },
    {
      ...base,
      id: 'teacher',
      title_key: 'teacher_homepage.request_approved',
      target_kind: 'teacher_homepage',
      params: { school: 'west' },
      target_id: 'teacher',
      actor_count: 1,
      box: 'review',
      kind: 'business',
    },
  ]
  respond(await next('/preferences'), { revision: 1, like_enabled: true, reply_enabled: true })
  respond(await next('/unread-count'), { count: items.length, by_box: { system: 1 } })
  respond(await next('/notifications'), { items })
  await flush()
  expect(state).toMatchObject({
    ready: true,
    model: {
      items: [
        {
          linked: true,
          count: t('notifications.count', { count: 4 }),
          updated: formatInstant(base.updated_at, 'zh-CN'),
        },
        {
          role: [
            t('notifications.role', { role: 'moderator' }),
            t('notifications.school', { school: 'west' }),
            t('notifications.module', { module: t('common.all') }),
          ].join(' · '),
          count: '',
        },
        {
          linked: true,
          status: t('notifications.ownerOnly'),
          reason: t('violation.receipt', { name: t('violation.categories.duplicate.name') }),
        },
        { linked: false, status: '', target_title: 'Review' },
        { linked: false, status: t('notifications.ownerOnlyStatus'), target_title: 'Review' },
        { linked: false, status: t('notifications.unavailable') },
        { linked: true, title_key: 'teacher_homepage.request_approved' },
      ],
    },
  })
  expect(notifications).toContain("msg['notifications.'+item.title_key]")
  expect(notifications).toMatch(/<t-button [^>]*wx:if="{{item.linked}}"[^>]*data-action="open"/)
  expect(notifications).not.toContain('item.created_at')
  for (const field of ['target_title', 'updated', 'count', 'reason', 'role', 'status'])
    expect(notifications).toContain('item.' + field)
  expect(requests.every((request) => request.method === 'GET')).toBe(true)
  const opened = page.perform('open', { id: 'teacher' })
  respond(await next('/teacher/read'), {}, 204)
  respond(await next('/unread-count', 1), { count: items.length - 1, by_box: {} })
  await opened
  expect(wx.navigateTo).toHaveBeenCalledWith({
    url: '/subpackages/catalog/subject?kind=teacher&code=1234567890&school=west',
  })
  expect(requests.filter((request) => request.method !== 'GET')).toHaveLength(1)
  page.onUnload()
})

it('requires the live teacher short code and school and never substitutes a UUID or current school', async () => {
  const { notificationTarget } = await import('../subpackages/account/targets')
  const row = {
    target_kind: 'teacher_homepage',
    target_status: 'accessible' as const,
    target_id: 'teacher',
    target_code: '1023456789',
    params: { school: 'west' },
  }
  expect(notificationTarget(row)).toEqual({
    route: 'subject',
    params: { kind: 'teacher', code: row.target_code, school: 'west' },
  })
  expect(notificationTarget({ ...row, target_code: '' })).toBeUndefined()
  expect(notificationTarget({ ...row, target_code: '999' })).toBeUndefined()
  expect(notificationTarget({ ...row, params: { school: 'bad/scope' } })).toBeUndefined()
  expect(notificationTarget({ ...row, params: {} })).toBeUndefined()
  expect(notificationTarget({ ...row, target_status: 'unavailable' })).toBeUndefined()
})

it('changes the inline home feed without reloading campus data or revealing anonymous authors', async () => {
  const { page, state, next, reads } = await home()
  respond(await next('/next-class-day'), day)
  respond(await next('/courses'), { items: [] })
  const post = {
    id: 'one', short_code: '1234567890', channel: 'course', state: 'published',
    body: 'A question', anonymous: true, anonymous_label: 'Anon', images: [],
    author: { username: 'hidden' }, created_at: '2026-12-20T10:20:00Z',
  }
  const first = await next('/posts')
  expect(new URL(first.url).searchParams.get('limit')).toBe('2')
  respond(first, { items: [post, { ...post, id: 'two' }], next_cursor: 'preview' })
  await flush()
  expect(state.model).toMatchObject({ columns: [[0], [1]], more: false })
  expect(JSON.stringify(state.model)).not.toContain('hidden')
  const change = page.perform('mode', { value: 'explore' })
  respond(await next('/community/meta'), { posts_enabled: true, extension_channels: [] })
  const full = await next('/posts', 1)
  expect(new URL(full.url).searchParams.get('limit')).toBe('20')
  respond(full, { items: [post], next_cursor: 'next' })
  await change
  expect(state.model).toMatchObject({ more: true })
  const append = page.perform('more')
  const second = await next('/posts', 2)
  expect(new URL(second.url).searchParams.get('cursor')).toBe('next')
  respond(second, { items: [{ ...post, id: 'more' }] })
  await append
  expect(state.model).toMatchObject({ columns: [[0], [1]], more: false })
  const filter = page.perform('channel', { value: 'campus' })
  const filtered = await next('/posts', 3)
  expect(new URL(filtered.url).searchParams.get('channel')).toBe('campus')
  respond(filtered, { items: [] })
  await filter
  expect(reads('/community/meta')).toHaveLength(1)
  expect(reads('/courses')).toHaveLength(1)
  expect(reads('/next-class-day')).toHaveLength(1)
  page.onUnload()
})

it('keeps the same cover offscreen through sidebar, compose, school, confirm and challenge exits', async () => {
  expect(notes).toContain("panel!=='none' || confirm?'covers-hidden':''")
  expect(styles).toContain('.covers-hidden .xhs-cover canvas { left: -200vw; }')
  const { page, state, reads, next } = await mount(() => import('./discover'), ['community'])
  const { beginChallenge } = await import('../runtime/tab-host')
  const { bridge, canvas, drawImage } = canvasBridge()
  Object.assign(wx, bridge)
  respond(await next('/posts'), { items: [{
    id: 'one', short_code: '1234567890', channel: 'course', state: 'published', body: 'Notes',
    images: [{ media_asset_id: 'aa', mime_type: 'image/png', size_bytes: png().byteLength }],
  }] })
  const photo = await next('/images/aa')
  for (const [panel, open, close] of [
    ['sidebar', page.openSidebar, page.closeSidebar],
    ['compose', page.compose, page.closeCompose],
    ['school', page.chooseSchool, page.dismissSchool],
  ] as const) {
    open.call(page)
    expect(state.panel).toBe(panel)
    const id = Number(state.panelId)
    if (panel === 'sidebar') {
      photo.success(previewResponse())
      await vi.waitFor(() => expect(drawImage).toHaveBeenCalledOnce())
    }
    close.call(page)
    expect(state.panel).toBe('leaving')
    page.panelClosed({ detail: { panel, id } })
    expect(state.panel).toBe('none')
    expect(canvas.width).toBe(1)
  }
  const finishChallenge = beginChallenge()
  expect(state.panel).toBe('challenge')
  finishChallenge()
  expect(state.panel).toBe('none')
  page.act({
    currentTarget: { dataset: { action: 'mode', value: 'explore', confirmText: 'Sure?' } },
  } as unknown as Parameters<typeof page.act>[0])
  expect(state.confirm).toBe('Sure?')
  page.cancel()
  expect(state.confirm).toBe('')
  expect(reads('/images/aa')).toHaveLength(1)
  expect(drawImage).toHaveBeenCalledOnce()
  page.onUnload()
})

it('keeps guest discovery and the sidebar free of member reads, including during a challenge', async () => {
  const { page, state, requests } = await mount(() => import('./discover'), ['community'], null)
  const { currentTabHost, beginChallenge } = await import('../runtime/tab-host')
  await flush()
  await page.perform('mode', { value: 'explore' })
  expect(state).toMatchObject({ guest: true, model: { items: [] } })
  page.openSidebar()
  expect(state.panel).toBe('sidebar')
  const sidebar = { detail: { panel: 'sidebar' as const, id: Number(state.panelId) } }
  expect(currentTabHost()?.hidden).toBe(true)
  const finish = beginChallenge()
  page.closeSidebar()
  page.panelClosed(sidebar)
  expect(state.panel).toBe('challenge')
  finish()
  expect(currentTabHost()?.hidden).toBe(false)
  expect(requests).toHaveLength(0)
  page.onUnload()
})

it('merges review and verification with separate cursors and only marks those two boxes read', async () => {
  const { page, state, next, reads } = await mount(() => import('../subpackages/account/notifications'), ['notifications'])
  const counts = { count: 9, by_box: { system: 5, interaction: 1, review: 1, verification: 2 } }
  respond(await next('/preferences'), { revision: 1, like_enabled: true, reply_enabled: true })
  respond(await next('/unread-count'), counts)
  respond(await next('/notifications'), { items: [] })
  await flush()
  const checks = page.perform('selectBox', { box: 'checks' })
  const base = { title_key: 'content.rejected', kind: 'business', target_status: 'unavailable', params: {} }
  const review = await next('/notifications', 1)
  const verification = await next('/notifications', 2)
  expect(new URL(review.url).searchParams.get('box')).toBe('review')
  expect(new URL(verification.url).searchParams.get('box')).toBe('verification')
  respond(review, { items: [{ ...base, id: 'older', box: 'review', updated_at: '2026-12-20T02:00:00Z' }], next_cursor: 'reviews' })
  respond(verification, { items: [{ ...base, id: 'newer', box: 'verification', updated_at: '2026-12-21T02:00:00Z' }] })
  await checks
  expect(state.model).toMatchObject({ byBox: { checks: 3 }, items: [{ id: 'newer' }, { id: 'older' }] })
  const more = page.perform('more')
  const remaining = await next('/notifications', 3)
  expect(new URL(remaining.url).searchParams.get('cursor')).toBe('reviews')
  respond(remaining, { items: [] })
  await more
  expect(reads('/notifications')).toHaveLength(4)
  const mark = page.perform('all')
  for (const [i, box] of ['review', 'verification'].entries()) {
    const write = await next('/read-all', i)
    expect(JSON.parse(new TextDecoder().decode(write.data))).toEqual({ box })
    respond(write, {}, 204)
  }
  respond(await next('/unread-count', 1), { count: 6, by_box: { system: 5, interaction: 1 } })
  respond(await next('/notifications', 4), { items: [] })
  respond(await next('/notifications', 5), { items: [] })
  await mark
  expect(state.model).toMatchObject({ byBox: { checks: 0, system: 5 } })
  page.onUnload()
})
