import { combine } from '../index'
export default combine(
  import.meta.glob<Record<string, string>>('../../locales/user/en-US/*.json', {
    eager: true,
    import: 'default',
  }),
)['en-US']
