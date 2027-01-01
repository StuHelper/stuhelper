import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { WechatRequestOptions } from '@stuhelper/client-core/miniprogram'
import app from '../app.json'
import styles from '../app.wxss?raw'
import header from '../components/root-header.wxml?raw'
import compose from '../components/sh-compose-sheet/index.wxml?raw'
import school from '../components/sh-school-sheet/index.wxml?raw'
import navbar from '../components/sh-navbar/index.wxml?raw'
import dock from './index.wxml?raw'
import dockStyles from './index.wxss?raw'
import tokens from '../../../../packages/design-tokens/src/miniprogram.gen.wxss?raw'

const request = vi.fn<(options: WechatRequestOptions) => { abort(): void }>(() => ({
  abort: vi.fn(),
}))
const roots = ['discover', 'catalog', 'feed', 'me'] as const
const pages = import.meta.glob<{ usingComponents: Record<string, string> }>('../pages/*.json', {
  eager: true,
  import: 'default',
})
beforeEach(() => {
  vi.stubGlobal(
    'getCurrentPages',
    vi.fn(() => []),
  )
  vi.stubGlobal('wx', {
    switchTab: vi.fn(),
    navigateTo: vi.fn(),
    setStorageSync: vi.fn(),
    request: request.mockClear(),
  })
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetModules()
})

async function component(load: () => Promise<unknown>) {
  const register = vi.fn()
  vi.stubGlobal('Component', register)
  await load()
  const { data, methods, properties, observers, lifetimes } = register.mock.calls[0][0]
  const state = { ...data }
  for (const [key, prop] of Object.entries<{ type: { name: string }; value: unknown }>(
    properties ?? {},
  )) {
    expect(typeof prop.value, key).toBe(prop.type.name.toLowerCase())
    state[key] = prop.value
  }
  const instance = {
    ...methods,
    data: state,
    setData: vi.fn((patch: object) => Object.assign(state, patch)),
    triggerEvent: vi.fn(),
  }
  return {
    instance,
    state,
    observers,
    attach: () => lifetimes.attached.call(instance),
    detach: () => lifetimes.detached.call(instance),
    visible(open: boolean, id: number) {
      Object.assign(state, { visible: open, panelId: id })
      observers['visible, panelId'].call(instance, open, id)
    },
  }
}

it.each(roots)('only accepts the bound %s host before and after a child page', async (root) => {
  const { bindTabHost, releaseTabHost } = await import('../runtime/tab-host')
  const { session, publishSession } = await import('../runtime/session')
  const { setTheme, setLocale } = await import('../runtime/i18n')
  session.capabilities = ['catalog', 'community', 'reviews']
  const bar = await component(() => import('./index'))
  const select = (route: string) => bar.instance.select({ currentTarget: { dataset: { route } } })
  const owner = { setData: vi.fn(), compose: vi.fn(), retap: vi.fn(), chooseSchool: vi.fn() }
  bar.attach()
  expect(bar.state).toMatchObject({ current: 'discover', hidden: true })
  select('feed')
  expect(wx.switchTab).not.toHaveBeenCalled()
  bindTabHost(owner, root)
  expect(bar.state).toMatchObject({ current: root, hidden: false })
  select(root)
  select('create')
  expect(owner.retap).toHaveBeenCalledOnce()
  expect(owner.compose).toHaveBeenCalledOnce()
  select(root === 'me' ? 'feed' : 'me')
  expect(wx.switchTab).toHaveBeenCalledOnce()
  releaseTabHost(owner)
  bar.instance.setData.mockClear()
  setTheme('dark')
  await setLocale('ar-EG')
  session.unreadStatus = 'ready'
  session.unreadCount = 115
  publishSession()
  expect(bar.state).toMatchObject({
    current: root,
    hidden: true,
    themeClass: 'dark',
    dir: 'rtl',
  })
  for (const [patch] of bar.instance.setData.mock.calls) {
    expect(patch).not.toHaveProperty('current')
    expect(patch).not.toHaveProperty('hidden')
  }
  expect(getCurrentPages).not.toHaveBeenCalled()
  bindTabHost(owner, root)
  expect(bar.state).toMatchObject({ current: root, hidden: false })
  bar.detach()
  releaseTabHost(owner)
  expect(bar.state.hidden).toBe(false)
})

