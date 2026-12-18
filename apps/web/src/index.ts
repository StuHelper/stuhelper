import { createShell, type AppOptions } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import App from './App.vue'
import Home from './Home.vue'
import './style.css'
export function createWebApp(options: AppOptions = {}) {
  return createShell(
    App,
    [{ path: '/', component: Home, meta: { title: 'common.home', menu: true } }],
    messages,
    options,
  )
}
