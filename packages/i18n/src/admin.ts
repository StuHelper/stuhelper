import { combine } from './index'
export default combine(
  import.meta.glob<Record<string, string>>('../locales/admin/*/*.json', {
    eager: true,
    import: 'default',
  }),
)