it('centers creation with one optional tab and leaves unread counts on the navbar only', async () => {
  const { session, publishSession } = await import('../runtime/session')
  const bar = await component(() => import('./index'))
  session.capabilities = ['catalog', 'reviews']
  session.unreadStatus = 'ready'
  session.unreadCount = 3
  bar.attach()
  expect(dock).not.toContain('unread')
  expect(dock).toContain('filled="{{current===item.value}}"')
  expect(bar.state.items).toMatchObject([
    { value: 'discover' },
    { value: 'catalog' },
    { value: 'create' },
    { value: 'me', wide: true },
  ])
  session.unreadStatus = 'unknown'
  session.capabilities = ['community']
  publishSession()
  expect(bar.state).not.toHaveProperty('unread')
  expect(bar.state.items).toMatchObject([
    { value: 'discover', wide: true },
    { value: 'create' },
    { value: 'feed' },
    { value: 'me' },
  ])
  bar.detach()
})

it('discards a drawer once on sheet replacement, release, or a blocked opening', async () => {
  const { bindTabHost, releaseTabHost, showSheet, beginChallenge } = await import('../runtime/tab-host')
  const owner = { setData: vi.fn(), compose: vi.fn(), retap: vi.fn(), chooseSchool: vi.fn() }
  bindTabHost(owner, 'feed')
  for (const sheet of ['compose', 'school'] as const) {
    const dismiss = vi.fn()
    showSheet(owner, 'options', dismiss)
    showSheet(owner, sheet)
    expect(dismiss).toHaveBeenCalledOnce()
    expect(owner.setData.mock.lastCall![0].panel).toBe(sheet)
  }
  const finish = beginChallenge()
  const blocked = vi.fn()
  showSheet(owner, 'options', blocked)
  expect(blocked).toHaveBeenCalledOnce()
  expect(owner.setData.mock.lastCall![0].panel).toBe('challenge')
  finish()
  const release = vi.fn()
  showSheet(owner, 'options', release)
  releaseTabHost(owner)
  expect(release).toHaveBeenCalledOnce()
})

it('waits for both popup leave events across replacement and challenge, even on late attach', async () => {
  const { bindTabHost, showSheet, beginChallenge, finishSheet } = await import(
    '../runtime/tab-host'
  )
  const owner = { setData: vi.fn(), compose: vi.fn(), retap: vi.fn(), chooseSchool: vi.fn() }
  bindTabHost(owner, 'feed')
  const bar = await component(() => import('./index'))
  const first = await component(() => import('../components/sh-compose-sheet/index'))
  const next = await component(() => import('../components/sh-school-sheet/index'))
  showSheet(owner, 'compose')
  const a = owner.setData.mock.lastCall![0].panelId
  first.visible(true, a)
  bar.attach()
  expect(bar.state).toMatchObject({ current: 'feed', hidden: true })
  bar.instance.select({ currentTarget: { dataset: { route: 'create' } } })
  expect(owner.compose).not.toHaveBeenCalled()
  first.instance.close()
  expect(first.instance.triggerEvent).toHaveBeenCalledWith('close', { id: a })
  showSheet(owner, 'school')
  const b = owner.setData.mock.lastCall![0].panelId
  first.visible(false, b)
  next.visible(true, b)
  next.instance.choose({ currentTarget: { dataset: { school: 'east' } } })
  expect(next.instance.triggerEvent).toHaveBeenCalledWith('select', { school: 'east', id: b })
  next.instance.close()
  expect(next.instance.triggerEvent).toHaveBeenCalledWith('close', { id: b })
  const end = beginChallenge()
  next.visible(false, owner.setData.mock.lastCall![0].panelId)
  for (const [sheet, panel, id] of [
    [first, 'compose', a],
    [next, 'school', b],
  ] as const) {
    expect(sheet.instance.triggerEvent).not.toHaveBeenCalledWith('closed', expect.anything())
    sheet.instance.closed()
    expect(sheet.instance.triggerEvent).toHaveBeenLastCalledWith('closed', { panel, id })
    finishSheet(owner, { detail: sheet.instance.triggerEvent.mock.lastCall[1] })
    expect(bar.state.hidden).toBe(true)
  }
  end()
  expect(bar.state.hidden).toBe(false)
  bar.detach()
})

