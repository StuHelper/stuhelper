import { combine } from './index'
export default combine(
  import.meta.glob<Record<string, string>>(
    '../locales/admin/*/{audit,catalog,common,errors,permissions,policies,rbac}.json',
    {
      eager: true,
      import: 'default',
    },
  ),
)
