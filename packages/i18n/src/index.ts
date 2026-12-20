export const languageName = (locale: string) =>
  new Intl.DisplayNames([locale], { type: 'language' }).of(
    locale === 'zh-TW' ? 'zh-Hant' : locale.split('-')[0],
  )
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