it.each(['Algebra', ''])(
  'shows the source school of a draft with target "%s"',
  async (target_name) => {
    const { session } = await import('../runtime/session')
    const { ui } = await import('../runtime/i18n')
    ui.msg = {
      ...ui.msg,
      'academic.draft.context': '{school} / {target}',
      'academic.draft.targetUnavailable': 'Unavailable',
    }
    Object.assign(session, {
      principal: { id: 'member' },
      capabilities: ['reviews', 'catalog'],
      school: 'west',
      schools: [
        { slug: 'east', name: 'East' },
        { slug: 'west', name: 'West' },
      ],
    })
    const sheet = await component(() => import('../components/sh-compose-sheet/index'))
    sheet.visible(true, 2)
    await vi.waitFor(() => expect(request).toHaveBeenCalledOnce())
    const items = [
      { id: 'draft', school: 'east', target_kind: 'course', target_id: 'course', target_name },
    ]
    request.mock.calls[0][0].success({
      statusCode: 200,
      header: { 'Content-Type': 'application/json' },
      data: new TextEncoder().encode(JSON.stringify({ items })).buffer,
    })
    await vi.waitFor(() =>
      expect(sheet.state.draftContext).toBe('East / ' + (target_name || 'Unavailable')),
    )
    expect(compose).toContain('{{draftContext}}')
    sheet.instance.resumeDraft()
    const url = new URL(vi.mocked(wx.navigateTo).mock.calls[0][0].url, 'https://example.test')
    if (target_name) {
      expect(url.pathname).toBe('/subpackages/catalog/editor')
      expect(Object.fromEntries(url.searchParams)).toMatchObject({
        draft: 'draft',
        school: 'east',
        id: 'course',
        kind: 'course',
      })
    } else {
      expect(url.pathname).toBe('/subpackages/catalog/drafts')
      expect(url.searchParams.get('section')).toBe('drafts')
    }
    sheet.visible(false, 2)
    expect(sheet.state.draftContext).toBe('')
    sheet.visible(true, 3)
    sheet.instance.closed()
    expect(sheet.instance.triggerEvent).not.toHaveBeenCalledWith('closed', expect.anything())
    expect(request).toHaveBeenCalledTimes(2)
    sheet.detach()
    expect(request.mock.results[1].value.abort).toHaveBeenCalledOnce()
  },
)

it('registers and wires both popups on exactly the four roots', () => {
  expect(Object.keys(app.usingComponents).sort()).toEqual([
    'sh-icon',
    'sh-mod-action',
    'sh-navbar',
    'sh-page-overlay',
  ])
  for (const [panel, markup] of [
    ['compose', compose],
    ['school', school],
  ] as const) {
    const name = 'sh-' + panel + '-sheet'
    for (const [path, page] of Object.entries(pages)) {
      const root = roots.some((tab) => path === '../pages/' + tab + '.json')
      expect(page.usingComponents?.[name]).toBe(root ? '/components/' + name + '/index' : undefined)
    }
    const tag = header.split('\n').find((line) => line.startsWith('<' + name))!
    expect(tag).toContain('panelId="{{panelId}}"')
    expect(tag).toContain('bind:closed="panelClosed"')
    expect(markup).toContain('bind:leaved="closed"')
    expect(markup).toContain('t-class="sheet-popup"')
    expect(markup).toContain('t-class-content="sheet-content"')
    expect(markup).toContain('<scroll-view scroll-y')
  }
  expect(styles).toMatch(
    /\.sheet-popup,\s*\.sheet-content\s*{[^}]*border-radius: 18px 18px 0 0;[^}]*overflow: hidden;/,
  )
})

it('reserves one generated dock height plus the inset on roots and only the inset on children', () => {
  expect(dock).toContain('aria-hidden="{{hidden}}"')
  expect(dock).toContain('sh-tabbar {{themeClass}} {{dir}}')
  expect(tokens).toContain('--dock-height: 44px')
  expect(tokens).toContain('--compose-width: 40px')
  expect(tokens).toContain('--compose-height: 28px')
  expect(tokens).toContain('--compose-radius: 8px')
  expect(tokens).toContain('--compose-size: 40px')
  expect(tokens).toContain('--safe-bottom: env(safe-area-inset-bottom, 0px)')
  expect(styles).toContain('--dock-space: calc(var(--dock-height) + max(4px, var(--safe-bottom)))')
  expect(styles).toMatch(
    /\.sh-page\.root > \.stack\s*{\s*padding-bottom: calc\(var\(--dock-space\) \+ var\(--space-section\)\)/,
  )
  expect(styles).toMatch(
    /\.sh-page > \.stack\s*{[^}]*padding-bottom: calc\(var\(--space-section\) \+ var\(--safe-bottom\)\)/,
  )
  expect(dockStyles).toMatch(
    /\.sh-tabbar\s*{[^}]*height: var\(--dock-space\);[^}]*background: rgba\(255,255,255,0.96\)/,
  )
  expect(dockStyles).toContain('height: var(--dock-height)')
  expect(dockStyles).not.toMatch(/safe-bottom|safe-area/)
  expect(dockStyles).toContain('border-top: 0.5px solid rgba(60,60,67,0.12)')
  expect(dockStyles).toMatch(
    /\.create\s*{[^}]*width: var\(--compose-width\);[^}]*height: var\(--compose-height\);[^}]*border-radius: var\(--compose-radius\);[^}]*background: var\(--c-blue\)/,
  )
})

