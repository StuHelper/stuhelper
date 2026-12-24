import { combine, direction, formatMessage, languageName } from '@stuhelper/i18n'

type Dictionary = Record<string, string>
const primary = combine(
  import.meta.glob<Dictionary>('../../../../packages/i18n/locales/user/zh-CN/*.json', {
    eager: true,
    import: 'default',
  }),
)['zh-CN']

// Static edges let weapp-vite emit relative require.async calls in the
// correct chunk, even when this module is shared by all pages.
const loaders = {
  'zh-CN': async () => primary,
  'en-US': async () => (await import('../subpackages/locales/en-US')).default,
  'ar-EG': async () => (await import('../subpackages/locales/ar-EG')).default,
  'es-ES': async () => (await import('../subpackages/locales/es-ES')).default,
  'fr-FR': async () => (await import('../subpackages/locales/fr-FR')).default,
  'ru-RU': async () => (await import('../subpackages/locales/ru-RU')).default,
  'ja-JP': async () => (await import('../subpackages/locales/ja-JP')).default,
  'ko-KR': async () => (await import('../subpackages/locales/ko-KR')).default,
}
export type Locale = keyof typeof loaders
export const languages = Object.keys(loaders).map((value) => ({ value, name: languageName(value) }))
export const ui = {
  loadedLocale: 'zh-CN' as Locale,
  dir: direction('zh-CN'),
  theme: 'system',
  msg: primary,
}
export const t = (key: string, params?: Record<string, string | number>) =>
  formatMessage(ui.msg[key] ?? primary[key] ?? key, params)

const listeners = new Set<() => void>()
export function observeUI(fn: () => void) {
  listeners.add(fn)
  return () => listeners.delete(fn)
}
let request = 0
export async function setLocale(locale: Locale, load = loaders[locale]) {
  const seq = ++request
  if (!Object.hasOwn(loaders, locale)) throw new RangeError()
  const messages = await load()
  if (seq !== request) return
  if (!messages?.['brand.name']) throw new Error('Missing locale')
  wx.setStorageSync('locale', locale)
  Object.assign(ui, { loadedLocale: locale, dir: direction(locale), msg: messages })
  listeners.forEach((fn) => fn())
}
export function setTheme(theme: string) {
  if (!['light', 'dark', 'system'].includes(theme)) return
  wx.setStorageSync('theme', theme)
  ui.theme = theme
  listeners.forEach((fn) => fn())
}
