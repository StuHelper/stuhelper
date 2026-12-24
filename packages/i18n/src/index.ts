import names from './native-names.json'
const nativeNames: Record<string, string> = names
export function languageName(locale: string) {
  if (typeof Intl !== 'undefined' && typeof Intl.DisplayNames === 'function')
    return new Intl.DisplayNames([locale], { type: 'language' }).of(locale.split('-')[0]) ?? locale
  return nativeNames[locale] ?? locale
}
export function formatMessage(template: string, params: Record<string, string | number> = {}) {
  return template.replace(/\{([\w.-]+)\}/g, (match, key) =>
    Object.hasOwn(params, key) ? String(params[key]) : match,
  )
}
export const direction = (locale: string) => (locale === 'ar-EG' ? 'rtl' : 'ltr')
export type Bundles = Record<string, Record<string, string>>
export function combine(files: Bundles) {
  const messages: Bundles = {}
  for (const [file, part] of Object.entries(files)) {
    const locale = file.split('/').at(-2)!
    Object.assign((messages[locale] ??= {}), part)
  }
  return messages
}

export interface LocaleBundleSource {
  locales: readonly string[]
  initial: Bundles
  load(locale: string): Promise<Record<string, string>>
}