it('provides typed navbar defaults, directional controls and physical right clearance', async () => {
  const { t } = await import('../runtime/i18n')
  const nav = await component(() => import('../components/sh-navbar/index'))
  const labels = nav.observers['heading,school,unread,unreadKnown,dir']
  expect(header).toContain('unread-known="{{unreadKnown}}"')
  labels.call(nav.instance)
  expect(nav.state.bellLabel).toBe(t('notifications.title'))
  nav.state.unreadKnown = true
  labels.call(nav.instance)
  expect(nav.state.bellLabel).toBe(t('notifications.unread', { count: 0 }))
  expect(navbar).toContain('padding-right: {{rightReserve}}px')
  expect(styles).toContain('.rtl .t-cell__right-icon')
  expect(styles).toContain('--td-radio-icon-checked-color: var(--button-fill)')
  expect(styles).toContain('--td-radio-icon-color: var(--on-accent)')
  expect(styles).toMatch(/\.handle\s*{[^}]*direction: ltr;[^}]*unicode-bidi: isolate;/)
  expect(styles).toMatch(
    /\.inline-meta\s*{[^}]*display: inline-flex;[^}]*align-items: center;[^}]*gap: 4px;/,
  )
})

it('renders all curated icons as local SVG masks, including filled tabs and explicit colors', async () => {
  const { shIcons, shIconSvg } = await import('../runtime/sh-icons.gen')
  const icon = await component(() => import('../components/sh-icon/index'))
  expect(icon.state).toMatchObject({ size: 20, color: '', filled: false })
  const markup = (await import('../components/sh-icon/index.wxml?raw')).default
  expect(markup).toContain("background-color: {{color || 'currentColor'}}")
  const css = (await import('../components/sh-icon/index.wxss?raw')).default
  const declarations = css.split('\n').map((line) => line.trim())
  for (const prefix of ['-webkit-', '']) {
    expect(declarations).toContain(prefix + 'mask-repeat: no-repeat;')
    expect(declarations).toContain(prefix + 'mask-position: center;')
  }
  const names = Object.keys(shIcons) as Array<keyof typeof shIcons>
  expect(names).toHaveLength(67)
  expect(names).toContain('menu')
  for (const name of ['house', 'bookOpen', 'messagesSquare', 'userRound', 'heart', 'bookmark', 'thumbsUp', 'star'] as const) {
    expect(shIconSvg(name, true)).not.toBe(shIconSvg(name, false))
  }
  expect(shIcons.keyRound).toContain('fill="black"')
  const update = icon.observers['name, filled']
  for (const name of names) {
    for (const filled of [false, true]) {
      update.call(icon.instance, name, filled)
      const svg = shIconSvg(name, filled)
      expect(svg).toContain('width="24" height="24"')
      expect(svg).not.toContain('currentColor')
      expect(icon.state.mask).toBe(
        "url('data:image/svg+xml;base64," + Buffer.from(svg).toString('base64') + "')",
      )
    }
  }
})

it('never paints an unmasked square before a name is set or after an unknown name', async () => {
  const icon = await component(() => import('../components/sh-icon/index'))
  const markup = (await import('../components/sh-icon/index.wxml?raw')).default
  expect(icon.state.mask).toBe('none')
  expect(markup).toMatch(/<view [^>]*wx:if="{{mask !== 'none'}}"[^>]*background-color:/)
  const update = icon.observers['name, filled']
  for (const unknown of ['', 'missing', 'constructor', '__proto__']) {
    update.call(icon.instance, 'house', true)
    expect(icon.state.mask).not.toBe('none')
    update.call(icon.instance, unknown, true)
    expect(icon.state.mask).toBe('none')
  }
})

