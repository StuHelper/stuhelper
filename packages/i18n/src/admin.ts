import { combine } from './index'
export default combine(
  import.meta.glob<Record<string, string>>(
    '../locales/admin/*/{access,audit,catalog,common,errors,moderation,permissions,policies,policyCenter,preferences,rbac,shell}.json',
    {
      eager: true,
      import: 'default',
    },
  ),
)
