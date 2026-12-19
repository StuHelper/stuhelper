import { createShell, type AppOptions } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/admin'
import App from './App.vue'
import '@stuhelper/design-tokens/tokens.css'
import 'ant-design-vue/dist/reset.css'
import './style.css'
export function createAdminApp(options: AppOptions = {}) {
  return createShell(
    App,
    [
      {
        path: '/',
        component: () => import('./Policies.vue'),
        meta: {
          title: 'policies.title',
          permission: 'platform.policies.read',
          menu: true,
          capability: 'policies',
        },
      },
      {
        path: '/schools',
        component: () => import('./Schools.vue'),
        meta: {
          title: 'catalog.schools',
          permission: 'catalog.read',
          menu: true,
          capability: 'catalog',
        },
      },
      {
        path: '/catalog',
        component: () => import('./Catalog.vue'),
        meta: {
          title: 'catalog.catalog',
          permission: 'catalog.read',
          menu: true,
          capability: 'catalog',
        },
      },
      {
        path: '/roles',
        component: () => import('./Roles.vue'),
        meta: { title: 'roles.title', permission: 'platform.roles.read', menu: true },
      },
      {
        path: '/bindings',
        component: () => import('./Bindings.vue'),
        meta: { title: 'bindings.title', permission: 'platform.bindings.read', menu: true },
      },
      {
        path: '/audit',
        component: () => import('./Audit.vue'),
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