it('mirrors only directional glyphs in RTL and keeps list arrows on a single transform', async () => {
  const icon = await component(() => import('../components/sh-icon/index'))
  const markup = (await import('../components/sh-icon/index.wxml?raw')).default
  const css = (await import('../components/sh-icon/index.wxss?raw')).default
  const settings = (await import('../subpackages/account/settings.wxml?raw')).default
  expect(icon.state.dir).toBe('inherit')
  expect(markup).toContain("directional && dir === 'rtl' ? 'mirrored' : ''")
  expect(css).toContain('.mirrored { transform: scaleX(-1); }')
  expect(navbar).toContain(`dir="{{dir}}" name="{{atRoot?'house':'chevronLeft'}}"`)
  expect(settings).toContain('dir="{{dir}}" name="logOut"')
  expect(settings).not.toMatch(/<sh-icon class="arrow"[^>]* dir=/)
  for (const name of ['logOut', 'chevronLeft', 'chevronRight', 'house', 'chevronDown']) {
    icon.observers['name, filled'].call(icon.instance, name, false)
    expect(icon.state.directional).toBe(['logOut', 'chevronLeft', 'chevronRight'].includes(name))
  }
})

it('builds the sidebar on open from permitted slots, with no remote summary fetch', async () => {
  Object.assign(wx, { getWindowInfo: () => ({ statusBarHeight: 24 }) })
  const { session } = await import('../runtime/session')
  const { registerMiniProgramExtensions } = await import('../runtime/extensions')
  session.capabilities = ['catalog', 'favorites', 'feedback']
  session.school = 'east'
  session.schools = [{ slug: 'east', my_schedule_enabled: false }] as typeof session.schools
  const { enabled } = await import('../runtime/routes')
  expect(enabled('schedule')).toBe(false)
  session.schools[0].my_schedule_enabled = true
  registerMiniProgramExtensions([{
    id: 'test',
    routes: {
      tool: { path: '/subpackages/sample/tool', title: 'nav.home' },
      locked: { path: '/subpackages/sample/locked', title: 'nav.me', member: true },
    },
    entries: [
      { slot: 'home.services', route: 'tool', order: 10, icon: 'school' },
      { slot: 'profile.services', route: 'locked', order: 20, icon: 'card' },
    ],
  }])
  const drawer = await component(() => import('../components/sh-sidebar/index'))
  drawer.visible(true, 1)
  expect(drawer.state.top).toBe(66)
  expect(drawer.state.groups[0].rows.map((r: { value: string }) => r.value)).toEqual(['tool'])
  expect(drawer.state.actions.map((r: { value: string }) => r.value)).toEqual(['schedule', 'feedback', 'settings'])
  expect(request).not.toHaveBeenCalled()
  drawer.instance.open({ currentTarget: { dataset: { route: 'settings', params: { section: 'locale' } } } })
  expect(drawer.instance.triggerEvent).toHaveBeenCalledWith('close')
  expect(wx.navigateTo).toHaveBeenCalledWith({ url: expect.stringContaining('settings?section=locale') })
  drawer.visible(false, 2)
  drawer.instance.closed()
  expect(drawer.instance.triggerEvent).toHaveBeenLastCalledWith('closed', { panel: 'sidebar', id: 1 })
  vi.useFakeTimers()
  try {
    drawer.instance.triggerEvent.mockClear()
    drawer.visible(true, 2)
    drawer.visible(false, 2)
    drawer.visible(true, 3)
    vi.advanceTimersByTime(300)
    expect(drawer.instance.triggerEvent).not.toHaveBeenCalled()
    drawer.visible(false, 3)
    vi.advanceTimersByTime(300)
    expect(drawer.instance.triggerEvent).toHaveBeenCalledTimes(1)
    expect(drawer.instance.triggerEvent).toHaveBeenCalledWith('closed', { panel: 'sidebar', id: 3 })
    drawer.instance.closed()
    expect(drawer.instance.triggerEvent).toHaveBeenCalledTimes(1)
    drawer.visible(true, 4)
    drawer.visible(false, 4)
    drawer.detach()
    vi.advanceTimersByTime(300)
    expect(drawer.instance.triggerEvent).toHaveBeenCalledTimes(1)
  } finally {
    vi.useRealTimers()
  }
})
