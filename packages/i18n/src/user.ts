import { combine } from './index'
export default combine(
  import.meta.glob<Record<string, string>>('../locales/user/*/*.json', {
    eager: true,
    import: 'default',
  }),
)
