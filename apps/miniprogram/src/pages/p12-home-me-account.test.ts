import { afterEach, expect, it, vi } from 'vitest'
import type { HttpError } from '@stuhelper/client-core'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import type { screen } from '../runtime/page'
import type { Schema } from '../runtime/session'
import styles from '../app.wxss?raw'
import auth from './auth.wxml?raw'
import discover from './discover.wxml?raw'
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
  const register = vi.fn<(options: ReturnType<typeof screen>) => void>()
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
  session.capabilities = capabilities
  const definition = register.mock.calls[0][0]
  const state: Record<string, unknown> = { ...definition.data }
  const page = Object.assign(definition, {
    busy: false,
    query: {},
    setData(data: Record<string, unknown>, done?: () => void) {
      Object.assign(state, data)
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
    errorAction: { route: 'sampleAction', label: t('common.confirm'), params: { school: 'east' } },
    model: {
      links: expect.arrayContaining([
        expect.objectContaining({ value: 'groups', name: t('groups.viewAll') }),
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

it('prefers a business error to an offline sibling and preserves a lone transport error', async () => {
  const { state, page, t, next } = await home()
  const schedule = await next('/next-class-day')
  schedule.fail({ errMsg: 'offline' })
  respond(await next('/courses'), { code: 'invalid' }, 422)
  respond(await next('/posts'), { items: [] })
  await flush()
  expect(state).toMatchObject({ ready: false, error: t('error.invalid') })
  page.retry()
  const retry = await next('/next-class-day', 1)
  retry.fail({ errMsg: 'offline' })
  respond(await next('/courses', 1), { items: [] })
  respond(await next('/posts', 1), { items: [] })
  await flush()
  expect(state).toMatchObject({ ready: false, error: t('error.network') })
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

it('gates the whole schedule, unread count and error action in the home template', () => {
  const hero = discover.match(/<view [^>]*class="hero"[^>]*>/)?.[0]
  expect(hero).toContain('ready && !error')
  expect(discover).toContain('unreadKnown && unread')
  expect(discover).toContain('inline-meta')
  expect(discover).toContain('components/status.wxml')
  expect(status).toContain('bind:tap="runErrorAction"')
  expect(status).toContain('{{errorAction.label}}')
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
  expect(me).toContain('class="muted handle"')
  expect(me).toMatch(/<\/block>\s*<view [^>]*wx:if="{{model.workbench}}"/)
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
        expect.objectContaining({ value: 'devices', name: t('devices.title'), icon: 'mobile' }),
      ]),
      themes: expect.arrayContaining([{ value: 'dark', label: t('shell.themeDark') }]),
    },
  })
  expect(wx.pageScrollTo).toHaveBeenCalledWith({ scrollTop: 450, duration: 0 })
  expect(settings).not.toContain('<t-cell')
  expect(requests).toHaveLength(0)
  page.onUnload()
})

it('gives form fields and standalone inputs a full label row in either direction', () => {
  expect(favorites).toMatch(
    /<t-form-item\b[^>]*\slabel="{{msg\['favorites\.name'\]}}"[^>]*>\s*<t-input\b[^>]*\sdata-field="name"/,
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
    url: '/subpackages/catalog/homepage?code=1234567890&school=west',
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
    route: 'homepage',
    params: { code: row.target_code, school: 'west' },
  })
  expect(notificationTarget({ ...row, target_code: '' })).toBeUndefined()
  expect(notificationTarget({ ...row, target_code: '999' })).toBeUndefined()
  expect(notificationTarget({ ...row, params: { school: 'bad/scope' } })).toBeUndefined()
  expect(notificationTarget({ ...row, params: {} })).toBeUndefined()
  expect(notificationTarget({ ...row, target_status: 'unavailable' })).toBeUndefined()
})
