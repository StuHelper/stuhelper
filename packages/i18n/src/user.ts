import { combine, type LocaleBundleSource } from './index'

const loaders = {
  'en-US': () => import('./user/en-US'),
  'fr-FR': () => import('./user/fr-FR'),
  'ru-RU': () => import('./user/ru-RU'),
  'ja-JP': () => import('./user/ja-JP'),
  'ko-KR': () => import('./user/ko-KR'),
  'es-ES': () => import('./user/es-ES'),
  'ar-EG': () => import('./user/ar-EG'),
}
const initial = combine(
  import.meta.glob<Record<string, string>>('../locales/user/zh-CN/*.json', {
    eager: true,
    import: 'default',
  }),
)
const source: LocaleBundleSource = {
  locales: ['zh-CN', ...Object.keys(loaders)].sort(),
  initial,
  async load(locale) {
    if (locale === 'zh-CN') return initial[locale]
    if (!Object.hasOwn(loaders, locale)) throw new RangeError('Unknown locale')
    return (await loaders[locale as keyof typeof loaders]()).default
  },
}
export default source
