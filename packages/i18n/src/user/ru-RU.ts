import { combine } from '../index'
export default combine(
  import.meta.glob<Record<string, string>>('../../locales/user/ru-RU/*.json', {
    eager: true,
    import: 'default',
  }),
)['ru-RU']
