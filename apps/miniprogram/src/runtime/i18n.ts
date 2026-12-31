import { combine, direction, formatMessage, languageName } from '@stuhelper/i18n'
import { miniProgramExtensions } from './extensions'

type Dictionary = Record<string, string>
const basePrimary = combine(
  import.meta.glob<Dictionary>('../../../../packages/i18n/locales/user/zh-CN/*.json', {
    eager: true,
    import: 'default',
  }),
)['zh-CN']
let primary: Dictionary = basePrimary

function mergeNonCore(
  base: Dictionary,
  target: Dictionary | undefined,
  bundle: Dictionary | undefined,
): Dictionary | undefined {
  if (!bundle) return target
  for (const [key, value] of Object.entries(bundle)) {
    if (Object.hasOwn(base, key) || key === '__proto__') continue
    target ??= { ...base }
    target[key] = value
  }
  return target
}

function mergeExtensionStatic(locale: string, base: Dictionary): Dictionary {
  let merged: Dictionary | undefined
  const extensions = miniProgramExtensions()
  for (const ext of extensions) {
    merged = mergeNonCore(base, merged, ext.i18nBundles?.['zh-CN'])
  }
  if (locale !== 'zh-CN') {
    for (const ext of extensions) {
      merged = mergeNonCore(base, merged, ext.i18nBundles?.[locale])
    }
  }
  return merged ?? base
}

// Static edges let weapp-vite emit relative require.async calls in the
// correct chunk, even when this module is shared by all pages.
const loaders = {
  'zh-CN': async () => basePrimary,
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
export function syncExtensionPrimaryLocale() {
  primary = mergeExtensionStatic('zh-CN', basePrimary)
  if (ui.loadedLocale === 'zh-CN') {
    ui.msg = primary
    listeners.forEach((fn) => fn())
  }
}
let request = 0
export async function setLocale(locale: Locale, load = loaders[locale]) {
  const seq = ++request
  if (!Object.hasOwn(loaders, locale)) throw new RangeError()
  const extensions = miniProgramExtensions()
  const [messages, ...extLoaded] = await Promise.all([
    load(),
    ...extensions.map((ext) =>
      ext.loadI18nBundle
        ? ext.loadI18nBundle(locale).catch((err) => {
            console.warn('Extension locale bundle failed:', ext.id, locale, err)
            return undefined
          })
        : Promise.resolve(undefined),
    ),
  ])
  if (seq !== request) return
  if (!messages?.['brand.name']) throw new Error('Missing locale')
  let merged = mergeExtensionStatic(locale, messages)
  for (const extra of extLoaded) {
    const next = mergeNonCore(messages, merged === messages ? undefined : merged, extra)
    if (next) merged = next
  }
  wx.setStorageSync('locale', locale)
  Object.assign(ui, { loadedLocale: locale, dir: direction(locale), msg: merged })
  listeners.forEach((fn) => fn())
}
export function setTheme(theme: string) {
  if (!['light', 'dark', 'system'].includes(theme)) return
  wx.setStorageSync('theme', theme)
  ui.theme = theme
  updateStatusBar()
  listeners.forEach((fn) => fn())
}

export function updateStatusBar(system = wx.getAppBaseInfo?.().theme) {
  const dark = (ui.theme === 'system' ? system : ui.theme) === 'dark'
  wx.setNavigationBarColor?.({
    frontColor: dark ? '#ffffff' : '#000000',
    backgroundColor: dark ? '#141416' : '#ffffff',
  })
}
