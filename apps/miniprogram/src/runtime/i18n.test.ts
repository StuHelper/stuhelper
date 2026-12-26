import { expect, it, vi, afterEach } from 'vitest'
import { setLocale, languages, t, ui, observeUI, setTheme } from './i18n'

afterEach(() => vi.unstubAllGlobals())
it('starts synchronously, loads each subpackage and commits direction only after success', async () => {
  const save = vi.fn()
  vi.stubGlobal('wx', { setStorageSync: save })
  expect(ui.loadedLocale).toBe('zh-CN')
  expect(t('consent.version', { version: 2026 })).toContain('2026')
  expect(languages).toHaveLength(8)
  const watch = vi.fn()
  const off = observeUI(watch)
  await setLocale('ar-EG')
  expect(ui.dir).toBe('rtl')
  expect(t('nav.me')).toMatch(/\p{Script=Arabic}/u)
  await expect(
    setLocale('fr-FR', async () => {
      throw new Error('offline')
    }),
  ).rejects.toThrow('offline')
  expect(ui.loadedLocale).toBe('ar-EG')
  expect(ui.dir).toBe('rtl')
  expect(save).toHaveBeenCalledTimes(1)
  expect(watch).toHaveBeenCalledTimes(1)
  let finish!: (value: Record<string, string>) => void
  const stale = new Promise<Record<string, string>>((resolve) => {
    finish = resolve
  })
  const pending = setLocale('ja-JP', () => stale)
  await setLocale('en-US')
  finish({ 'brand.name': 'stale' })
  await pending
  expect(ui.loadedLocale).toBe('en-US')
  expect(ui.dir).toBe('ltr')
  expect(t('brand.name')).toBe('StuHelper')
  off()
})

it('syncs an attached tab bar after cold locale loading and manual theme changes', async () => {
  const register = vi.fn()
  vi.stubGlobal('Component', register)
  vi.stubGlobal('wx', { setStorageSync: vi.fn() })
  vi.stubGlobal('getCurrentPages', () => [{ route: 'pages/me' }])
  await setLocale('zh-CN')
  await import('../custom-tab-bar/index')
  const { methods, lifetimes } = register.mock.calls[0][0]
  const setData = vi.fn()
  const bar = { ...methods, setData }
  const pending = setLocale('ar-EG')
  lifetimes.attached.call(bar)
  expect(setData.mock.lastCall?.[0]).toMatchObject({ current: 'me', dir: 'ltr' })
  await pending
  const value = setData.mock.lastCall?.[0]
  expect(value.dir).toBe('rtl')
  expect(value.items.at(-1).name).toBe(t('nav.me'))
  setTheme('dark')
  expect(setData.mock.lastCall?.[0].theme).toBe('dark')
  lifetimes.detached.call(bar)
  setTheme('light')
  expect(setData).toHaveBeenCalledTimes(3)
})
