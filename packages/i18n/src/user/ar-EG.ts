import { combine } from '../index'
export default combine(
  import.meta.glob<Record<string, string>>('../../locales/user/ar-EG/*.json', {
    eager: true,
    import: 'default',
  }),
)['ar-EG']
