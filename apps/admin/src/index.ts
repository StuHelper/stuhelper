import { createShell, type AppOptions } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/admin'
import App from './App.vue'
import Policies from './Policies.vue'
import Audit from './Audit.vue'
import 'ant-design-vue/dist/reset.css'
import './style.css'
export function createAdminApp(options: AppOptions = {}) {
  return createShell(
    App,
    [
      {
        path: '/',
        component: Policies,
        meta: {
          title: 'policies.title',
          permission: 'platform.policies.read',
          menu: true,
          capability: 'policies',
        },
      },
      {
        path: '/audit',
        component: Audit,
        meta: {
          title: 'audit.title',
          permission: 'platform.audit.read',
          menu: true,
          capability: 'audit',
        },
      },
    ],
    messages,
    options,
  )
}
