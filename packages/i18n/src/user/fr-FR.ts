import { combine } from '../index'
export default combine(
  import.meta.glob<Record<string, string>>('../../locales/user/fr-FR/*.json', {
    eager: true,
    import: 'default',
  }),
)['fr-FR']
