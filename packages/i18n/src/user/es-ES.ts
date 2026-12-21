import { combine } from '../index'
export default combine(
  import.meta.glob<Record<string, string>>('../../locales/user/es-ES/*.json', {
    eager: true,
    import: 'default',
  }),
)['es-ES']
