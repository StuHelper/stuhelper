import { combine } from './index'
export default combine(
  import.meta.glob<Record<string, string>>(
    '../locales/user/*/{auth,catalog,common,errors,profile}.json',
    {
      eager: true,
      import: 'default',
    },
  ),
)
