import { combine } from '../index'
export default combine(
  import.meta.glob<Record<string, string>>('../../locales/user/ja-JP/*.json', {
    eager: true,
    import: 'default',
  }),
)['ja-JP']
